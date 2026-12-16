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

type MarketsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewMarketsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *MarketsLogic {
	return &MarketsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *MarketsLogic) Markets() (resp *types.MarketsResp, err error) {
	rpcResp, err := l.svcCtx.MatchSvr.GetMarkets(l.ctx, &match_svr.Request{})
	if err != nil {
		return nil, fmt.Errorf("matchsvr GetMarkets: %w", err)
	}
	return &types.MarketsResp{Markets: rpcResp.Markets}, nil
}
