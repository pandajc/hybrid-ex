//go:build integration

// 取消订单全链路集成测试：CancelOrder RPC → cancel_order Lua 状态分流 →
// （PENDING：Redis 直接解冻取消 / RELAYING|SENT：cancel outbox → cancel relay →
// 撮合引擎删除 → order_cancel_result → 取消结果消费 FinalizeCancel 解冻）。
//
// 前置条件同 chain_test.go，另要求 trade-svr / match-svr 为含取消链路的最新构建
// （Lua 函数库在 trade-svr 启动时自动 FUNCTION LOAD REPLACE，无需手动刷新）。
//
// 运行：go test -tags integration ./tests/integration/ -v -run TestCancel -count=1
package integration

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/tradesig"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"google.golang.org/grpc/metadata"
	"hybrid-ex/service/trade-svr/tradesvrclient"
)

// orderRecord 订单记录 hash（RedisKeyOrder）
func orderRecord(t *testing.T, ctx context.Context, rdb *redis.Redis, wallet, orderId string) map[string]string {
	t.Helper()
	m, err := rdb.HgetallCtx(ctx, fmt.Sprintf(consts.RedisKeyOrder, wallet, orderId))
	if err != nil {
		t.Fatalf("hgetall order record %s: %v", orderId, err)
	}
	return m
}

// freezeRecord 订单冻结记录 hash（RedisKeyOrderFreeze）
func freezeRecord(t *testing.T, ctx context.Context, rdb *redis.Redis, wallet, orderId string) map[string]string {
	t.Helper()
	m, err := rdb.HgetallCtx(ctx, fmt.Sprintf(consts.RedisKeyOrderFreeze, wallet, orderId))
	if err != nil {
		t.Fatalf("hgetall freeze record %s: %v", orderId, err)
	}
	return m
}

// assertFreezeGone 断言指定订单的冻结记录已删除（解冻完成的标记）
func assertFreezeGone(t *testing.T, ctx context.Context, rdb *redis.Redis, wallet, orderId string) {
	t.Helper()
	m := freezeRecord(t, ctx, rdb, wallet, orderId)
	if len(m) != 0 {
		t.Fatalf("freeze record still exists, orderId: %s, record: %v", orderId, m)
	}
}

// cancelOrder 调 trade-svr 取消订单（wallet 走 gRPC metadata，请求带 EIP-712 签名）
func cancelOrder(t *testing.T, ctx context.Context, cli tradesvrclient.TradeSvr,
	key *ecdsa.PrivateKey, orderId string) *tradesvrclient.CancelOrderResponse {
	t.Helper()
	wallet := walletOfKey(key)
	sig, err := testSigClient.SignCancel(key, tradesig.CancelParams{Wallet: wallet, OrderID: orderId})
	if err != nil {
		t.Fatalf("sign cancel %s: %v", orderId, err)
	}
	rpcCtx := metadata.NewOutgoingContext(ctx, metadata.Pairs("wallet", wallet))
	resp, err := cli.CancelOrder(rpcCtx, &tradesvrclient.CancelOrderRequest{OrderId: orderId, Signature: sig})
	if err != nil {
		t.Fatalf("cancel order %s: %v", orderId, err)
	}
	return resp
}

// waitOrderStatusCANCELED 等待 Redis 订单记录状态流转到 CANCELED（异步取消链路闭环）
func waitOrderStatusCANCELED(t *testing.T, rdb *redis.Redis, wallet, orderId string) {
	t.Helper()
	waitFor(t, 20*time.Second, "redis order status CANCELED, orderId: "+orderId, func() (bool, error) {
		m, err := rdb.HgetCtx(context.Background(),
			fmt.Sprintf(consts.RedisKeyOrder, wallet, orderId), "status")
		if err != nil {
			return false, nil
		}
		return m == consts.OrderStatusCanceled, nil
	})
}

