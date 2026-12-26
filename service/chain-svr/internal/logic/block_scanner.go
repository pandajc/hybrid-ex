package logic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/contracts/erc20"
	"hybrid-ex/common/contracts/settle"
	"hybrid-ex/common/contracts/vault"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/mq"
	"hybrid-ex/service/chain-svr/internal/config"
	"hybrid-ex/service/chain-svr/internal/svc"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
	"github.com/segmentio/kafka-go"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logc"
	"gorm.io/gorm"
)

// vaultEventCursor Vault contract 事件扫描游标名（block_scan_tab.name）
const vaultEventCursor = "vault_events"

// ethTokenSymbol 链上零地址 token 对应的token符号
const ethTokenSymbol = "NATIVE"

// ethZeroAddress 原生 token 的链上零地址（tokenMap 的 key）
const ethZeroAddress = "0x0000000000000000000000000000000000000000"

// ethNativeDecimals 原生 token 精度
const ethNativeDecimals = 18

// Vault 合约事件名（ABI 解析 + eventIDs map 的 key）
const (
	eventNameAddToken           = "AddTokenEvent"
	eventNameDeposit            = "DepositEvent"
	eventNameApplyForceWithdraw = "ApplyForceWithdrawEvent"
	eventNameForceWithdraw      = "ForceWithdrawEvent"
	eventNameWithdrawByAdmin    = "WithdrawByAdminEvent"
)

// 初始化错误消息
const (
	errChainConfigRequired  = "chain rpc url / vault address required"
	errKafkaBrokersRequired = "kafka brokers required"
)

// BlockScanner 区块扫描器：周期通过 FilterLogs 拉取 Vault contract 地址的事件日志
// （只有 to=vault 的交易才会产生该地址的 log，Addresses 参数在节点侧过滤），
// Go 侧按 logs 类型过滤分发 ——
//   - AddTokenEvent：读元数据入库 token_tab 并更新内存 token 映射；
//   - DepositEvent：发 Kafka（balance_flow），trade-svr 消费写流水表 + Redis 入账；
//   - ApplyForceWithdrawEvent：发 Kafka（force_withdraw），trade-svr 消费冻结
//     用户并撤销其全部未终态订单；
//   - ForceWithdrawEvent：记录执行日志（余额已全部链上转出，链下余额同步 todo）；
//   - ForceWithdrawEvent：立即冻结用户（Redis 标记，禁止下单），并撤销其全部
//     未终态订单（发 cancel_order 消息，撮合侧消费取消）。
//
// 游标存 block_scan_tab：FromBlock=游标+1，全部处理成功后推进到本次最大高度；
// 任一条失败游标不推进，下轮从游标重拉（消费端 (biz_type,biz_no) 唯一键 /
// 冻结 SET / 撤单取消 幂等兜底）。
type BlockScanner struct {
	ctx          context.Context
	svcCtx       *svc.ServiceContext
	blockScanDAO dao.BlockScanDAO
	tokenDAO     dao.TokenDAO
	// client 链 RPC 客户端（ethclient，同时满足 bind.ContractFilterer）
	client *ethclient.Client
	// filterer Vault 合约日志解析器（abigen 生成）
	filterer *vault.VaultFilterer
	// settleFilterer Settle 合约日志解析器（abigen 生成）
	settleFilterer *settle.SettleFilterer
	// vaultAddr Vault 合约地址
	vaultAddr common.Address
	// settleAddr Settle 合约地址（批量结算事件源）
	settleAddr common.Address
	// tokenMap 链上 token 合约地址（小写 hex）→ token 符号
	tokenMap map[string]string
	// tokenDecimals 链上 token 合约地址（小写 hex）→ 精度（金额换算 10^-decimals）
	tokenDecimals map[string]int
	// depositProducer 充值事件 → balance_flow 主题
	depositProducer mq.IProducer
	// settleProducer 批量结算完成 → settle_done 主题
	settleProducer mq.IProducer
	// forceProducer 强制提现申请 → force_withdraw 主题
	forceProducer mq.IProducer
	// withdrawDoneProducer 常规提现链上确认 → withdraw_done 主题
	withdrawDoneProducer mq.IProducer
	// eventIDs 事件名 → 事件 ID（topic0）映射：初始化时从 Vault ABI 解析一次，
	// handleLog 按 topics[0] 匹配分发
	eventIDs map[string]common.Hash
}

