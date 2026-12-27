// Package lua 加载并调用 Redis Functions（本目录下的 *.lua 库）。
package lua

import (
	"context"
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"time"

	red "github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
	zeroredis "github.com/zeromicro/go-zero/core/stores/redis"
)

//go:embed ex.lua
var libCode string

// 已注册的 function 名，与 ex.lua 中 redis.register_function 一致
const FuncTransferFieldBalance = "transfer_field_balance"

// 余额 hash 字段名，与 ex.lua 中 FLD_* 一致
const (
	FieldSettledAvailable = "settled_available"
	FieldSettledFrozen    = "settled_frozen"
	FieldPendingAvailable = "pending_available"
	FieldPendingFrozen    = "pending_frozen"
	FieldPendingTotal     = "pending_total"
)

// BalanceScale 余额记账精度：余额字段统一存 scale 10^8 的非负整数字符串
// （人读单位 1 = 字段值 100000000），由 Go 侧 decimal.Shift(8) 换算。
// 10^8 对应 token decimals ≤8 的链上精度（自研 token decimals=8），
// 18 位 decimals 的第三方 token 充值时 dust 截断，流水表保留精确值。
const BalanceScale = 8

// toScaled 金额 decimal → scale 10^8 整数字符串（Lua 大数运算的入参格式）
func toScaled(d decimal.Decimal) string {
	return d.Shift(BalanceScale).Truncate(0).String()
}

// Transfer 描述一笔字段间转账。
// FromField 为空表示纯入账（充值）；ToField 为空表示纯出账（提现/实扣）。
type Transfer struct {
	FromField string
	ToField   string
	Amount    decimal.Decimal
}

// InsufficientBalanceError 余额不足，Field 为扣减失败的字段名，此时未做任何变更。
type InsufficientBalanceError struct {
	Field string
}

func (e *InsufficientBalanceError) Error() string {
	if e.Field == "" {
		return "insufficient balance"
	}
	return "insufficient balance for " + e.Field
}

// ErrInsufficientBalance 用于 errors.Is 判断余额不足。
var ErrInsufficientBalance = &InsufficientBalanceError{}

func (e *InsufficientBalanceError) Is(target error) bool {
	_, ok := target.(*InsufficientBalanceError)
	return ok
}

// LimitExceededError 下单限额校验未通过（create_order Lua 侧拒绝，未做任何变更）。
// Kind 为具体限额项，与 ErrExceed* 哨兵配合 errors.Is 判断
type LimitExceededError struct {
	Kind string
}

func (e *LimitExceededError) Error() string {
	switch e.Kind {
	case KindMaxOpenOrders:
		return "exceed max open orders"
	case KindUserPendingLimit:
		return "exceed user pending limit"
	case KindGlobalPendingLimit:
		return "exceed global pending limit"
	}
	return "exceed limit " + e.Kind
}

func (e *LimitExceededError) Is(target error) bool {
	_, ok := target.(*LimitExceededError)
	return ok
}

// 限额错误哨兵与 Lua 侧错误串对应（mapTransferResult 按串映射）
const (
	KindMaxOpenOrders      = "max_open_orders"
	KindUserPendingLimit   = "user_pending_limit"
	KindGlobalPendingLimit = "global_pending_limit"
)

// ErrExceedMaxOpenOrders 挂单数超限
var ErrExceedMaxOpenOrders = &LimitExceededError{Kind: KindMaxOpenOrders}

// ErrExceedUserPendingLimit 单用户 pending 占用超限
var ErrExceedUserPendingLimit = &LimitExceededError{Kind: KindUserPendingLimit}

// ErrExceedGlobalPendingLimit 全局 pending 占用超限
var ErrExceedGlobalPendingLimit = &LimitExceededError{Kind: KindGlobalPendingLimit}

