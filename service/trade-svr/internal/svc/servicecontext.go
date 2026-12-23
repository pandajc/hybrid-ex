package svc

import (
	"context"
	"errors"
	"fmt"

	"hybrid-ex/common/dao"
	"hybrid-ex/common/lua"
	"hybrid-ex/common/tradesig"
	"hybrid-ex/service/trade-svr/internal/config"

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
}

func NewServiceContext(c *config.Config) (*ServiceContext, error) {
	rdb := redis.MustNewRedis(c.Redis.RedisConf)
	// 启动时加载（或更新）Lua function 库，create_order 等 FCALL 依赖它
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
	return &ServiceContext{
		Config:    *c,
		Rdb:       rdb,
		Db:        db,
		SigSigner: sigSigner,
	}, nil
}
