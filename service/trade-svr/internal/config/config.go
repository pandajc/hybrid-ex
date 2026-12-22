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
	// Kafka 成交消息消费配置
	Kafka KafkaConsumerConfig
	// Clear 成交清算配置（费率、幂等 TTL、补偿扫描参数）
	Clear ClearConfig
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

// KafkaConsumerConfig 成交消息 Kafka 消费配置
type KafkaConsumerConfig struct {
	// Brokers Kafka broker 地址列表
	Brokers []string
	// TradeTopic 成交消息主题
	TradeTopic string `json:",default=match_trade"`
	// TradeGroup 消费组
	TradeGroup string `json:",default=trade_consumer"`
	// FlowTopic 链上充值流水主题（chain-svr 扫描 Vault contract 充值事件产生）
	FlowTopic string `json:",default=balance_flow"`
	// FlowGroup 充值流水消费组
	FlowGroup string `json:",default=balance_flow_consumer"`
	// ForceWithdrawTopic 强制提现申请主题（chain-svr 扫描 ApplyForceWithdrawEvent 产生）
	ForceWithdrawTopic string `json:",default=force_withdraw"`
	// ForceWithdrawGroup 强制提现消费组
	ForceWithdrawGroup string `json:",default=force_withdraw_consumer"`
	// CancelResultTopic 撮合取消结果主题（撮合引擎成功删除订单后发）
	CancelResultTopic string `json:",default=order_cancel_result"`
	// CancelResultGroup 取消结果消费组
	CancelResultGroup string `json:",default=cancel_result_consumer"`
	// SettleDoneTopic 链上批量结算完成主题（chain-svr 扫描 BatchSettleEvent 产生）
	SettleDoneTopic string `json:",default=settle_done"`
	// SettleDoneGroup 结算完成消费组
	SettleDoneGroup string `json:",default=settle_done_consumer"`
}

// ClearConfig 清算配置
type ClearConfig struct {
	// MakerFeeRate maker 挂单方手续费率（对收到的token计费）
	MakerFeeRate string `json:",default=0.001"`
	// TakerFeeRate taker 主动方手续费率（对收到的token计费）
	TakerFeeRate string `json:",default=0.002"`
	// IdemTTL Redis 清算幂等键 TTL：需覆盖「DB 状态标记延迟 + 补偿扫描间隔」，过期后重复清算只能靠 DB 状态防
	IdemTTL time.Duration `json:",default=24h"`
	// ScanInterval 补偿扫描间隔
	ScanInterval time.Duration `json:",default=30s"`
	// StaleThreshold 扫描只捞 updated_at 早于此阈值的行（避开消费者正在处理的行）
	StaleThreshold time.Duration `json:",default=1m"`
	// OrderNotFoundTimeout 订单回写遇 order not found 的最长重试时长：
	// 窗口内按瞬时错误重试（relay 落库与成交消费的竞态），超时说明订单数据缺失
	// （下游丢失/误删），升级为确定性失败：置「清算失败待人工」并 commit，告警人工修复
	OrderNotFoundTimeout time.Duration `json:",default=2m"`
	// ScanBatch 补偿扫描单轮批量
	ScanBatch int `json:",default=100"`
}
