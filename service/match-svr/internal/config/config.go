package config

import "github.com/zeromicro/go-zero/zrpc"

type Config struct {
	zrpc.RpcServerConf
	MatchSvrConfig
}

type MatchSvrConfig struct {
	Markets []MarketConfig `json:"markets"`
}
type MarketConfig struct {
	Market string
}
