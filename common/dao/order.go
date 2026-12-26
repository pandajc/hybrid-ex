package dao

import (
	"context"
	"strings"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao/model"
	"hybrid-ex/common/dao/query"

	"github.com/shopspring/decimal"
	"gorm.io/gen/field"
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
	// UpdateStatus 订单状态置为给定值（幂等，撮合取消确认回写 CANCELED 等），
	// 0 行更新说明订单尚未落库，返回 gorm.ErrRecordNotFound
	UpdateStatus(ctx context.Context, orderId string, status string) error
	// FindOpenOrdersByWallet 指定钱包查询全部未终态订单：初始（PENDING）+ 未完全
	// 成交（PARTIAL_FILLED），按创建时间升序返回；无挂单返回空切片
	FindOpenOrdersByWallet(ctx context.Context, wallet string) ([]*Order, error)
	// FindUpdatedSince 增量扫描：updated_at >= since 且 (updated_at, order_id) 位组
	// 比较大于游标的订单，按 (updated_at, order_id) 升序取 limit 条（对账扫描用，
	// 游标取上一批最后一条即可顺序翻页；order_id 兜底同一毫秒批量的边界）
	FindUpdatedSince(ctx context.Context, since time.Time,
		cursor time.Time, cursorOrderID string, limit int) ([]*Order, error)
	// FindRecentByWallet 指定钱包查询最近订单（created_at 降序，走
	// idx_order_tab_wallet），供 dashboard「我的订单」展示；market 为空则不过滤
	FindRecentByWallet(ctx context.Context, wallet, market string, limit int) ([]*Order, error)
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
	// status 用条件更新防覆盖：CANCELED 是终态，取消竞态窗口下的成交回写不改写
	// 取消状态（remain_amount 照常回写——成交是既成事实）；updated_at 由 gorm
	// 按字段名约定自动填充，显式赋值会与自动填充重复
	info, err := d.q.OrderTab.WithContext(ctx).
		Where(
			d.q.OrderTab.OrderID.Eq(orderId),
			d.q.OrderTab.Status.Neq(consts.OrderStatusCanceled),
		).
		UpdateSimple(
			d.q.OrderTab.RemainAmount.Value(remainAmount),
			d.q.OrderTab.Status.Value(status),
		)
	if err != nil {
		return err
	}
	// status 条件未命中（订单已 CANCELED）：remain 仍需回写（成交是事实）
	if info.RowsAffected == 0 {
		return d.updateRemainOnly(ctx, orderId, remainAmount)
	}
	return nil
}

// updateRemainOnly 仅回写剩余数量（订单已 CANCELED 时的成交回写路径）
func (d *orderDAO) updateRemainOnly(ctx context.Context, orderId string, remainAmount decimal.Decimal) error {
	info, err := d.q.OrderTab.WithContext(ctx).
		Where(d.q.OrderTab.OrderID.Eq(orderId)).
		UpdateSimple(d.q.OrderTab.RemainAmount.Value(remainAmount))
	if err != nil {
		return err
	}
	if info.RowsAffected == 0 {
		// 更新 0 行说明订单还不存在（relay 落库与成交消费的竞态或数据异常），
		// 返回 NotFound 让调用方按可重试错误处理
		return gorm.ErrRecordNotFound
	}
	return nil
}

// UpdateStatus 订单状态置为给定值（updated_at 由 gorm 自动填充）
func (d *orderDAO) UpdateStatus(ctx context.Context, orderId string, status string) error {
	info, err := d.q.OrderTab.WithContext(ctx).
		Where(d.q.OrderTab.OrderID.Eq(orderId)).
		UpdateSimple(d.q.OrderTab.Status.Value(status))
	if err != nil {
		return err
	}
	if info.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// FindOpenOrdersByWallet 指定钱包查询未终态订单：初始（PENDING）+ 未完全成交
// （PARTIAL_FILLED），按创建时间升序；无挂单返回空切片。
// wallet 用 lower() 匹配：链上事件的钱包地址是全小写 hex，DB 里 wallet 可能带大小写
// （下单 metadata 原样入库），大小写不敏感才不漏单
func (d *orderDAO) FindOpenOrdersByWallet(ctx context.Context, wallet string) ([]*Order, error) {
	lowerWallet := field.NewString("", "wallet").Lower()
	return d.q.OrderTab.WithContext(ctx).
		Where(
			lowerWallet.Eq(strings.ToLower(wallet)),
			d.q.OrderTab.Status.In(consts.OrderStatusPending, consts.OrderStatusPartialFilled),
		).
		Order(d.q.OrderTab.CreatedAt).
		Find()
}

// FindUpdatedSince 增量扫描：updated_at >= since 且 (updated_at, order_id) 位组
// 比较大于游标的订单，按 (updated_at, order_id) 升序取 limit 条。对账扫描用，
// 游标传上一批最后一条即可顺序翻页，order_id 兜底同一毫秒批量的边界。
func (d *orderDAO) FindUpdatedSince(ctx context.Context, since time.Time,
	cursor time.Time, cursorOrderID string, limit int) ([]*Order, error) {
	// 位组比较走原生 SQL（gen 无 Or 组合条件的表达式 API），表名由 UnderlyingDB 携带
	var rows []*Order
	err := d.q.OrderTab.WithContext(ctx).UnderlyingDB().
		Where("updated_at >= ?", since).
		Where("(updated_at, order_id) > (?, ?)", cursor, cursorOrderID).
		Order("updated_at asc, order_id asc").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// FindRecentByWallet 指定钱包查询最近订单（created_at 降序）。wallet 入库时
// 统一小写（下单 metadata 原样入库），大小写不敏感才不漏单
func (d *orderDAO) FindRecentByWallet(ctx context.Context, wallet, market string, limit int) ([]*Order, error) {
	lowerWallet := field.NewString("", "wallet").Lower()
	stmt := d.q.OrderTab.WithContext(ctx).
		Where(lowerWallet.Eq(strings.ToLower(wallet)))
	if market != "" {
		stmt = stmt.Where(d.q.OrderTab.Market.Eq(market))
	}
	return stmt.Order(d.q.OrderTab.CreatedAt.Desc()).Limit(limit).Find()
}
