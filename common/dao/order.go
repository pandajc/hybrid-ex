package dao

import (
	"context"

	"hybrid-ex/common/dao/model"
	"hybrid-ex/common/dao/query"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Order 订单表记录（order_tab），字段说明见 service/trade-svr/sql/order.sql
type Order = model.OrderTab

// OrderDAO order_tab 表访问接口
type OrderDAO interface {
	// Insert 插入订单；order_id 主键冲突时忽略（relay at-least-once 重投的幂等保证）
	Insert(ctx context.Context, data *Order) error
	// FindByOrderId 指定订单号查询，未找到返回 gorm.ErrRecordNotFound
	FindByOrderId(ctx context.Context, orderId string) (*Order, error)
	// UpdateRemainAndStatus 成交回写：把订单剩余数量与状态置为给定绝对值（幂等，
	// 同一笔成交重复回写不会叠加），0 行更新说明订单尚未落库，返回 gorm.ErrRecordNotFound
	UpdateRemainAndStatus(ctx context.Context, orderId string,
		remainAmount decimal.Decimal, status string) error
}

type orderDAO struct {
	q *query.Query
}

var _ OrderDAO = (*orderDAO)(nil)

// NewOrderDAO 基于已建立的 gorm 连接构造 order_tab 表 DAO
func NewOrderDAO(db *gorm.DB) OrderDAO {
	return &orderDAO{q: query.Use(db)}
}

func (d *orderDAO) Insert(ctx context.Context, data *Order) error {
	// on conflict do nothing 等价于原 MySQL 的 insert ignore，按主键幂等
	return d.q.OrderTab.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(data)
}

func (d *orderDAO) FindByOrderId(ctx context.Context, orderId string) (*Order, error) {
	return d.q.OrderTab.WithContext(ctx).
		Where(d.q.OrderTab.OrderID.Eq(orderId)).
		First()
}

func (d *orderDAO) UpdateRemainAndStatus(ctx context.Context, orderId string,
	remainAmount decimal.Decimal, status string) error {
	info, err := d.q.OrderTab.WithContext(ctx).
		Where(d.q.OrderTab.OrderID.Eq(orderId)).
		UpdateSimple(
			d.q.OrderTab.RemainAmount.Value(remainAmount),
			d.q.OrderTab.Status.Value(status),
			// updated_at 由 gorm 按字段名约定自动填充，显式赋值会与自动填充
			// 重复（PG 报 "multiple assignments to same column updated_at"）
		)
	if err != nil {
		return err
	}
	// 更新 0 行说明订单还不存在（relay 落库与成交消费的竞态或数据异常），
	// 返回 NotFound 让调用方按可重试错误处理
	if info.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
