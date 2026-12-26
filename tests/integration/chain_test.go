//go:build integration

// 全链路集成测试：下单(gRPC) → redis outbox → order_tab → 撮合(Redis Stream) →
// match_trade(Kafka) → 成交清算 → trade_tab/trade_clear_tab/order_tab/余额断言。
//
// 前置条件：
//  1. redis(6379)、PostgreSQL(5432)、kafka(9092) 已启动，match_trade 主题已创建
//  2. trade-svr(127.0.0.1:8182) 与 match-svr 已运行（Markets 含 TOKENA-TOKENB）
//
// 运行：go test -tags integration ./tests/integration/ -v -run TestOrderToTradeChain -count=1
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

	"github.com/ethereum/go-ethereum/crypto"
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
	testMarket       = "TOKENA-TOKENB"
)

func newRdb(t *testing.T) *redis.Redis {
	t.Helper()
	return redis.MustNewRedis(redis.RedisConf{Host: "127.0.0.1:6379", Type: "node"})
}

func newTradeClient(t *testing.T) tradesvrclient.TradeSvr {
	t.Helper()
	cli := zrpc.MustNewClient(zrpc.RpcClientConf{
		Endpoints: []string{"127.0.0.1:8182"},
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

// createOrder 调 trade-svr 下单（默认 TOKENA-TOKENB 市场，其余见 createOrderInMarket）
func createOrder(t *testing.T, ctx context.Context, cli tradesvrclient.TradeSvr,
	key *ecdsa.PrivateKey, orderId, side, price, amount string, nonce uint64) {
	t.Helper()
	createOrderInMarket(t, ctx, cli, key, orderId, testMarket, side, price, amount, nonce)
}

// createOrderInMarket 指定市场下单（wallet 走 gRPC metadata，请求带 EIP-712 签名，
// 服务端验签失败将拒绝；expireAt=0 永不过期）
func createOrderInMarket(t *testing.T, ctx context.Context, cli tradesvrclient.TradeSvr,
	key *ecdsa.PrivateKey, orderId, market, side, price, amount string, nonce uint64) {
	t.Helper()
	wallet := walletOfKey(key)
	params := tradesig.OrderParams{
		OrderID:   orderId,
		Wallet:    wallet,
		Market:    market,
		Side:      side,
		OrderType: "limit",
		Price:     price,
		Amount:    amount,
		Nonce:     nonce,
	}
	sig, err := testSigClient.SignOrder(key, params)
	if err != nil {
		t.Fatalf("sign order %s: %v", orderId, err)
	}
	rpcCtx := metadata.NewOutgoingContext(ctx, metadata.Pairs("wallet", wallet))
	resp, err := cli.CreateOrder(rpcCtx, &tradesvrclient.CreateOrderRequest{
		OrderId:   orderId,
		Market:    market,
		Side:      side,
		Type:      "limit",
		Price:     price,
		Amount:    amount,
		Nonce:     nonce,
		Signature: sig,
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

// testSigVaultAddr 与 trade-svr etc/tradesvr.yaml 的 Sig.VaultAddr 保持同步，
// 合约重新部署后两处一起更新（contracts/script/Deploy.s.sol 输出）
const testSigVaultAddr = "0xDc64a140Aa3E981100a9becA4E685f962f0cF6C9"

// testSigClient 测试签名器（域参数与服务端配置一致，否则验签必失败）
var testSigClient = mustTestSigSigner()

func mustTestSigSigner() *tradesig.Signer {
	s, err := tradesig.NewSigner(tradesig.Config{ChainID: 31337, VaultAddr: testSigVaultAddr})
	if err != nil {
		panic("test sig signer invalid: " + err.Error())
	}
	return s
}

// mustTestWallet 按名字确定性派生测试钱包（私钥 + 小写 hex 地址）。wallet 必须
// 是合法 EVM 地址：下单/撤单按 EIP-712 签名恢复地址验签，占位字符串不再可用。
// 名字固定 → 地址固定（Redis 余额键稳定）；带 runID 的名字每轮产生新钱包
func mustTestWallet(name string) (*ecdsa.PrivateKey, string) {
	for i := 0; i < 64; i++ {
		hash := crypto.Keccak256([]byte("TEST_WALLET_KEY_" + name + "_" + strconv.Itoa(i)))
		key, err := crypto.ToECDSA(hash)
		if err == nil {
			return key, strings.ToLower(crypto.PubkeyToAddress(key.PublicKey).Hex())
		}
	}
	panic("derive test wallet " + name + ": exhausted retry")
}

// walletOfKey 从私钥取小写 hex 地址
func walletOfKey(key *ecdsa.PrivateKey) string {
	return strings.ToLower(crypto.PubkeyToAddress(key.PublicKey).Hex())
}

// hgetDecimal 读取 hash 字段的 token 金额：Redis 余额字段是 scale 10^8 整数字符串
// （common/lua.BalanceScale），转回人读 decimal 供断言使用（期望值写人读单位）
func hgetDecimal(m map[string]string, field string) decimal.Decimal {
	d, err := decimal.NewFromString(m[field])
	if err != nil {
		return decimal.Zero
	}
	return d.Shift(-8)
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
	aliceKey, alice := mustTestWallet("ALICE_" + runID)
	bobKey, bob := mustTestWallet("BOB_" + runID)
	sellOrderId := testOrderPrefix + "SELL_" + runID
	buyOrderId := testOrderPrefix + "BUY_" + runID

	// 动态唯一价格：高于所有现存挂单（seed 挂单只存在撮合内存簿、失败轮次残单），
	// 本用例 maker/taker 互相同价成交，不与任何现存挂单交叉
	price := uniquePrice(t, rdb)
	boughtNet := mustDecimal(price).Sub(mustDecimal(price).Mul(mustDecimal("0.001"))) // maker 收到净额（0.1% 费）
	paidQuote := mustDecimal(price)                                                   // bob 冻结 quote 总额

	// 手续费账户清零后断言绝对值：fee 账户是跨轮累积的全局 key，历史轮次残留
	// （含浮点时代的人读格式）会让差值断言失真；清零后本轮 credit_fee 只入账本笔
	if _, err := rdb.DelCtx(ctx, fmt.Sprintf(consts.RedisKeyFee, "TOKENB")); err != nil {
		t.Fatalf("del fee TOKENB: %v", err)
	}
	if _, err := rdb.DelCtx(ctx, fmt.Sprintf(consts.RedisKeyFee, "TOKENA")); err != nil {
		t.Fatalf("del fee TOKENA: %v", err)
	}
	feeTOKENBBefore, _ := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyFee, "TOKENB"), "balance")
	feeTOKENABefore, _ := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyFee, "TOKENA"), "balance")

	// ===== 1. 充值测试资金 =====
	deposit(t, ctx, rdb, alice, "TOKENA", mustDecimal("10"), runID)
	deposit(t, ctx, rdb, bob, "TOKENB", mustDecimal("1000000"), runID)

	// ===== 2. 下单：alice 限价卖 1 TOKENA @ 50000（maker），bob 限价买 1 TOKENA @ 50000（taker）=====
	// outbox 全局队列 FIFO + 撮合单分区顺序消费：maker 先入簿，taker 后到必成交
	createOrder(t, ctx, cli, aliceKey, sellOrderId, "sell", price, "1", uint64(time.Now().UnixNano()))
	createOrder(t, ctx, cli, bobKey, buyOrderId, "buy", price, "1", uint64(time.Now().UnixNano()))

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
	if trade.Price.String() != price || trade.Amount.String() != "1" || trade.QuoteAmount.String() != price {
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
	// alice(maker 卖方)：1 TOKENA 冻结被扣（10→9），买入 TOKENB 净额 = price - 0.1% 费 入 pending
	aliceTOKENA := balanceOf(ctx, rdb, alice, "TOKENA")
	aliceTOKENB := balanceOf(ctx, rdb, alice, "TOKENB")
	if hgetDecimal(aliceTOKENA, "settled_available").String() != "9" {
		t.Fatalf("alice TOKENA settled_available = %s, want 9", aliceTOKENA["settled_available"])
	}
	if hgetDecimal(aliceTOKENA, "settled_frozen").String() != "0" {
		t.Fatalf("alice TOKENA settled_frozen = %s, want 0", aliceTOKENA["settled_frozen"])
	}
	if got := hgetDecimal(aliceTOKENB, "pending_available"); got.Sub(boughtNet).Abs().Cmp(mustDecimal("0.000000001")) > 0 {
		t.Fatalf("alice TOKENB pending_available = %s, want %s", got.String(), boughtNet.String())
	}
	// bob(taker 买方)：price TOKENB 冻结被扣，买入 TOKENA 净额 1-0.002(taker费0.2%)=0.998 入 pending
	bobTOKENA := balanceOf(ctx, rdb, bob, "TOKENA")
	bobTOKENB := balanceOf(ctx, rdb, bob, "TOKENB")
	wantBobAvail := mustDecimal("1000000").Sub(paidQuote)
	if hgetDecimal(bobTOKENB, "settled_available").String() != wantBobAvail.String() {
		t.Fatalf("bob TOKENB settled_available = %s, want %s", bobTOKENB["settled_available"], wantBobAvail.String())
	}
	if hgetDecimal(bobTOKENB, "settled_frozen").String() != "0" {
		t.Fatalf("bob TOKENB settled_frozen = %s, want 0", bobTOKENB["settled_frozen"])
	}
	wantBobTokenA := mustDecimal("1").Sub(mustDecimal("1").Mul(mustDecimal("0.002")))
	if got := hgetDecimal(bobTOKENA, "pending_available"); got.Sub(wantBobTokenA).Abs().Cmp(mustDecimal("0.000000001")) > 0 {
		t.Fatalf("bob TOKENA pending_available = %s, want %s", got.String(), wantBobTokenA.String())
	}

	// ===== 8. 手续费入账断言（全局账户，差值下限）=====
	// 手续费账户为全局累积账户：此前中断轮次残留的清算中成交（由补偿扫描续作）
	// 也会在本轮窗口内入账，因此断言差值 >= 本笔期望值；单笔不重复入账由
	// trade_clear_tab 操作行 + Redis 幂等键保证
	feeTOKENBAfter, _ := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyFee, "TOKENB"), "balance")
	feeTOKENAAfter, _ := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyFee, "TOKENA"), "balance")
	feeTOKENBDiff := hgetDecimal(map[string]string{"balance": feeTOKENBAfter}, "balance").Sub(mustDecimal(feeTOKENBBefore))
	feeTOKENADiff := hgetDecimal(map[string]string{"balance": feeTOKENAAfter}, "balance").Sub(mustDecimal(feeTOKENABefore))
	// HINCRBYFLOAT 浮点累积尾差：费率乘法结果带 1e-15 级误差，断言留容差
	tolerance := mustDecimal("0.000000001")
	// fail 条件 = 期望值 - 实际差值 > 容差（实际差值允许因浮点尾差略小于期望）
	wantMakerFee := mustDecimal(price).Mul(mustDecimal("0.001"))
	if wantMakerFee.Sub(feeTOKENBDiff).Cmp(tolerance) > 0 {
		t.Fatalf("fee TOKENB diff = %s, want >= %s", feeTOKENBDiff.String(), wantMakerFee.String())
	}
	wantTakerFee := mustDecimal("1").Mul(mustDecimal("0.002"))
	if wantTakerFee.Sub(feeTOKENADiff).Cmp(tolerance) > 0 {
		t.Fatalf("fee TOKENA diff = %s, want >= %s", feeTOKENADiff.String(), wantTakerFee.String())
	}

	t.Logf("chain test passed, tradeId: %v, sell: %s, buy: %s", trade.TradeID, sellOrderId, buyOrderId)
}
