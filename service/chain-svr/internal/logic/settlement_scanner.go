package logic

import (
	"context"
	"fmt"
	"strings"
	"time"

	"hybrid-ex/common/dao"
	"hybrid-ex/service/chain-svr/internal/svc"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logc"
)

// tradeScanBatchSize 单批扫描的最大成交数（限制单次批量，防止一次性拉取过多）
const tradeScanBatchSize = 100

// TradeSettlement 待上链的成交结算数据：从 trade_tab 已清算成交中提取的关键字段，
// 组装后准备调用智能合约。手续费不在成交表中，合约侧费率处理 todo。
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
	// TradeTime 成交历史时间（毫秒）
	TradeTime int64
}

// SettlementScanner 已清算成交扫描器：周期扫描 trade_tab 中清算完成的成交
// （clear_status=2），提取关键字段组装 TradeSettlement 批次，准备调用智能合约。
// todo: 上链状态标记/提交游标，避免每轮重复组批同一批数据（当前仅组装备用）
type SettlementScanner struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	tradeDAO dao.TradeDAO
}

func NewSettlementScanner(ctx context.Context, svcCtx *svc.ServiceContext, tradeDAO dao.TradeDAO) *SettlementScanner {
	return &SettlementScanner{
		ctx:      ctx,
		svcCtx:   svcCtx,
		tradeDAO: tradeDAO,
	}
}

// Start 启动扫描循环（后台协程），ctx 取消后退出
func (s *SettlementScanner) Start(ctx context.Context) {
	s.ctx = ctx
	go s.loop()
}

func (s *SettlementScanner) loop() {
	interval := s.svcCtx.Config.Chain.ScanInterval
	logc.Infof(s.ctx, "settlement scanner started, interval: %v, batch: %v", interval, tradeScanBatchSize)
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

// scanOnce 单轮扫描：取一批评算完成（clear_status=2）的成交，提取关键字段组装结算数据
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
			TradeTime:    row.TradeTime,
		})
	}
	logc.Infof(ctx, "settlement batch prepared, count: %v, firstTradeId: %v, lastTradeId: %v",
		len(list), list[0].TradeID, list[len(list)-1].TradeID)
	// todo: 调用智能合约上链，消费 list（按 TradeID 幂等）
}

// splitMarket 拆分交易对为 base/quote，格式 BASE-QUOTE（如 TOKENA-TOKENB）
func splitMarket(market string) (string, string, error) {
	parts := strings.Split(market, "-")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid market %q, expect BASE-QUOTE", market)
	}
	return parts[0], parts[1], nil
}
