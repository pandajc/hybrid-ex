package dao

import (
	"context"
	"time"

	"hybrid-ex/common/dao/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// BalanceFlow 余额流水表记录（balance_flow_tab），字段说明见 service/trade-svr/sql/balance_flow.sql
type BalanceFlow = model.BalanceFlowTab

// BalanceFlowDAO balance_flow_tab 表访问接口。
// 幂等约定（DB 优先，与 ClearOpDAO 相同）：(biz_type, biz_no) 唯一键是幂等键；
// 执行者在事务内占位插入，唯一冲突说明流水已存在（已入账/他人执行中），不再动 Redis。
// 行存在即入账成功。事务内使用的方法须用事务绑定的实例（dao.NewBalanceFlowDAO(tx)）调用。
type BalanceFlowDAO interface {
	// InsertClaim 事务内占位插入流水行：唯一键冲突返回 inserted=false，调用方
	// 跳过 Redis 入账直接结束；其他错误原样返回
	InsertClaim(ctx context.Context, flow *BalanceFlow) (bool, error)
}

type balanceFlowDAO struct {
	// db 原生 gorm 句柄（InsertClaim 需要读取唯一冲突错误）
	db *gorm.DB
}

var _ BalanceFlowDAO = (*balanceFlowDAO)(nil)

// NewBalanceFlowDAO 基于已建立的 gorm 连接（或事务 tx）构造 balance_flow_tab 表 DAO；
// 事务内操作传 tx 构造实例
func NewBalanceFlowDAO(db *gorm.DB) BalanceFlowDAO {
	return &balanceFlowDAO{db: db}
}

func (d *balanceFlowDAO) InsertClaim(ctx context.Context, flow *BalanceFlow) (bool, error) {
	if flow.CreatedAt.IsZero() {
		flow.CreatedAt = time.Now()
	}
	// ON CONFLICT DO NOTHING：PG 下唯一键冲突不报错、不中止事务（对比：吞掉 23505
	// 继续执行会置事务 aborted，后续语句全部 25P02），RowsAffected=0 即流水已存在
	res := d.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(flow)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}
