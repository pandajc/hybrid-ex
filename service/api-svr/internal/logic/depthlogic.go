// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package logic

import (
	"context"
	"fmt"

	"hybrid-ex/service/api-svr/internal/svc"
	"hybrid-ex/service/api-svr/internal/types"
	"hybrid-ex/service/match-svr/match_svr"

	"github.com/zeromicro/go-zero/core/logx"
)

type DepthLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewDepthLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DepthLogic {
	return &DepthLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *DepthLogic) Depth(req *types.DepthReq) (resp *types.DepthResp, err error) {
	rpcResp, err := l.svcCtx.MatchSvr.GetDepth(l.ctx, &match_svr.DepthReq{
		Market: req.Market,
		Levels: int32(req.Levels),
	})
	if err != nil {
		return nil, fmt.Errorf("matchsvr GetDepth market=%s: %w", req.Market, err)
	}
	if !rpcResp.Ready || rpcResp.Data == nil {
		return &types.DepthResp{Ready: false}, nil
	}
	d := rpcResp.Data
	data := &types.DepthData{
		Market:      d.Market,
		TimestampMs: d.TimestampMs,
		Sequence:    d.Sequence,
		TotalOrders: d.TotalOrders,
		BestBid:     d.BestBid,
		BestAsk:     d.BestAsk,
		Spread:      d.Spread,
		MidPrice:    d.MidPrice,
		Bids:        make([]types.DepthLevel, 0, len(d.Bids)),
		Asks:        make([]types.DepthLevel, 0, len(d.Asks)),
		Trades:      make([]types.TradeTick, 0, len(d.Trades)),
	}
	for _, lv := range d.Bids {
		data.Bids = append(data.Bids, types.DepthLevel{
			Price: lv.Price, Total: lv.Total, Cumulative: lv.Cumulative, Orders: lv.Orders,
		})
	}
	for _, lv := range d.Asks {
		data.Asks = append(data.Asks, types.DepthLevel{
			Price: lv.Price, Total: lv.Total, Cumulative: lv.Cumulative, Orders: lv.Orders,
		})
	}
	for _, t := range d.Trades {
		data.Trades = append(data.Trades, types.TradeTick{
			TradeId: t.TradeId, Price: t.Price, Amount: t.Amount, QuoteAmount: t.QuoteAmount,
			TakerSide: t.TakerSide, TakerOrder: t.TakerOrder, MakerOrder: t.MakerOrder, TimeMs: t.TimeMs,
		})
	}
	return &types.DepthResp{Ready: true, Data: data}, nil
}
