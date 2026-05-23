package logic

import (
	"context"

	"hybrid-ex/service/match-svr/internal/svc"
	"hybrid-ex/service/match-svr/match_svr"

	"github.com/zeromicro/go-zero/core/logx"
)

type PingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewPingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PingLogic {
	return &PingLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *PingLogic) Ping(in *match_svr.Request) (*match_svr.Response, error) {
	// todo: add your logic here and delete this line

	return &match_svr.Response{}, nil
}
