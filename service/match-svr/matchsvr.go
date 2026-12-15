package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"hybrid-ex/service/match-svr/internal/app"
	"hybrid-ex/service/match-svr/internal/config"
	"hybrid-ex/service/match-svr/internal/server"
	"hybrid-ex/service/match-svr/internal/svc"
	"hybrid-ex/service/match-svr/match_svr"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/matchsvr.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	ctx := context.Background()
	svcCtx := svc.NewServiceContext(c)

	// 启动撮合消费（订单 Redis Stream → 撮合引擎）与快照持久化（后台协程）
	application := app.NewApp(ctx, svcCtx)
	if err := application.Run(ctx); err != nil {
		log.Fatalf("start match consumers: %v", err)
	}

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		match_svr.RegisterMatchSvrServer(grpcServer, server.NewMatchSvrServer(svcCtx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
