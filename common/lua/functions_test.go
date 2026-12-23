package lua

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	zeroredis "github.com/zeromicro/go-zero/core/stores/redis"

	"hybrid-ex/common/consts"
)

// testIdemTTL 测试用幂等键过期时间
const testIdemTTL = 10 * time.Minute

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

// scaled 人读十进制字符串 → scale 10^8 整数字符串（与 Lua 侧记账格式一致，
// 断言期望值写人读单位保持可读）
func scaled(s string) string {
	d, err := decimal.NewFromString(s)
	if err != nil {
		panic("bad scaled literal " + s + ": " + err.Error())
	}
	return d.Shift(BalanceScale).Truncate(0).String()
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

	key := fmt.Sprintf("ex:bal:test:deposit:%d", time.Now().UnixNano())
	t.Cleanup(func() { _, _ = rdb.DoCtx(ctx, "del", key) })

	// 首次充值触发 init，幂等键 d1
	if err := Deposit(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(10.5), "d1", testIdemTTL); err != nil {
		t.Fatalf("deposit: %v", err)
	}
	// 幂等重放：同一幂等键 d1 重复充值，余额和 version 都不应变化
	if err := Deposit(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(10.5), "d1", testIdemTTL); err != nil {
		t.Fatalf("deposit replay: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != scaled("10.5") {
		t.Errorf("settled_available = %q, want %q", got, "10.5")
	}

	// 不同幂等键 d2 正常累加
	if err := Deposit(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(0.25), "d2", testIdemTTL); err != nil {
		t.Fatalf("deposit again: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != scaled("10.75") {
		t.Errorf("settled_available = %q, want %q", got, "10.75")
	}

	// init 会补齐全部字段，未动过的字段为 0
	for _, f := range []string{FieldSettledFrozen, FieldPendingAvailable, FieldPendingFrozen, FieldPendingTotal} {
		if got := hgetString(t, rdb, key, f); got != scaled("0") {
			t.Errorf("%s = %q, want %q", f, got, "0")
		}
	}
	// version：init=1，有效充值 2 次（重放不计），重放不产生新的变更
	if got := hgetString(t, rdb, key, "version"); got != "3" {
		t.Errorf("version = %q, want %q", got, "3")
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
	t.Cleanup(func() { _, _ = rdb.DoCtx(ctx, "del", key) })

	// 准备：充值10→冻结6（avail=4, frozen=6）→充值pending 2
	if err := Deposit(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(10), "d1", testIdemTTL); err != nil {
		t.Fatalf("deposit: %v", err)
	}
	if err := Freeze(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(6), "f1", testIdemTTL); err != nil {
		t.Fatalf("freeze: %v", err)
	}
	if err := Deposit(ctx, rdb, key, FieldPendingAvailable, decimal.NewFromFloat(2), "d2", testIdemTTL); err != nil {
		t.Fatalf("deposit pending: %v", err)
	}

	// 实扣 frozen 4
	if err := Debit(ctx, rdb, key, FieldSettledFrozen, decimal.NewFromFloat(4), "b1", testIdemTTL); err != nil {
		t.Fatalf("debit: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledFrozen); got != scaled("2") {
		t.Errorf("frozen = %q, want 2", got)
	}

	// 超额实扣失败，余额不变
	err := Debit(ctx, rdb, key, FieldSettledFrozen, decimal.NewFromFloat(100), "b2", testIdemTTL)
	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("want ErrInsufficientBalance, got %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledFrozen); got != scaled("2") {
		t.Errorf("frozen after failed debit = %q, want 2", got)
	}

	// 失败不占用幂等键：同键 b2 改小额重试成功
	if err := Debit(ctx, rdb, key, FieldSettledFrozen, decimal.NewFromFloat(1), "b2", testIdemTTL); err != nil {
		t.Fatalf("debit retry same idem: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledFrozen); got != scaled("1") {
		t.Errorf("frozen = %q, want 1", got)
	}

	// 结算 2：pending → settled
	if err := Settle(ctx, rdb, key, decimal.NewFromFloat(2), "s1", testIdemTTL); err != nil {
		t.Fatalf("settle: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldPendingAvailable); got != scaled("0") {
		t.Errorf("pending = %q, want 0", got)
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != scaled("6") {
		t.Errorf("settled = %q, want 6", got)
	}

	// 幂等重放：同一幂等键重复结算，余额不变
	if err := Settle(ctx, rdb, key, decimal.NewFromFloat(2), "s1", testIdemTTL); err != nil {
		t.Fatalf("settle replay: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != scaled("6") {
		t.Errorf("settled after replay = %q, want 6", got)
	}
}

func TestDepositDebitFieldGuard(t *testing.T) {
	rdb := newLocalRedis(t)
	ctx := context.Background()

	key := fmt.Sprintf("ex:bal:test:guard:%d", time.Now().UnixNano())
	t.Cleanup(func() { _, _ = rdb.DoCtx(ctx, "del", key) })

	// 充值只允许 available 字段
	if err := Deposit(ctx, rdb, key, FieldSettledFrozen, decimal.NewFromFloat(1), "g1", testIdemTTL); err == nil {
		t.Error("deposit to frozen field should fail, got nil")
	}
	// 实扣只允许 frozen 字段
	if err := Debit(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(1), "g2", testIdemTTL); err == nil {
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

	if err := Deposit(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(10), "d1", testIdemTTL); err != nil {
		t.Fatalf("deposit: %v", err)
	}

	// 冻结 6：available → frozen
	if err := Freeze(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(6), "f1", testIdemTTL); err != nil {
		t.Fatalf("freeze: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != scaled("4") {
		t.Errorf("available = %q, want 4", got)
	}
	if got := hgetString(t, rdb, key, FieldSettledFrozen); got != scaled("6") {
		t.Errorf("frozen = %q, want 6", got)
	}

	// 解冻 2：frozen → available
	if err := Unfreeze(ctx, rdb, key, FieldSettledFrozen, decimal.NewFromFloat(2), "u1", testIdemTTL); err != nil {
		t.Fatalf("unfreeze: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledFrozen); got != scaled("4") {
		t.Errorf("frozen = %q, want 4", got)
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != scaled("6") {
		t.Errorf("available = %q, want 6", got)
	}

	// 超额冻结失败，余额不变
	err := Freeze(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(100), "f2", testIdemTTL)
	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("want ErrInsufficientBalance, got %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != scaled("6") {
		t.Errorf("available after failed freeze = %q, want 6", got)
	}

	// 方向校验：冻结只允许 available，解冻只允许 frozen
	if err := Freeze(ctx, rdb, key, FieldSettledFrozen, decimal.NewFromFloat(1), "f3", testIdemTTL); err == nil {
		t.Error("freeze on frozen field should fail, got nil")
	}
	if err := Unfreeze(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromFloat(1), "u2", testIdemTTL); err == nil {
		t.Error("unfreeze on available field should fail, got nil")
	}
}

func TestClearTrade(t *testing.T) {
	rdb := newLocalRedis(t)
	ctx := context.Background()

	if err := LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load function library: %v", err)
	}

	ts := time.Now().UnixNano()
	user := fmt.Sprintf("ct%d", ts)
	// 生产同款 key 格式：同一用户的 hash tag 一致，Cluster 下多 key 同 slot
	soldKey := fmt.Sprintf(consts.RedisKeyBalance, user, "TOKENA")
	boughtKey := fmt.Sprintf(consts.RedisKeyBalance, user, "TOKENC")
	freezeKey := fmt.Sprintf(consts.RedisKeyOrder, user, "order1")
	userPendingKey := fmt.Sprintf(consts.RedisKeyUserPending, user)
	globalPendingKey := consts.RedisKeyGlobalPending
	t.Cleanup(func() {
		_, _ = rdb.DoCtx(ctx, "del", soldKey, boughtKey, freezeKey, userPendingKey, globalPendingKey)
	})
	// 模拟 create_order 已把冻结总额 9 计入占用计数（6+3）
	for _, k := range []string{userPendingKey, globalPendingKey} {
		if _, err := rdb.DoCtx(ctx, "set", k, scaled("9")); err != nil {
			t.Fatalf("init pending counter: %v", err)
		}
	}

	// 卖出侧：settled_frozen=6（settled_available=4）、pending_frozen=3
	if err := Deposit(ctx, rdb, soldKey, FieldSettledAvailable, decimal.NewFromFloat(10), "d1", testIdemTTL); err != nil {
		t.Fatalf("deposit settled: %v", err)
	}
	if err := Freeze(ctx, rdb, soldKey, FieldSettledAvailable, decimal.NewFromFloat(6), "f1", testIdemTTL); err != nil {
		t.Fatalf("freeze settled: %v", err)
	}
	if err := Deposit(ctx, rdb, soldKey, FieldPendingAvailable, decimal.NewFromFloat(3), "d2", testIdemTTL); err != nil {
		t.Fatalf("deposit pending: %v", err)
	}
	if err := Freeze(ctx, rdb, soldKey, FieldPendingAvailable, decimal.NewFromFloat(3), "f2", testIdemTTL); err != nil {
		t.Fatalf("freeze pending: %v", err)
	}
	// 模拟 create_order 的订单冻结记录
	if _, err := rdb.DoCtx(ctx, "hset", freezeKey, "settled_amount", scaled("6"), "pending_amount", scaled("3")); err != nil {
		t.Fatalf("init freeze record: %v", err)
	}

	// 清算#1：卖4（全部从settled_frozen扣），买净额2.5
	if err := ClearTrade(ctx, rdb, soldKey, boughtKey, freezeKey,
		userPendingKey, globalPendingKey,
		decimal.NewFromFloat(4), decimal.NewFromFloat(2.5), "t1", testIdemTTL); err != nil {
		t.Fatalf("clear trade 1: %v", err)
	}
	if got := hgetString(t, rdb, soldKey, FieldSettledFrozen); got != scaled("2") {
		t.Errorf("settled_frozen = %q, want 2", got)
	}
	if got := hgetString(t, rdb, freezeKey, "settled_amount"); got != scaled("2") {
		t.Errorf("freeze settled_amount = %q, want 2", got)
	}
	if got := hgetString(t, rdb, boughtKey, FieldPendingAvailable); got != scaled("2.5") {
		t.Errorf("bought pending_available = %q, want 2.5", got)
	}

	// 清算#2：卖4 → settled_frozen 只有2，剩下2从pending_frozen扣
	if err := ClearTrade(ctx, rdb, soldKey, boughtKey, freezeKey,
		userPendingKey, globalPendingKey,
		decimal.NewFromFloat(4), decimal.NewFromFloat(1.5), "t2", testIdemTTL); err != nil {
		t.Fatalf("clear trade 2: %v", err)
	}
	if got := hgetString(t, rdb, soldKey, FieldSettledFrozen); got != scaled("0") {
		t.Errorf("settled_frozen = %q, want 0", got)
	}
	if got := hgetString(t, rdb, soldKey, FieldPendingFrozen); got != scaled("1") {
		t.Errorf("pending_frozen = %q, want 1", got)
	}
	if got := hgetString(t, rdb, freezeKey, "pending_amount"); got != scaled("1") {
		t.Errorf("freeze pending_amount = %q, want 1", got)
	}
	if got := hgetString(t, rdb, boughtKey, FieldPendingAvailable); got != scaled("4") {
		t.Errorf("bought pending_available = %q, want 4", got)
	}

	// 幂等重放：同一 tradeKey 重复清算，余额不变
	if err := ClearTrade(ctx, rdb, soldKey, boughtKey, freezeKey,
		userPendingKey, globalPendingKey,
		decimal.NewFromFloat(4), decimal.NewFromFloat(1.5), "t2", testIdemTTL); err != nil {
		t.Fatalf("clear trade replay: %v", err)
	}
	if got := hgetString(t, rdb, boughtKey, FieldPendingAvailable); got != scaled("4") {
		t.Errorf("bought pending_available after replay = %q, want 4", got)
	}

	// 超额清算失败，余额不变；同 tradeKey 改小金额重试成功
	err := ClearTrade(ctx, rdb, soldKey, boughtKey, freezeKey,
		userPendingKey, globalPendingKey,
		decimal.NewFromFloat(100), decimal.NewFromFloat(1), "t3", testIdemTTL)
	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("want ErrInsufficientBalance, got %v", err)
	}
	if err := ClearTrade(ctx, rdb, soldKey, boughtKey, freezeKey,
		userPendingKey, globalPendingKey,
		decimal.NewFromFloat(1), decimal.NewFromFloat(0.5), "t3", testIdemTTL); err != nil {
		t.Fatalf("clear trade retry same idem: %v", err)
	}
	if got := hgetString(t, rdb, boughtKey, FieldPendingAvailable); got != scaled("4.5") {
		t.Errorf("bought pending_available = %q, want 4.5", got)
	}
	// pending 占用计数：create 计 9，清算 #1/#2 各扣 4、#3 扣 1 → 0
	if got := getString(t, rdb, userPendingKey); got != scaled("0") {
		t.Errorf("user pending counter = %q, want 0", got)
	}
	if got := getString(t, rdb, globalPendingKey); got != scaled("0") {
		t.Errorf("global pending counter = %q, want 0", got)
	}
}

func TestCreditFee(t *testing.T) {
	rdb := newLocalRedis(t)
	ctx := context.Background()

	if err := LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load function library: %v", err)
	}

	key := fmt.Sprintf("ex:bal:test:fee:%d", time.Now().UnixNano())
	t.Cleanup(func() { _, _ = rdb.DoCtx(ctx, "del", key) })

	if err := CreditFee(ctx, rdb, key, decimal.NewFromFloat(0.25), "t1", testIdemTTL); err != nil {
		t.Fatalf("credit fee: %v", err)
	}
	// 幂等重放：同一 tradeKey 手续费只入账一次
	if err := CreditFee(ctx, rdb, key, decimal.NewFromFloat(0.25), "t1", testIdemTTL); err != nil {
		t.Fatalf("credit fee replay: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldBalance); got != scaled("0.25") {
		t.Errorf("balance = %q, want 0.25", got)
	}
	// 首次入账自动建 key：version=1，重放不递增
	if got := hgetString(t, rdb, key, "version"); got != "1" {
		t.Errorf("version = %q, want 1", got)
	}

	// 不同 tradeKey 正常累加
	if err := CreditFee(ctx, rdb, key, decimal.NewFromFloat(0.25), "t2", testIdemTTL); err != nil {
		t.Fatalf("credit fee 2: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldBalance); got != scaled("0.5") {
		t.Errorf("balance = %q, want 0.5", got)
	}
	if got := hgetString(t, rdb, key, "version"); got != "2" {
		t.Errorf("version = %q, want 2", got)
	}
}

func TestCreateOrder(t *testing.T) {
	rdb := newLocalRedis(t)
	ctx := context.Background()

	if err := LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load function library: %v", err)
	}

	user := fmt.Sprintf("co%d", time.Now().UnixNano())
	balKey := fmt.Sprintf(consts.RedisKeyBalance, user, "TOKENA")
	freezeKey := fmt.Sprintf("ex:order:{%s}:ord1:freeze", user)
	nonceKey := fmt.Sprintf("ex:order:{%s}:ord1:nonce", user)
	outboxKey := fmt.Sprintf(consts.RedisKeyOrder, user, "ord1")
	outboxPendingKey := fmt.Sprintf("ex:list:order_pending:test:%d", time.Now().UnixNano())
	userPendingKey := fmt.Sprintf("ex:bal:{%s}:pending_cnt", user)
	globalPendingKey := "ex:global:pending_cnt:test"
	userOpenOrdersKey := fmt.Sprintf("ex:bal:{%s}:open_orders", user)
	t.Cleanup(func() {
		_, _ = rdb.DoCtx(ctx, "del", balKey, freezeKey, nonceKey, outboxKey, userPendingKey, userOpenOrdersKey, outboxPendingKey)
	})

	// 充值 settled_available=10，下单冻结 4
	if err := Deposit(ctx, rdb, balKey, FieldSettledAvailable, decimal.NewFromFloat(10), "d1", testIdemTTL); err != nil {
		t.Fatalf("deposit: %v", err)
	}

	err := CreateOrder(ctx, rdb, balKey, freezeKey, nonceKey, outboxKey, outboxPendingKey,
		userPendingKey, globalPendingKey, userOpenOrdersKey, CreateOrderParams{
			Wallet: "0xabc", Token: "TOKENA", Amount: decimal.NewFromFloat(4),
			OrderID: "ord1", FromSettled: true,
			OrderJSON: `{"id":"ord1","price":"100","qty":"4"}`, ShardID: "0",
			NonceTTL: time.Minute,
		})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}

	// 冻结结果
	if got := hgetString(t, rdb, balKey, FieldSettledAvailable); got != scaled("6") {
		t.Errorf("settled_available = %q, want 6", got)
	}
	if got := hgetString(t, rdb, balKey, FieldSettledFrozen); got != scaled("4") {
		t.Errorf("settled_frozen = %q, want 4", got)
	}
	// 订单冻结记录
	if got := hgetString(t, rdb, freezeKey, "settled_amount"); got != scaled("4") {
		t.Errorf("freeze settled_amount = %q, want 4", got)
	}
	if got := hgetString(t, rdb, freezeKey, "pending_amount"); got != scaled("0") {
		t.Errorf("freeze pending_amount = %q, want 0", got)
	}
	// 订单记录状态
	if got := hgetString(t, rdb, outboxKey, "status"); got != "PENDING" {
		t.Errorf("outbox status = %q, want PENDING", got)
	}
	// list 投递：队首元素含 id 和 wallet
	v, verr := rdb.DoCtx(ctx, "lrange", outboxPendingKey, 0, 0)
	if verr != nil {
		t.Fatalf("lrange: %v", verr)
	}
	items, ok := v.([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("list items = %v (%T), want 1 element", v, v)
	}
	raw, _ := items[0].(string)
	var elem struct {
		ID     string `json:"id"`
		Wallet string `json:"wallet"`
	}
	if err := json.Unmarshal([]byte(raw), &elem); err != nil {
		t.Fatalf("unmarshal list element %q: %v", raw, err)
	}
	if elem.ID != "ord1" || elem.Wallet != "0xabc" {
		t.Errorf("list element = %+v, want id=ord1 wallet=0xabc", elem)
	}

	// 防重放：同一订单（同一 nonce key）重复提交返回成功但不重复冻结
	err = CreateOrder(ctx, rdb, balKey, freezeKey, nonceKey, outboxKey, outboxPendingKey,
		userPendingKey, globalPendingKey, userOpenOrdersKey, CreateOrderParams{
			Wallet: "0xabc", Token: "TOKENA", Amount: decimal.NewFromFloat(4),
			OrderID: "ord1", FromSettled: true,
			OrderJSON: `{"id":"ord1"}`, ShardID: "0",
			NonceTTL: time.Minute,
		})
	if err != nil {
		t.Fatalf("create order replay: %v", err)
	}
	if got := hgetString(t, rdb, balKey, FieldSettledFrozen); got != scaled("4") {
		t.Errorf("settled_frozen after replay = %q, want 4", got)
	}

	// 新订单号（新 nonce key）正常下单：冻结剩余的 6
	freezeKey2 := fmt.Sprintf("ex:order:{%s}:ord2:freeze", user)
	nonceKey2 := fmt.Sprintf("ex:order:{%s}:ord2:nonce", user)
	outboxKey2 := fmt.Sprintf(consts.RedisKeyOrder, user, "ord2")
	t.Cleanup(func() { _, _ = rdb.DoCtx(ctx, "del", freezeKey2, nonceKey2, outboxKey2) })
	if err := CreateOrder(ctx, rdb, balKey, freezeKey2, nonceKey2, outboxKey2, outboxPendingKey,
		userPendingKey, globalPendingKey, userOpenOrdersKey, CreateOrderParams{
			Wallet: "0xabc", Token: "TOKENA", Amount: decimal.NewFromFloat(6),
			OrderID: "ord2", FromSettled: true,
			OrderJSON: `{"id":"ord2"}`, ShardID: "0",
			NonceTTL: time.Minute,
		}); err != nil {
		t.Fatalf("create order 2: %v", err)
	}
	if got := hgetString(t, rdb, balKey, FieldSettledFrozen); got != scaled("10") {
		t.Errorf("settled_frozen = %q, want 10", got)
	}

	// 余额不足：下单失败返回 ErrInsufficientBalance（不占用 nonce，可充值后重试）
	freezeKey3 := fmt.Sprintf("ex:order:{%s}:ord3:freeze", user)
	nonceKey3 := fmt.Sprintf("ex:order:{%s}:ord3:nonce", user)
	outboxKey3 := fmt.Sprintf(consts.RedisKeyOrder, user, "ord3")
	err = CreateOrder(ctx, rdb, balKey, freezeKey3, nonceKey3, outboxKey3, outboxPendingKey,
		userPendingKey, globalPendingKey, userOpenOrdersKey, CreateOrderParams{
			Wallet: "0xabc", Token: "TOKENA", Amount: decimal.NewFromFloat(100),
			OrderID: "ord3", FromSettled: true,
			OrderJSON: `{"id":"ord3"}`, ShardID: "0",
			NonceTTL: time.Minute,
		})
	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("want ErrInsufficientBalance, got %v", err)
	}
	// 失败不占用 nonce：ord3 的 nonce key 不应存在，充值后可重试
	ev, eerr := rdb.DoCtx(ctx, "exists", nonceKey3)
	if eerr != nil {
		t.Fatalf("exists nonce3: %v", eerr)
	}
	if n, ok := ev.(int64); !ok || n != 0 {
		t.Errorf("nonce3 exists = %v, want 0", ev)
	}
}

// TestScalePrecisionNoDrift 整数化改造的精度回归：浮点方案下 0.001 累加 1000 次
// 会产生 ...0001 级尾差（HINCRBYFLOAT），整数 scale 运算必须精确到分毫不差
func TestScalePrecisionNoDrift(t *testing.T) {
	ctx := context.Background()
	rdb := newLocalRedis(t)
	if err := LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load function library: %v", err)
	}
	key := "TEST:lua:precision:" + strconv.FormatInt(time.Now().UnixNano(), 10)
	defer func() { _, _ = rdb.DelCtx(ctx, key) }()

	// 1000 次 0.001 入账，余额必须精确等于 1
	step := decimal.NewFromFloat(0.001)
	for i := 0; i < 1000; i++ {
		if err := Deposit(ctx, rdb, key, FieldSettledAvailable, step,
			fmt.Sprintf("p%d", i), testIdemTTL); err != nil {
			t.Fatalf("deposit %d: %v", i, err)
		}
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != scaled("1") {
		t.Fatalf("balance after 1000 x 0.001 = %s, want exact %s (no float drift)",
			got, scaled("1"))
	}
}

// TestScaleBigNumbers 超出 double 精确范围（>2^53）的大金额运算：快路径与
// 慢路径（逐位字符串运算）结果必须一致且精确
func TestScaleBigNumbers(t *testing.T) {
	ctx := context.Background()
	rdb := newLocalRedis(t)
	if err := LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load function library: %v", err)
	}
	key := "TEST:lua:bigint:" + strconv.FormatInt(time.Now().UnixNano(), 10)
	defer func() { _, _ = rdb.DelCtx(ctx, key) }()

	// 大额充值：scale 后 20 位（>2^53，必然走慢路径）
	huge := decimal.NewFromInt(98765432).Add(decimal.NewFromFloat(0.12345678))
	if err := Deposit(ctx, rdb, key, FieldSettledAvailable, huge, "h1", testIdemTTL); err != nil {
		t.Fatalf("deposit huge: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != scaled(huge.String()) {
		t.Fatalf("huge deposit stored = %s, want %s", got, scaled(huge.String()))
	}

	// 大额冻结 + 解冻：往返必须回到原值
	if err := Freeze(ctx, rdb, key, FieldSettledAvailable, huge, "f1", testIdemTTL); err != nil {
		t.Fatalf("freeze huge: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledFrozen); got != scaled(huge.String()) {
		t.Fatalf("frozen = %s, want %s", got, scaled(huge.String()))
	}
	if err := Unfreeze(ctx, rdb, key, FieldSettledFrozen, huge, "u1", testIdemTTL); err != nil {
		t.Fatalf("unfreeze huge: %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != scaled(huge.String()) {
		t.Fatalf("available after unfreeze = %s, want %s (round-trip exact)", got, scaled(huge.String()))
	}
	if got := hgetString(t, rdb, key, FieldSettledFrozen); got != scaled("0") {
		t.Fatalf("frozen after unfreeze = %s, want 0", got)
	}
}

// TestScaleBigInsufficientBalance 大金额余额不足判定（慢路径比较）
func TestScaleBigInsufficientBalance(t *testing.T) {
	ctx := context.Background()
	rdb := newLocalRedis(t)
	if err := LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load function library: %v", err)
	}
	key := "TEST:lua:bigshort:" + strconv.FormatInt(time.Now().UnixNano(), 10)
	defer func() { _, _ = rdb.DelCtx(ctx, key) }()

	if err := Deposit(ctx, rdb, key, FieldSettledAvailable, decimal.NewFromInt(1), "d1", testIdemTTL); err != nil {
		t.Fatalf("deposit: %v", err)
	}
	// 比 1 多 1 个最小单位的大额扣减，必须判定不足且余额分毫未动
	want := decimal.NewFromInt(1).Add(decimal.NewFromFloat(0.00000001))
	err := Debit(ctx, rdb, key, FieldSettledFrozen, want, "b1", testIdemTTL)
	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("want ErrInsufficientBalance, got %v", err)
	}
	if got := hgetString(t, rdb, key, FieldSettledAvailable); got != scaled("1") {
		t.Fatalf("available after failed debit = %s, want unchanged %s", got, scaled("1"))
	}
}
