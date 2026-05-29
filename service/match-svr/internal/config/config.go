package config

import "github.com/zeromicro/go-zero/zrpc"

type Config struct {
	zrpc.RpcServerConf
	MatchSvrConfig
}

type MatchSvrConfig struct {
	Market string `json:"market"`
}