// Load 加载（或更新）Lua function 库到 Redis，服务启动时调用一次。
// 注意 Redis Cluster 下 FUNCTION 命令只作用于执行的节点，需保证所有节点已加载。
func Load(ctx context.Context, rdb red.Cmdable) error {
	return rdb.FunctionLoadReplace(ctx, libCode).Err()
}

// LoadZero 同 Load，go-zero redis 客户端（未封装 FUNCTION，走 Do 透传）。
func LoadZero(ctx context.Context, rdb *zeroredis.Redis) error {
	_, err := rdb.DoCtx(ctx, "function", "load", "replace", libCode)
	return err
}

// TransferFieldBalance 在单个余额 hash 内做多笔字段间转账，先全部校验再全部执行。
// keys = [余额key]；args = from1, to1, amount1, ..., fromN, toN, amountN, updated_at, idempotency_key, idempotency_ttl，
// 与 ex.lua 中 transfer_field_balance 的约定一致。
// 幂等键命中（此前已执行过）时返回 nil，不会重复变更余额。
func TransferFieldBalance(ctx context.Context, rdb red.Cmdable, key, idemKey string, idemTTL time.Duration, transfers ...Transfer) error {
	if err := validateIdem(idemKey, idemTTL); err != nil {
		return err
	}
	_, err := rdb.FCall(ctx, FuncTransferFieldBalance, []string{key}, transferArgs(transfers, idemKey, idemTTL)...).Result()
	return mapTransferResult(err)
}

// TransferFieldBalanceZero 同 TransferFieldBalance，go-zero redis 客户端。
// FCALL 的 numkeys 固定为 1（只操作一个余额 key）。
func TransferFieldBalanceZero(ctx context.Context, rdb *zeroredis.Redis, key, idemKey string, idemTTL time.Duration, transfers ...Transfer) error {
	if err := validateIdem(idemKey, idemTTL); err != nil {
		return err
	}
	args := append([]any{"fcall", FuncTransferFieldBalance, 1, key}, transferArgs(transfers, idemKey, idemTTL)...)
	_, err := rdb.DoCtx(ctx, args...)
	return mapTransferResult(err)
}

// transferArgs 组装 args = from1, to1, amount1, ..., fromN, toN, amountN, updated_at, idempotency_key, idempotency_ttl(ms)，
// updated_at 在此处自动生成。
func transferArgs(transfers []Transfer, idemKey string, idemTTL time.Duration) []any {
	args := make([]any, 0, len(transfers)*3+3)
	for _, t := range transfers {
		args = append(args, t.FromField, t.ToField, toScaled(t.Amount))
	}
	return append(args, nowUnixMilli(), idemKey, idemTTL.Milliseconds())
}

func mapTransferResult(err error) error {
	if err != nil {
		// Lua 侧 {err = 'insufficient balance for '..from} 会变成 Redis error reply
		const prefix = "insufficient balance for "
		if msg := err.Error(); strings.HasPrefix(msg, prefix) {
			return &InsufficientBalanceError{Field: strings.TrimPrefix(msg, prefix)}
		}
		// create_order 的余额检查合并了 settled+pending，返回不带字段名的错误
		if err.Error() == "insufficient balance" {
			return &InsufficientBalanceError{}
		}
		// create_order 限额三检查的拒绝串 → 限额错误（未做任何变更，可按需重试或拒绝）
		const kindMaxOpen = "exceed max open orders"
		const kindUser = "exceed user pending limit"
		const kindGlobal = "exceed global pending limit"
		switch err.Error() {
		case kindMaxOpen:
			return &LimitExceededError{Kind: KindMaxOpenOrders}
		case kindUser:
			return &LimitExceededError{Kind: KindUserPendingLimit}
		case kindGlobal:
			return &LimitExceededError{Kind: KindGlobalPendingLimit}
		}
		return err
	}
	// Lua 侧 {ok = 'duplicate'}（幂等命中）与 {ok = 'success'} 都视为成功
	return nil
}