// uniquePrice 取撮合订单簿买卖盘「夹缝中点」的价格：高于最高买价、低于最低卖价，
// 本用例 maker 挂卖不会与现存卖盘交叉、taker 买单只会吃同价的 maker 卖单。
//
// 为什么从快照取而不是查 order_tab：seed_test 的挂单只存在于撮合内存订单簿
// （不落 order_tab），买单价格 5-6 万、卖单价格 6 万出头，固定/表内价格区间都
// 会撞上——买价低于 seed 卖单被误吃、卖价高于 seed 买单被瞬间吃光。
// 撮合不变式保证最优卖价 > 最优买价，夹缝中点必然落在空档；空簿回退 50000。
func uniquePrice(t *testing.T, rdb *redis.Redis) string {
	t.Helper()
	// 快照可能刚被 reset 测试删除，撮合最长 2s 才重写：轮询等待而非立即回退
	var raw string
	for i := 0; i < 20; i++ {
		v, err := rdb.LindexCtx(context.Background(),
			fmt.Sprintf(consts.RedisKeyOrderBookSnapshot, testMarket), 0)
		if err == nil && v != "" {
			raw = v
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if raw == "" {
		// 撮合未运行/空簿：用保守默认值
		return "50000"
	}
	snap := &struct {
		Bids []struct {
			Price decimal.Decimal `json:"price"`
		} `json:"bids"`
		Asks []struct {
			Price decimal.Decimal `json:"price"`
		} `json:"asks"`
	}{}
	if err := json.Unmarshal([]byte(raw), snap); err != nil {
		t.Fatalf("parse order book snapshot: %v", err)
	}
	// 撮合不变式：最优卖价 > 最优买价（bids 降序取首位最高，asks 升序取首位最低）
	if len(snap.Bids) == 0 || len(snap.Asks) == 0 {
		return "50000"
	}
	maxBid := snap.Bids[0].Price
	minAsk := snap.Asks[0].Price
	mid := maxBid.Add(minAsk).Div(mustDecimal("2"))
	return mid.String()
}

// TestCancelPendingOrderDirect 下单后 relay 处理前立即取消（PENDING 直接取消路径）：
// cancel_order Lua 原子解冻 + 置 CANCELED；relay 领取到 CANCELED 跳过落库与投递，
// 订单不进撮合。relay 轮询间隔 200ms，RPC 返回后立即取消几乎必命中 PENDING；
// 若 relay 抢先处理（竞速失败）则跳过，SENT 异步路径由 TestCancelSentOrderAsync 覆盖。
func TestCancelPendingOrderDirect(t *testing.T) {
	ctx := context.Background()
	rdb := newRdb(t)
	cli := newTradeClient(t)
	runID := strconv.FormatInt(time.Now().UnixNano(), 10)
	walletKey, wallet := mustTestWallet("CANCEL_P_" + runID)
	orderId := testOrderPrefix + "CANCEL_P_" + runID

	deposit(t, ctx, rdb, wallet, "TOKENA", mustDecimal("10"), runID)
	createOrder(t, ctx, cli, walletKey, orderId, "sell", "60000", "1", uint64(time.Now().UnixNano()))

	// 立即取消（竞速 relay）
	resp := cancelOrder(t, ctx, cli, walletKey, orderId)
	if resp.Status == consts.OrderStatusCancelRequested {
		t.Skipf("relay claimed order before cancel (race lost), covered by TestCancelSentOrderAsync")
	}
	if resp.Status != consts.OrderStatusCanceled {
		t.Fatalf("unexpected cancel status: %s", resp.Status)
	}

	// Redis 订单已取消、冻结记录已删、余额恢复（冻结 1 → available 10）
	rec := orderRecord(t, ctx, rdb, wallet, orderId)
	if rec["status"] != consts.OrderStatusCanceled {
		t.Fatalf("redis order status = %s, want CANCELED", rec["status"])
	}
	assertFreezeGone(t, ctx, rdb, wallet, orderId)
	bal := balanceOf(ctx, rdb, wallet, "TOKENA")
	if hgetDecimal(bal, "settled_available").String() != "10" {
		t.Fatalf("settled_available = %s, want 10 (fully unfrozen)", bal["settled_available"])
	}
	if hgetDecimal(bal, "settled_frozen").String() != "0" {
		t.Fatalf("settled_frozen = %s, want 0", bal["settled_frozen"])
	}

	// relay 消费到 CANCELED：跳过落库与投递（DB 无该订单行、无成交）
	time.Sleep(2 * time.Second)
	db, err := dao.NewDB(testDSN)
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	orderDAO := dao.NewOrderDAO(db)
	if _, err := orderDAO.FindByOrderId(ctx, orderId); err == nil {
		t.Fatalf("canceled-before-relay order should NOT be inserted into order_tab, orderId: %s", orderId)
	}
}

// TestCancelSentOrderAsync 已投递撮合（SENT）后的异步取消全链路：
// cancel → cancel_requested 压 cancel outbox → cancel relay 发撮合 → 撮合删除订单 →
// order_cancel_result → 取消结果消费 FinalizeCancel 解冻 → Redis/DB 状态回写。
func TestCancelSentOrderAsync(t *testing.T) {
	ctx := context.Background()
	rdb := newRdb(t)
	cli := newTradeClient(t)
	db, err := dao.NewDB(testDSN)
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	orderDAO := dao.NewOrderDAO(db)

	runID := strconv.FormatInt(time.Now().UnixNano(), 10)
	walletKey, wallet := mustTestWallet("CANCEL_S_" + runID)
	orderId := testOrderPrefix + "CANCEL_S_" + runID

	deposit(t, ctx, rdb, wallet, "TOKENA", mustDecimal("10"), runID)
	createOrder(t, ctx, cli, walletKey, orderId, "sell", "70000", "5", uint64(time.Now().UnixNano()))

	// 等 relay 落库 + 投递（DB 行出现 → Redis SENT）
	waitFor(t, 15*time.Second, "order_tab row", func() (bool, error) {
		_, err := orderDAO.FindByOrderId(ctx, orderId)
		return err == nil, nil
	})
	waitFor(t, 15*time.Second, "redis order status SENT", func() (bool, error) {
		m, err := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyOrder, wallet, orderId), "status")
		if err != nil {
			return false, nil
		}
		return m == "SENT", nil
	})
	// 缓冲：让撮合入簿（避免取消消息先于订单消息到达的乱序窗口）
	time.Sleep(1 * time.Second)

	// 中间态断言：冻结 5，available 5
	bal := balanceOf(ctx, rdb, wallet, "TOKENA")
	if hgetDecimal(bal, "settled_frozen").String() != "5" || hgetDecimal(bal, "settled_available").String() != "5" {
		t.Fatalf("pre-cancel balance = %v, want frozen 5 / available 5", bal)
	}

	resp := cancelOrder(t, ctx, cli, walletKey, orderId)
	if resp.Status != consts.OrderStatusCancelRequested {
		t.Fatalf("unexpected cancel status: %s, want CANCEL_REQUESTED", resp.Status)
	}

	// 异步链路闭环：解冻 + Redis/DB 状态
	waitOrderStatusCANCELED(t, rdb, wallet, orderId)
	assertFreezeGone(t, ctx, rdb, wallet, orderId)
	bal = balanceOf(ctx, rdb, wallet, "TOKENA")
	if hgetDecimal(bal, "settled_available").String() != "10" {
		t.Fatalf("settled_available = %s, want 10 (fully unfrozen)", bal["settled_available"])
	}
	if hgetDecimal(bal, "settled_frozen").String() != "0" {
		t.Fatalf("settled_frozen = %s, want 0", bal["settled_frozen"])
	}
	row, err := orderDAO.FindByOrderId(ctx, orderId)
	if err != nil {
		t.Fatalf("find order: %v", err)
	}
	if row.Status != consts.OrderStatusCanceled {
		t.Fatalf("db order status = %s, want CANCELED", row.Status)
	}
}

