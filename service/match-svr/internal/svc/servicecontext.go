package svc

import (
	"hybrid-ex/common/mq"
	"hybrid-ex/service/match-svr/internal/config"
	"hybrid-ex/service/match-svr/internal/depth"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

type ServiceContext struct {
	Config   config.Config
	Rdb      *redis.Redis
	DepthHub *depth.DepthHub
}

func NewServiceContext(c config.Config) *ServiceContext {
	rdb := redis.MustNewRedis(c.Redis.RedisConf)

	// 注入 market -> partition 映射（先于 app.NewApp 的消费者/生产者创建）：
	// 樓合侧取 Markets[].Partition；生产侧（trade-svr outbox relay）的映射必须
	// 与此处一致，否则订单落在消费组不订阅的分区
	partitions := make(map[string]int, len(c.Markets))
	for _, m := range c.Markets {
		partitions[m.Market] = m.Partition
	}
	mq.InitMarketPartitions(partitions)

	return &ServiceContext{
		Config:   c,
		Rdb:      rdb,
		DepthHub: depth.NewDepthHub(),
	}
}
