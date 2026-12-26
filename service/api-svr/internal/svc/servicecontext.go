// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package svc

import (
	"fmt"
	"time"

	"hybrid-ex/service/api-svr/internal/auth"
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
	// Auth 登录态管理器：EIP-191 钱包签名登录换 JWT，受保护接口 Bearer 校验
	Auth *auth.Manager
	// Challenges 登录挑战一次性存储（nonce → 地址，TTL 内单次消费）
	Challenges *auth.ChallengeStore
}

func NewServiceContext(c config.Config) *ServiceContext {
	matchConn := zrpc.MustNewClient(c.MatchSvrRpc)
	tradeConn := zrpc.MustNewClient(c.TradeSvrRpc)
	authMgr, err := auth.NewManager(c.Auth.AccessSecret, time.Duration(c.Auth.AccessExpire)*time.Second)
	if err != nil {
		panic(fmt.Sprintf("new auth manager: %v", err))
	}
	return &ServiceContext{
		Config:     c,
		MatchSvr:   match_svr.NewMatchSvrClient(matchConn.Conn()),
		TradeSvr:   trade_svr.NewTradeSvrClient(tradeConn.Conn()),
		matchConn:  matchConn,
		Auth:       authMgr,
		Challenges: auth.NewChallengeStore(),
	}
}
