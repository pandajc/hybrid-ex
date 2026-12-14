// gorm gen 代码生成器：连接数据库读取表结构，生成 common/dao/model 与
// common/dao/query 包（模型结构体 + 类型安全查询代码）。
//
// 运行（在仓库根目录）：go run ./common/dao/cmd/gen
// 可用环境变量 DAO_GEN_DSN 覆盖默认 DSN。
package main

import (
	"fmt"
	"os"

	"gorm.io/driver/postgres"
	"gorm.io/gen"
	"gorm.io/gorm"
)

// defaultDSN 本地开发库（trust 认证，免密）
const defaultDSN = "host=127.0.0.1 port=5432 user=postgres dbname=hybrid_ex sslmode=disable TimeZone=Asia/Shanghai"

func main() {
	dsn := os.Getenv("DAO_GEN_DSN")
	if dsn == "" {
		dsn = defaultDSN
	}
	// 生成器自包含，直接开连接（连接池配置对生成无意义），不依赖手写的 dao 层
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		fmt.Fprintln(os.Stderr, "connect db:", err)
		os.Exit(1)
	}

	g := gen.NewGenerator(gen.Config{
		// 相对仓库根目录的输出路径
		OutPath:      "common/dao/query",
		ModelPkgPath: "common/dao/model",
		// 生成全局 Q 变量与 SetDefault，也可用 query.Use(db) 建实例
		Mode: gen.WithDefaultQuery,
	})
	g.UseDB(db)
	// decimal/numeric 列映射为 shopspring decimal，避免 float 精度问题
	//（价格、数量列均为 NUMERIC(38,18)）
	g.WithDataTypeMap(map[string]func(columnType gorm.ColumnType) (dataType string){
		"decimal": func(columnType gorm.ColumnType) (dataType string) { return "decimal.Decimal" },
		"numeric": func(columnType gorm.ColumnType) (dataType string) { return "decimal.Decimal" },
	})
	g.ApplyBasic(g.GenerateAllTable()...)
	g.Execute()
}
