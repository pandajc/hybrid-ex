//go:build integration

// 结算上链全链路集成测试（此前未覆盖的主干，PROGRESS P2 #8）：
// 链上充值入账 → 下单 → 撮合成交 → 清算 → SettlementScanner 组批（batchId 确定性
// 生成）→ operator EIP-712 签名 → eth_call 模拟 → batchSettle 交易 → WaitMined
// → settle_batch_tab SUBMITTED → BlockScanner BatchSettleEvent → settle_done
// → SettleDoneConsumer：trade settle_status=1 / settled_at 回填 / Redis 订单
// SETTLED / 余额 pending → settled。
//
// 前置：三服务已运行（trade-svr / match-svr / chain-svr），anvil 已部署，
// operator = anvil #0（根 .env）。运行：
//
//	go test -tags integration ./tests/integration/ -v -run TestSettleEndToEnd -count=1
package integration

import (
	"context"
	"fmt"
	"testing"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/lua"

	"gorm.io/gorm"
)

// findBatchByTrade settle_batch_tab 按 tradeId JSONB 包含查询（批次重组后批次 ID
// 会变，以成交归属定位批次而非固定 batchId）。同一成交可能命中多行（剥离重组的
// FAILED 旧批次 + SUBMITTED 新批次），优先 SUBMITTED，其次 PREPARED，最后 FAILED
func findBatchByTrade(ctx context.Context, db *gorm.DB, tradeId int64) (*dao.SettleBatch, error) {
	var rows []*dao.SettleBatch
	err := db.WithContext(ctx).Raw(
		"SELECT * FROM settle_batch_tab WHERE trade_ids @> ?::jsonb LIMIT 10",
		fmt.Sprintf("[%d]", tradeId),
	).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	rank := func(b *dao.SettleBatch) int {
		switch consts.SettleBatchStatus(b.Status) {
		case consts.SettleBatchStatusSubmitted:
			return 0
		case consts.SettleBatchStatusPrepared:
			return 1
		default:
			return 2
		}
	}
	if len(rows) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	best := rows[0]
	for _, b := range rows[1:] {
		if rank(b) < rank(best) {
			best = b
		}
	}
	return best, nil
}