// NewBlockScanner 构造区块扫描器：拨号链 RPC → 加载 token 映射 → 解析事件 ID →
// 组装 Kafka 生产者
func NewBlockScanner(ctx context.Context, svcCtx *svc.ServiceContext,
	blockScanDAO dao.BlockScanDAO, tokenDAO dao.TokenDAO) (*BlockScanner, error) {
	client, filterer, settleFilterer, vaultAddr, settleAddr, err := dialChain(ctx, svcCtx.Config.Chain)
	if err != nil {
		return nil, err
	}
	tokenMap, tokenDecimals, err := loadTokenMap(ctx, tokenDAO)
	if err != nil {
		return nil, err
	}
	eventIDs, err := parseEventIDs()
	if err != nil {
		return nil, err
	}
	if len(svcCtx.Config.Kafka.Brokers) == 0 {
		return nil, fmt.Errorf(errKafkaBrokersRequired)
	}
	depositProducer, forceProducer, withdrawDoneProducer := newProducers(svcCtx.Config.Kafka.Brokers)
	settleProducer := mq.NewKafkaProducer(svcCtx.Config.Kafka.Brokers, consts.TopicSettleDone, &kafka.Hash{})
	return &BlockScanner{
		ctx:                  ctx,
		svcCtx:               svcCtx,
		blockScanDAO:         blockScanDAO,
		tokenDAO:             tokenDAO,
		client:               client,
		filterer:             filterer,
		settleFilterer:       settleFilterer,
		vaultAddr:            vaultAddr,
		settleAddr:           settleAddr,
		tokenMap:             tokenMap,
		tokenDecimals:        tokenDecimals,
		eventIDs:             eventIDs,
		depositProducer:      depositProducer,
		forceProducer:        forceProducer,
		withdrawDoneProducer: withdrawDoneProducer,
		settleProducer:       settleProducer,
	}, nil
}

// dialChain 校验链上配置并拨号 RPC，构造 Vault 合约日志解析器
func dialChain(ctx context.Context, cfg config.ChainConfig) (*ethclient.Client, *vault.VaultFilterer, *settle.SettleFilterer, common.Address, common.Address, error) {
	if cfg.RpcUrl == "" || cfg.VaultAddress == "" {
		return nil, nil, nil, common.Address{}, common.Address{}, fmt.Errorf(errChainConfigRequired)
	}
	rpcClient, err := rpc.DialContext(ctx, cfg.RpcUrl)
	if err != nil {
		return nil, nil, nil, common.Address{}, common.Address{}, fmt.Errorf("eth dial %s: %w", cfg.RpcUrl, err)
	}
	client := ethclient.NewClient(rpcClient)
	vaultAddr := common.HexToAddress(cfg.VaultAddress)
	filterer, err := vault.NewVaultFilterer(vaultAddr, client)
	if err != nil {
		return nil, nil, nil, common.Address{}, common.Address{}, fmt.Errorf("new vault filterer: %w", err)
	}
	settleAddr := common.HexToAddress(cfg.SettleAddress)
	settleFilterer, err := settle.NewSettleFilterer(settleAddr, client)
	if err != nil {
		return nil, nil, nil, common.Address{}, common.Address{}, fmt.Errorf("new settle filterer: %w", err)
	}
	return client, filterer, settleFilterer, vaultAddr, settleAddr, nil
}

// loadTokenMap 加载 token 地址→符号/精度 映射：零地址内置 NATIVE，再全量加载
// token_tab（数据来源是 addToken 事件，见 handleAddToken），运行中事件增量更新
func loadTokenMap(ctx context.Context, tokenDAO dao.TokenDAO) (map[string]string, map[string]int, error) {
	tokenMap := map[string]string{ethZeroAddress: ethTokenSymbol}
	tokenDecimals := map[string]int{ethZeroAddress: ethNativeDecimals}
	tokens, err := tokenDAO.FindAll(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("load tokens: %w", err)
	}
	for _, t := range tokens {
		tokenMap[t.Address] = t.Symbol
		tokenDecimals[t.Address] = int(t.Decimals)
	}
	return tokenMap, tokenDecimals, nil
}

