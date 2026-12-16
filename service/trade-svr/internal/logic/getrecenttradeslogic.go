package logic

import (
	"context"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
	"hybrid-ex/service/trade-svr/internal/svc"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetRecentTradesLogic struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	tradeDAO dao.TradeDAO
	logx.Logger
}

func NewGetRecentTradesLogic(ctx context.Context, svcCtx *svc.ServiceContext,
	tradeDAO dao.TradeDAO) *GetRecentTradesLogic {
	return &GetRecentTradesLogic{
		ctx:      ctx,
		svcCtx:   svcCtx,
		tradeDAO: tradeDAO,
		Logger:   logx.WithContext(ctx),
	}
}

// GetRecentTrades 最近成交流水（trade_tab 按 trade_time 降序）
func (l *GetRecentTradesLogic) GetRecentTrades(in *trade_svr.RecentTradesReq) (*trade_svr.RecentTradesResp, error) {
	limit := int(in.Limit)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	trades, err := l.tradeDAO.FindRecentTrades(l.ctx, in.Market, limit)
	if err != nil {
		return nil, err
	}
	list := make([]*trade_svr.RecentTrade, 0, len(trades))
	for _, t := range trades {
		list = append(list, &trade_svr.RecentTrade{
			TradeId:     t.TradeID,
			TradeTimeMs: t.TradeTime,
			Price:       t.Price.String(),
			Amount:      t.Amount.String(),
			QuoteAmount: t.QuoteAmount.String(),
			TakerSide:   consts.OrderSide(t.TakerSide).String(),
		})
	}
	return &trade_svr.RecentTradesResp{Trades: list}, nil
}
