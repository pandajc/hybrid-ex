package svc

import (
	"hybrid-ex/service/match-svr/internal/config"

	"github.com/zeromicro/go-zero/core/stores/redis"
	// "github.com/redis/go-redis/v9"
)

type ServiceContext struct {
	Config config.Config
	Rdb    *redis.Redis
}

func NewServiceContext(c config.Config) *ServiceContext {

	rdb := redis.MustNewRedis(c.Redis.RedisConf)

	return &ServiceContext{
		Config: c,
		Rdb:    rdb,
	}
}
