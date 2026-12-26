// withdraw_submit.go 常规提现链上提交器：周期扫描 withdraw_tab 待提交单（PENDING）
// → 标 SUBMITTING（发交易前置位，防崩溃重发双提）→ withdrawByAdmin 交易（透传用户
// EIP-712 签名，链上验签 + withdrawId 防重）→ WaitMined → SUBMITTED；revert → FAILED
// + withdraw_failed 消息（trade-svr 消费自动解冻）。
// 卡单策略：SUBMITTING 卡住（提交器崩溃/交易丢失）不自动重提——交易可能已广播，
// 重发虽被链上 withdrawId 防重兜底但会 revert 噪声，置 FAILED 误判；只告警人工处理。
package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/contracts/vault"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/mq"
	"hybrid-ex/service/chain-svr/internal/svc"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/segmentio/kafka-go"
	"github.com/zeromicro/go-zero/core/logc"
)

// withdrawSubmitBatchSize 单轮扫描的提现单批量上限
const withdrawSubmitBatchSize = 20

// withdrawStuckSubmittingAge SUBMITTING 卡单告警阈值（提交器崩溃/交易丢失，资金冻结卡住）
const withdrawStuckSubmittingAge = 10 * time.Minute

// WithdrawSubmitter 常规提现提交器：扫 withdraw_tab PENDING 单 → withdrawByAdmin 上链。
// 与 SettlementScanner 同构的后台扫描循环（复用 Chain.ScanInterval 与 operator 私钥）
type WithdrawSubmitter struct {
	ctx         context.Context
	svcCtx      *svc.ServiceContext
	withdrawDAO dao.WithdrawDAO
	// client 链 RPC 客户端
	client *ethclient.Client
	// transactor Vault 合约交易发送器（abigen 生成）
	transactor *vault.VaultTransactor
	// txOpts 交易发送选项（vault owner 私钥 + 链 ID，发送时复制并按调用设置 ctx）
	txOpts *bind.TransactOpts
	// tokenAddrBySym token 符号 → 链上合约地址（NATIVE = 零地址）
	tokenAddrBySym map[string]common.Address
	// tokenDecimalsBySym token 符号 → 精度（人读单位 → 链上最小单位换算）
	tokenDecimalsBySym map[string]int
	// failProducer 提交失败 → withdraw_failed 主题（trade-svr 消费自动解冻）
	failProducer mq.IProducer
}

// NewWithdrawSubmitter 构造提交器：拨号链 RPC → 解析 operator 私钥（须为 vault
// owner，withdrawByAdmin onlyOwner）→ 构造 Vault 交易发送器 → 加载 token 符号映射
func NewWithdrawSubmitter(ctx context.Context, svcCtx *svc.ServiceContext,
	withdrawDAO dao.WithdrawDAO, tokenDAO dao.TokenDAO) (*WithdrawSubmitter, error) {
	client, _, _, vaultAddr, _, err := dialChain(ctx, svcCtx.Config.Chain)
	if err != nil {
		return nil, err
	}
	if svcCtx.Config.Chain.OperatorPrivateKey == "" {
		client.Close()
		return nil, fmt.Errorf("chain operator private key required")
	}
	key, err := crypto.HexToECDSA(strings.TrimPrefix(svcCtx.Config.Chain.OperatorPrivateKey, "0x"))
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("parse operator private key: %w", err)
	}
	chainID, err := client.ChainID(ctx)
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("chain id: %w", err)
	}
	txOpts, err := bind.NewKeyedTransactorWithChainID(key, chainID)
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("new keyed transactor: %w", err)
	}
	transactor, err := vault.NewVaultTransactor(vaultAddr, client)
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("new vault transactor: %w", err)
	}
	tokenAddrBySym, tokenDecimalsBySym, err := loadTokenContracts(ctx, tokenDAO)
	if err != nil {
		client.Close()
		return nil, err
	}
	return &WithdrawSubmitter{
		ctx:                ctx,
		svcCtx:             svcCtx,
		withdrawDAO:        withdrawDAO,
		client:             client,
		transactor:         transactor,
		txOpts:             txOpts,
		tokenAddrBySym:     tokenAddrBySym,
		tokenDecimalsBySym: tokenDecimalsBySym,
		failProducer:       mq.NewKafkaProducer(svcCtx.Config.Kafka.Brokers, consts.TopicWithdrawFailed, &kafka.Hash{}),
	}, nil
}

// Start 启动扫描循环（后台协程），ctx 取消后退出
func (s *WithdrawSubmitter) Start(ctx context.Context) {
	s.ctx = ctx
	go s.loop()
}

