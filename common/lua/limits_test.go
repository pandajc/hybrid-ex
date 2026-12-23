package lua

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	zeroredis "github.com/zeromicro/go-zero/core/stores/redis"

	"hybrid-ex/common/consts"
)

// 限额三字段（挂单数 / user pending / global pending）单元测试：
// create_order 检查与拒绝语义、挂单集合与 pending 占用计数的全生命周期维护
//（create 累加登记、直接取消扣回、成交消耗扣减、FILLED/取消移除挂单成员）

// getString 普通 string key 读取（pending 占用计数为 string 存储）
func getString(t *testing.T, rdb *zeroredis.Redis, key string) string {
	t.Helper()
	v, err := rdb.DoCtx(context.Background(), "get", key)
	if err != nil {
		// key 不存在时 go-zero 返回 "redis: nil" 类错误，按空串处理
		if strings.Contains(err.Error(), "redis: nil") {
			return ""
		}
		t.Fatalf("get %s: %v", key, err)
	}
	if v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		t.Fatalf("get %s: unexpected type %T (%v)", key, v, v)
	}
	return s
}

func scardOf(t *testing.T, rdb *zeroredis.Redis, key string) int64 {
	t.Helper()
	v, err := rdb.DoCtx(context.Background(), "scard", key)
	if err != nil {
		t.Fatalf("scard %s: %v", key, err)
	}
	n, ok := v.(int64)
	if !ok {
		t.Fatalf("scard %s: unexpected type %T (%v)", key, v, v)
	}
	return n
}

// limitEnv 限额测试环境：一个用户的下单所需全部 key（限额值由用例自填）
type limitEnv struct {
	rdb               *zeroredis.Redis
	ctx               context.Context
	user              string
	balKey            string
	userPendingKey    string
	globalPendingKey  string
	userOpenOrdersKey string
	outboxPendingKey  string
}

func newLimitEnv(t *testing.T, rdb *zeroredis.Redis, tag string) *limitEnv {
	t.Helper()
	ctx := context.Background()
	e := &limitEnv{
		rdb:               rdb,
		ctx:               ctx,
		user:              fmt.Sprintf("%s%d", tag, time.Now().UnixNano()),
		balKey:            fmt.Sprintf(consts.RedisKeyBalance, fmt.Sprintf("%s%d", tag, time.Now().UnixNano()), "TOKENA"),
		userPendingKey:    "",
		globalPendingKey:  "ex:global:pending_cnt:limits-test",
		userOpenOrdersKey: "",
		outboxPendingKey:  fmt.Sprintf("ex:list:order_pending:limits-test:%d", time.Now().UnixNano()),
	}
	e.userPendingKey = fmt.Sprintf(consts.RedisKeyUserPending, e.user)
	e.userOpenOrdersKey = fmt.Sprintf(consts.RedisKeyUserOpenOrders, e.user)
	t.Cleanup(func() {
		_, _ = rdb.DoCtx(ctx, "del", e.balKey, e.userPendingKey, e.globalPendingKey,
			e.userOpenOrdersKey, e.outboxPendingKey)
	})
	return e
}

// createOne 下单一笔（amount 人读单位），返回 CreateOrder 错误
func (e *limitEnv) createOne(t *testing.T, orderId string, amount float64,
	maxOpen int64, userLimit, globalLimit decimal.Decimal) error {
	t.Helper()
	freezeKey := fmt.Sprintf(consts.RedisKeyOrderFreeze, e.user, orderId)
	nonceKey := fmt.Sprintf(consts.RedisKeyNonce, e.user, orderId)
	outboxKey := fmt.Sprintf(consts.RedisKeyOrder, e.user, orderId)
	e.rdb.DoCtx(e.ctx, "del", freezeKey, nonceKey, outboxKey)
	t.Cleanup(func() { _, _ = e.rdb.DoCtx(e.ctx, "del", freezeKey, nonceKey, outboxKey) })
	return CreateOrder(e.ctx, e.rdb, e.balKey, freezeKey, nonceKey, outboxKey, e.outboxPendingKey,
		e.userPendingKey, e.globalPendingKey, e.userOpenOrdersKey, CreateOrderParams{
			Wallet: "0xlimiter", Token: "TOKENA", Amount: decimal.NewFromFloat(amount),
			OrderID: orderId, FromSettled: true,
			OrderJSON: `{"id":"` + orderId + `"}`, ShardID: "0",
			NonceTTL:         time.Minute,
			UserPendingLimit: userLimit, GlobalPendingLimit: globalLimit,
			MaxOpenOrders: maxOpen,
		})
}