// validateIdem 幂等参数校验
func validateIdem(idemKey string, idemTTL time.Duration) error {
	if idemKey == "" {
		return fmt.Errorf("idempotency key is empty")
	}
	if idemTTL <= 0 {
		return fmt.Errorf("idempotency ttl must be positive, got %v", idemTTL)
	}
	return nil
}

func nowUnixMilli() string {
	return strconv.FormatInt(time.Now().UnixMilli(), 10)
}

// Deposit 入账：向 available 字段增加金额（from = ”）。
// idemKey/idemTTL 幂等控制：同一幂等键在过期前重复调用不会重复入账。
func Deposit(ctx context.Context, rdb *zeroredis.Redis, key, field string, amount decimal.Decimal, idemKey string, idemTTL time.Duration) error {
	if !isAvailableField(field) {
		return fmt.Errorf("deposit only allows available field, got %q", field)
	}
	return TransferFieldBalanceZero(ctx, rdb, key, idemKey, idemTTL, Transfer{ToField: field, Amount: amount})
}

// Debit 实扣：从 frozen 字段直接扣减金额（to = ”），余额不足返回 ErrInsufficientBalance。
// idemKey/idemTTL 幂等控制：同一幂等键在过期前重复调用只会实扣一次。
func Debit(ctx context.Context, rdb *zeroredis.Redis, key, field string, amount decimal.Decimal, idemKey string, idemTTL time.Duration) error {
	if !isFrozenField(field) {
		return fmt.Errorf("debit only allows frozen field, got %q", field)
	}
	return TransferFieldBalanceZero(ctx, rdb, key, idemKey, idemTTL, Transfer{FromField: field, Amount: amount})
}

// isAvailableField 入账只允许 available 字段
func isAvailableField(field string) bool {
	return field == FieldSettledAvailable || field == FieldPendingAvailable
}

// isFrozenField 实扣只允许 frozen 字段
func isFrozenField(field string) bool {
	return field == FieldSettledFrozen || field == FieldPendingFrozen
}

// Settle 结算：pending_available → settled_available，余额不足返回 ErrInsufficientBalance。
// 走专用 settle function，幂等键存于 余额key:idem:{idemKey}，同一 idemKey 只结算一次。
func Settle(ctx context.Context, rdb *zeroredis.Redis, key string, amount decimal.Decimal, idemKey string, idemTTL time.Duration) error {
	if err := validateIdem(idemKey, idemTTL); err != nil {
		return err
	}
	args := []any{"fcall", FuncSettle, 1, key,
		toScaled(amount), nowUnixMilli(), idemKey, idemTTL.Milliseconds()}
	_, err := rdb.DoCtx(ctx, args...)
	return mapTransferResult(err)
}

// frozenPair available ↔ frozen 字段配对，双向各一条
var frozenPair = map[string]string{
	FieldSettledAvailable: FieldSettledFrozen,
	FieldPendingAvailable: FieldPendingFrozen,
	FieldSettledFrozen:    FieldSettledAvailable,
	FieldPendingFrozen:    FieldPendingAvailable,
}

// Freeze 冻结：available 字段 → 对应 frozen 字段，余额不足返回 ErrInsufficientBalance。
func Freeze(ctx context.Context, rdb *zeroredis.Redis, key, field string, amount decimal.Decimal, idemKey string, idemTTL time.Duration) error {
	if !isAvailableField(field) {
		return fmt.Errorf("freeze only allows available field, got %q", field)
	}
	return TransferFieldBalanceZero(ctx, rdb, key, idemKey, idemTTL, Transfer{FromField: field, ToField: frozenPair[field], Amount: amount})
}

// Unfreeze 解冻：frozen 字段 → 对应 available 字段，余额不足返回 ErrInsufficientBalance。
func Unfreeze(ctx context.Context, rdb *zeroredis.Redis, key, field string, amount decimal.Decimal, idemKey string, idemTTL time.Duration) error {
	if !isFrozenField(field) {
		return fmt.Errorf("unfreeze only allows frozen field, got %q", field)
	}
	return TransferFieldBalanceZero(ctx, rdb, key, idemKey, idemTTL, Transfer{FromField: field, ToField: frozenPair[field], Amount: amount})
}

