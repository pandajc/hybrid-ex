//go:build integration

// 快照恢复集成测试：验证撮合引擎重启后能从 Redis 快照恢复订单簿内存。
// 分两个阶段由外部编排（中间需重启 match-svr）：
//  1. TestSnapshotRestorePhase1_MakeRestingOrder：挂一笔不会成交的卖单（价格
//     远离盘口），等待快照记录该挂单，订单号写入 redis 供阶段2 读取
//  2. TestSnapshotRestorePhase2_TradeAfterRestart：（外部重启 match-svr 后执行）
//     下对手买单，断言成交的 maker 正是阶段1 那笔恢复回来的挂单
package integration

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/metadata"
	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/lua"
	"hybrid-ex/common/tradesig"
	"hybrid-ex/service/trade-svr/tradesvrclient"
)

// 阶段间共享的固定标识（不带 runID，跨阶段/跨重启可复用）
const (
	restoreSellKey = "TEST:restore:sell_order_id"
	// restorePrice 由 Phase1 运行时动态取盘口夹缝价（固定 60000 会与 seed 盘口价位
	// 撞车，成交对被 seed 挂单干扰）；Phase2 断言从 trade 行反读，不再依赖常量
)

// 阶段间共享的钱包：名字固定 → 地址/私钥确定（跨进程派生一致，Phase2 可用同一
// 私钥为 Phase1 的挂单签名撤单）
var (
	restoreAliceKey, restoreAlice = mustTestWallet("RESTORE_ALICE")
	restoreBobKey, restoreBob     = mustTestWallet("RESTORE_BOB")
)

func TestSnapshotRestorePhase1_MakeRestingOrder(t *testing.T) {
	ctx := context.Background()
	rdb := newRdb(t)
	if err := lua.LoadZero(ctx, rdb); err != nil {
		t.Fatalf("load lua functions: %v", err)
	}
	cli := newTradeClient(t)

	runID := strconv.FormatInt(time.Now().UnixNano(), 10)
	sellOrderId := testOrderPrefix + "RESTORE_SELL_" + runID

	deposit(t, ctx, rdb, restoreAlice, "TOKENA", mustDecimal("10"), "P1_"+runID)
	// 挂单价取盘口夹缝中点（高于买盘/低于卖盘）→ 不与现存挂单成交，留在订单簿等待快照；
	// 价格同时写入 redis 供 Phase2 断言（跨重启传递）
	restorePrice := uniquePrice(t, rdb)
	createOrder(t, ctx, cli, restoreAliceKey, sellOrderId, "sell", restorePrice, "2", uint64(time.Now().UnixNano()))

	// 等快照记录该挂单：asks 里出现该价格档位
	waitFor(t, 20*time.Second, "snapshot with resting ask "+restorePrice, func() (bool, error) {
		raw, err := rdb.LindexCtx(ctx, fmt.Sprintf(consts.RedisKeyOrderBookSnapshot, testMarket), 0)
		if err != nil {
			return false, nil // 快照可能还没产生，继续等
		}
		return strings.Contains(raw, restorePrice), nil
	})
	if _, err := rdb.DoCtx(ctx, "set", "TEST:restore:price", restorePrice); err != nil {
		t.Fatalf("save restore price: %v", err)
	}

	// 订单号写给阶段2（通过 redis 传递，跨进程/重启不丢）
	if _, err := rdb.DoCtx(ctx, "set", restoreSellKey, sellOrderId); err != nil {
		t.Fatalf("save sell order id: %v", err)
	}
	t.Logf("phase1 done, resting order: %s", sellOrderId)
}

func TestSnapshotRestorePhase2_TradeAfterRestart(t *testing.T) {
	ctx := context.Background()
	rdb := newRdb(t)
	cli := newTradeClient(t)
	db, err := dao.NewDB(testDSN)
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	tradeDAO := dao.NewTradeDAO(db)

	// 读取阶段1 的挂单订单号
	raw, err := rdb.DoCtx(ctx, "get", restoreSellKey)
	if err != nil {
		t.Fatalf("get sell order id: %v", err)
	}
	sellOrderId, ok := raw.(string)
	if !ok || sellOrderId == "" {
		t.Fatalf("no sell order id found, run phase1 first")
	}

	runID := strconv.FormatInt(time.Now().UnixNano(), 10)
	buyOrderId := testOrderPrefix + "RESTORE_BUY_" + runID
	// 挂单价从 redis 读（Phase1 写入，跨重启传递）
	PriceRaw, err := rdb.DoCtx(ctx, "get", "TEST:restore:price")
	if err != nil {
		t.Fatalf("read restore price: %v", err)
	}
	restorePriceStr, _ := PriceRaw.(string)
	if restorePriceStr == "" {
		t.Fatalf("restore price not found, run phase1 first")
	}
	deposit(t, ctx, rdb, restoreBob, "TOKENB", mustDecimal("200000"), "P2_"+runID)
	// 买 1 @ 挂单价：应与恢复回来的挂单成交（taker 吃 1，maker 剩 1）
	defer func() {
		// 残单清理（尽力，带签名）：Phase1 挂 2 个只成交 1 个，剩余 1 个挂在簿上会污染后续 seed 的盘口
		mctx := metadata.NewOutgoingContext(ctx, metadata.Pairs("wallet", restoreAlice))
		sigA, _ := testSigClient.SignCancel(restoreAliceKey, tradesig.CancelParams{Wallet: restoreAlice, OrderID: sellOrderId})
		_, _ = cli.CancelOrder(mctx, &tradesvrclient.CancelOrderRequest{OrderId: sellOrderId, Signature: sigA})
	}()
	createOrder(t, ctx, cli, restoreBobKey, buyOrderId, "buy", restorePriceStr, "1", uint64(time.Now().UnixNano()))

	// 断言成交产生，且 maker 正是阶段1 那笔（重启前挂的、从快照恢复回来的挂单）
	var trade *dao.Trade
	waitFor(t, 30*time.Second, "trade with restored maker", func() (bool, error) {
		row, err := tradeDAO.FindByTakerMaker(ctx, buyOrderId, sellOrderId)
		if err != nil {
			return false, nil // 未成交继续等
		}
		trade = row
		return true, nil
	})
	waitFor(t, 15*time.Second, "trade cleared", func() (bool, error) {
		row, err := tradeDAO.FindByTakerMaker(ctx, buyOrderId, sellOrderId)
		if err != nil {
			return false, err
		}
		return row.ClearStatus == int16(consts.TradeClearStatusCleared), nil
	})

	if trade.Price.String() != restorePriceStr || trade.Amount.String() != "1" {
		t.Fatalf("unexpected trade fields, price: %s, amount: %s", trade.Price.String(), trade.Amount.String())
	}
	t.Logf("snapshot restore verified, tradeId: %v, maker(restored): %s", trade.TradeID, trade.MakerOrderID)
}
