//go:build integration

// 可视化造数集成测试：从业务入口造一套干净的演示数据。
// 充值(lua.Deposit，链上入金入口未实现前的正确做法) → trade-svr CreateOrder
// 下单(gRPC) → relay → 撮合 → 成交 → 清算。严禁绕过接口直接向 Kafka 投递消息。
//
// 前置：redis/PG/kafka 已启动，trade-svr(127.0.0.1:8182)、match-svr 已运行；
// 环境已清空（PG 业务表、Redis ex:*、Kafka topic 重建）。
//
// 运行：go test -tags integration ./tests/integration/ -v -run TestSeedVisualization -count=1
package integration

import (
	"context"
	"crypto/ecdsa"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/lua"
	"hybrid-ex/common/tradesig"
	"hybrid-ex/service/trade-svr/tradesvrclient"

	"google.golang.org/grpc/metadata"
)

// seedMarket seed 专用市场：只有本用例在 TOKENC-TOKEND 上交易，盘口永远干净。
// TOKENA-TOKENB 的撮合内存簿会跨套件残留挂单，而 TestResetEnvironment 只清
// Redis 不清内存簿——同价位残单时间优先排在本轮挂单前面，市场单会先吃残单
// 产生毒成交（maker 记录已被 reset 清掉，清算 OrderNotFound 标 FAILED），
// 固定价 60000 的造数在套件里因此 flaky（详见 matchsvr.yaml Markets 注释）
const seedMarket = "TOKENC-TOKEND"

// seed 钱包固定命名（TEST_ 前缀，一眼可识别）；Deposit 幂等键用钱包+token 固定，
// 重复跑测试不重复充值；订单号带 runID 防重放
var (
	seedSellerKey, seedSeller = mustTestWallet("SEED_SELLER")
	seedBuyerKey, seedBuyer   = mustTestWallet("SEED_BUYER")
)

