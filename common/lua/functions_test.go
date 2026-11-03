package lua

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	zeroredis "github.com/zeromicro/go-zero/core/stores/redis"
)

// newLocalRedis 连接本地默认 Redis（127.0.0.1:6379），不可用则跳过测试。
func newLocalRedis(t *testing.T) *zeroredis.Redis {
	t.Helper()

	rdb, err := zeroredis.NewRedis(zeroredis.RedisConf{
		Host: "127.0.0.1:6379",
		Type: zeroredis.NodeType,
	})
	if err != nil {
		t.Skipf("local redis unavailable: %v", err)
	}
	if _, err := rdb.DoCtx(context.Background(), "ping"); err != nil {
		t.Skipf("local redis unavailable: %v", err)
	}
	return rdb
}

func hgetString(t *testing.T, rdb *zeroredis.Redis, key, field string) string {
	t.Helper()
	v, err := rdb.DoCtx(context.Background(), "hget", key, field)
	if err != nil {
		t.Fatalf("hget %s %s: %v", key, field, err)
	}
	s, ok := v.(string)
	if !ok {
		t.Fatalf("hget %s %s: unexpected type %T (%v)", key, field, v, v)
	}
	return s
}

func TestDeposit(t *testing.T) {
	rdb := newLocalRedis(t)
	ctx := context.Background()

	if err := LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load function library: %v", err)
	}

	key := fmt.Sprintf("ex:bal:test:deposit:%d", time.Now().Unix())
	// t.Cleanup(func() { rdb.DelCtx(ctx, key) })

	// 首次充值会触发余额初始化
	if err := Deposit(ctx, rdb, key, "settled_available", decimal.NewFromFloat(10.5)); err != nil {
		t.Fatalf("deposit: %v", err)
	}
	// 二次充值验证累加
	if err := Deposit(ctx, rdb, key, "settled_available", decimal.NewFromFloat(0.25)); err != nil {
		t.Fatalf("deposit again: %v", err)
	}

	if got := hgetString(t, rdb, key, "settled_available"); got != "10.75" {
		t.Errorf("settled_available = %q, want %q", got, "10.75")
	}
	// 充值触发 init：初始 version=1，两次充值各 +1
	if got := hgetString(t, rdb, key, "version"); got != "3" {
		t.Errorf("version = %q, want %q", got, "3")
	}
	// init 会补齐全部字段，未动过的字段为 0
	for _, f := range []string{"settled_frozen", "pending_available", "pending_frozen", "pending_total"} {
		if got := hgetString(t, rdb, key, f); got != "0" {
			t.Errorf("%s = %q, want %q", f, got, "0")
		}
	}
	if got := hgetString(t, rdb, key, "updated_at"); got == "" {
		t.Error("updated_at is empty")
	}
}

func TestDebitAndSettle(t *testing.T) {
	rdb := newLocalRedis(t)
	ctx := context.Background()

	if err := LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load function library: %v", err)
	}

	key := fmt.Sprintf("ex:bal:test:debit_settle:%d", time.Now().UnixNano())
	// if _, err := rdb.DoCtx(ctx, "del", key); err != nil {
	// 	t.Fatalf("clean test key: %v", err)
	// }
	// t.Cleanup(func() { _, _ = rdb.DoCtx(ctx, "del", key) })

	// 准备余额：充值 10 后冻结 6（settled_available=4，settled_frozen=6），再充值 pending_available=2
	if err := Deposit(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(10)); err != nil {
		t.Fatalf("deposit settled: %v", err)
	}
	if err := TransferFieldBalanceZero(ctx, rdb, key, Transfer{
		FromField: FieldSettledAvailable,
		ToField:   FieldSettledFrozen,
		Amount:    decimal.NewFromFloat(6),
	}); err != nil {
		t.Fatalf("freeze: %v", err)
	}
	if err := Deposit(ctx, rdb, key, FieldPendingAvailable, decimal.NewFromFloat(2)); err != nil {
		t.Fatalf("deposit pending: %v", err)
	}

	// 实扣 frozen 4
	if err := Debit(ctx, rdb, key, FieldSettledFrozen, decimal.NewFromFloat(4)); err != nil {
		t.Fatalf("debit: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledFrozen); got != "2" {
		t.Errorf("settled_frozen = %q, want %q", got, "2")
	}

	// 超额实扣：返回 ErrInsufficientBalance，余额不变
	err := Debit(ctx, rdb, key, FieldSettledFrozen, decimal.NewFromFloat(100))
	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("debit over balance: err = %v, want ErrInsufficientBalance", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledFrozen); got != "2" {
		t.Errorf("settled_frozen after failed debit = %q, want %q", got, "2")
	}

	// 结算 2：pending_available → settled_available
	if err := Settle(ctx, rdb, key, decimal.NewFromFloat(2)); err != nil {
		t.Fatalf("settle: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldPendingAvailable); got != "0" {
		t.Errorf("pending_available = %q, want %q", got, "0")
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != "6" {
		t.Errorf("settled_available = %q, want %q", got, "6")
	}
}

func TestDepositDebitFieldGuard(t *testing.T) {
	rdb := newLocalRedis(t)
	ctx := context.Background()

	key := fmt.Sprintf("ex:bal:test:guard:%d", time.Now().UnixNano())
	t.Cleanup(func() { _, _ = rdb.DoCtx(ctx, "del", key) })

	// 充值只允许 available 字段
	if err := Deposit(ctx, rdb, key, FieldSettledFrozen, decimal.NewFromFloat(1)); err == nil {
		t.Error("deposit to frozen field should fail, got nil")
	}
	// 实扣只允许 frozen 字段
	if err := Debit(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(1)); err == nil {
		t.Error("debit from available field should fail, got nil")
	}
}

func TestFreezeUnfreeze(t *testing.T) {
	rdb := newLocalRedis(t)
	ctx := context.Background()

	if err := LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load function library: %v", err)
	}

	key := fmt.Sprintf("ex:bal:test:freeze:%d", time.Now().UnixNano())
	t.Cleanup(func() { _, _ = rdb.DoCtx(ctx, "del", key) })

	if err := Deposit(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(10)); err != nil {
		t.Fatalf("deposit: %v", err)
	}

	// 冻结 6：available → frozen
	if err := Freeze(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(6)); err != nil {
		t.Fatalf("freeze: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != "4" {
		t.Errorf("settled_available = %q, want %q", got, "4")
	}
	if got := hgetString(t, rdb, key, FieldSettledFrozen); got != "6" {
		t.Errorf("settled_frozen = %q, want %q", got, "6")
	}

	// 解冻 2：frozen → available
	if err := Unfreeze(ctx, rdb, key, FieldSettledFrozen, decimal.NewFromFloat(2)); err != nil {
		t.Fatalf("unfreeze: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledFrozen); got != "4" {
		t.Errorf("settled_frozen = %q, want %q", got, "4")
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != "6" {
		t.Errorf("settled_available = %q, want %q", got, "6")
	}

	// 超额冻结：返回 ErrInsufficientBalance，余额不变
	err := Freeze(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(100))
	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("freeze over balance: err = %v, want ErrInsufficientBalance", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != "6" {
		t.Errorf("settled_available after failed freeze = %q, want %q", got, "6")
	}

	// 字段校验：冻结只允许 available，解冻只允许 frozen
	if err := Freeze(ctx, rdb, key, FieldSettledFrozen, decimal.NewFromFloat(1)); err == nil {
		t.Error("freeze on frozen field should fail, got nil")
	}
	if err := Unfreeze(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(1)); err == nil {
		t.Error("unfreeze on available field should fail, got nil")
	}
}
