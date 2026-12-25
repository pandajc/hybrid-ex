package logic

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/contracts/settle"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/eip712"
	"hybrid-ex/service/chain-svr/internal/svc"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logc"
)

// tradeScanBatchSize 单批扫描的最大成交数（限制单次批量，防止一次性拉取过多）
const tradeScanBatchSize = 100

// TradeSettlement 待上链的成交结算数据：从 trade_tab 已清算成交中提取的关键字段，
// 组装后准备调用智能合约（费用为清算时点固化的 maker_fee/taker_fee）
type TradeSettlement struct {
	// TradeID 成交 ID（链上结算的幂等键）
	TradeID int64
	// Market 交易对，如 TOKENA-TOKENB
	Market string
	// Base/Quote 拆分后的base token与quote token
	Base  string
	Quote string
	// Taker/Maker 订单号与钱包
	TakerOrderID string
	TakerWallet  string
	MakerOrderID string
	MakerWallet  string
	// Price 成交价（quote/base）
	Price decimal.Decimal
	// Amount base 成交量
	Amount decimal.Decimal
	// QuoteAmount quote 成交额 = price * amount
	QuoteAmount decimal.Decimal
	// MakerSide maker 方向（consts.OrderSide）：isBuy = maker 是买方，
	// 决定双边费用各自落在哪个 token（与 Settle 合约口径一致）
	MakerSide int16
	// MakerFee maker 侧手续费（maker 收到 token 计价，清算时固化到 trade_tab）
	MakerFee decimal.Decimal
	// TakerFee taker 侧手续费（taker 收到 token 计价，清算时固化到 trade_tab）
	TakerFee decimal.Decimal
	// TradeTime 成交历史时间（毫秒）
	TradeTime int64
}

// SettlementScanner 已清算成交扫描器：周期扫描 trade_tab 中清算完成未结算的成交
// （clear_status=2 且 settle_status=0），提取关键字段组装 TradeSettlement 批次，
// 落库批次映射后构造 SettlementBatch → operator EIP-712 签名 → 提交 Settle
// contract 的 batchSettle 交易（见 settlement_submit.go）
type SettlementScanner struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	tradeDAO dao.TradeDAO
	batchDAO dao.SettleBatchDAO
	// client 链 RPC 客户端
	client *ethclient.Client
	// transactor Settle 合约交易发送器（abigen 生成）
	transactor *settle.SettleTransactor
	// txOpts 交易发送选项（operator 私钥 + 链 ID），发送时复制并按调用设置 ctx
	txOpts *bind.TransactOpts
	// signer SettlementBatch 的 EIP-712 签名器（operator 身份，域参数与合约一致）
	signer *eip712.Signer
	// settleAddr Settle 合约地址
	settleAddr common.Address
	// tokenAddrBySym token 符号 → 链上合约地址（NATIVE = 零地址）
	tokenAddrBySym map[string]common.Address
	// tokenDecimalsBySym token 符号 → 精度（人读单位 → 链上最小单位换算）
	tokenDecimalsBySym map[string]int
}

// NewSettlementScanner 构造结算扫描器：拨号链 RPC → 解析 operator 私钥 →
// 构造 Settle 交易发送器与 EIP-712 签名器 → 加载 token 符号映射
func NewSettlementScanner(ctx context.Context, svcCtx *svc.ServiceContext,
	tradeDAO dao.TradeDAO, batchDAO dao.SettleBatchDAO, tokenDAO dao.TokenDAO) (*SettlementScanner, error) {
	client, _, _, _, settleAddr, err := dialChain(ctx, svcCtx.Config.Chain)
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
	transactor, err := settle.NewSettleTransactor(settleAddr, client)
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("new settle transactor: %w", err)
	}
	tokenAddrBySym, tokenDecimalsBySym, err := loadTokenContracts(ctx, tokenDAO)
	if err != nil {
		client.Close()
		return nil, err
	}
	return &SettlementScanner{
		ctx:                ctx,
		svcCtx:             svcCtx,
		tradeDAO:           tradeDAO,
		batchDAO:           batchDAO,
		client:             client,
		transactor:         transactor,
		txOpts:             txOpts,
		signer:             settle.NewBatchSigner(key, chainID, settleAddr),
		settleAddr:         settleAddr,
		tokenAddrBySym:     tokenAddrBySym,
		tokenDecimalsBySym: tokenDecimalsBySym,
	}, nil
}

// Start 启动扫描循环（后台协程），ctx 取消后退出
func (s *SettlementScanner) Start(ctx context.Context) {
	s.ctx = ctx
	go s.loop()
}

func (s *SettlementScanner) loop() {
	interval := s.svcCtx.Config.Chain.ScanInterval
	logc.Infof(s.ctx, "settlement scanner started, interval: %v, batch: %v, settle: %v",
		interval, tradeScanBatchSize, s.settleAddr)
	for {
		select {
		case <-s.ctx.Done():
			logc.Infof(s.ctx, "settlement scanner stopped")
			return
		case <-time.After(interval):
		}
		s.scanOnce()
	}
}

