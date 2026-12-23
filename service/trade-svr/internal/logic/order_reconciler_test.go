package logic

import (
	"testing"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
)

// 订单对账纯函数单元测试：状态兼容矩阵、冻结期望值、checkOrder 各差异场景。
// 不依赖 Redis/DB，只测比对规则本身

// reconcilerOrder 构造测试订单（买 TOKENA 卖 TOKENB 市场语义不影响纯函数，
// 字段只取 side/type/price/amount/remain_amount/status）
func reconcilerOrder(side int16, typ int16, price, amount, remain string,
	status string) *dao.Order {
	return &dao.Order{
		OrderID:      "reconcile-test-1",
		Wallet:       "0xreconcile-test-wallet",
		Side:         side,
		Type:         typ,
		Price:        mustDecimalTest(price),
		Amount:       mustDecimalTest(amount),
		RemainAmount: mustDecimalTest(remain),
		Status:       status,
	}
}

func findingTypes(findings []reconcileFinding) map[string]bool {
	m := make(map[string]bool, len(findings))
	for _, f := range findings {
		m[f.Type] = true
	}
	return m
}

func TestStatusCompatible(t *testing.T) {
	// 兼容组合：Redis 中间态期间 DB 停留 PENDING；取消请求与任意 DB 状态兼容；
	// 终态一一对应
	compat := [][2]string{
		{"PENDING", "PENDING"},
		{"PENDING", "RELAYING"},
		{"PENDING", "SENT"},
		{"PENDING", "CANCEL_REQUESTED"},
		{"PARTIAL_FILLED", "CANCEL_REQUESTED"},
		{"FILLED", "CANCEL_REQUESTED"},
		{"CANCELED", "CANCEL_REQUESTED"},
		{"SETTLED", "CANCEL_REQUESTED"},
		{"CANCELED", "CANCELED"},
		{"PARTIAL_FILLED", "PARTIAL_FILLED"},
		{"FILLED", "FILLED"},
		{"SETTLED", "SETTLED"},
	}
	for _, pair := range compat {
		if !statusCompatible(pair[0], pair[1]) {
			t.Fatalf("statusCompatible(%v, %v) = false, want true", pair[0], pair[1])
		}
	}
	// 不兼容组合：一侧回写丢失（DB 落后 Redis 终态 / Redis 停在中间态而 DB 已前进）
	incompat := [][2]string{
		{"PENDING", "CANCELED"},        // DB 没收到取消回写
		{"PENDING", "FILLED"},          // DB 没收到成交回写
		{"PENDING", "SETTLED"},         // DB 没收到结算回写
		{"PARTIAL_FILLED", "SENT"},     // DB 前进而 Redis 状态回写丢失
		{"FILLED", "PENDING"},          // 同上
		{"FILLED", "PARTIAL_FILLED"},   // Redis 丢最后一次成交标记
		{"CANCELED", "PENDING"},        // Redis 丢取消标记
		{"SETTLED", "PARTIAL_FILLED"},  // Redis 丢结算标记
		{"PARTIAL_FILLED", "CANCELED"}, // 取消确认消费丢失
		{"FILLED", "CANCELED"},
		{"PENDING", "UNKNOWN"}, // Redis 未知状态
		{"PENDING", ""},        // 空状态
	}
	for _, pair := range incompat {
		if statusCompatible(pair[0], pair[1]) {
			t.Fatalf("statusCompatible(%v, %v) = true, want false", pair[0], pair[1])
		}
	}
}

