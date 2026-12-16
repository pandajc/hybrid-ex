// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package svc

import (
	"hybrid-ex/service/api-svr/internal/config"
	"hybrid-ex/service/match-svr/match_svr"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/zeromicro/go-zero/zrpc"
)

type ServiceContext struct {
	Config    config.Config
	MatchSvr  match_svr.MatchSvrClient
	TradeSvr  trade_svr.TradeSvrClient
	matchConn zrpc.Client
}

func NewServiceContext(c config.Config) *ServiceContext {
	matchConn := zrpc.MustNewClient(c.MatchSvrRpc)
	tradeConn := zrpc.MustNewClient(c.TradeSvrRpc)
	return &ServiceContext{
		Config:    c,
		MatchSvr:  match_svr.NewMatchSvrClient(matchConn.Conn()),
		TradeSvr:  trade_svr.NewTradeSvrClient(tradeConn.Conn()),
		matchConn: matchConn,
	}
}