func TestSettleEndToEnd(t *testing.T) {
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

	ethCli := e2eDial(t)
	deployer := e2eDeployer(t)

	// 每轮独立 runID：钱包/订单号不与历史轮次重叠，余额可做绝对值断言
	runID := fmt.Sprintf("%d", time.Now().UnixNano())
	aliceKey, alice := mustTestWallet("SETTLE_ALICE_" + runID)
	bobKey, bob := mustTestWallet("SETTLE_BOB_" + runID)

	// ===== 1. 链上充值（DepositEvent → 扫块 → balance_flow → Redis 入账）=====
	// 充值链路端到端覆盖：不用 lua.Deposit 直接入账，等扫描链路把 settled_available 充进 Redis
	e2eFundOnChain(t, ctx, ethCli, deployer, aliceKey, e2eTokenA, mustDecimal("10").Shift(18).BigInt())
	e2eFundOnChain(t, ctx, ethCli, deployer, bobKey, e2eTokenB, mustDecimal("1000000").Shift(18).BigInt())
	waitFor(t, 60*time.Second, "alice on-chain deposit credited (TOKENA=10)", func() (bool, error) {
		m := balanceOf(ctx, rdb, alice, "TOKENA")
		return hgetDecimal(m, "settled_available").Equal(mustDecimal("10")), nil
	})
	waitFor(t, 60*time.Second, "bob on-chain deposit credited (TOKENB=1000000)", func() (bool, error) {
		m := balanceOf(ctx, rdb, bob, "TOKENB")
		return hgetDecimal(m, "settled_available").Equal(mustDecimal("1000000")), nil
	})

	// ===== 2. 下单成交清算（同价互吃：alice maker 卖 / bob taker 买）=====
	price := uniquePrice(t, rdb)
	sellOrderId := testOrderPrefix + "SETTLE_SELL_" + runID
	buyOrderId := testOrderPrefix + "SETTLE_BUY_" + runID
	createOrder(t, ctx, cli, aliceKey, sellOrderId, "sell", price, "1", uint64(time.Now().UnixNano()))
	createOrder(t, ctx, cli, bobKey, buyOrderId, "buy", price, "1", uint64(time.Now().UnixNano()))

	var trade *dao.Trade
	waitFor(t, 30*time.Second, "trade_tab row", func() (bool, error) {
		row, err := tradeDAO.FindByTakerMaker(ctx, buyOrderId, sellOrderId)
		if err != nil {
			return false, nil
		}
		trade = row
		return true, nil
	})
	waitFor(t, 15*time.Second, "trade_clear_tab 3 ops", func() (bool, error) {
		cnt, err := opDAO.CountByTrade(ctx, trade.TradeID)
		if err != nil {
			return false, err
		}
		return cnt == 3, nil
	})
	waitFor(t, 15*time.Second, "trade clear_status=CLEARED", func() (bool, error) {
		row, err := tradeDAO.FindByTradeID(ctx, trade.TradeID)
		if err != nil {
			return false, err
		}
		return row.ClearStatus == int16(consts.TradeClearStatusCleared), nil
	})
	t.Logf("trade cleared, tradeId: %v, price: %s", trade.TradeID, trade.Price.String())

	// ===== 3. 结算组批上链：批次 SUBMITTED（含 tx hash）=====
	// 重试/剥离重组会使批次 ID 变化，以成交归属定位批次
	var batch *dao.SettleBatch
	waitFor(t, 90*time.Second, "settle batch SUBMITTED with tx", func() (bool, error) {
		b, err := findBatchByTrade(ctx, db, trade.TradeID)
		if err != nil {
			return false, nil
		}
		if consts.SettleBatchStatus(b.Status) != consts.SettleBatchStatusSubmitted || b.TxHash == "" {
			return false, nil
		}
		batch = b
		return true, nil
	})
	t.Logf("batch submitted, batchId: %v, tx: %v", batch.BatchID, batch.TxHash)

	// ===== 4. settle_done 消费终态：成交/批次/订单/余额四路断言 =====
	waitFor(t, 60*time.Second, "trade settle_status=1 with batch_id", func() (bool, error) {
		row, err := tradeDAO.FindByTradeID(ctx, trade.TradeID)
		if err != nil {
			return false, err
		}
		return row.SettleStatus == 1 && row.BatchID == batch.BatchID, nil
	})
	waitFor(t, 60*time.Second, "batch settled_at backfilled", func() (bool, error) {
		b, err := findBatchByTrade(ctx, db, trade.TradeID)
		if err != nil {
			return false, err
		}
		return b.SettledAt > 0, nil
	})
	for _, oc := range [][2]string{{alice, sellOrderId}, {bob, buyOrderId}} {
		waitFor(t, 30*time.Second, "redis order status SETTLED, "+oc[1], func() (bool, error) {
			m, err := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyOrder, oc[0], oc[1]), "status")
			return err == nil && m == consts.OrderStatusSettled, nil
		})
	}

	// ===== 5. 余额断言（新钱包绝对值）：pending_available 已流转 settled_available =====
	boughtNet := mustDecimal(price).Sub(mustDecimal(price).Mul(mustDecimal("0.001"))) // maker 收到净额（0.1% 费）
	tol := mustDecimal("0.000000001")
	aliceTA := balanceOf(ctx, rdb, alice, "TOKENA")
	if hgetDecimal(aliceTA, "settled_available").String() != "9" {
		t.Fatalf("alice TOKENA settled_available = %s, want 9", aliceTA["settled_available"])
	}
	aliceTB := balanceOf(ctx, rdb, alice, "TOKENB")
	if got := hgetDecimal(aliceTB, "settled_available"); got.Sub(boughtNet).Abs().Cmp(tol) > 0 {
		t.Fatalf("alice TOKENB settled_available = %s, want %s", got.String(), boughtNet.String())
	}
	if got := hgetDecimal(aliceTB, "pending_available"); !got.IsZero() {
		t.Fatalf("alice TOKENB pending_available = %s, want 0 (settled moved)", got.String())
	}
	bobTA := balanceOf(ctx, rdb, bob, "TOKENA")
	wantBobTokenA := mustDecimal("1").Sub(mustDecimal("1").Mul(mustDecimal("0.002"))) // taker 费 0.2%
	if got := hgetDecimal(bobTA, "settled_available"); got.Sub(wantBobTokenA).Abs().Cmp(tol) > 0 {
		t.Fatalf("bob TOKENA settled_available = %s, want %s", got.String(), wantBobTokenA.String())
	}
	if got := hgetDecimal(bobTA, "pending_available"); !got.IsZero() {
		t.Fatalf("bob TOKENA pending_available = %s, want 0 (settled moved)", got.String())
	}
	bobTB := balanceOf(ctx, rdb, bob, "TOKENB")
	wantBobAvail := mustDecimal("1000000").Sub(mustDecimal(price))
	if got := hgetDecimal(bobTB, "settled_available"); got.Sub(wantBobAvail).Abs().Cmp(tol) > 0 {
		t.Fatalf("bob TOKENB settled_available = %s, want %s", got.String(), wantBobAvail.String())
	}
	t.Logf("settle e2e passed, tradeId: %v, batchId: %v, tx: %v", trade.TradeID, batch.BatchID, batch.TxHash)
}
