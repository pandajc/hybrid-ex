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
	return "insufficient balance for " + e.Field
}

// ErrInsufficientBalance 用于 errors.Is 判断余额不足。
var ErrInsufficientBalance = &InsufficientBalanceError{}

func (e *InsufficientBalanceError) Is(target error) bool {
	_, ok := target.(*InsufficientBalanceError)
	return ok
}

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
// keys = [余额key]；args = from1, to1, amount1, ..., fromN, toN, amountN, updated_at，
// 与 ex.lua 中 fcall_transfer_field_balance 的约定一致。
func TransferFieldBalance(ctx context.Context, rdb red.Cmdable, key string, transfers ...Transfer) error {
	err := rdb.FCall(ctx, FuncTransferFieldBalance, []string{key}, transferArgs(transfers)...).Err()
	return mapTransferErr(err)
}

// TransferFieldBalanceZero 同 TransferFieldBalance，go-zero redis 客户端。
// FCALL 的 numkeys 固定为 1（只操作一个余额 key）。
func TransferFieldBalanceZero(ctx context.Context, rdb *zeroredis.Redis, key string, transfers ...Transfer) error {
	args := append([]any{"fcall", FuncTransferFieldBalance, 1, key}, transferArgs(transfers)...)
	_, err := rdb.DoCtx(ctx, args...)
	return mapTransferErr(err)
}

// transferArgs 组装 args = from1, to1, amount1, ..., fromN, toN, amountN, updated_at，
// updated_at 在此处自动生成。
func transferArgs(transfers []Transfer) []any {
	args := make([]any, 0, len(transfers)*3+1)
	for _, t := range transfers {
		args = append(args, t.FromField, t.ToField, t.Amount.String())
	}
	return append(args, nowUnixMilli())
}

func mapTransferErr(err error) error {
	if err != nil {
		// Lua 侧 {err = 'insufficient balance for '..from} 会变成 Redis error reply
		const prefix = "insufficient balance for "
		if msg := err.Error(); strings.HasPrefix(msg, prefix) {
			return &InsufficientBalanceError{Field: strings.TrimPrefix(msg, prefix)}
		}
		return err
	}
	return nil
}

func nowUnixMilli() string {
	return strconv.FormatInt(time.Now().UnixMilli(), 10)
}

// Deposit 入账：向 available 字段增加金额（from = ''）。
func Deposit(ctx context.Context, rdb *zeroredis.Redis, key, field string, amount decimal.Decimal) error {
	if !isAvailableField(field) {
		return fmt.Errorf("deposit only allows available field, got %q", field)
	}
	return TransferFieldBalanceZero(ctx, rdb, key, Transfer{ToField: field, Amount: amount})
}

// Debit 实扣：从 frozen 字段直接扣减金额（to = ''），余额不足返回 ErrInsufficientBalance。
func Debit(ctx context.Context, rdb *zeroredis.Redis, key, field string, amount decimal.Decimal) error {
	if !isFrozenField(field) {
		return fmt.Errorf("debit only allows frozen field, got %q", field)
	}
	return TransferFieldBalanceZero(ctx, rdb, key, Transfer{FromField: field, Amount: amount})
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
func Settle(ctx context.Context, rdb *zeroredis.Redis, key string, amount decimal.Decimal) error {
	return TransferFieldBalanceZero(ctx, rdb, key, Transfer{
		FromField: FieldPendingAvailable,
		ToField:   FieldSettledAvailable,
		Amount:    amount,
	})
}

// frozenPair available ↔ frozen 字段配对，双向各一条
var frozenPair = map[string]string{
	FieldSettledAvailable: FieldSettledFrozen,
	FieldPendingAvailable: FieldPendingFrozen,
	FieldSettledFrozen:    FieldSettledAvailable,
	FieldPendingFrozen:    FieldPendingAvailable,
}

// Freeze 冻结：available 字段 → 对应 frozen 字段，余额不足返回 ErrInsufficientBalance。
func Freeze(ctx context.Context, rdb *zeroredis.Redis, key, field string, amount decimal.Decimal) error {
	if !isAvailableField(field) {
		return fmt.Errorf("freeze only allows available field, got %q", field)
	}
	return TransferFieldBalanceZero(ctx, rdb, key, Transfer{FromField: field, ToField: frozenPair[field], Amount: amount})
}

// Unfreeze 解冻：frozen 字段 → 对应 available 字段，余额不足返回 ErrInsufficientBalance。
func Unfreeze(ctx context.Context, rdb *zeroredis.Redis, key, field string, amount decimal.Decimal) error {
	if !isFrozenField(field) {
		return fmt.Errorf("unfreeze only allows frozen field, got %q", field)
	}
	return TransferFieldBalanceZero(ctx, rdb, key, Transfer{FromField: field, ToField: frozenPair[field], Amount: amount})
}
