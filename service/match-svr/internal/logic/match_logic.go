package logic

import (
	"hybrid-ex/common/mq"
	"hybrid-ex/service/match-svr/internal/svc"
)

type OrderBook struct {
}
type Order struct {
}

type MatchLogic struct {
	svcCtx  *svc.ServiceContext
	orderMQ mq.IMQ
}

func NewMatchLogic(svcCtx *svc.ServiceContext) MatchLogic {

	return MatchLogic{
		svcCtx:  svcCtx,
		orderMQ: mq.NewRedisMQ(svcCtx.Rdb),
	}
}
