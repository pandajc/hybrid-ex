package logic

import (
	"context"

	"hybrid-ex/service/match-svr/internal/svc"
	"hybrid-ex/service/match-svr/match_svr"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetMarketsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetMarketsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetMarketsLogic {
	return &GetMarketsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetMarkets 引擎承载的市场列表
func (l *GetMarketsLogic) GetMarkets(in *match_svr.Request) (*match_svr.MarketsResp, error) {
	markets := make([]string, 0, len(l.svcCtx.Config.Markets))
	for _, m := range l.svcCtx.Config.Markets {
		markets = append(markets, m.Market)
	}
	return &match_svr.MarketsResp{Markets: markets}, nil
}
