package dao

import (
	"context"

	"hybrid-ex/common/dao/model"
	"hybrid-ex/common/dao/query"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Order 订单表记录（order_tab），字段说明见 service/trade-svr/sql/order.sql
type Order = model.OrderTab

// OrderDAO order_tab 表访问接口
type OrderDAO interface {
	// Insert 插入订单；order_id 主键冲突时忽略（relay at-least-once 重投的幂等保证）
	Insert(ctx context.Context, data *Order) error
	// FindByOrderId 按订单号查询，未找到返回 gorm.ErrRecordNotFound
	FindByOrderId(ctx context.Context, orderId string) (*Order, error)
}

type orderDAO struct {
	q *query.Query
}

var _ OrderDAO = (*orderDAO)(nil)

// NewOrderDAO 基于已建立的 gorm 连接构造 orders 表 DAO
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