// 已注册的 function 名，与 ex.lua 中 redis.register_function 一致
const (
	FuncClearTrade = "clear_trade"
	FuncCreditFee  = "credit_fee"
	FuncSettle     = "settle"
)

// ClearTrade 清算一笔成交中单个用户的两侧余额（买卖双方各自调用一次）：
// 卖出 token 从冻结扣减（先 settled_frozen 再 pending_frozen，同步扣减订单冻结记录的
// settled_amount/pending_amount），买入 token 的净额（已扣手续费）入 pending_available。
// keys = [卖出token余额key, 买入token余额key, 订单冻结记录key]，幂等键存于卖出侧 key:idem:{tradeKey}，
// 同一 tradeKey 只清算一次，冻结不足返回 ErrInsufficientBalance 且不占用幂等键。
// 手续费不在本方法内处理：调用方算好净额与手续费后，分别调 ClearTrade 和 CreditFee。
func ClearTrade(ctx context.Context, rdb *zeroredis.Redis, soldKey, boughtKey, freezeKey,
	userPendingKey, globalPendingKey string,
	soldAmount, boughtNet decimal.Decimal, tradeKey string, idemTTL time.Duration) error {
	if err := validateIdem(tradeKey, idemTTL); err != nil {
		return err
	}
	args := []any{"fcall", FuncClearTrade, 5, soldKey, boughtKey, freezeKey, userPendingKey, globalPendingKey,
		toScaled(soldAmount), toScaled(boughtNet), nowUnixMilli(), tradeKey, idemTTL.Milliseconds()}
	_, err := rdb.DoCtx(ctx, args...)
	return mapTransferResult(err)
}

// FieldBalance 手续费账户的单字段余额（手续费账户不用用户余额的多字段结构）
const FieldBalance = "balance"

// CreditFee 成交手续费入账到手续费账户。
// 手续费账户是简化结构：单个 balance 字段累计金额（另有 version/updated_at），
// 不走用户余额的多字段结构；同一 tradeKey 只入账一次。
func CreditFee(ctx context.Context, rdb *zeroredis.Redis, key string, feeAmount decimal.Decimal, tradeKey string, idemTTL time.Duration) error {
	if err := validateIdem(tradeKey, idemTTL); err != nil {
		return err
	}
	args := []any{"fcall", FuncCreditFee, 1, key,
		toScaled(feeAmount), nowUnixMilli(), tradeKey, idemTTL.Milliseconds()}
	_, err := rdb.DoCtx(ctx, args...)
	return mapTransferResult(err)
}

// FuncCreateOrder 已注册的 function 名，与 ex.lua 中 redis.register_function 一致
const FuncCreateOrder = "create_order"

// CreateOrderParams 对应 ex.lua create_order 的 args 约定。
// Wallet/Token/Amount/OrderID 为核心字段；FromSettled=true 时余额优先从 settled_available 冻结，
// 不够再扣 pending_available。防重放：nonceKey 过期期内同一订单重复提交返回成功且不重复冻结，
// NonceTTL 必须为正。限额三字段（'0'/0 = 不限制，维护恒为开启）：
// 超限返回对应 ErrExceed*，未做任何变更可重试。
type CreateOrderParams struct {
	Wallet             string          // args[1] 钱包地址
	Token              string          // args[2] 卖出（冻结）的 token
	Amount             decimal.Decimal // args[3] 委托数量
	OrderID            string          // args[4] 订单号
	FromSettled        bool            // args[5] '1'/'0'
	OrderJSON          string          // args[6] 完整订单 JSON，写入订单记录
	ShardID            string          // args[7] 撮合分片
	NonceTTL           time.Duration   // args[8] 防重放 nonce 过期时间，必须为正
	UserPendingLimit   decimal.Decimal // args[10] 单用户 pending 冻结占用限额，"0" 不限制
	GlobalPendingLimit decimal.Decimal // args[11] 全局 pending 冻结占用限额，"0" 不限制
	MaxOpenOrders      int64           // args[12] 最大挂单数，0 不限制
}

