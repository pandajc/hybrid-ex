package config

import "github.com/zeromicro/go-zero/zrpc"

type Config struct {
	zrpc.RpcServerConf
	MatchSvrConfig
	// Kafka 成交消息投递配置
	Kafka KafkaConfig
	// SnapshotIntervalSecs 定时快照间隔（秒），深度可视化按此频率刷新
	SnapshotIntervalSecs int `json:",default=10"`
	// Visual 深度可视化 HTTP 配置
	Visual VisualConfig
}

type VisualConfig struct {
	// Port 可视化 HTTP 监听端口（gRPC 见 etc/matchsvr.yaml ListenOn 8183；
	// 8185 与 api-svr HTTP 8181 错开，端口规划见 chain-svr etc/chainsvr.yaml 头注释）
	Port int `json:",default=8185"`
}

type MatchSvrConfig struct {
	Markets []MarketConfig `json:"markets"`
}
type MarketConfig struct {
	Market string
	// Partition 该市场订单 topic 的分区号（默认 0）。新市场上线在此登记分区，
	// 无需改代码；生产必须与 trade-svr 的 MarketPartitions 保持一致
	//（同一映射决定 outbox 投递与撮合消费两侧的分区路由）
	Partition int `json:",default=0"`
}

// KafkaConfig Kafka 配置
type KafkaConfig struct {
	// Brokers Kafka broker 地址列表
	Brokers []string
	// TradeTopic 成交消息主题（撮合引擎发往下游清算）
	TradeTopic string `json:",default=match_trade"`
}
