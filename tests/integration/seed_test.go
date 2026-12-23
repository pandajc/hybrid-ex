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
	tradeDAO := dao.NewTradeDAO(db)
	opDAO := dao.NewClearOpDAO(db)
	orderDAO := dao.NewOrderDAO(db)

	runID := strconv.FormatInt(time.Now().UnixNano(), 10)

	// ===== 1. 充值（幂等，重复跑不叠加）=====
	// 幂等键带 runID：每轮独立充值（固定键跨轮只充一次，历史轮次残单的冻结
	// 会耗尽余额导致本轮挂单 insufficient balance）
	deposit(t, ctx, rdb, seedSeller, "TOKENA", mustDecimal("100"), "seed_"+runID)
	deposit(t, ctx, rdb, seedBuyer, "TOKENB", mustDecimal("10000000"), "seed_"+runID)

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
	var restingIds []string
	for i, lv := range levels {
		for j := 0; j < lv.count; j++ {
			oid := fmt.Sprintf("%sSEED_%s_%s_%s_%d_%d", testOrderPrefix, lv.side, lv.price, runID, i, j)
			nonce++
			createOrder(t, ctx, cli, lv.key, oid, lv.side, lv.price, lv.amount, nonce)
			restingIds = append(restingIds, oid)
		}
	}

	// ===== 3. 等全部挂单 relay 落库 order_tab =====
	waitFor(t, 60*time.Second, "all resting orders in order_tab", func() (bool, error) {
		for _, oid := range restingIds {
			if _, err := orderDAO.FindByOrderId(ctx, oid); err != nil {
				return false, nil
			}
		}
		return true, nil
	})

	// ===== 3.5 等撮合侧盘口就绪：深度快照（2s 一轮）里出现 60000 卖档 =====
	waitFor(t, 60*time.Second, "match book ready (snapshot has 60000 ask)", func() (bool, error) {
		raw, err := rdb.LindexCtx(ctx, fmt.Sprintf(consts.RedisKeyOrderBookSnapshot, testMarket), 0)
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
		Market:    testMarket,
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
		Market:    testMarket,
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
	// 按 taker 断言成交发生（不锁 maker）：多轮测试的残单会先于本轮挂单被市价单
	// 吃掉（同档位 FIFO），第一笔成交的 maker 可能是历史轮次挂单
	var trade *dao.Trade
	waitFor(t, 120*time.Second, "seed trade in trade_tab", func() (bool, error) {
		row, err := tradeDAO.FindFirstByTaker(ctx, takerOrderId)
		if err != nil {
			if err.Error() != "record not found" {
				t.Logf("find seed trade err: %v", err)
			}
			return false, nil
		}
		trade = row
		return true, nil
	})
	waitFor(t, 120*time.Second, "trade clear_status=CLEARED", func() (bool, error) {
		row, err := tradeDAO.FindByTradeID(ctx, trade.TradeID)
		if err != nil {
			return false, nil
		}
		return int(row.ClearStatus) == int(consts.TradeClearStatusCleared), nil
	})
	waitFor(t, 120*time.Second, "trade_clear_tab 3 ops", func() (bool, error) {
		cnt, err := opDAO.CountByTrade(ctx, trade.TradeID)
		if err != nil {
			return false, err
		}
		return cnt == 3, nil
	})

	t.Logf("seed done: runID=%s, tradeId=%d price=%s amount=%s",
		runID, trade.TradeID, trade.Price.String(), trade.Amount.String())
}
