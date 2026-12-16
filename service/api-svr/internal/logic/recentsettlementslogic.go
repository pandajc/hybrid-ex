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

type RecentSettlementsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewRecentSettlementsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RecentSettlementsLogic {
	return &RecentSettlementsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// RecentSettlements 转发 trade-svr 最近链上结算查询（上链未实现，当前为 mock）
func (l *RecentSettlementsLogic) RecentSettlements(req *types.RecentReq) (resp *types.RecentSettlementsResp, err error) {
	rpcResp, err := l.svcCtx.TradeSvr.GetRecentSettlements(l.ctx, &trade_svr.RecentSettlementsReq{
		Market: req.Market,
		Limit:  int32(req.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("tradesvr GetRecentSettlements: %w", err)
	}
	settlements := make([]types.RecentSettlement, 0, len(rpcResp.Settlements))
	for _, s := range rpcResp.Settlements {
		settlements = append(settlements, types.RecentSettlement{
			TradeId:       s.TradeId,
			SettledTimeMs: s.SettledTimeMs,
			TxHash:        s.TxHash,
		})
	}
	return &types.RecentSettlementsResp{Settlements: settlements}, nil
}