// CreateOrder 下单：校验并冻结余额（先 settled 后 pending），写订单冻结记录与订单记录，
// 并向 outbox pending stream 投递撮合消息。
// 8 个 key 必须同 slot（Cluster）：
// balKey/nonceKey/userPendingKey/userOpenOrdersKey 用 consts.RedisKeyBalance 类似的 {user} tag，
// freezeKey/outboxKey 用 consts.RedisKeyOrder，globalPendingKey 与 outboxPendingKey 为全局 key
// （Cluster 下无法与用户 key 同 slot，Lua 侧启用前需拆分脚本）。
// 余额不足返回 ErrInsufficientBalance，冻结结果看订单冻结记录的 settled_amount/pending_amount。
func CreateOrder(ctx context.Context, rdb *zeroredis.Redis,
	balKey, freezeKey, nonceKey, outboxKey, outboxPendingKey,
	userPendingKey, globalPendingKey, userOpenOrdersKey string, p CreateOrderParams) error {
	if p.NonceTTL <= 0 {
		return fmt.Errorf("nonce ttl must be positive, got %v", p.NonceTTL)
	}
	args := []any{
		p.Wallet, p.Token, toScaled(p.Amount), p.OrderID,
		boolArg(p.FromSettled), p.OrderJSON, p.ShardID, p.NonceTTL.Milliseconds(),
		nowUnixMilli(),
		// 限额与金额同口径：转 scale 10^8 整数字符串（此前占位 0 时 .String() 恰好
		// 也是 "0" 未暴露口径不一致）
		toScaled(p.UserPendingLimit), toScaled(p.GlobalPendingLimit), p.MaxOpenOrders,
	}
	fcall := append([]any{"fcall", FuncCreateOrder, 8,
		balKey, freezeKey, nonceKey, outboxKey, outboxPendingKey,
		userPendingKey, globalPendingKey, userOpenOrdersKey}, args...)
	_, err := rdb.DoCtx(ctx, fcall...)
	return mapTransferResult(err)
}

