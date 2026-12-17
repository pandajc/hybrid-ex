package dao

import (
	"context"
	"time"

	"hybrid-ex/common/dao/model"
	"hybrid-ex/common/dao/query"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// BlockScan 区块扫描游标记录（block_scan_tab），字段说明见 service/trade-svr/sql/balance_flow.sql
type BlockScan = model.BlockScanTab

// BlockScanDAO block_scan_tab 表访问接口：按扫描任务名记录已处理到的区块高度
type BlockScanDAO interface {
	// Find 指定游标名查询，未找到返回 gorm.ErrRecordNotFound（调用方回落到配置的起始区块）
	Find(ctx context.Context, name string) (*BlockScan, error)
	// Save upsert 游标：处理完一个区块后推进高度（幂等，重复推进取较大值）
	Save(ctx context.Context, name string, blockNumber int64) error
}

type blockScanDAO struct {
	q *query.Query
}

var _ BlockScanDAO = (*blockScanDAO)(nil)

// NewBlockScanDAO 基于已建立的 gorm 连接构造 block_scan_tab 表 DAO
func NewBlockScanDAO(db *gorm.DB) BlockScanDAO {
	return &blockScanDAO{q: query.Use(db)}
}

func (d *blockScanDAO) Find(ctx context.Context, name string) (*BlockScan, error) {
	return d.q.BlockScanTab.WithContext(ctx).
		Where(d.q.BlockScanTab.Name.Eq(name)).
		First()
}

func (d *blockScanDAO) Save(ctx context.Context, name string, blockNumber int64) error {
	now := time.Now()
	return d.q.BlockScanTab.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "name"}},
			DoUpdates: []clause.Assignment{
				// 取较大值：多实例并发扫描/游标回退场景下不允许倒退
				{Column: clause.Column{Name: "block_number"},
					Value: gorm.Expr("GREATEST(block_scan_tab.block_number, EXCLUDED.block_number)")},
				{Column: clause.Column{Name: "updated_at"}, Value: now},
			},
		}).
		Create(&BlockScan{Name: name, BlockNumber: blockNumber, UpdatedAt: now})
}
