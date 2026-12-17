package dao_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"hybrid-ex/common/dao"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// newTestDAO 连接测试库（默认本地 PostgreSQL），返回清理函数删除测试数据
func newTestDAO(t *testing.T) (dao.OrderDAO, func()) {
	t.Helper()
	dsn := os.Getenv("DAO_TEST_DSN")
	if dsn == "" {
		dsn = "host=127.0.0.1 port=5432 user=postgres dbname=hybrid_ex sslmode=disable TimeZone=Asia/Shanghai"
	}
	db, err := dao.NewDB(dsn)
	if err != nil {
		t.Fatalf("connect db: %v", err)
	}
	cleanup := func() {
		if err := db.Exec("delete from orders where order_id like 'dao-test-%'").Error; err != nil {
			t.Logf("cleanup err: %v", err)
		}
	}
	return dao.NewOrderDAO(db), cleanup
}

func TestOrderDAOInsertAndFind(t *testing.T) {
	orderDAO, cleanup := newTestDAO(t)
	defer cleanup()
	ctx := context.Background()

	order := &dao.Order{
		OrderID:      "dao-test-1",
		Wallet:       "0xdao-test-wallet",
		Market:       "TOKENA-TOKENB",
		Side:         1, // 买
		Type:         1, // 限价
		Price:        decimal.RequireFromString("100.5"),
		Amount:       decimal.RequireFromString("2"),
		RemainAmount: decimal.RequireFromString("2"),
		Timestamp:    time.Now().UnixNano(),
		Sequence:     42,
		Status:       "PENDING",
		Shard:        "0",
		CreatedAt:    time.UnixMilli(time.Now().UnixMilli()),
		UpdatedAt:    time.Now(),
	}
	if err := orderDAO.Insert(ctx, order); err != nil {
		t.Fatalf("insert: %v", err)
	}
	// order_id 主键冲突时忽略（on conflict do nothing），重复插入不报错
	if err := orderDAO.Insert(ctx, order); err != nil {
		t.Fatalf("duplicate insert should be ignored: %v", err)
	}

	got, err := orderDAO.FindByOrderId(ctx, "dao-test-1")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if got.OrderID != "dao-test-1" || got.Wallet != order.Wallet ||
		!got.Price.Equal(order.Price) || !got.Amount.Equal(order.Amount) ||
		got.Sequence != 42 || got.Side != 1 || got.Status != "PENDING" {
		t.Fatalf("unexpected order: %+v", got)
	}

	// 未找到返回 gorm.ErrRecordNotFound
	_, err = orderDAO.FindByOrderId(ctx, "dao-test-missing")
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("missing order should return gorm.ErrRecordNotFound, got: %v", err)
	}
}