func TestSeedVisualization(t *testing.T) {
	ctx := context.Background()
	rdb := newRdb(t)
	if err := lua.LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load lua functions: %v", err)
	}
	cli := newTradeClient(t)

	db, err := dao.NewDB(testDSN)
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	orderDAO := dao.NewOrderDAO(db)

	runID := strconv.FormatInt(time.Now().UnixNano(), 10)

	// ===== 1. 充值（幂等，重复跑不叠加）=====
	// 幂等键带 runID：每轮独立充值（固定键跨轮只充一次，历史轮次残单的冻结
	// 会耗尽余额导致本轮挂单 insufficient balance）
	deposit(t, ctx, rdb, seedSeller, "TOKENC", mustDecimal("100"), "seed_"+runID)
	deposit(t, ctx, rdb, seedBuyer, "TOKEND", mustDecimal("10000000"), "seed_"+runID)

	// ===== 2. 挂双边限价单造盘口（价格错开，互不成交）=====
	// 卖侧 5 档：60000(2单) / 60050 / 60100 / 60150 / 60200
	// 买侧 4 档：59900(2单) / 59850 / 59800 / 59750
	type level struct {
		key                         *ecdsa.PrivateKey
		wallet, side, price, amount string
		count                       int
	}
	levels := []level{
		{seedSellerKey, seedSeller, "sell", "60000", "1.0", 2}, {seedSellerKey, seedSeller, "sell", "60050", "1.8", 1},
		{seedSellerKey, seedSeller, "sell", "60100", "2.2", 1}, {seedSellerKey, seedSeller, "sell", "60150", "0.6", 1},
		{seedSellerKey, seedSeller, "sell", "60200", "4.0", 1},
		{seedBuyerKey, seedBuyer, "buy", "59900", "2.0", 2}, {seedBuyerKey, seedBuyer, "buy", "59850", "2.5", 1},
		{seedBuyerKey, seedBuyer, "buy", "59800", "0.5", 1}, {seedBuyerKey, seedBuyer, "buy", "59750", "3.2", 1},
	}
	nonce := uint64(time.Now().UnixNano())
	type restingOrder struct {
		key     *ecdsa.PrivateKey
		wallet  string
		orderId string
	}
	var restingIds []restingOrder
	for i, lv := range levels {
		for j := 0; j < lv.count; j++ {
			oid := fmt.Sprintf("%sSEED_%s_%s_%s_%d_%d", testOrderPrefix, lv.side, lv.price, runID, i, j)
			nonce++
			createOrderInMarket(t, ctx, cli, lv.key, oid, seedMarket, lv.side, lv.price, lv.amount, nonce)
			restingIds = append(restingIds, restingOrder{key: lv.key, wallet: lv.wallet, orderId: oid})
		}
	}
	// 撤销全部残留挂单：seed 专用市场必须回到空盘口。残单跨套件被
	// TestResetEnvironment 清掉 Redis 记录后会成为毒成交源（内存簿不随 reset 清空）。
	// 显式函数 + defer 兜底：正常路径在终态断言前显式撤单，中途 Fatal 也尽力清理
	cancelResting := func() {
		for _, ro := range restingIds {
			mctx := metadata.NewOutgoingContext(ctx, metadata.Pairs("wallet", ro.wallet))
			sig, serr := testSigClient.SignCancel(ro.key, tradesig.CancelParams{Wallet: ro.wallet, OrderID: ro.orderId})
			if serr != nil {
				t.Logf("sign cancel %s: %v", ro.orderId, serr)
				continue
			}
			if _, cerr := cli.CancelOrder(mctx, &tradesvrclient.CancelOrderRequest{OrderId: ro.orderId, Signature: sig}); cerr != nil {
				t.Logf("cancel resting %s: %v", ro.orderId, cerr)
			}
		}
	}
	defer cancelResting()

	// ===== 3. 等全部挂单 relay 落库 order_tab =====
	waitFor(t, 60*time.Second, "all resting orders in order_tab", func() (bool, error) {
		for _, ro := range restingIds {
			if _, err := orderDAO.FindByOrderId(ctx, ro.orderId); err != nil {
				return false, nil
			}
		}
		return true, nil
	})

	// ===== 3.5 等撮合侧盘口就绪：深度快照（2s 一轮）里出现 60000 卖档 =====
	waitFor(t, 60*time.Second, "match book ready (snapshot has 60000 ask)", func() (bool, error) {
		raw, err := rdb.LindexCtx(ctx, fmt.Sprintf(consts.RedisKeyOrderBookSnapshot, seedMarket), 0)
		if err != nil {
			return false, nil
		}
		return strings.Contains(raw, "60000"), nil
	})

	// ===== 4. 市价买单吃穿 60000 档部分量 → 产生成交（taker=seedBuyer）=====
	// 盘口卖一 60000 共 2.0 TOKENA，吃 1.5 TOKENA，quote 支出 90000 TOKENB
	nonce++
	takerOrderId := fmt.Sprintf("%sSEED_MARKET_BUY_%s", testOrderPrefix, runID)
	rpcCtx := metadata.NewOutgoingContext(ctx, metadata.Pairs("wallet", seedBuyer))
	marketSig, sigErr := testSigClient.SignOrder(seedBuyerKey, tradesig.OrderParams{
		OrderID:   takerOrderId,
		Wallet:    seedBuyer,
		Market:    seedMarket,
		Side:      "buy",
		OrderType: "market",
		Price:     "",
		Amount:    "90000",
		Nonce:     nonce,
	})
	if sigErr != nil {
		t.Fatalf("sign market order: %v", sigErr)
	}
	if _, err := cli.CreateOrder(rpcCtx, &tradesvrclient.CreateOrderRequest{
		OrderId:   takerOrderId,
		Market:    seedMarket,
		Side:      "buy",
		Type:      "market",
		Price:     "",
		Amount:    "90000",
		Nonce:     nonce,
		Signature: marketSig,
	}); err != nil {
		t.Fatalf("create market order: %v", err)
	}

	// ===== 5. 断言成交与清算 =====
	// 按 taker 维度断言「存在至少一笔清算完成的成交」（不锁 maker、不锁第一笔）：
	// 全量套件中 TestResetEnvironment 会清空 Redis ex:* 订单记录，但撮合内存簿
	// 仍残留前序挂单——市场单会先吃到这些残量产生「毒成交」（maker 记录缺失，
	// OrderNotFoundTimeout 快速标 FAILED 排空，见 tradesvr.yaml Clear 注释）。
	// 毒成交是环境噪声，断言本轮 taker 有成交完成清算即可
	var trade *dao.Trade
	waitFor(t, 120*time.Second, "seed trade cleared (any fill of taker)", func() (bool, error) {
		var rows []*dao.Trade
		if err := db.WithContext(ctx).Raw(
			"SELECT * FROM trade_tab WHERE taker_order_id = ? AND clear_status = ? ORDER BY created_at LIMIT 1",
			takerOrderId, int16(consts.TradeClearStatusCleared),
		).Scan(&rows).Error; err != nil || len(rows) == 0 {
			return false, nil
		}
		trade = rows[0]
		return true, nil
	})

	// 收尾：显式撤单 + 等全部挂单到终态（CANCELED/FILLED），专用市场盘口清空，
	// 下一轮（含全量套件中 reset 之后）从空盘口开始，彻底消除毒成交
	cancelResting()
	waitFor(t, 90*time.Second, "all seed resting orders finalized", func() (bool, error) {
		for _, ro := range restingIds {
			st, err := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyOrder, ro.wallet, ro.orderId), "status")
			if err != nil || (st != consts.OrderStatusCanceled && st != consts.OrderStatusFilled) {
				return false, nil
			}
		}
		return true, nil
	})

	t.Logf("seed done: runID=%s, tradeId=%d price=%s amount=%s",
		runID, trade.TradeID, trade.Price.String(), trade.Amount.String())
}
