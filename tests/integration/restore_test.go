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

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/lua"
)

// 阶段间共享的固定标识（不带 runID，跨阶段/跨重启可复用）
const (
	restoreAlice   = "TEST_WALLET_RESTORE_ALICE"
	restoreBob     = "TEST_WALLET_RESTORE_BOB"
	restoreSellKey = "TEST:restore:sell_order_id"
	restorePrice   = "60000"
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

	deposit(t, ctx, rdb, restoreAlice, "BTC", mustDecimal("10"), "P1_"+runID)
	// 挂单价 60000 远离当前盘口（簿中无对手）→ 不成交，留在订单簿等待快照
	createOrder(t, ctx, cli, restoreAlice, sellOrderId, "sell", restorePrice, "2", uint64(time.Now().UnixNano()))

	// 等快照记录该挂单：asks 里出现 60000 档位
	waitFor(t, 20*time.Second, "snapshot with resting ask 60000", func() (bool, error) {
		raw, err := rdb.LindexCtx(ctx, fmt.Sprintf(consts.RedisKeyOrderBookSnapshot, testMarket), 0)
		if err != nil {
			return false, nil // 快照可能还没产生，继续等
		}
		return strings.Contains(raw, restorePrice), nil
	})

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
	deposit(t, ctx, rdb, restoreBob, "USDC", mustDecimal("200000"), "P2_"+runID)
	// 买 1 @ 60000：应与恢复回来的挂单成交（taker 吃 1，maker 剩 1）
	createOrder(t, ctx, cli, restoreBob, buyOrderId, "buy", restorePrice, "1", uint64(time.Now().UnixNano()))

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

	if trade.Price.String() != restorePrice || trade.Amount.String() != "1" {
		t.Fatalf("unexpected trade fields, price: %s, amount: %s", trade.Price.String(), trade.Amount.String())
	}
	t.Logf("snapshot restore verified, tradeId: %v, maker(restored): %s", trade.TradeID, trade.MakerOrderID)
}