func TestCreateOrderLimitChecks(t *testing.T) {
	rdb := newLocalRedis(t)
	ctx := context.Background()
	if err := LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load function library: %v", err)
	}
	e := newLimitEnv(t, rdb, "lim")
	if err := Deposit(ctx, rdb, e.balKey, FieldSettledAvailable, decimal.NewFromFloat(1000), "d1", testIdemTTL); err != nil {
		t.Fatalf("deposit: %v", err)
	}

	// ---- 挂单数限额：max=2，第 3 单拒绝 ----
	mk := decimal.NewFromInt(0)
	if err := e.createOne(t, "lo1", 1, 2, mk, mk); err != nil {
		t.Fatalf("create 1: %v", err)
	}
	if err := e.createOne(t, "lo2", 1, 2, mk, mk); err != nil {
		t.Fatalf("create 2: %v", err)
	}
	err := e.createOne(t, "lo3", 1, 2, mk, mk)
	if !errors.Is(err, ErrExceedMaxOpenOrders) {
		t.Fatalf("want ErrExceedMaxOpenOrders, got %v", err)
	}
	if n := scardOf(t, rdb, e.userOpenOrdersKey); n != 2 {
		t.Fatalf("open orders = %v, want 2（拒绝不改集合）", n)
	}
	// 拒绝不占 nonce、不写冻结记录、计数不变
	if v := getString(t, rdb, fmt.Sprintf(consts.RedisKeyNonce, e.user, "lo3")); v != "" {
		t.Fatalf("rejected order should not set nonce, got %q", v)
	}
	if got := getString(t, rdb, e.userPendingKey); got != scaled("2") {
		t.Fatalf("user pending counter = %q, want 2", got)
	}

	// 取消一单腾出名额后可下
	if _, err := CancelOrder(ctx, rdb,
		fmt.Sprintf(consts.RedisKeyOrder, e.user, "lo1"),
		fmt.Sprintf(consts.RedisKeyOrderFreeze, e.user, "lo1"),
		e.balKey, e.outboxPendingKey,
		e.userPendingKey, e.globalPendingKey, e.userOpenOrdersKey,
		"lo1", e.user); err != nil {
		t.Fatalf("cancel lo1: %v", err)
	}
	if err := e.createOne(t, "lo3", 1, 2, mk, mk); err != nil {
		t.Fatalf("create 3 after cancel: %v", err)
	}

	// ---- user pending 限额：limit=10，当前计数 2：+7=9 放行，+1.5 超限拒绝，
	// 边界内 +1 恰好到 10 放行，再 +0.5 拒绝 ----
	ul := decimal.NewFromFloat(10)
	if err = e.createOne(t, "lu1", 7, 0, ul, mk); err != nil {
		t.Fatalf("create within user limit: %v", err)
	}
	if got := getString(t, rdb, e.userPendingKey); got != scaled("9") {
		t.Fatalf("user pending counter = %q, want 9", got)
	}
	err = e.createOne(t, "lu2", 1.5, 0, ul, mk)
	if !errors.Is(err, ErrExceedUserPendingLimit) {
		t.Fatalf("want ErrExceedUserPendingLimit, got %v", err)
	}
	if err := e.createOne(t, "lu3", 1, 0, ul, mk); err != nil {
		t.Fatalf("create at boundary: %v", err)
	}
	err = e.createOne(t, "lu4", 0.5, 0, ul, mk)
	if !errors.Is(err, ErrExceedUserPendingLimit) {
		t.Fatalf("want ErrExceedUserPendingLimit at boundary, got %v", err)
	}

	// ---- global pending 限额：计数已到 10，limit=10.5 时 +1=11 超限拒绝；
	// 放宽到 11 后恰好边界放行 ----
	gl := decimal.NewFromFloat(10.5)
	err = e.createOne(t, "lg1", 1, 0, mk, gl)
	if !errors.Is(err, ErrExceedGlobalPendingLimit) {
		t.Fatalf("want ErrExceedGlobalPendingLimit, got %v", err)
	}
	if err := e.createOne(t, "lg1", 1, 0, mk, decimal.NewFromFloat(11)); err != nil {
		t.Fatalf("create within global limit: %v", err)
	}
}

