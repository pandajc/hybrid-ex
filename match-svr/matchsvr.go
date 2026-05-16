package main

import (
	"flag"
	"fmt"
	"hybrid-ex/match-svr/internal/config"
	"hybrid-ex/match-svr/internal/server"
	"hybrid-ex/match-svr/internal/svc"
	"hybrid-ex/match-svr/match_svr"

	// "hybrid-ex/match-svr/internal/config"
	// "hybrid-ex/match-svr/internal/server"
	// "hybrid-ex/match-svr/internal/svc"
	// "hybrid-ex/match-svr/match_svr"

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
	ctx := svc.NewServiceContext(c)

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		match_svr.RegisterMatchSvrServer(grpcServer, server.NewMatchSvrServer(ctx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
