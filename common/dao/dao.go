// Package dao 公共数据库访问层（DAO）。
//
// 基于 gorm 访问 PostgreSQL；model/query 子包由 gorm gen 生成（勿手改），
// 表结构变更后重新生成：go run ./common/dao/cmd/gen
package dao

import (
	"fmt"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// NewDB 打开 PostgreSQL 连接并配置连接池。
// DSN 为 key=value 形式，例如：
//
//	host=127.0.0.1 port=5432 user=postgres dbname=hybrid_ex sslmode=disable TimeZone=Asia/Shanghai
func NewDB(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql.DB: %w", err)
	}
	sqlDB.SetMaxOpenConns(64)
	sqlDB.SetMaxIdleConns(8)
	sqlDB.SetConnMaxLifetime(time.Hour)
	return db, nil
}
