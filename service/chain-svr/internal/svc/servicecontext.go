package svc

import (
	"fmt"

	"hybrid-ex/common/dao"
	"hybrid-ex/service/chain-svr/internal/config"

	"github.com/zeromicro/go-zero/core/stores/redis"
	"gorm.io/gorm"
)

// ServiceContext 全局资源上下文：只放 config/redis/db 这类关键全局变量，
// DAO 等业务依赖由 internal/di 统一装配，注入到 logic 构造函数
type ServiceContext struct {
	Config config.Config
	// Rdb 冻结用户标记等 Redis 用途
	Rdb *redis.Redis
	// Db 全局数据库连接（gorm）
	Db *gorm.DB
}

func NewServiceContext(c *config.Config) (*ServiceContext, error) {
	rdb := redis.MustNewRedis(c.Redis)
	if c.DB.DataSource == "" {
		return nil, fmt.Errorf("db datasource is empty")
	}
	db, err := dao.NewDB(c.DB.DataSource)
	if err != nil {
		return nil, fmt.Errorf("new db: %w", err)
	}
	return &ServiceContext{
		Config: *c,
		Rdb:    rdb,
		Db:     db,
	}, nil
}
