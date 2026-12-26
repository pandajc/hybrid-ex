package logic

import (
	"context"
	"strings"

	"hybrid-ex/common/dao"
	"hybrid-ex/service/trade-svr/internal/svc"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetMyTradesLogic struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	tradeDAO dao.TradeDAO
	logx.Logger
}

func NewGetMyTradesLogic(ctx context.Context, svcCtx *svc.ServiceContext,
	tradeDAO dao.TradeDAO) *GetMyTradesLogic {
	return &GetMyTradesLogic{
		ctx:      ctx,
		svcCtx:   svcCtx,
		tradeDAO: tradeDAO,
		Logger:   logx.WithContext(ctx),
	}
}

// GetMyTrades 用户成交列表：trade_tab 按 taker/maker 任一维度命中，合并为我方
// 视角（side/role/orderId/fee 均取我方侧）。wallet 从 gRPC metadata 透传
func (l *GetMyTradesLogic) GetMyTrades(in *trade_svr.MyTradesReq) (*trade_svr.MyTradesResp, error) {
	wallet, err := WalletFromContext(l.ctx)
	if err != nil {
		return nil, err
	}
	limit := int(in.Limit)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	trades, err := l.tradeDAO.FindRecentByWallet(l.ctx, wallet, in.Market, limit)
	if err != nil {
		return nil, err
	}
	list := make([]*trade_svr.MyTrade, 0, len(trades))
	for _, t := range trades {
		mt := myTradeView(t, wallet)
		list = append(list, mt)
	}
	return &trade_svr.MyTradesResp{Trades: list}, nil
}

// myTradeView 把成交行转为我方视角：按 wallet 命中 taker 或 maker 侧，
// 方向/角色/订单号/手续费取我方字段。费用 token 为我方收到 token（清算口径：
// 买方收 base、卖方收 quote），与我方 fee 同币种可直接展示
func myTradeView(t *dao.Trade, wallet string) *trade_svr.MyTrade {
	lower := strings.ToLower(wallet)
	if strings.EqualFold(t.TakerWallet, lower) {
		return &trade_svr.MyTrade{
			TradeId:      t.TradeID,
			Market:       t.Market,
			TradeTimeMs:  t.TradeTime,
			Price:        t.Price.String(),
			Amount:       t.Amount.String(),
			QuoteAmount:  t.QuoteAmount.String(),
			Side:         int32(t.TakerSide),
			Role:         "taker",
			OrderId:      t.TakerOrderID,
			Fee:          t.TakerFee.String(),
			FeeToken:     feeToken(t.Market, t.TakerSide),
			ClearStatus:  int32(t.ClearStatus),
			SettleStatus: int32(t.SettleStatus),
		}
	}
	// maker 侧：maker_side 与 taker_side 相对（consts.OrderSide.Opposite 语义）
	return &trade_svr.MyTrade{
		TradeId:      t.TradeID,
		Market:       t.Market,
		TradeTimeMs:  t.TradeTime,
		Price:        t.Price.String(),
		Amount:       t.Amount.String(),
		QuoteAmount:  t.QuoteAmount.String(),
		Side:         int32(t.MakerSide),
		Role:         "maker",
		OrderId:      t.MakerOrderID,
		Fee:          t.MakerFee.String(),
		FeeToken:     feeToken(t.Market, t.MakerSide),
		ClearStatus:  int32(t.ClearStatus),
		SettleStatus: int32(t.SettleStatus),
	}
}

// feeToken 我方手续费的 token 符号：买方收到 base、卖方收到 quote（费用从
// 收到额计），market 形如 "BASE-QUOTE"，解析失败返回空串
func feeToken(market string, side int16) string {
	parts := strings.SplitN(market, "-", 2)
	if len(parts) != 2 {
		return ""
	}
	if side == 1 { // buy
		return parts[0]
	}
	return parts[1]
}
