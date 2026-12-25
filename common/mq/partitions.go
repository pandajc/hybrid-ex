package mq

import (
	"github.com/segmentio/kafka-go"
)

const UNKNOWN_PARTITION_NAME = "unknow"

var (
	// 可以独立分区，也可以共享分区。
	// 内置默认只保留兜底项，真实市场 → 分区映射由各服务启动时从配置注入
	// （InitMarketPartitions）：match-svr 用 Markets[].Market/Partition，
	// trade-svr 用 MarketPartitions，两处配置必须一致（同一映射 split 生产/消费两侧）
	marketPartitionMap = map[string]int{
		// 未指定的market，正常不应该出现，只预留
		UNKNOWN_PARTITION_NAME: 0,
		"":                     0,

		// 集成测试市场（reset_test 等不加载服务配置，保持内置可用）
		"TOKENA-TOKENB": 0,
	}
)

// InitMarketPartitions 服务启动时注入配置的 market → partition 映射（config
// 覆盖内置默认值，新增 market 追加）。必须在任何生产者/消费者创建之前调用；
// 未在映射中的 market 由 GetPartitionByMarket 返回 !ok（match-svr 启动 panic 校验）
func InitMarketPartitions(pairs map[string]int) {
	for market, p := range pairs {
		if market == "" || market == UNKNOWN_PARTITION_NAME {
			continue // 兜底项不允许被配置覆盖
		}
		marketPartitionMap[market] = p
	}
}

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