func boolArg(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// 已注册的 function 名（取消订单链路），与 ex.lua 中 redis.register_function 一致
const (
	FuncMarkOrderTraded  = "mark_order_traded"
	FuncMarkOrderSettled = "mark_order_settled"
	FuncCancelOrder      = "cancel_order"
	FuncClaimRelayOrder  = "claim_relay_order"
	FuncMarkSentOrCancel = "mark_sent_or_cancel"
	FuncFinalizeCancel   = "finalize_cancel"
)

// MarkOrderTraded 成交回写 Redis 订单状态（FILLED/PARTIAL_FILLED），CANCELED 终态
// 不被改写（取消竞态下的成交：订单保持已取消，资金流转由清算照常完成）；
// 流转到 FILLED 时从挂单集合移除该单（PARTIAL_FILLED 仍占用挂单名额）
func MarkOrderTraded(ctx context.Context, rdb *zeroredis.Redis, orderKey, userOpenOrdersKey, orderId, status string) error {
	_, err := rdb.DoCtx(ctx, "fcall", FuncMarkOrderTraded, 2, orderKey, userOpenOrdersKey,
		status, nowUnixMilli(), orderId)
	return mapTransferResult(err)
}

// MarkOrderSettled 链上结算确认的订单终局标记：FILLED → SETTLED（全部额度消耗完）；
// PARTIAL_FILLED/CANCELED 不流转返回 "skip"，已 SETTLED 返回 "duplicate"
func MarkOrderSettled(ctx context.Context, rdb *zeroredis.Redis, orderKey string) (string, error) {
	return fcallStatus(ctx, rdb, []any{"fcall", FuncMarkOrderSettled, 1, orderKey, nowUnixMilli()})
}

// fcallStatus 执行 FCALL 并把 {ok='x'} 的 x 作为状态字符串返回；
// 错误 reply（余额不足等）按 transfer 语义映射
func fcallStatus(ctx context.Context, rdb *zeroredis.Redis, args []any) (string, error) {
	v, err := rdb.DoCtx(ctx, args...)
	if err != nil {
		return "", mapTransferResult(err)
	}
	s, _ := v.(string)
	return s, nil
}

// CancelOrder 取消订单（取消入口）：按订单状态原子分流——
//
//	PENDING（未 relay 处理）→ 直接解冻冻结余量、置 CANCELED，返回 "canceled"；
//	RELAYING / SENT → 标记 cancel_requested 并压 cancel outbox pending list，
//	  返回 "requested"（异步经撮合确认后由 FinalizeCancel 解冻）；
//	已是 CANCELED → "duplicate"（重复请求幂等）。
//
// keys = [订单记录key, 冻结记录key, 余额key, cancel outbox pending list key,
// user pending计数key, global pending计数key, 挂单集合key]（PENDING 直接取消分支
// 需要后三个 key 维护限额计数与挂单集合）
func CancelOrder(ctx context.Context, rdb *zeroredis.Redis,
	orderKey, freezeKey, balanceKey, cancelPendingKey,
	userPendingKey, globalPendingKey, userOpenOrdersKey string,
	orderId, wallet string) (string, error) {
	return fcallStatus(ctx, rdb, []any{"fcall", FuncCancelOrder, 7,
		orderKey, freezeKey, balanceKey, cancelPendingKey,
		userPendingKey, globalPendingKey, userOpenOrdersKey,
		orderId, wallet, nowUnixMilli()})
}

// ClaimRelayOrder relay 领取订单（处理前原子领取）：
// PENDING/RELAYING → 置 RELAYING 返回 "claimed"（继续落库+投递）；
// CANCELED → "canceled"（跳过落库与投递，解冻已由 CancelOrder 完成）；
// SENT → "sent"（置 SENT 后未出队的重投，跳过避免重复投递撮合）
func ClaimRelayOrder(ctx context.Context, rdb *zeroredis.Redis, orderKey string) (string, error) {
	return fcallStatus(ctx, rdb, []any{"fcall", FuncClaimRelayOrder, 1, orderKey, nowUnixMilli()})
}

// MarkSentOrCancel relay 投递前原子检查（防「取消插入 relay 处理中窗口」）：
// CANCEL_REQUESTED → 不投递，解冻置 CANCELED 返回 "canceled"；
// 其他 → 置 SENT 返回 "sent"（调用方发撮合 MQ）
func MarkSentOrCancel(ctx context.Context, rdb *zeroredis.Redis, orderKey, freezeKey, balanceKey,
	userPendingKey, globalPendingKey, userOpenOrdersKey, orderId string) (string, error) {
	return fcallStatus(ctx, rdb, []any{"fcall", FuncMarkSentOrCancel, 6,
		orderKey, freezeKey, balanceKey,
		userPendingKey, globalPendingKey, userOpenOrdersKey,
		orderId, nowUnixMilli()})
}

// FinalizeCancel 撮合取消确认（取消结果消费调用）：解冻冻结记录余量、订单置
// CANCELED，返回 "canceled"；重复结果消息返回 "duplicate"；已成交终态
// （FILLED/SETTLED，取消与成交竞态的晚到回执）返回 "filled_skip"，不改写终态
func FinalizeCancel(ctx context.Context, rdb *zeroredis.Redis, balanceKey, freezeKey, orderKey,
	userPendingKey, globalPendingKey, userOpenOrdersKey, orderId string) (string, error) {
	return fcallStatus(ctx, rdb, []any{"fcall", FuncFinalizeCancel, 6,
		balanceKey, freezeKey, orderKey,
		userPendingKey, globalPendingKey, userOpenOrdersKey,
		orderId, nowUnixMilli()})
}
