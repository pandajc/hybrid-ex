package config

import (
	"time"

	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	Trade TradeConfig
	// DB 订单落库配置
	DB DBConfig
	// Relay outbox pending stream 消费配置
	Relay OutboxRelayConfig
}

// TradeConfig 交易配置
// Redis 复用 RpcServerConf.Redis（与 match-svr 相同用法）
type TradeConfig struct {
	// NonceTTL 下单防重放 nonce 过期时间，必须为正
	NonceTTL time.Duration `json:",default=1h"`
	// ShardID 撮合分片，写入订单记录 shard 字段
	ShardID string `json:",default=0"`
	// FromSettled 冻结余额优先使用 settled_available，不够再扣 pending_available
	FromSettled bool `json:",default=true"`
}

// DBConfig 订单 PostgreSQL 配置，DDL 见 service/trade-svr/sql/order.sql
type DBConfig struct {
	// DataSource PostgreSQL DSN（key=value 形式），例如：
	// host=127.0.0.1 port=5432 user=postgres dbname=hybrid_ex sslmode=disable
	DataSource string
}

// OutboxRelayConfig outbox pending list 消费配置
type OutboxRelayConfig struct {
	// BatchSize 每轮 LRANGE 窥探队首的批量
	BatchSize int `json:",default=16"`
	// PollInterval 队列为空或处理失败时的轮询间隔
	PollInterval time.Duration `json:",default=200ms"`
}
