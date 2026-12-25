package svc

import (
	"context"
	"errors"
	"fmt"
	"math/big"

	"hybrid-ex/common/contracts/vault"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/eip712"
	"hybrid-ex/common/lua"
	"hybrid-ex/common/mq"
	"hybrid-ex/common/tradesig"
	"hybrid-ex/service/trade-svr/internal/config"

	"github.com/ethereum/go-ethereum/common"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"gorm.io/gorm"
)

// ServiceContext 全局资源上下文：只放 config/redis/db 这类关键全局变量，
// DAO 等业务依赖由 internal/di 统一装配，注入到各 logic 构造函数
type ServiceContext struct {
	Config config.Config
	Rdb    *redis.Redis
	// Db 全局数据库连接（gorm）
	Db *gorm.DB
	// SigSigner 用户下单/撤单 EIP-712 验签器（域参数来自 Config.Sig）
	SigSigner *tradesig.Signer
	// VaultSigner 常规提现 Withdraw EIP-712 验签器（Vault 域，key=nil 纯验签；
	// 域参数与 Config.Sig 同源：chainId + vault 地址随部署更新）
	VaultSigner *eip712.Signer
}

func NewServiceContext(c *config.Config) (*ServiceContext, error) {
	// 注入 market -> partition 映射（先于 outbox relay 的生产者创建）：投递侧
	// 取本配置；撮合侧（match-svr Markets[].Partition）必须与此处一致，否则
	// 订单落在消费组不订阅的分区
	mq.InitMarketPartitions(c.MarketPartitions)
	rdb := redis.MustNewRedis(c.Redis.RedisConf)
	// 启动时加载（或 2 更新）Lua function 库，create_order 等 FCALL 依赖它
	if err := lua.LoadZero(context.Background(), rdb); err != nil {
		return nil, fmt.Errorf("load lua functions: %w", err)
	}
	if c.DB.DataSource == "" {
		return nil, errors.New("db datasource is empty, configure DB.DataSource (see sql/order.sql)")
	}
	db, err := dao.NewDB(c.DB.DataSource)
	if err != nil {
		return nil, fmt.Errorf("new db: %w", err)
	}
	sigSigner, err := tradesig.NewSigner(tradesig.Config{
		ChainID:       c.Sig.ChainID,
		VaultAddr:     c.Sig.VaultAddr,
		DomainName:    c.Sig.DomainName,
		DomainVersion: c.Sig.DomainVersion,
	})
	if err != nil {
		return nil, fmt.Errorf("new sig signer: %w", err)
	}
	// 常规提现 Withdraw 域验签器：域参数与用户签名/合约 EIP712("Vault","1.0") 一致
	vaultSigner := vault.NewWithdrawSigner(nil, big.NewInt(c.Sig.ChainID), common.HexToAddress(c.Sig.VaultAddr))
	return &ServiceContext{
		Config:      *c,
		Rdb:         rdb,
		Db:          db,
		SigSigner:   sigSigner,
		VaultSigner: vaultSigner,
	}, nil
}