func (s *WithdrawSubmitter) loop() {
	interval := s.svcCtx.Config.Chain.ScanInterval
	logc.Infof(s.ctx, "withdraw submitter started, interval: %v", interval)
	for {
		select {
		case <-s.ctx.Done():
			logc.Infof(s.ctx, "withdraw submitter stopped")
			return
		case <-time.After(interval):
		}
		s.scanOnce()
	}
}

// scanOnce 单轮：待提交单逐笔提交 + SUBMITTING 卡单告警扫描
func (s *WithdrawSubmitter) scanOnce() {
	ctx := s.ctx
	// 卡单扫描：SUBMITTING 且 updated_at 早于阈值的单（提交器崩溃/交易丢失），
	// 告警人工——交易可能已广播，人工核对链上回执后决定重置 PENDING 或终止
	stale, err := s.withdrawDAO.FindStuckSubmitting(ctx, time.Now().Add(-withdrawStuckSubmittingAge), withdrawSubmitBatchSize)
	if err != nil {
		logc.Errorf(ctx, "withdraw submitter find stuck err: %v", err)
	}
	for _, row := range stale {
		logc.Errorf(ctx, "WITHDRAW SUBMIT STUCK ALERT: withdrawId: %v, wallet: %v, token: %v, amount: %v, status stuck since: %v, tx: %v",
			row.WithdrawID, row.Wallet, row.Token, row.Amount.String(), row.UpdatedAt.Format(time.RFC3339), row.TxHash)
	}
	rows, err := s.withdrawDAO.FindSubmitPending(ctx, withdrawSubmitBatchSize)
	if err != nil {
		logc.Errorf(ctx, "withdraw submitter find pending err: %v", err)
		return
	}
	for i := range rows {
		s.submitOne(ctx, rows[i])
	}
}

// submitOne 提交一笔提现单上链。提交是尽力而为的异步流程：MarkSubmitting 占单后
// 各步失败只告警，下轮扫描与卡单告警兜底；revert 终态发 withdraw_failed 自动解冻
func (s *WithdrawSubmitter) submitOne(ctx context.Context, row *dao.Withdraw) {
	withdrawId, err := vault.ParseWithdrawID(row.WithdrawID)
	if err != nil {
		// 落库前已规范化校验，出现即数据被绕过，告警人工
		logc.Errorf(ctx, "WITHDRAW MANUAL FIX REQUIRED: bad withdraw id, withdrawId: %v, err: %v",
			row.WithdrawID, err)
		return
	}
	// 占单：PENDING → SUBMITTING（条件更新，返回 false 说明他人已处理，跳过）
	marked, err := s.withdrawDAO.MarkSubmitting(ctx, row.WithdrawID)
	if err != nil {
		logc.Errorf(ctx, "withdraw submitter mark submitting err: %v, withdrawId: %v", err, row.WithdrawID)
		return
	}
	if !marked {
		return
	}
	tokenAddr, decimals, err := s.tokenContract(row.Token)
	if err != nil {
		logc.Errorf(ctx, "withdraw submitter token contract err: %v, withdrawId: %v", err, row.WithdrawID)
		return
	}
	amount, err := chainAmount(row.Amount, decimals)
	if err != nil {
		logc.Errorf(ctx, "withdraw submitter chain amount err: %v, withdrawId: %v", err, row.WithdrawID)
		return
	}
	user := common.HexToAddress(row.Wallet)
	expireAt := big.NewInt(row.ExpireAt)
	sig := common.FromHex(row.Signature)
	opts := *s.txOpts
	opts.Context = ctx
	tx, err := s.transactor.WithdrawByAdmin(&opts, user, tokenAddr, amount, withdrawId, expireAt, sig)
	if err != nil {
		// 契约性 revert：abigen 发送前 eth_estimateGas 先行执行，余额不足/签名
		// 非法/单号已用等确定性 revert 在估算阶段即失败——交易不会广播，永远等
		// 不到 receipt.Status==0 的终态分支，单据会卡死 SUBMITTING（资金冻结）。
		// 此类 revert 与链上 revert 同为终态：MarkFailed + withdraw_failed 自动
		// 解冻。网络类错误不含 "execution reverted"，仍走下方卡单兜底
		if strings.Contains(err.Error(), "execution reverted") {
			reason := "withdrawByAdmin estimate reverted: " + err.Error()
			if len(reason) > 200 { // fail_reason 列 varchar(255)，留余量
				reason = reason[:200]
			}
			logc.Errorf(ctx, "withdraw estimate reverted, withdrawId: %v, err: %v", row.WithdrawID, err)
			if ferr := s.withdrawDAO.MarkFailed(ctx, row.WithdrawID, "", reason); ferr != nil {
				logc.Errorf(ctx, "withdraw mark failed err: %v, withdrawId: %v", ferr, row.WithdrawID)
				return
			}
			s.produceFailed(ctx, row, "", reason)
			return
		}
		// 发送失败（交易可能未广播，也可能广播后网络中断，无法区分）：保持 SUBMITTING，
		// 卡单告警兜底人工核对；不自动重置 PENDING 防重发双提
		logc.Errorf(ctx, "withdraw tx send err: %v, withdrawId: %v", err, row.WithdrawID)
		return
	}
	logc.Infof(ctx, "withdraw tx sent, withdrawId: %v, tx: %v", row.WithdrawID, tx.Hash().String())

	// 等待上链确认；超时保持 SUBMITTING（交易若最终上链，事件消费侧照常置 DONE；
	// 若丢失则卡单告警人工）
	waitCtx, cancel := context.WithTimeout(ctx, txWaitTimeout)
	defer cancel()
	receipt, err := bind.WaitMined(waitCtx, s.client, tx)
	if err != nil {
		logc.Errorf(ctx, "withdraw wait mined err: %v, withdrawId: %v, tx: %v", err, row.WithdrawID, tx.Hash().String())
		return
	}
	if receipt.Status == 0 {
		// revert 终态（签名不合法/过期/链上余额不足/单号已用等）：MarkFailed + 发
		// withdraw_failed 消息，trade-svr 消费自动解冻。交易已终局，不重试
		logc.Errorf(ctx, "withdraw tx reverted, withdrawId: %v, tx: %v", row.WithdrawID, tx.Hash().String())
		if err := s.withdrawDAO.MarkFailed(ctx, row.WithdrawID, tx.Hash().String(), "withdrawByAdmin tx reverted"); err != nil {
			logc.Errorf(ctx, "withdraw mark failed err: %v, withdrawId: %v", err, row.WithdrawID)
			return
		}
		s.produceFailed(ctx, row, tx.Hash().String(), "withdrawByAdmin tx reverted")
		return
	}
	// 提交确认：SUBMITTING → SUBMITTED。返回 false 说明事件消费侧已先行置 DONE
	//（事件扫描快于 WaitMined 返回），终态不被覆盖，非错误
	marked, err = s.withdrawDAO.MarkSubmitted(ctx, row.WithdrawID, tx.Hash().String())
	if err != nil {
		logc.Errorf(ctx, "withdraw mark submitted err: %v, withdrawId: %v", err, row.WithdrawID)
		return
	}
	if !marked {
		logc.Infof(ctx, "withdraw already finalized by event consumer, withdrawId: %v", row.WithdrawID)
		return
	}
	logc.Infof(ctx, "withdraw submitted, withdrawId: %v, block: %v, tx: %v", row.WithdrawID, receipt.BlockNumber.Int64(), tx.Hash().String())
}

