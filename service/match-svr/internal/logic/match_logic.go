package logic

import (
	"hybrid-ex/service/match-svr/internal/svc"
)

type OrderBook struct {
}
type Order struct {
}

type MatchLogic struct {
	svcCtx *svc.ServiceContext
}

func NewMatchLogic(svcCtx *svc.ServiceContext) MatchLogic {

	return MatchLogic{
		svcCtx: svcCtx,
	}
}
