package logic

import (
	"context"

	"hybrid-ex/service/match-svr/internal/svc"
	"hybrid-ex/service/match-svr/match_svr"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetDepthLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetDepthLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetDepthLogic {
	return &GetDepthLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetDepth 返回内存 DepthHub 最新一份展示快照，levels 截断每侧档位数
func (l *GetDepthLogic) GetDepth(in *match_svr.DepthReq) (*match_svr.DepthResp, error) {
	snap, ok := l.svcCtx.DepthHub.Get(in.Market)
	if !ok {
		return &match_svr.DepthResp{Ready: false}, nil
	}
	levels := int(in.Levels)
	if levels <= 0 || levels > 200 {
		levels = 15
	}
	if levels > len(snap.Bids) {
		levels = len(snap.Bids)
	}
	askLevels := min(levels, len(snap.Asks))
	bids := make([]*match_svr.DepthLevel, 0, levels)
	for _, lv := range snap.Bids[:levels] {
		bids = append(bids, &match_svr.DepthLevel{
			Price: lv.Price, Total: lv.Total, Cumulative: lv.Cumulative, Orders: int64(lv.Orders),
		})
	}
	asks := make([]*match_svr.DepthLevel, 0, askLevels)
	for _, lv := range snap.Asks[:askLevels] {
		asks = append(asks, &match_svr.DepthLevel{
			Price: lv.Price, Total: lv.Total, Cumulative: lv.Cumulative, Orders: int64(lv.Orders),
		})
	}
	trades := make([]*match_svr.TradeTick, 0, len(snap.Trades))
	for _, t := range snap.Trades {
		trades = append(trades, &match_svr.TradeTick{
			TradeId: t.TradeID, Price: t.Price, Amount: t.Amount, QuoteAmount: t.QuoteAmount,
			TakerSide: t.TakerSide, TakerOrder: t.TakerOrder, MakerOrder: t.MakerOrder, TimeMs: t.TimeMs,
		})
	}
	return &match_svr.DepthResp{
		Ready: true,
		Data: &match_svr.DepthSnapshot{
			Market: snap.Market, TimestampMs: snap.TimestampMs, Sequence: snap.Sequence,
			TotalOrders: int64(snap.TotalOrders), BestBid: snap.BestBid, BestAsk: snap.BestAsk,
			Spread: snap.Spread, MidPrice: snap.MidPrice,
			Bids: bids, Asks: asks, Trades: trades,
		},
	}, nil
}