// parseEventIDs 解析 Vault ABI，构建 事件名 → 事件 ID（topic0）映射
func parseEventIDs() (map[string]common.Hash, error) {
	contractABI, err := abi.JSON(strings.NewReader(vault.VaultABI))
	if err != nil {
		return nil, fmt.Errorf("parse vault abi: %w", err)
	}
	names := []string{eventNameAddToken, eventNameDeposit, eventNameApplyForceWithdraw,
		eventNameForceWithdraw, eventNameWithdrawByAdmin}
	eventIDs := make(map[string]common.Hash, len(names))
	for _, name := range names {
		ev, ok := contractABI.Events[name]
		if !ok {
			return nil, fmt.Errorf("event %s not found in vault abi", name)
		}
		eventIDs[name] = ev.ID
	}
	return eventIDs, nil
}

// newProducers 组装事件分发用的 Kafka 生产者：充值流水、强制提现申请、常规提现确认
func newProducers(brokers []string) (mq.IProducer, mq.IProducer, mq.IProducer) {
	depositProducer := mq.NewKafkaProducer(brokers, consts.TopicBalanceFlow, &kafka.Hash{})
	forceProducer := mq.NewKafkaProducer(brokers, consts.TopicForceWithdraw, &kafka.Hash{})
	withdrawDoneProducer := mq.NewKafkaProducer(brokers, consts.TopicWithdrawDone, &kafka.Hash{})
	return depositProducer, forceProducer, withdrawDoneProducer
}

// Start 启动扫描循环（后台协程），ctx 取消后退出
func (s *BlockScanner) Start(ctx context.Context) {
	s.ctx = ctx
	go s.loop()
}

func (s *BlockScanner) loop() {
	interval := s.svcCtx.Config.Chain.BlockScanInterval
	logc.Infof(s.ctx, "block scanner started, interval: %v, vault: %v", interval, s.vaultAddr)
	for {
		select {
		case <-s.ctx.Done():
			logc.Infof(s.ctx, "block scanner stopped")
			return
		case <-time.After(interval):
		}
		s.scanOnce()
	}
}

// scanOnce 单轮扫描：一次 FilterLogs 从游标+1 拉到链上最新高度（限流 MaxScanBlocks），
// 节点只返回 Vault contract 地址的日志；按事件类型过滤分发处理，全部成功后
// 游标推进到本次处理的最大高度；任一条失败游标不推进，下轮从游标重拉
func (s *BlockScanner) scanOnce() {
	ctx := s.ctx
	cursor, err := s.blockScanDAO.Find(ctx, vaultEventCursor)
	var from int64
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			logc.Errorf(ctx, "block scanner load cursor err: %v", err)
			return
		}
		// 无游标：从配置起始块开始
		from = s.svcCtx.Config.Chain.StartBlock
	} else {
		from = cursor.BlockNumber + 1
	}
	header, err := s.client.HeaderByNumber(ctx, nil)
	if err != nil {
		logc.Errorf(ctx, "block scanner latest header err: %v", err)
		return
	}
	latest := header.Number.Int64()
	if latest < from {
		return
	}
	target := latest
	if latest-from >= int64(s.svcCtx.Config.Chain.MaxScanBlocks) {
		target = from + int64(s.svcCtx.Config.Chain.MaxScanBlocks) - 1
	}
	logs, err := s.client.FilterLogs(ctx, ethereum.FilterQuery{
		FromBlock: big.NewInt(from),
		ToBlock:   big.NewInt(target),
		Addresses: []common.Address{s.vaultAddr, s.settleAddr},
	})
	if err != nil {
		logc.Errorf(ctx, "block scanner filter logs %d-%d err: %v", from, target, err)
		return
	}
	for i := range logs {
		if err := s.handleLog(ctx, &logs[i]); err != nil {
			logc.Errorf(ctx, "block scanner handle log err: %v, block: %v, tx: %v",
				err, logs[i].BlockNumber, logs[i].TxHash.String())
			return
		}
	}
	if err := s.blockScanDAO.Save(ctx, vaultEventCursor, target); err != nil {
		logc.Errorf(ctx, "block scanner save cursor %d err: %v", target, err)
		return
	}
	if len(logs) > 0 {
		logc.Infof(ctx, "block scanned, range: %d-%d, vaultLogs: %v", from, target, len(logs))
	}
}

