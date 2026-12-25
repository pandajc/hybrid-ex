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
	// Sig 用户下单/撤单 EIP-712 签名验签域配置
	Sig SigConfig
	// Reconcile 订单对账配置（DB ↔ Redis 一致性扫描）
	Reconcile ReconcileConfig
	// MarketPartitions market -> 订单 topic 分区映射。新市场上线在此登记分区号
	// （默认 0），无需改代码；必须与 match-svr 的 Markets[].Partition 一致，
	// 否则 outbox 投递的分区撮合侧不消费。启动时经 mq.InitMarketPartitions 注入
	MarketPartitions map[string]int `json:",optional"`
}

// ReconcileConfig 订单对账配置：比对 order_tab 与 Redis 订单记录/冻结记录的
// 一致性，差异持续超过 Grace 打告警日志。告警只打日志（本项目无外发通道）。
// 扫描模型：每轮只扫游标增量 + 可疑单复查，Window 仅用于启动首扫与周期兜底
type ReconcileConfig struct {
	// Enabled 是否启用对账
	Enabled bool `json:",default=true"`
	// Interval 扫描周期（每轮工作量 ∝ 间隔内变化量，与窗口大小无关）
	Interval time.Duration `json:",default=30s"`
	// Window 回看窗口：启动首扫与兜底回扫的范围（覆盖 Redis 重启丢数据场景）
	Window time.Duration `json:",default=5m"`
	// FullScanInterval 兜底全窗口回扫间隔（防游标边界缝隙，如 updated_at 回拨）
	FullScanInterval time.Duration `json:",default=10m"`
	// Grace 差异持续超过该时长才告警（滤掉清算/取消并发竞态的瞬时差异）
	Grace time.Duration `json:",default=60s"`
	// ScanBatch 增量扫描单批行数
	ScanBatch int `json:",default=500"`
	// MaxAlertPerRound 单轮告警条数上限（防日志刷屏，超出部分下轮再报）
	MaxAlertPerRound int `json:",default=20"`
	// OutboxDepthAlert outbox pending list 深度告警阈值：长时间积压说明投递
	// 链路异常，也是「订单只存在 Redis、永远到不了 DB」盲区的唯一间接信号
	OutboxDepthAlert int `json:",default=500"`
}

// SigConfig 用户签名验签域参数（common/tradesig）：签名域 = name + version +
// chainId + verifyingContract(vault)，任一项与签名客户端不一致即验签失败
type SigConfig struct {
	// ChainID 链 ID（本地 anvil 为 31337）
	ChainID int64 `json:",default=31337"`
	// VaultAddr Vault 合约地址（每次部署后更新，见 contracts/script/Deploy.s.sol 输出）
	VaultAddr string
	// DomainName 域名覆盖，空串用默认 hybrid-ex
	DomainName string `json:",optional"`
	// DomainVersion 版本覆盖，空串用默认 1.0
	DomainVersion string `json:",optional"`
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
	// MaxOpenOrders 单用户最大挂单数（create_order 限额检查），0 不限制；
	// 挂单集合与 pending 占用计数的维护不受该开关影响，恒为开启
	MaxOpenOrders int64 `json:",default=0"`
	// UserPendingLimit 单用户 pending 冻结占用限额（人读十进制串，Lua 侧转 scale 整数），
	// "0" 不限制
	UserPendingLimit string `json:",default=0"`
	// GlobalPendingLimit 全局 pending 冻结占用限额，"0" 不限制
	GlobalPendingLimit string `json:",default=0"`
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
	// WithdrawDoneTopic 常规提现链上确认主题（chain-svr 扫描 WithdrawByAdminEvent 产生）
	WithdrawDoneTopic string `json:",default=withdraw_done"`
	// WithdrawDoneGroup 常规提现确认消费组
	WithdrawDoneGroup string `json:",default=withdraw_done_consumer"`
	// WithdrawFailedTopic 常规提现提交失败主题（chain-svr 提交器 revert 后产生）
	WithdrawFailedTopic string `json:",default=withdraw_failed"`
	// WithdrawFailedGroup 常规提现失败解冻消费组
	WithdrawFailedGroup string `json:",default=withdraw_failed_consumer"`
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
