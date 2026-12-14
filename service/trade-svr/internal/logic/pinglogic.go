package logic

import (
	"context"

	"hybrid-ex/service/trade-svr/internal/svc"
	"hybrid-ex/service/trade-svr/trade_svr"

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

func (l *PingLogic) Ping(in *trade_svr.Request) (*trade_svr.Response, error) {
	// todo: add your logic here and delete this line

	return &trade_svr.Response{}, nil
}
