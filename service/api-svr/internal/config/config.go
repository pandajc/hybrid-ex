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
	// Auth 登录态 JWT 配置：EIP-191 钱包签名换 JWT，受保护接口 Bearer 校验
	Auth struct {
		AccessSecret string
		AccessExpire int64 // 秒
	}
	// DashboardURL 根路径重定向到的前端 dashboard 地址（前端独立服务）
	DashboardURL string
}
