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

// TestOrderDAOFindUpdatedSince 增量扫描查询：since 过滤、(updated_at, order_id)
// 位组游标翻页、同 updated_at 毫秒内 order_id 边界
func TestOrderDAOFindUpdatedSince(t *testing.T) {
	dsn := os.Getenv("DAO_TEST_DSN")
	if dsn == "" {
		dsn = "host=127.0.0.1 port=5432 user=postgres dbname=hybrid_ex sslmode=disable TimeZone=Asia/Shanghai"
	}
	db, err := dao.NewDB(dsn)
	if err != nil {
		t.Fatalf("connect db: %v", err)
	}
	ctx := context.Background()
	cleanup := func() {
		_ = db.Exec("delete from order_tab where order_id like 'dao-reconcile-%'").Error
	}
	cleanup()
	defer cleanup()

	base := time.Now().Add(-3 * time.Hour).Truncate(time.Millisecond)
	mk := func(id string, updated time.Time) *dao.Order {
		return &dao.Order{
			OrderID:      id,
			Wallet:       "0xdao-reconcile-wallet",
			Market:       "TOKENA-TOKENB",
			Side:         1,
			Type:         1,
			Price:        decimal.RequireFromString("1"),
			Amount:       decimal.RequireFromString("1"),
			RemainAmount: decimal.RequireFromString("1"),
			Timestamp:    base.UnixNano(),
			Sequence:     0,
			Status:       "PENDING",
			Shard:        "0",
			CreatedAt:    base,
			UpdatedAt:    updated,
		}
	}
	ids := []string{"dao-reconcile-a", "dao-reconcile-b", "dao-reconcile-c"}
	rows := []*dao.Order{
		mk(ids[0], base),
		mk(ids[1], base.Add(2*time.Hour)),
		mk(ids[2], base.Add(2*time.Hour)), // 同毫秒批量，验证 order_id 边界
	}
	for _, o := range rows {
		if err := dao.NewOrderDAO(db).Insert(ctx, o); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	orderDAO := dao.NewOrderDAO(db)

	// since 早于全部 → 按时间升序返回 3 条
	got, err := orderDAO.FindUpdatedSince(ctx, base.Add(-time.Minute), base.Add(-time.Hour), "", 10)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(got) != 3 || got[0].OrderID != ids[0] || got[2].OrderID != ids[2] {
		t.Fatalf("got = %v, want 3 rows ascending", orderIDsOf(got))
	}

	// since 晚于前两条 → 只剩最后一批（同毫秒两条都要返回）
	got, err = orderDAO.FindUpdatedSince(ctx, base.Add(time.Hour), base.Add(-time.Hour), "", 10)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got = %v, want 2 rows in same-ms batch", orderIDsOf(got))
	}

	// 游标翻页：limit 2 → 第一批 2 条；从最后一条游标续读 → 恰好剩 1 条
	got, err = orderDAO.FindUpdatedSince(ctx, base.Add(-time.Minute), base.Add(-time.Hour), "", 2)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got = %v, want 2 rows (batch limit)", orderIDsOf(got))
	}
	last := got[len(got)-1]
	got2, err := orderDAO.FindUpdatedSince(ctx, base.Add(-time.Minute), last.UpdatedAt, last.OrderID, 2)
	if err != nil {
		t.Fatalf("find next page: %v", err)
	}
	if len(got2) != 1 || got2[0].OrderID == last.OrderID {
		t.Fatalf("next page = %v, want exactly 1 row after cursor", orderIDsOf(got2))
	}
}

func orderIDsOf(rows []*dao.Order) []string {
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.OrderID
	}
	return ids
}