// TestLimitMaintenanceLifecycle 占用计数与挂单集合的生命周期维护（限额关闭时也维护）：
// create 登记/累加 → 直接取消扣回/移除 → 成交按消耗扣减 → FILLED 移除成员 →
// 撮合取消确认（FinalizeCancel）扣回/移除
func TestLimitMaintenanceLifecycle(t *testing.T) {
	rdb := newLocalRedis(t)
	ctx := context.Background()
	if err := LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load function library: %v", err)
	}
	e := newLimitEnv(t, rdb, "lif")
	if err := Deposit(ctx, rdb, e.balKey, FieldSettledAvailable, decimal.NewFromFloat(100), "d1", testIdemTTL); err != nil {
		t.Fatalf("deposit: %v", err)
	}
	mk := decimal.NewFromInt(0)
	orderKey := func(id string) string { return fmt.Sprintf(consts.RedisKeyOrder, e.user, id) }
	freezeKey := func(id string) string { return fmt.Sprintf(consts.RedisKeyOrderFreeze, e.user, id) }
	boughtKey := fmt.Sprintf(consts.RedisKeyBalance, e.user, "TOKENC")

	// 1. create：登记 + 累加
	if err := e.createOne(t, "lm1", 4, 0, mk, mk); err != nil {
		t.Fatalf("create lm1: %v", err)
	}
	if n := scardOf(t, rdb, e.userOpenOrdersKey); n != 1 {
		t.Fatalf("open orders = %v, want 1", n)
	}
	if got := getString(t, rdb, e.userPendingKey); got != scaled("4") {
		t.Fatalf("user counter = %q, want 4", got)
	}
	if got := getString(t, rdb, e.globalPendingKey); got != scaled("4") {
		t.Fatalf("global counter = %q, want 4", got)
	}

	// 2. PENDING 直接取消：扣回 + 移除
	if r, err := CancelOrder(ctx, rdb, orderKey("lm1"), freezeKey("lm1"), e.balKey,
		e.outboxPendingKey, e.userPendingKey, e.globalPendingKey, e.userOpenOrdersKey,
		"lm1", e.user); err != nil || r != "canceled" {
		t.Fatalf("cancel lm1 = %v, %v, want canceled", r, err)
	}
	if n := scardOf(t, rdb, e.userOpenOrdersKey); n != 0 {
		t.Fatalf("open orders after cancel = %v, want 0", n)
	}
	if got := getString(t, rdb, e.userPendingKey); got != scaled("0") {
		t.Fatalf("user counter after cancel = %q, want 0", got)
	}

	// 3. 成交消耗：create 后清算一半 → 计数减半；FILLED 移除成员
	if err := e.createOne(t, "lm2", 6, 0, mk, mk); err != nil {
		t.Fatalf("create lm2: %v", err)
	}
	if _, err := rdb.DoCtx(ctx, "hset", freezeKey("lm2"), "token", "TOKENA"); err != nil {
		t.Fatalf("set freeze token: %v", err)
	}
	if err := ClearTrade(ctx, rdb, e.balKey, boughtKey, freezeKey("lm2"),
		e.userPendingKey, e.globalPendingKey,
		decimal.NewFromFloat(2), decimal.NewFromFloat(1), "t1", testIdemTTL); err != nil {
		t.Fatalf("clear trade: %v", err)
	}
	if got := getString(t, rdb, e.userPendingKey); got != scaled("4") {
		t.Fatalf("user counter after clear = %q, want 4", got)
	}
	if err := MarkOrderTraded(ctx, rdb, orderKey("lm2"), e.userOpenOrdersKey, "lm2",
		consts.OrderStatusPartialFilled); err != nil {
		t.Fatalf("mark partial: %v", err)
	}
	// PARTIAL_FILLED 仍占用名额
	if n := scardOf(t, rdb, e.userOpenOrdersKey); n != 1 {
		t.Fatalf("open orders after partial = %v, want 1", n)
	}
	if err := MarkOrderTraded(ctx, rdb, orderKey("lm2"), e.userOpenOrdersKey, "lm2",
		consts.OrderStatusFilled); err != nil {
		t.Fatalf("mark filled: %v", err)
	}
	if n := scardOf(t, rdb, e.userOpenOrdersKey); n != 0 {
		t.Fatalf("open orders after filled = %v, want 0", n)
	}
	// 剩余 4 全部消耗 → 计数归 0（幂等重放不再扣）
	if err := ClearTrade(ctx, rdb, e.balKey, boughtKey, freezeKey("lm2"),
		e.userPendingKey, e.globalPendingKey,
		decimal.NewFromFloat(4), decimal.NewFromFloat(2), "t2", testIdemTTL); err != nil {
		t.Fatalf("clear trade rest: %v", err)
	}
	if got := getString(t, rdb, e.userPendingKey); got != scaled("0") {
		t.Fatalf("user counter after full clear = %q, want 0", got)
	}

	// 4. 撮合取消确认（FinalizeCancel）：扣回 + 移除
	if err := e.createOne(t, "lm3", 3, 0, mk, mk); err != nil {
		t.Fatalf("create lm3: %v", err)
	}
	if _, err := rdb.DoCtx(ctx, "hset", freezeKey("lm3"), "token", "TOKENA"); err != nil {
		t.Fatalf("set freeze token: %v", err)
	}
	if r, err := FinalizeCancel(ctx, rdb, e.balKey, freezeKey("lm3"), orderKey("lm3"),
		e.userPendingKey, e.globalPendingKey, e.userOpenOrdersKey, "lm3"); err != nil || r != "canceled" {
		t.Fatalf("finalize lm3 = %v, %v, want canceled", r, err)
	}
	if n := scardOf(t, rdb, e.userOpenOrdersKey); n != 0 {
		t.Fatalf("open orders after finalize = %v, want 0", n)
	}
	if got := getString(t, rdb, e.globalPendingKey); got != scaled("0") {
		t.Fatalf("global counter after finalize = %q, want 0", got)
	}
}
