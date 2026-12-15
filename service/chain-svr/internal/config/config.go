package config

import "time"

type Config struct {
	// DB 成交数据扫描（PostgreSQL）
	DB DBConfig
	// Chain 上链任务配置
	Chain ChainConfig
}

// DBConfig PostgreSQL 配置
type DBConfig struct {
	// DataSource DSN（key=value 形式），例如：
	// host=127.0.0.1 port=5432 user=postgres dbname=hybrid_ex sslmode=disable
	DataSource string
}

// ChainConfig 上链任务配置
type ChainConfig struct {
	// ScanInterval 已清算成交扫描间隔
	ScanInterval time.Duration `json:",default=10s"`
}