// TestCancelPartiallyFilledOrder 部分成交后取消（异步路径 + 余量解冻）：
// alice 挂卖 2，bob 吃 1 → alice 订单 PARTIAL_FILLED，冻结记录余量 1（清算同步扣减）；
// 取消后只解冻余量 1：settled_available 8 → 9，已成交部分的资金流转不受影响。
func TestCancelPartiallyFilledOrder(t *testing.T) {
	ctx := context.Background()
	rdb := newRdb(t)
	cli := newTradeClient(t)
	db, err := dao.NewDB(testDSN)
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	orderDAO := dao.NewOrderDAO(db)
	tradeDAO := dao.NewTradeDAO(db)

	runID := strconv.FormatInt(time.Now().UnixNano(), 10)
	aliceKey, alice := mustTestWallet("CANCEL_PF_A_" + runID)
	bobKey, bob := mustTestWallet("CANCEL_PF_B_" + runID)
	sellOrderId := testOrderPrefix + "CANCEL_PF_S_" + runID
	buyOrderId := testOrderPrefix + "CANCEL_PF_B_" + runID
	price := uniquePrice(t, rdb)

	deposit(t, ctx, rdb, alice, "TOKENA", mustDecimal("10"), runID)
	deposit(t, ctx, rdb, bob, "TOKENB", mustDecimal("1000000"), runID)

	// 残单清理：测试失败退出时尽力取消双方挂单（taker 未成交也会挂在簿上），
	// 避免残留干扰后续用例；已成交订单返回 FILLED 拒绝，忽略即可
	defer func() {
		// 残单清理（尽力）：带签名的撤单请求，失败忽略
		mctx := metadata.NewOutgoingContext(ctx, metadata.Pairs("wallet", walletOfKey(aliceKey)))
		sigA, _ := testSigClient.SignCancel(aliceKey, tradesig.CancelParams{Wallet: walletOfKey(aliceKey), OrderID: sellOrderId})
		_, _ = cli.CancelOrder(mctx, &tradesvrclient.CancelOrderRequest{OrderId: sellOrderId, Signature: sigA})
		bctx := metadata.NewOutgoingContext(ctx, metadata.Pairs("wallet", walletOfKey(bobKey)))
		sigB, _ := testSigClient.SignCancel(bobKey, tradesig.CancelParams{Wallet: walletOfKey(bobKey), OrderID: buyOrderId})
		_, _ = cli.CancelOrder(bctx, &tradesvrclient.CancelOrderRequest{OrderId: buyOrderId, Signature: sigB})
	}()
	// alice 卖 2 入簿，bob 买 1 吃一半
	createOrder(t, ctx, cli, aliceKey, sellOrderId, "sell", price, "2", uint64(time.Now().UnixNano()))
	waitFor(t, 15*time.Second, "redis order status SENT (maker)", func() (bool, error) {
		m, err := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyOrder, alice, sellOrderId), "status")
		if err != nil {
			return false, nil
		}
		return m == "SENT", nil
	})
	time.Sleep(1 * time.Second) // 撮合入簿缓冲
	createOrder(t, ctx, cli, bobKey, buyOrderId, "buy", price, "1", uint64(time.Now().UnixNano()))

	// 等部分成交：alice 订单 remain=1、PARTIAL_FILLED
	waitFor(t, 30*time.Second, "partial filled (remain 1)", func() (bool, error) {
		row, err := orderDAO.FindByOrderId(ctx, sellOrderId)
		if err != nil {
			return false, nil
		}
		return row.RemainAmount.String() == "1" && row.Status == consts.OrderStatusPartialFilled, nil
	})

	// 等清算完成（clear_status=CLEARED）：清算 Lua 同步扣减冻结记录余量后才有中间态
	waitFor(t, 30*time.Second, "trade cleared", func() (bool, error) {
		row, err := tradeDAO.FindByTakerMaker(ctx, buyOrderId, sellOrderId)
		if err != nil {
			return false, nil
		}
		return row.ClearStatus == int16(consts.TradeClearStatusCleared), nil
	})
	// 中间态断言：冻结 2-1=1，available 10-2=8；成交所得 TOKENB 净额 = price*1 - maker费
	aliceA := balanceOf(ctx, rdb, alice, "TOKENA")
	if hgetDecimal(aliceA, "settled_available").String() != "8" ||
		hgetDecimal(aliceA, "settled_frozen").String() != "1" {
		t.Fatalf("pre-cancel balance = %v, want available 8 / frozen 1", aliceA)
	}
	aliceB := balanceOf(ctx, rdb, alice, "TOKENB")
	wantBought := mustDecimal(price).Sub(mustDecimal(price).Mul(mustDecimal("0.001")))
	// HINCRBYFLOAT 浮点累积尾差（如 ...00000153）：金额比较用 1e-9 容差。
	// 已知隐患：余额字段靠 HINCRBYFLOAT 做资金运算，长期应转整数最小单位或 decimal
	tolerance := mustDecimal("0.000000001")
	gotBought := hgetDecimal(aliceB, "pending_available")
	if gotBought.Sub(wantBought).Abs().Cmp(tolerance) > 0 {
		t.Fatalf("alice TOKENB pending_available = %s, want %s (±1e-9)", gotBought.String(), wantBought.String())
	}

	// 取消（SENT → 异步路径）
	resp := cancelOrder(t, ctx, cli, aliceKey, sellOrderId)
	if resp.Status != consts.OrderStatusCancelRequested {
		t.Fatalf("unexpected cancel status: %s, want CANCEL_REQUESTED", resp.Status)
	}
	waitOrderStatusCANCELED(t, rdb, alice, sellOrderId)
	assertFreezeGone(t, ctx, rdb, alice, sellOrderId)

	// 解冻余量 1：available 8 → 9，frozen 1 → 0
	aliceA = balanceOf(ctx, rdb, alice, "TOKENA")
	if hgetDecimal(aliceA, "settled_available").String() != "9" {
		t.Fatalf("settled_available = %s, want 9 (unfreeze remainder 1)", aliceA["settled_available"])
	}
	if hgetDecimal(aliceA, "settled_frozen").String() != "0" {
		t.Fatalf("settled_frozen = %s, want 0", aliceA["settled_frozen"])
	}
	row, err := orderDAO.FindByOrderId(ctx, sellOrderId)
	if err != nil {
		t.Fatalf("find order: %v", err)
	}
	if row.Status != consts.OrderStatusCanceled || row.RemainAmount.String() != "1" {
		t.Fatalf("db order status = %s, remain = %s, want CANCELED / 1", row.Status, row.RemainAmount.String())
	}
	// bob 订单正常完全成交，成交链路不受取消影响
	bobRow, err := orderDAO.FindByOrderId(ctx, buyOrderId)
	if err != nil || bobRow.Status != consts.OrderStatusFilled {
		t.Fatalf("bob order should stay FILLED, err: %v, status: %v", err, bobRow)
	}
	_, err = tradeDAO.FindByTakerMaker(ctx, buyOrderId, sellOrderId)
	if err != nil {
		t.Fatalf("trade row should exist: %v", err)
	}
}

