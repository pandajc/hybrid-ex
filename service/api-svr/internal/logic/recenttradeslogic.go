// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package logic

import (
	"context"
	"fmt"

	"hybrid-ex/service/api-svr/internal/svc"
	"hybrid-ex/service/api-svr/internal/types"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/zeromicro/go-zero/core/logx"
)

type RecentTradesLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewRecentTradesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RecentTradesLogic {
	return &RecentTradesLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// RecentTrades 转发 trade-svr 最近成交流水查询
func (l *RecentTradesLogic) RecentTrades(req *types.RecentReq) (resp *types.RecentTradesResp, err error) {
	rpcResp, err := l.svcCtx.TradeSvr.GetRecentTrades(l.ctx, &trade_svr.RecentTradesReq{
		Market: req.Market,
		Limit:  int32(req.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("tradesvr GetRecentTrades: %w", err)
	}
	trades := make([]types.RecentTrade, 0, len(rpcResp.Trades))
	for _, t := range rpcResp.Trades {
		trades = append(trades, types.RecentTrade{
			TradeId:     t.TradeId,
			TradeTimeMs: t.TradeTimeMs,
			Price:       t.Price,
			Amount:      t.Amount,
			QuoteAmount: t.QuoteAmount,
			TakerSide:   t.TakerSide,
		})
	}
	return &types.RecentTradesResp{Trades: trades}, nil
}
