package svc

import (
	"hybrid-ex/service/match-svr/internal/config"
	"hybrid-ex/service/match-svr/internal/depth"

	"github.com/zeromicro/go-zero/core/stores/redis"
	// "github.com/redis/go-redis/v9"
)

type ServiceContext struct {
	Config   config.Config
	Rdb      *redis.Redis
	DepthHub *depth.DepthHub
}

func NewServiceContext(c config.Config) *ServiceContext {

	rdb := redis.MustNewRedis(c.Redis.RedisConf)

	return &ServiceContext{
		Config:   c,
		Rdb:      rdb,
		DepthHub: depth.NewDepthHub(),
	}
}
