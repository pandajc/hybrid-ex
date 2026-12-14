// Package app trade-svr 应用装配与启动：组合 config/server/relay，
// 由 internal/di 统一装配。
package app

import (
	"context"
	"fmt"

	"hybrid-ex/service/trade-svr/internal/config"
	"hybrid-ex/service/trade-svr/internal/logic"
	"hybrid-ex/service/trade-svr/internal/server"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

// App trade-svr 应用：持有装配完成的组件，Run 启动后台组件与 rpc server
type App struct {
	config *config.Config
	server *server.TradeSvrServer
	relay  *logic.OutboxRelay
}

func NewApp(config *config.Config, server *server.TradeSvrServer, relay *logic.OutboxRelay) *App {
	return &App{
		config: config,
		server: server,
		relay:  relay,
	}
}

// Run 启动 outbox relay 后台消费循环与 rpc server（阻塞）
func (a *App) Run(ctx context.Context) error {
	// outbox relay：消费订单 pending list → 落库 → 投递撮合 MQ
	a.relay.Start(ctx)

	s := zrpc.MustNewServer(a.config.RpcServerConf, func(grpcServer *grpc.Server) {
		trade_svr.RegisterTradeSvrServer(grpcServer, a.server)
		if a.config.Mode == service.DevMode || a.config.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()
	fmt.Printf("Starting rpc server at %s...\n", a.config.ListenOn)
	s.Start()
	return nil
}