// produceFailed 发 withdraw_failed 消息（带进程内重试；最终失败只告警，冻结资金
// 由人工处理——消息丢失不影响 DB 状态与告警的完整性）
func (s *WithdrawSubmitter) produceFailed(ctx context.Context, row *dao.Withdraw, txHash string, reason string) {
	msg := mq.WithdrawFailedMessage{
		Wallet:     row.Wallet,
		Token:      row.Token,
		Amount:     row.Amount,
		WithdrawId: row.WithdrawID,
		TxHash:     txHash,
		Reason:     reason,
		BlockTime:  time.Now().UnixMilli(),
	}
	data, err := json.Marshal(msg)
	if err != nil {
		logc.Errorf(ctx, "withdraw failed msg marshal err: %v, withdrawId: %v", err, row.WithdrawID)
		return
	}
	const attempts = 3
	for i := 0; i < attempts; i++ {
		if err := s.failProducer.SendMessage(ctx, msg.Wallet, data); err != nil {
			logc.Errorf(ctx, "withdraw failed msg produce err: %v, attempt: %d/%d, withdrawId: %v",
				err, i+1, attempts, row.WithdrawID)
			continue
		}
		logc.Infof(ctx, "withdraw failed msg dispatched, withdrawId: %v", row.WithdrawID)
		return
	}
	logc.Errorf(ctx, "WITHDRAW FAILED MSG LOST ALERT: produce exhausted, withdrawId: %v, funds stay frozen, manual fix required", row.WithdrawID)
}

// tokenContract token 符号 → (链上地址, 精度)；未入库 symbol 报错（提交失败
// 不上链，人工排查 token 数据；与 SettlementScanner.tokenContract 同口径）
func (s *WithdrawSubmitter) tokenContract(symbol string) (common.Address, int, error) {
	addr, ok := s.tokenAddrBySym[symbol]
	if !ok {
		return common.Address{}, 0, fmt.Errorf("token %q not onboarded", symbol)
	}
	return addr, s.tokenDecimalsBySym[symbol], nil
}
