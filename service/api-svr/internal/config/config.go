// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package config

import (
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	rest.RestConf
	// MatchSvrRpc 撮合服务 gRPC 直连（无注册中心，Endpoints 直连模式）
	MatchSvrRpc zrpc.RpcClientConf
	// TradeSvrRpc 交易清算服务 gRPC 直连
	TradeSvrRpc zrpc.RpcClientConf
}
