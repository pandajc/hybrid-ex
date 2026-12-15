package config

import "github.com/zeromicro/go-zero/zrpc"

type Config struct {
	zrpc.RpcServerConf
	MatchSvrConfig
	// Kafka 成交消息投递配置
	Kafka KafkaConfig
}

type MatchSvrConfig struct {
	Markets []MarketConfig `json:"markets"`
}
type MarketConfig struct {
	Market string
}

// KafkaConfig Kafka 配置
type KafkaConfig struct {
	// Brokers Kafka broker 地址列表
	Brokers []string
	// TradeTopic 成交消息主题（撮合引擎发往下游清算）
	TradeTopic string `json:",default=match_trade"`
}