// handleLog 按 topics[0] 匹配事件 ID 分发（ID 映射初始化时已从 Vault ABI 解析好）：
//   - AddTokenEvent：读元数据入库 token_tab
//   - DepositEvent：充值入账消息
//   - ApplyForceWithdrawEvent：记录申请日志（申请只是开启延迟等待，无资金动作）
//   - ForceWithdrawEvent：立即冻结用户并撤销全部未终态订单
//
// 其余事件（withdrawByAdmin / ownership 转移）无资金动作，跳过
func (s *BlockScanner) handleLog(ctx context.Context, lg *types.Log) error {
	if len(lg.Topics) == 0 {
		return nil
	}
	// 先按产生日志的合约地址分流：Settle contract 的批量结算事件与 Vault 事件的
	// topic0 空间互不重叠，但地址分流更直观且可扩展第三个合约
	if lg.Address == s.settleAddr {
		return s.handleSettleLog(ctx, lg)
	}
	topic0 := lg.Topics[0]
	switch topic0 {
	case s.eventIDs[eventNameAddToken]:
		if ev, err := s.filterer.ParseAddTokenEvent(*lg); err == nil {
			return s.handleAddToken(ctx, ev, lg)
		}
	case s.eventIDs[eventNameDeposit]:
		if ev, err := s.filterer.ParseDepositEvent(*lg); err == nil {
			return s.handleDeposit(ctx, ev, lg)
		}
	case s.eventIDs[eventNameApplyForceWithdraw]:
		if ev, err := s.filterer.ParseApplyForceWithdrawEvent(*lg); err == nil {
			return s.handleForceWithdraw(ctx, ev, lg)
		}
	case s.eventIDs[eventNameForceWithdraw]:
		if ev, err := s.filterer.ParseForceWithdrawEvent(*lg); err == nil {
			// 链上强制提现已执行（用户余额已全部链上转出）：记录日志；
			// 链下 Redis 余额与订单状态同步 todo
			logc.Infof(ctx, "force withdraw executed, user: %v, tx: %v",
				strings.ToLower(ev.User.String()), lg.TxHash.String())
			return nil
		}
	case s.eventIDs[eventNameWithdrawByAdmin]:
		if ev, err := s.filterer.ParseWithdrawByAdminEvent(*lg); err == nil {
			return s.handleWithdrawByAdmin(ctx, ev, lg)
		}
	}
	return nil
}

// handleAddToken addToken 事件：事件只含合约地址，元数据由本方法用标准
// IERC20Metadata 绑定调用 name/symbol/decimals 读取 → token_tab 按 address
// 幂等入库 → 更新内存 token 映射（后续充值事件的地址解析立即生效）。
// 原生 token（零地址）非 ERC20 合约，用固定元数据入库。
// 元数据读取失败（非标准 token）：告警跳过该事件（不入库不进映射，其充值事件
// 由 tokenInfo 按地址兜底），游标正常推进，人工检查该 token 合规性
func (s *BlockScanner) handleAddToken(ctx context.Context, ev *vault.VaultAddTokenEvent, lg *types.Log) error {
	addr := strings.ToLower(ev.Token.String())
	var symbol, name string
	var decimals int
	if addr == ethZeroAddress {
		symbol, name, decimals = ethTokenSymbol, "Native", ethNativeDecimals
	} else {
		caller, err := erc20.NewIERC20MetadataCaller(ev.Token, s.client)
		if err != nil {
			logc.Errorf(ctx, "new erc20 caller err: %v, token: %v, tx: %v", err, addr, lg.TxHash.String())
			return nil
		}
		if name, err = caller.Name(nil); err != nil {
			logc.Errorf(ctx, "read erc20 name err: %v, token: %v, tx: %v", err, addr, lg.TxHash.String())
			return nil
		}
		if symbol, err = caller.Symbol(nil); err != nil {
			logc.Errorf(ctx, "read erc20 symbol err: %v, token: %v, tx: %v", err, addr, lg.TxHash.String())
			return nil
		}
		var d uint8
		if d, err = caller.Decimals(nil); err != nil {
			logc.Errorf(ctx, "read erc20 decimals err: %v, token: %v, tx: %v", err, addr, lg.TxHash.String())
			return nil
		}
		decimals = int(d)
	}
	if err := s.tokenDAO.Upsert(ctx, &dao.Token{
		Address:     addr,
		Symbol:      symbol,
		Name:        name,
		Decimals:    int16(decimals),
		TxHash:      lg.TxHash.String(),
		BlockNumber: int64(lg.BlockNumber),
	}); err != nil {
		return fmt.Errorf("upsert token %s: %w", addr, err)
	}
	s.tokenMap[addr] = symbol
	s.tokenDecimals[addr] = decimals
	logc.Infof(ctx, "add token event handled, address: %v, symbol: %v, name: %v, decimals: %v, tx: %v",
		addr, symbol, name, decimals, lg.TxHash.String())
	return nil
}

