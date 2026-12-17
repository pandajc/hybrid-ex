package dao

import (
	"context"
	"errors"
	"time"

	"hybrid-ex/common/dao/model"
	"hybrid-ex/common/dao/query"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ClearOp 清算操作记录（trade_clear_tab），字段说明见 service/trade-svr/sql/trade_clear.sql。
// 行存在即代表该操作清算成功（行只在 lua 成功后随事务提交生效）。
type ClearOp = model.TradeClearTab

// ClearOpDAO trade_clear_tab 表访问接口。
// 幂等约定（DB 优先）：复合主键 (trade_id, op) 是操作级唯一索引；执行者在事务内
// 占位插入，唯一冲突说明操作行已存在（已成功/他人执行中），不执行 lua。
// InsertClaim/DeleteClaim/CountByTrade 中事务内使用的方法须用事务绑定的 DAO 实例
// （dao.NewClearOpDAO(tx)）调用。
type ClearOpDAO interface {
	// InsertClaim 事务内占位插入操作行：唯一键冲突（操作行已存在）返回 inserted=false，
	// 调用方不执行 lua；其他错误原样返回
	InsertClaim(ctx context.Context, tradeId int64, op TradeOp) (bool, error)
	// DeleteClaim 事务内删除占位行（业务性失败时撤销占位，与成交置失败同一事务提交）
	DeleteClaim(ctx context.Context, tradeId int64, op TradeOp) error
	// CountByTrade 统计该成交已成功的操作数（行存在即成功）
	CountByTrade(ctx context.Context, tradeId int64) (int64, error)
}

type clearOpDAO struct {
	// db 原生 gorm 句柄（InsertClaim 需要读取 RowsAffected 判断占位是否插入成功）
	db *gorm.DB
	q  *query.Query
}

var _ ClearOpDAO = (*clearOpDAO)(nil)

// NewClearOpDAO 基于已建立的 gorm 连接（或事务 tx）构造 trade_clear_tab 表 DAO；
// 事务内操作传 tx 构造实例
func NewClearOpDAO(db *gorm.DB) ClearOpDAO {
	return &clearOpDAO{db: db, q: query.Use(db)}
}

func (d *clearOpDAO) InsertClaim(ctx context.Context, tradeId int64, op TradeOp) (bool, error) {
	now := time.Now()
	rec := &ClearOp{
		TradeID:   tradeId,
		Op:        int16(op),
		CreatedAt: now,
		UpdatedAt: now,
	}
	// ON CONFLICT DO NOTHING：PG 下唯一键冲突不报错、不中止事务（吞 23505 继续执行
	// 会置事务 aborted，后续语句全部 25P02），RowsAffected=0 即占位行已存在
	res := d.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(rec)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (d *clearOpDAO) DeleteClaim(ctx context.Context, tradeId int64, op TradeOp) error {
	_, err := d.q.TradeClearTab.WithContext(ctx).
		Where(
			d.q.TradeClearTab.TradeID.Eq(tradeId),
			d.q.TradeClearTab.Op.Eq(int16(op)),
		).
		Delete()
	return err
}

func (d *clearOpDAO) CountByTrade(ctx context.Context, tradeId int64) (int64, error) {
	return d.q.TradeClearTab.WithContext(ctx).
		Where(d.q.TradeClearTab.TradeID.Eq(tradeId)).
		Count()
}

// isDuplicateKeyError 是否唯一键冲突（SQLSTATE 23505）：
// gorm 驱动开启错误翻译时是 gorm.ErrDuplicatedKey，未翻译时是 pgconn.PgError，
// 两种都识别（本项目 gorm.Config 未开 Translate，实际走 pgconn 分支）
func isDuplicateKeyError(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