// TestCancelDuplicateAndMissing 幂等与异常：重复取消返回 CANCELED（duplicate 幂等）、
// 取消不存在的订单返回 NotFound
func TestCancelDuplicateAndMissing(t *testing.T) {
	ctx := context.Background()
	rdb := newRdb(t)
	cli := newTradeClient(t)
	db, err := dao.NewDB(testDSN)
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	orderDAO := dao.NewOrderDAO(db)

	runID := strconv.FormatInt(time.Now().UnixNano(), 10)
	walletKey, wallet := mustTestWallet("CANCEL_DUP_" + runID)
	orderId := testOrderPrefix + "CANCEL_DUP_" + runID

	deposit(t, ctx, rdb, wallet, "TOKENA", mustDecimal("10"), runID)
	createOrder(t, ctx, cli, walletKey, orderId, "sell", "80000", "3", uint64(time.Now().UnixNano()))
	waitFor(t, 15*time.Second, "order_tab row", func() (bool, error) {
		_, err := orderDAO.FindByOrderId(ctx, orderId)
		return err == nil, nil
	})
	waitFor(t, 15*time.Second, "redis order status SENT", func() (bool, error) {
		m, err := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyOrder, wallet, orderId), "status")
		if err != nil {
			return false, nil
		}
		return m == "SENT", nil
	})
	time.Sleep(1 * time.Second) // 撮合入簿缓冲

	// 第一次取消（异步路径）→ 等闭环
	resp := cancelOrder(t, ctx, cli, walletKey, orderId)
	if resp.Status != consts.OrderStatusCancelRequested {
		t.Fatalf("first cancel status = %s, want CANCEL_REQUESTED", resp.Status)
	}
	waitOrderStatusCANCELED(t, rdb, wallet, orderId)

	// 第二次取消（重复请求）→ duplicate 幂等，仍返回 CANCELED
	resp2 := cancelOrder(t, ctx, cli, walletKey, orderId)
	if resp2.Status != consts.OrderStatusCanceled {
		t.Fatalf("duplicate cancel status = %s, want CANCELED", resp2.Status)
	}

	// 取消不存在的订单（带有效签名）→ NotFound
	missOrderId := testOrderPrefix + "NOT_EXISTS_" + runID
	missSig, sigErr := testSigClient.SignCancel(walletKey, tradesig.CancelParams{Wallet: wallet, OrderID: missOrderId})
	if sigErr != nil {
		t.Fatalf("sign cancel missing: %v", sigErr)
	}
	rpcCtx := metadata.NewOutgoingContext(ctx, metadata.Pairs("wallet", wallet))
	_, err = cli.CancelOrder(rpcCtx, &tradesvrclient.CancelOrderRequest{
		OrderId: missOrderId, Signature: missSig})
	if err == nil {
		t.Fatalf("cancel missing order should fail with NotFound")
	}
}

