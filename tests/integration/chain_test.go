//go:build integration

// 全链路集成测试：下单(gRPC) → redis outbox → order_tab → 撮合(Redis Stream) →
// match_trade(Kafka) → 成交清算 → trade_tab/trade_clear_tab/order_tab/余额断言。
//
// 前置条件：
//  1. redis(6379)、PostgreSQL(5432)、kafka(9092) 已启动，match_trade 主题已创建
//  2. trade-svr(127.0.0.1:8081) 与 match-svr 已运行（Markets 含 BTC-USDC）
//
// 运行：go test -tags integration ./tests/integration/ -v -run TestOrderToTradeChain -count=1
package integration

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/lua"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc/metadata"
	"hybrid-ex/service/trade-svr/tradesvrclient"
)

// ===== 测试数据专用前缀（一眼可识别是测试数据）=====
const (
	testWalletPrefix = "TEST_WALLET_"
	testOrderPrefix  = "TEST_ORDER_"
	testDepositTTL   = 1 * time.Hour
	testDSN          = "host=127.0.0.1 port=5432 user=postgres dbname=hybrid_ex sslmode=disable TimeZone=Asia/Shanghai"
	testMarket       = "BTC-USDC"
)

func newRdb(t *testing.T) *redis.Redis {
	t.Helper()
	return redis.MustNewRedis(redis.RedisConf{Host: "127.0.0.1:6379", Type: "node"})
}

func newTradeClient(t *testing.T) tradesvrclient.TradeSvr {
	t.Helper()
	cli := zrpc.MustNewClient(zrpc.RpcClientConf{
		Endpoints: []string{"127.0.0.1:8081"},
		NonBlock:  true,
	})
	return tradesvrclient.NewTradeSvr(cli)
}

// deposit 给测试钱包充值（入 settled_available），幂等键带 runID 防跨轮冲突
func deposit(t *testing.T, ctx context.Context, rdb *redis.Redis, wallet, token string, amount decimal.Decimal, runID string) {
	t.Helper()
	idem := fmt.Sprintf("TEST_DEPOSIT_%s_%s_%s", wallet, token, runID)
	err := lua.Deposit(ctx, rdb, fmt.Sprintf(consts.RedisKeyBalance, wallet, token),
		lua.FieldSettledAvailable, amount, idem, testDepositTTL)
	if err != nil {
		t.Fatalf("deposit %s %s: %v", wallet, token, err)
	}
}

// createOrder 调 trade-svr 下单（wallet 走 gRPC metadata）
func createOrder(t *testing.T, ctx context.Context, cli tradesvrclient.TradeSvr,
	wallet, orderId, side, price, amount string, nonce uint64) {
	t.Helper()
	rpcCtx := metadata.NewOutgoingContext(ctx, metadata.Pairs("wallet", wallet))
	resp, err := cli.CreateOrder(rpcCtx, &tradesvrclient.CreateOrderRequest{
		OrderId:   orderId,
		Market:    testMarket,
		Side:      side,
		Type:      "limit",
		Price:     price,
		Amount:    amount,
		Nonce:     nonce,
		Signature: "TEST_SIGNATURE",
	})
	if err != nil {
		t.Fatalf("create order %s: %v", orderId, err)
	}
	if resp.Status != "PENDING" {
		t.Fatalf("order %s unexpected status: %s", orderId, resp.Status)
	}
}

// waitFor 轮询等待条件成立，超时 Fatal
func waitFor(t *testing.T, timeout time.Duration, what string, cond func() (bool, error)) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		ok, err := cond()
		if err != nil {
			t.Fatalf("%s: check err: %v", what, err)
		}
		if ok {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("timeout(%v) waiting for %s", timeout, what)
}

func mustDecimal(s string) decimal.Decimal {
	d, _ := decimal.NewFromString(s)
	return d
}

func hgetDecimal(m map[string]string, field string) decimal.Decimal {
	return mustDecimal(m[field])
}

