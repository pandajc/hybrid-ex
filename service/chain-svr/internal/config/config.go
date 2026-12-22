package config

import (
	"time"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

type Config struct {
	// Redis 冻结用户标记（forceWithdraw 事件）等 Redis 用途
	Redis redis.RedisConf
	// DB 成交数据扫描（PostgreSQL）
	DB DBConfig
	// Chain 上链/区块扫描任务配置
	Chain ChainConfig
	// Kafka 流水/撤单消息生产配置
	Kafka KafkaConfig
}

// DBConfig PostgreSQL 配置
type DBConfig struct {
	// DataSource DSN（key=value 形式），例如：
	// host=127.0.0.1 port=5432 user=postgres dbname=hybrid_ex sslmode=disable
	DataSource string
}

// ChainConfig 上链/区块扫描任务配置
type ChainConfig struct {
	// ScanInterval 已清算成交扫描间隔
	ScanInterval time.Duration `json:",default=10s"`
	// RpcUrl 链 RPC 地址（anvil 本地节点 http://127.0.0.1:8545）
	RpcUrl string
	// VaultAddress Vault contract 地址
	VaultAddress string
	// SettleAddress Settle contract 地址（批量结算事件源）
	SettleAddress string
	// OperatorPrivateKey operator 私钥：EIP-712 签名 SettlementBatch + 提交
	// batchSettle 交易。合约鉴权只认签名（operator 地址在合约部署时指定），
	// 交易发送方可以是任意有 gas 的账户；当前简化为同一私钥，生产部署建议
	// 拆分（operator 离线冷签 / sender 热钱包发交易）
	OperatorPrivateKey string
	// StartBlock 首次扫描起始区块（无 DB 游标时使用；DB 游标存在则从游标+1 继续）
	StartBlock int64 `json:",default=0"`
	// BlockScanInterval 区块扫描间隔
	BlockScanInterval time.Duration `json:",default=3s"`
	// MaxScanBlocks 单轮最多处理的区块数（防止落后过多时单轮卡死）
	MaxScanBlocks int `json:",default=200"`
}

// KafkaConfig 流水/撤单消息生产配置
type KafkaConfig struct {
	// Brokers Kafka broker 地址列表
	Brokers []string
}