// TestCancelFilledOrderRejectCancel 完全成交后的取消（终态保护）：
// 成交清算会把 Redis 订单状态同步置 FILLED（mark_order_traded，与手续费/余额
// 增减并列的清算分支）；取消 FILLED 订单被 cancel_order Lua 拒绝（{ok='filled'}），
// 接口返回真实状态 FILLED，订单状态不被改写、不解冻（冻结余量已为 0，无资金动作）。
func TestCancelFilledOrderRejectCancel(t *testing.T) {
	ctx := context.Background()
	rdb := newRdb(t)
	cli := newTradeClient(t)
	db, err := dao.NewDB(testDSN)
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	orderDAO := dao.NewOrderDAO(db)

	runID := strconv.FormatInt(time.Now().UnixNano(), 10)
	aliceKey, alice := mustTestWallet("CANCEL_F_A_" + runID)
	bobKey, bob := mustTestWallet("CANCEL_F_B_" + runID)
	sellOrderId := testOrderPrefix + "CANCEL_F_S_" + runID
	buyOrderId := testOrderPrefix + "CANCEL_F_B_" + runID

	price := uniquePrice(t, rdb)
	deposit(t, ctx, rdb, alice, "TOKENA", mustDecimal("10"), runID)
	deposit(t, ctx, rdb, bob, "TOKENB", mustDecimal("1000000"), runID)
	createOrder(t, ctx, cli, aliceKey, sellOrderId, "sell", price, "1", uint64(time.Now().UnixNano()))
	waitFor(t, 15*time.Second, "redis order status SENT (maker)", func() (bool, error) {
		m, err := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyOrder, alice, sellOrderId), "status")
		if err != nil {
			return false, nil
		}
		return m == "SENT", nil
	})
	time.Sleep(1 * time.Second)
	createOrder(t, ctx, cli, bobKey, buyOrderId, "buy", price, "1", uint64(time.Now().UnixNano()))
	waitFor(t, 30*time.Second, "order filled", func() (bool, error) {
		row, err := orderDAO.FindByOrderId(ctx, sellOrderId)
		if err != nil {
			return false, nil
		}
		return row.Status == consts.OrderStatusFilled, nil
	})

	// Redis 状态已被清算同步为 FILLED（成交回写，不再是 SENT）
	waitFor(t, 10*time.Second, "redis order status FILLED", func() (bool, error) {
		m, err := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyOrder, alice, sellOrderId), "status")
		if err != nil {
			return false, nil
		}
		return m == consts.OrderStatusFilled, nil
	})

	// 取消被终态保护拒绝：返回真实状态 FILLED，状态不被改写
	resp := cancelOrder(t, ctx, cli, aliceKey, sellOrderId)
	if resp.Status != consts.OrderStatusFilled {
		t.Fatalf("cancel filled order status = %s, want FILLED (rejected)", resp.Status)
	}
	rec := orderRecord(t, ctx, rdb, alice, sellOrderId)
	if rec["status"] != consts.OrderStatusFilled {
		t.Fatalf("order status = %s, want still FILLED (terminal state protected)", rec["status"])
	}
	bal := balanceOf(ctx, rdb, alice, "TOKENA")
	if hgetDecimal(bal, "settled_frozen").String() != "0" {
		t.Fatalf("settled_frozen = %s, want 0 (fully traded, freeze drained)", bal["settled_frozen"])
	}
}
