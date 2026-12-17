package mq

import (
	"github.com/segmentio/kafka-go"
)

const UNKNOWN_PARTITION_NAME = "unknow"

var (
	// 可以独立分区，也可以共享分区
	marketPartitionMap = map[string]int{
		// 未指定的market，正常不应该出现，只预留
		UNKNOWN_PARTITION_NAME: 0,
		"":                     0,

		// 集成测试市场（match-svr 启动时 Markets 里的市场必须在此注册分区）
		"TOKENA-TOKENB": 0,

		// 热门market可以分区
		// "TOKENB-NATIVE": 1,

		// 长尾的market，可以共享分区
		// "AAA-BBB": 2,
		// "CCC-DDD": 2,
	}
)

func GetPartitionByMarket(market string) (int, bool) {
	p, ok := marketPartitionMap[market]
	return p, ok
}

type MarketKeyBalancer struct {
}

// 只用于明确的market与partition对应的情况，其他业务应根据key来hash
func (b *MarketKeyBalancer) Balance(msg kafka.Message, partitions ...int) (partition int) {
	if len(msg.Key) == 0 {
		return 0
	}
	key := string(msg.Key)
	if p, ok := marketPartitionMap[key]; ok {
		return p
	}
	return 0
}

type RedisStreamBalancer interface {
	Balance(key string) int
}

type MarketKeyRedisStreamBalancer struct {
}

func (b *MarketKeyRedisStreamBalancer) Balance(key string) int {
	if p, ok := marketPartitionMap[key]; ok {
		return p
	}
	return 0
}