// handleDeposit 充值事件 → DepositMessage → balance_flow 主题（key=wallet，
// 同一钱包落同一分区保证流水顺序）
func (s *BlockScanner) handleDeposit(ctx context.Context, ev *vault.VaultDepositEvent,
	lg *types.Log) error {
	token, decimals := s.tokenInfo(ev.Token)
	// 链上最小单位 → 人读单位（10^-decimals），与 Redis/流水的人读单位对齐；
	// 截断到 8 位小数（BalanceScale）：18 位 decimals 的第三方 token 充值 dust
	// 不入 Redis 余额（流水表按此同值记录，精确原值在链上可回查）
	amount := decimal.NewFromBigInt(ev.Amount, -int32(decimals)).Truncate(8)
	msg := mq.DepositMessage{
		Wallet:      strings.ToLower(ev.User.String()),
		Token:       token,
		Amount:      amount,
		TxHash:      lg.TxHash.String(),
		BlockNumber: int64(lg.BlockNumber),
		BlockTime:   time.Now().UnixMilli(), // 日志不携带链上时间戳，用处理时刻（参考信息）
		TxIndex:     lg.TxIndex,
		LogIndex:    lg.Index,
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal deposit msg tx %s: %w", msg.TxHash, err)
	}
	if err := s.depositProducer.SendMessage(ctx, msg.Wallet, data); err != nil {
		return fmt.Errorf("produce deposit msg tx %s: %w", msg.TxHash, err)
	}
	logc.Infof(ctx, "deposit event dispatched, wallet: %v, token: %v, amount: %v, tx: %v",
		msg.Wallet, msg.Token, msg.Amount.String(), msg.TxHash)
	return nil
}

// handleForceWithdraw 强制提现申请事件（applyForceWithdraw 调用）：用户申请绕过
// 链下系统直接提现。申请即冻结信号（不等链上 3 天延迟到期），本方法只发 Kafka
// 消息（force_withdraw 主题），冻结用户与撤销挂单由 trade-svr 消费处理
// （与充值流水相同的 链上事件 → Kafka → 业务处理 分层）
func (s *BlockScanner) handleForceWithdraw(ctx context.Context, ev *vault.VaultApplyForceWithdrawEvent, lg *types.Log) error {
	msg := mq.ForceWithdrawMessage{
		Wallet:      strings.ToLower(ev.User.String()),
		TxHash:      lg.TxHash.String(),
		BlockNumber: int64(lg.BlockNumber),
		BlockTime:   time.Now().UnixMilli(),
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal force withdraw msg tx %s: %w", msg.TxHash, err)
	}
	if err := s.forceProducer.SendMessage(ctx, msg.Wallet, data); err != nil {
		return fmt.Errorf("produce force withdraw msg tx %s: %w", msg.TxHash, err)
	}
	logc.Infof(ctx, "force withdraw event dispatched, wallet: %v, tx: %v", msg.Wallet, msg.TxHash)
	return nil
}