func TestExpectedFrozenScale(t *testing.T) {
	// 卖单：冻结 base = remain（10 → 10e8）
	o := reconcilerOrder(int16(consts.OrderSideAsk), int16(consts.OrderTypeLimit),
		"100", "10", "4", "PARTIAL_FILLED")
	exp, exact := expectedFrozenScale(o)
	if !exact || !exp.Equal(mustDecimalTest("400000000")) {
		t.Fatalf("sell expect = %v, exact = %v, want 400000000/true", exp.String(), exact)
	}
	// 限价买单：冻结 quote = remain * price（4 * 100 → 4e10）
	o = reconcilerOrder(int16(consts.OrderSideBid), int16(consts.OrderTypeLimit),
		"100", "10", "4", "PARTIAL_FILLED")
	exp, exact = expectedFrozenScale(o)
	if !exact || !exp.Equal(mustDecimalTest("40000000000")) {
		t.Fatalf("buy limit expect = %v, exact = %v, want 40000000000/true", exp.String(), exact)
	}
	// 市价买单：amount 即 quote 冻结上限，只能校验上限
	o = reconcilerOrder(int16(consts.OrderSideBid), int16(consts.OrderTypeMarket),
		"0", "500", "4", "PARTIAL_FILLED")
	exp, exact = expectedFrozenScale(o)
	if exact || !exp.Equal(mustDecimalTest("50000000000")) {
		t.Fatalf("buy market expect = %v, exact = %v, want 50000000000/false", exp.String(), exact)
	}
}

func freezeMap(settled, pending string) map[string]string {
	return map[string]string{
		"order_id":       "reconcile-test-1",
		"token":          "TOKENA",
		"settled_amount": settled,
		"pending_amount": pending,
	}
}

func TestCheckOrder_AllGood(t *testing.T) {
	// 部分成交卖单：remain 4 → 冻结 3e8 + 1e8 = 4e8，状态一致，无差异
	o := reconcilerOrder(int16(consts.OrderSideAsk), int16(consts.OrderTypeLimit),
		"100", "10", "4", "PARTIAL_FILLED")
	findings := checkOrder(o,
		map[string]string{"status": "PARTIAL_FILLED", "updated_at": "1"},
		freezeMap("300000000", "100000000"))
	if len(findings) != 0 {
		t.Fatalf("findings = %v, want empty", findings)
	}
}

func TestCheckOrder_RecordMissing(t *testing.T) {
	// Redis 订单记录缺失：未终态与终态都告 RECORD_MISSING
	o := reconcilerOrder(int16(consts.OrderSideAsk), int16(consts.OrderTypeLimit),
		"100", "10", "4", "PARTIAL_FILLED")
	findings := checkOrder(o, map[string]string{}, map[string]string{})
	if len(findings) != 1 || findings[0].Type != mismatchRecordMissing {
		t.Fatalf("findings = %v, want RECORD_MISSING", findings)
	}
	o = reconcilerOrder(int16(consts.OrderSideAsk), int16(consts.OrderTypeLimit),
		"100", "10", "0", "SETTLED")
	findings = checkOrder(o, map[string]string{}, map[string]string{})
	if len(findings) != 1 || findings[0].Type != mismatchRecordMissing {
		t.Fatalf("findings = %v, want RECORD_MISSING (terminal)", findings)
	}
}

func TestCheckOrder_StatusMismatch(t *testing.T) {
	// DB FILLED 而 Redis 停在 SENT：Redis 成交标记回写丢失
	o := reconcilerOrder(int16(consts.OrderSideAsk), int16(consts.OrderTypeLimit),
		"100", "10", "0", "FILLED")
	findings := checkOrder(o,
		map[string]string{"status": "SENT", "updated_at": "1"},
		map[string]string{})
	if len(findings) != 1 || findings[0].Type != mismatchStatus {
		t.Fatalf("findings = %v, want STATUS_MISMATCH", findings)
	}
}

func TestCheckOrder_FreezeDiverged(t *testing.T) {
	// 限价买单 remain 4 * price 100 → 期望冻结 4e10，实际 1.5e10：多扣/丢失
	o := reconcilerOrder(int16(consts.OrderSideBid), int16(consts.OrderTypeLimit),
		"100", "10", "4", "PARTIAL_FILLED")
	findings := checkOrder(o,
		map[string]string{"status": "PARTIAL_FILLED", "updated_at": "1"},
		freezeMap("15000000000", "0"))
	if len(findings) != 1 || findings[0].Type != mismatchFreezeDiff {
		t.Fatalf("findings = %v, want FREEZE_DIVERGED", findings)
	}
	// 容差内（±2 scale 单位）不算差异
	findings = checkOrder(o,
		map[string]string{"status": "PARTIAL_FILLED", "updated_at": "1"},
		freezeMap("39999999998", "0"))
	if len(findings) != 0 {
		t.Fatalf("findings = %v, want empty (within tolerance)", findings)
	}
}

