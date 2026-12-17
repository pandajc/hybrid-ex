package dao

import (
	"context"
	"time"

	"hybrid-ex/common/dao/model"
	"hybrid-ex/common/dao/query"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Token 支持token表记录（token_tab），字段说明见 service/trade-svr/sql/token.sql
type Token = model.TokenTab

// TokenDAO token_tab 表访问接口。
// 数据来源：chain-svr 扫描 Vault contract 的 AddTokenEvent，元数据由 scanner 用
// 标准 IERC20Metadata 绑定调用读取后按 address 幂等写入。
type TokenDAO interface {
	// FindAll 全量token列表（scanner 启动时构建 地址→元数据 映射）
	FindAll(ctx context.Context) ([]*Token, error)
	// Upsert 按 address 幂等写入/更新（重复 addToken 事件不重复插入，覆盖更新元数据）
	Upsert(ctx context.Context, t *Token) error
}

type tokenDAO struct {
	q *query.Query
}

var _ TokenDAO = (*tokenDAO)(nil)

// NewTokenDAO 基于已建立的 gorm 连接构造 token_tab 表 DAO
func NewTokenDAO(db *gorm.DB) TokenDAO {
	return &tokenDAO{q: query.Use(db)}
}

func (d *tokenDAO) FindAll(ctx context.Context) ([]*Token, error) {
	return d.q.TokenTab.WithContext(ctx).
		Order(d.q.TokenTab.TokenID).
		Find()
}

func (d *tokenDAO) Upsert(ctx context.Context, t *Token) error {
	now := time.Now()
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	return d.q.TokenTab.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "address"}},
			DoUpdates: []clause.Assignment{
				{Column: clause.Column{Name: "symbol"}, Value: t.Symbol},
				{Column: clause.Column{Name: "name"}, Value: t.Name},
				{Column: clause.Column{Name: "decimals"}, Value: t.Decimals},
				{Column: clause.Column{Name: "tx_hash"}, Value: t.TxHash},
				{Column: clause.Column{Name: "block_number"}, Value: t.BlockNumber},
			},
		}).
		Create(t)
}