func balanceOf(ctx context.Context, rdb *redis.Redis, wallet, token string) map[string]string {
	m, err := rdb.HgetallCtx(ctx, fmt.Sprintf(consts.RedisKeyBalance, wallet, token))
	if err != nil {
		return map[string]string{}
	}
	return m
}

func TestOrderToTradeChain(t *testing.T) {
	ctx := context.Background()
	rdb := newRdb(t)
	// 幂等加载 lua functions（trade-svr 启动也会加载，双保险）
	if err := lua.LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load lua functions: %v", err)
	}
	cli := newTradeClient(t)

	db, err := dao.NewDB(testDSN)
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	tradeDAO := dao.NewTradeDAO(db)
	opDAO := dao.NewClearOpDAO(db)
	orderDAO := dao.NewOrderDAO(db)

	// 每轮独立 runID：钱包/订单号不与历史轮次重叠，余额可做绝对值断言
	runID := strconv.FormatInt(time.Now().UnixNano(), 10)
	alice := testWalletPrefix + "ALICE_" + runID
	bob := testWalletPrefix + "BOB_" + runID
	sellOrderId := testOrderPrefix + "SELL_" + runID
	buyOrderId := testOrderPrefix + "BUY_" + runID

	// 手续费账户跨轮累积，断言差值
	feeUSDCBefore, _ := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyFee, "USDC"), "balance")
	feeBTCBefore, _ := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyFee, "BTC"), "balance")

	// ===== 1. 充值测试资金 =====
	deposit(t, ctx, rdb, alice, "BTC", mustDecimal("10"), runID)
	deposit(t, ctx, rdb, bob, "USDC", mustDecimal("1000000"), runID)

	// ===== 2. 下单：alice 限价卖 1 BTC @ 50000（maker），bob 限价买 1 BTC @ 50000（taker）=====
	// outbox 全局队列 FIFO + 撮合单分区顺序消费：maker 先入簿，taker 后到必成交
	createOrder(t, ctx, cli, alice, sellOrderId, "sell", "50000", "1", uint64(time.Now().UnixNano()))
	createOrder(t, ctx, cli, bob, buyOrderId, "buy", "50000", "1", uint64(time.Now().UnixNano()))

	// ===== 3. 等 outbox relay 落库 order_tab（两行）=====
	waitFor(t, 15*time.Second, "order_tab rows", func() (bool, error) {
		_, err1 := orderDAO.FindByOrderId(ctx, sellOrderId)
		_, err2 := orderDAO.FindByOrderId(ctx, buyOrderId)
		return err1 == nil && err2 == nil, nil
	})

	// ===== 4. 等撮合 + kafka + 成交消费：trade_tab 出现该订单对的成交 =====
	var trade *dao.Trade
	waitFor(t, 30*time.Second, "trade_tab row", func() (bool, error) {
		row, err := tradeDAO.FindByTakerMaker(ctx, buyOrderId, sellOrderId)
		if err != nil {
			return false, nil // 未成交继续等
		}
		trade = row
		return true, nil
	})
	if trade.Price.String() != "50000" || trade.Amount.String() != "1" || trade.QuoteAmount.String() != "50000" {
		t.Fatalf("unexpected trade fields, price: %s, amount: %s, quote: %s",
			trade.Price.String(), trade.Amount.String(), trade.QuoteAmount.String())
	}

	// ===== 5. 等三个清算操作全部完成 + 成交总状态推进到清算完成 =====
	waitFor(t, 15*time.Second, "trade_clear_tab 3 ops", func() (bool, error) {
		cnt, err := opDAO.CountByTrade(ctx, trade.TradeID)
		if err != nil {
			return false, err
		}
		return cnt == 3, nil
	})
	waitFor(t, 15*time.Second, "trade clear_status=CLEARED", func() (bool, error) {
		row, err := tradeDAO.FindByTakerMaker(ctx, buyOrderId, sellOrderId)
		if err != nil {
			return false, err
		}
		return row.ClearStatus == int16(consts.TradeClearStatusCleared), nil
	})

	// ===== 6. 订单回写断言：双方订单全部成交（剩余 0、FILLED）=====
	for _, oid := range []string{sellOrderId, buyOrderId} {
		o, err := orderDAO.FindByOrderId(ctx, oid)
		if err != nil {
			t.Fatalf("find order %s: %v", oid, err)
		}
		if o.RemainAmount.String() != "0" || o.Status != consts.OrderStatusFilled {
			t.Fatalf("order %s not filled, remain: %s, status: %s", oid, o.RemainAmount.String(), o.Status)
		}
	}

	// ===== 7. 余额断言（新钱包，绝对值）=====
	// alice(maker 卖方)：1 BTC 冻结被扣（settled_available 10→9），买入 USDC 净额 50000-50(maker费0.1%)=49950 入 pending
	aliceBTC := balanceOf(ctx, rdb, alice, "BTC")
	aliceUSDC := balanceOf(ctx, rdb, alice, "USDC")
	if hgetDecimal(aliceBTC, "settled_available").String() != "9" {
		t.Fatalf("alice BTC settled_available = %s, want 9", aliceBTC["settled_available"])
	}
	if hgetDecimal(aliceBTC, "settled_frozen").String() != "0" {
		t.Fatalf("alice BTC settled_frozen = %s, want 0", aliceBTC["settled_frozen"])
	}
	if hgetDecimal(aliceUSDC, "pending_available").String() != "49950" {
		t.Fatalf("alice USDC pending_available = %s, want 49950", aliceUSDC["pending_available"])
	}
	// bob(taker 买方)：50000 USDC 冻结被扣，买入 BTC 净额 1-0.002(taker费0.2%)=0.998 入 pending
	bobBTC := balanceOf(ctx, rdb, bob, "BTC")
	bobUSDC := balanceOf(ctx, rdb, bob, "USDC")
	if hgetDecimal(bobUSDC, "settled_available").String() != "950000" {
		t.Fatalf("bob USDC settled_available = %s, want 950000", bobUSDC["settled_available"])
	}
	if hgetDecimal(bobUSDC, "settled_frozen").String() != "0" {
		t.Fatalf("bob USDC settled_frozen = %s, want 0", bobUSDC["settled_frozen"])
	}
	if hgetDecimal(bobBTC, "pending_available").String() != "0.998" {
		t.Fatalf("bob BTC pending_available = %s, want 0.998", bobBTC["pending_available"])
	}

	// ===== 8. 手续费入账断言（全局账户，差值下限）=====
	// 手续费账户为全局累积账户：此前中断轮次残留的清算中成交（由补偿扫描续作）
	// 也会在本轮窗口内入账，因此断言差值 >= 本笔期望值；单笔不重复入账由
	// trade_clear_tab 操作行 + Redis 幂等键保证
	feeUSDCAfter, _ := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyFee, "USDC"), "balance")
	feeBTCAfter, _ := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyFee, "BTC"), "balance")
	feeUSDCDiff := hgetDecimal(map[string]string{"balance": feeUSDCAfter}, "balance").Sub(mustDecimal(feeUSDCBefore))
	feeBTCDiff := hgetDecimal(map[string]string{"balance": feeBTCAfter}, "balance").Sub(mustDecimal(feeBTCBefore))
	if feeUSDCDiff.Cmp(mustDecimal("50")) < 0 {
		t.Fatalf("fee USDC diff = %s, want >= 50", feeUSDCDiff.String())
	}
	if feeBTCDiff.Cmp(mustDecimal("0.002")) < 0 {
		t.Fatalf("fee BTC diff = %s, want >= 0.002", feeBTCDiff.String())
	}

	t.Logf("chain test passed, tradeId: %v, sell: %s, buy: %s", trade.TradeID, sellOrderId, buyOrderId)
}