func TestCheckOrder_FreezeMissing(t *testing.T) {
	// 未终态单冻结记录丢失
	o := reconcilerOrder(int16(consts.OrderSideAsk), int16(consts.OrderTypeLimit),
		"100", "10", "4", "PENDING")
	findings := checkOrder(o,
		map[string]string{"status": "PENDING", "updated_at": "1"},
		map[string]string{})
	if len(findings) != 1 || findings[0].Type != mismatchFreezeMissing {
		t.Fatalf("findings = %v, want FREEZE_MISSING", findings)
	}
}

func TestCheckOrder_FreezeStuck(t *testing.T) {
	// DB 终态但冻结仍有余量：解冻丢失，资金卡死
	o := reconcilerOrder(int16(consts.OrderSideAsk), int16(consts.OrderTypeLimit),
		"100", "10", "0", "FILLED")
	findings := checkOrder(o,
		map[string]string{"status": "FILLED", "updated_at": "1"},
		freezeMap("100000000", "0"))
	if len(findings) != 1 || findings[0].Type != mismatchFreezeStuck {
		t.Fatalf("findings = %v, want FREEZE_STUCK", findings)
	}
	// 终态冻结全 0 或 key 缺失：无害不告警
	findings = checkOrder(o,
		map[string]string{"status": "FILLED", "updated_at": "1"},
		freezeMap("0", "0"))
	if len(findings) != 0 {
		t.Fatalf("findings = %v, want empty (zero freeze)", findings)
	}
	findings = checkOrder(o,
		map[string]string{"status": "FILLED", "updated_at": "1"},
		map[string]string{})
	if len(findings) != 0 {
		t.Fatalf("findings = %v, want empty (freeze key absent)", findings)
	}
}

func TestCheckOrder_FreezeExceedMarketBuy(t *testing.T) {
	// 市价买单：冻结超过下单冻结上限（amount=500 → 5e10）
	o := reconcilerOrder(int16(consts.OrderSideBid), int16(consts.OrderTypeMarket),
		"0", "500", "4", "PARTIAL_FILLED")
	findings := checkOrder(o,
		map[string]string{"status": "PARTIAL_FILLED", "updated_at": "1"},
		freezeMap("60000000000", "0"))
	if len(findings) != 1 || findings[0].Type != mismatchFreezeExceed {
		t.Fatalf("findings = %v, want FREEZE_EXCEED", findings)
	}
	// 低于上限：市价买单无法精确校验，不告警
	findings = checkOrder(o,
		map[string]string{"status": "PARTIAL_FILLED", "updated_at": "1"},
		freezeMap("10000000000", "0"))
	if len(findings) != 0 {
		t.Fatalf("findings = %v, want empty (below cap)", findings)
	}
}

func TestCheckOrder_FreezeFieldsDefaultZero(t *testing.T) {
	// 冻结记录存在但字段缺失：按 0 处理（与 Lua HGET 缺省语义一致），
	// remain 4 → 期望 4e8，实际 0 → FREEZE_DIVERGED
	o := reconcilerOrder(int16(consts.OrderSideAsk), int16(consts.OrderTypeLimit),
		"100", "10", "4", "PARTIAL_FILLED")
	findings := checkOrder(o,
		map[string]string{"status": "PARTIAL_FILLED", "updated_at": "1"},
		map[string]string{"order_id": "reconcile-test-1"})
	types := findingTypes(findings)
	if !types[mismatchFreezeDiff] {
		t.Fatalf("findings = %v, want FREEZE_DIVERGED", findings)
	}
}