// scanOnce 单轮扫描：取一批评算完成未结算（clear_status=2 且 settle_status=0）的
// 成交，提取关键字段组装结算数据；新批次提交上链，历史批次仅待提交状态重试
func (s *SettlementScanner) scanOnce() {
	ctx := s.ctx
	rows, err := s.tradeDAO.FindClearedTrades(ctx, tradeScanBatchSize)
	if err != nil {
		logc.Errorf(ctx, "settlement scanner find cleared trades err: %v", err)
		return
	}
	if len(rows) == 0 {
		return
	}
	list := make([]TradeSettlement, 0, len(rows))
	for _, row := range rows {
		base, quote, err := splitMarket(row.Market)
		if err != nil {
			// market 格式异常（理论不该出现），告警跳过该条
			logc.Errorf(ctx, "settlement scanner bad market, skip, tradeId: %v, market: %s, err: %v",
				row.TradeID, row.Market, err)
			continue
		}
		list = append(list, TradeSettlement{
			TradeID:      row.TradeID,
			Market:       row.Market,
			Base:         base,
			Quote:        quote,
			TakerOrderID: row.TakerOrderID,
			TakerWallet:  row.TakerWallet,
			MakerOrderID: row.MakerOrderID,
			MakerWallet:  row.MakerWallet,
			Price:        row.Price,
			Amount:       row.Amount,
			QuoteAmount:  row.QuoteAmount,
			MakerSide:    row.MakerSide,
			MakerFee:     row.MakerFee,
			TakerFee:     row.TakerFee,
			TradeTime:    row.TradeTime,
		})
	}
	// 批次落库：batchId 由成交列表内容确定性生成（同一批内容 → 同一 batchId，
	// 重复组批/链上重复调用幂等），Settle contract 的 settledTrades 映射按 tradeId
	// 防重，settle_batch_tab 是结算事件消费侧反查成交列表的依据
	batchId := deriveBatchId(tradeIdListOf(list))
	inserted, err := s.batchDAO.Insert(ctx, &dao.SettleBatch{
		BatchID:  batchId,
		TradeIds: marshalTradeIds(tradeIdListOf(list)),
		Count:    int32(len(list)),
	})
	if err != nil {
		logc.Errorf(ctx, "settlement batch insert err: %v", err)
		return
	}
	if !inserted {
		// 同批内容此前已组批：仅待提交状态重试（已提交/失败不重复上链）；
		// 提交确认成功后成交由 settle_done 消费侧置 settle_status=1，不再扫到
		batch, err := s.batchDAO.FindByBatchId(ctx, batchId)
		if err != nil {
			logc.Errorf(ctx, "settlement batch find err: %v, batchId: %v", err, batchId)
			return
		}
		if consts.SettleBatchStatus(batch.Status) != consts.SettleBatchStatusPrepared {
			return
		}
		logc.Infof(ctx, "settlement batch retry submit, batchId: %v, count: %v", batchId, len(list))
	} else {
		logc.Infof(ctx, "settlement batch prepared, batchId: %v, count: %v, firstTradeId: %v, lastTradeId: %v",
			batchId, len(list), list[0].TradeID, list[len(list)-1].TradeID)
	}
	s.submitBatch(ctx, batchId, list)
}

// splitMarket 拆分交易对为 base/quote，格式 BASE-QUOTE（如 TOKENA-TOKENB）
func splitMarket(market string) (string, string, error) {
	parts := strings.Split(market, "-")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid market %q, expect BASE-QUOTE", market)
	}
	return parts[0], parts[1], nil
}

// tradeIdListOf 批次成交 ID 列表（保持传入顺序，供 batchId 派生与批次落库）
func tradeIdListOf(list []TradeSettlement) []int64 {
	ids := make([]int64, 0, len(list))
	for _, t := range list {
		ids = append(ids, t.TradeID)
	}
	return ids
}

// deriveBatchId 批次 ID 由成交列表内容确定性生成（同一批内容 -> 同一 batchId，
// 重复组批/链上重复调用幂等）；二分剔除产生的子批次内容不同 -> 子批次 ID 不同，
// 链上 batchId/tradeId 双重幂等保证剔除重试不重复结算
func deriveBatchId(ids []int64) string {
	idsJSON, err := json.Marshal(ids)
	if err != nil {
		// int64 列表 marshal 不会失败，防御性兜底：退化为按内容拼接
		panic(fmt.Errorf("marshal trade ids: %w", err))
	}
	sum := sha256.Sum256(idsJSON)
	return "0x" + hex.EncodeToString(sum[:])
}

// marshalTradeIds 成交 ID 列表 -> settle_batch_tab.trade_ids（JSONB 列），
// 失败 panic（同 deriveBatchId，int64 列表不可能失败）
func marshalTradeIds(ids []int64) string {
	idsJSON, err := json.Marshal(ids)
	if err != nil {
		panic(fmt.Errorf("marshal trade ids: %w", err))
	}
	return string(idsJSON)
}