// handleWithdrawByAdmin 常规提现链上确认事件：WithdrawByAdminEvent 带提现单号
// （indexed withdrawId，与 withdraw_tab 主键同形态），事件↔提现单精确关联 →
// WithdrawDoneMessage → withdraw_done 主题（key=wallet，同一钱包落同一分区保证流水顺序）
func (s *BlockScanner) handleWithdrawByAdmin(ctx context.Context, ev *vault.VaultWithdrawByAdminEvent, lg *types.Log) error {
	token, decimals := s.tokenInfo(ev.Token)
	// 链上最小单位 → 人读单位：提现额由链下换算后提交（整最小单位），换算回人读值精确
	amount := decimal.NewFromBigInt(ev.Amount, -int32(decimals))
	msg := mq.WithdrawDoneMessage{
		Wallet:      strings.ToLower(ev.User.String()),
		Token:       token,
		Amount:      amount,
		WithdrawId:  vault.WithdrawIDHex(ev.WithdrawId),
		TxHash:      lg.TxHash.String(),
		BlockNumber: int64(lg.BlockNumber),
		BlockTime:   time.Now().UnixMilli(), // 日志不携带链上时间戳，用处理时刻（参考信息）
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal withdraw done msg, withdrawId %s: %w", msg.WithdrawId, err)
	}
	if err := s.withdrawDoneProducer.SendMessage(ctx, msg.Wallet, data); err != nil {
		return fmt.Errorf("produce withdraw done msg, withdrawId %s: %w", msg.WithdrawId, err)
	}
	logc.Infof(ctx, "withdraw by admin event dispatched, wallet: %v, token: %v, amount: %v, withdrawId: %v, tx: %v",
		msg.Wallet, msg.Token, msg.Amount.String(), msg.WithdrawId, msg.TxHash)
	return nil
}

// tokenInfo token 合约地址 → (token符号, 精度)。零地址 = NATIVE；
// 未配置地址的告警并用地址串兜底 + 18 位精度（人工补配置后新流水才正确）
func (s *BlockScanner) tokenInfo(addr common.Address) (string, int) {
	key := strings.ToLower(addr.String())
	symbol, ok := s.tokenMap[key]
	if !ok {
		symbol = key
	}
	decimals, ok := s.tokenDecimals[key]
	if !ok {
		decimals = 18
	}
	return symbol, decimals
}

// handleSettleLog 解析 Settle contract 的批量结算成功事件：
// BatchSettleEvent(batchId, count) → SettleDoneMessage → settle_done 主题
// （key=batchId，同一批次的结算消息落同一分区保证顺序）。结算明细靠
// settle_batch_tab 反查（组批时落库的 batchId → tradeIds 映射）
func (s *BlockScanner) handleSettleLog(ctx context.Context, lg *types.Log) error {
	ev, err := s.settleFilterer.ParseBatchSettleEvent(*lg)
	if err != nil {
		// Settle 合约的其他事件（updateOperator 等）不在关注范围，跳过
		return nil
	}
	msg := mq.SettleDoneMessage{
		// 与 deriveBatchId / settle_batch_tab.batch_id 同规范形态（0x 前缀小写），
		// 消费侧按此反查批次；无前缀会导致 FindByBatchId miss 消息被丢弃
		BatchId:     common.Hash(ev.BatchId).Hex(),
		Count:       ev.Count.Int64(),
		TxHash:      lg.TxHash.String(),
		BlockNumber: int64(lg.BlockNumber),
		// 事件 timestamp = 结算交易所在块的链上时间（秒），转毫秒供展示层取真实结算时间
		TimestampMs: ev.Timestamp.Int64() * 1000,
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal settle done msg, batchId %s: %w", msg.BatchId, err)
	}
	if err := s.settleProducer.SendMessage(ctx, msg.BatchId, data); err != nil {
		return fmt.Errorf("produce settle done msg, batchId %s: %w", msg.BatchId, err)
	}
	logc.Infof(ctx, "batch settle event dispatched, batchId: %v, count: %v, tx: %v",
		msg.BatchId, msg.Count, msg.TxHash)
	return nil
}
