//go:build demo

// Dashboard 实时演示造数用例（demo build tag，与单测/集成测试完全隔离）：
// 每 2s 一轮、多账户从业务入口(trade-svr gRPC, EIP-712 签名)持续下单，
// 让 dashboard 的三个公开面板持续动起来：
//   - 深度图：maker 双边阶梯挂单随中枢价随机游走不断换档（match-svr 2s 快照）
//   - 最近成交：每轮一对穿越盘口的吃单限价单，几乎每轮都有成交
//   - 最近上链结算：成交持续产生，chain-svr ~10s 扫描清算完成的成交批量上链
//
// 与单测/集成测试的隔离：本目录独立 package，文件带 //go:build demo，
// go test ./... 与 go test -tags integration ./tests/integration/ 都不会编译本文件。
//
// 前置（同集成测试）：redis/PG/kafka/anvil 已启动；trade-svr、match-svr、
// chain-svr 均已运行；.env 的 OPERATOR_PRIVATE_KEY 与合约部署一致。
//
// 运行（不会自动结束，Ctrl+C 优雅退出并撤销残留挂单）：
//
//	# 方式一：编译成二进制运行（推荐，Ctrl+C 退出干净，无 go test 包装层噪声；
//	#   裸二进制默认无超时，不必也不能带 -timeout，需写 -test.timeout）
//	go test -tags demo -c -o bin/demo-live.test ./tests/demo
//	./bin/demo-live.test -test.run TestDashboardLiveDemo -test.v
//
//	# 方式二：直接 go test 运行（Ctrl+C 时外层会打印 FAIL，退出逻辑不受影响；
//	#   -timeout 0 必须，否则 go test 默认 10m 超时会强杀长跑）
//	go test -tags demo ./tests/demo/ -run TestDashboardLiveDemo -count=1 -timeout 0 -v
//
// 市场固定 TOKENA-TOKENB（dashboard 默认展示的第一个市场）。钱包/订单号一律
// TEST_ 前缀，钱包地址跨运行固定。
//
// 毒成交防御：TOKENA-TOKENB 的撮合内存簿会残留历史挂单（集成 seed 的残单
// Redis 记录已被 reset，撤单 API 404 清不掉；demo 挂单一旦穿越残单成交，
// 清算找不到 maker 记录直接 FAILED，全链路断在清算，结算永远无数据）。
// 防御两层：① 启动时撤掉所有可再派生私钥的测试钱包（历史 demo + seed）的
// 残留挂单；② 探测剩余「清不掉」挂单的夹缝 [最高买价, 最低卖价]，全程只在
// 夹缝内定价，两侧永不穿越残单。夹缝 < 200 直接 Fatal，需 DEL
// ex:match:snapshot:TOKENA-TOKENB 后重启 match-svr（重启会从快照恢复残单）。
//
// 充值必须走链上 vault.Deposit（deployer=anvil #0，根 .env OPERATOR_PRIVATE_KEY）：
// 上链结算 batchSettle 校验 Vault 真实托管余额，lua.Deposit 只有链下账本，
// 结算模拟会逐笔 revert 剥离（settle_status=2），结算面板永远不动。链上充值
// 经 chain-svr 扫块入账 settled_available 后才开始下单；重跑会重复充值
// （anvil 测试币无价值，不做幂等）。余额按长会话设计，手续费只损耗链下账本。
package demo

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/contracts/erc20"
	"hybrid-ex/common/contracts/vault"
	"hybrid-ex/common/envcfg"
	"hybrid-ex/common/tradesig"
	"hybrid-ex/service/trade-svr/tradesvrclient"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc/metadata"
)

const (
	demoMarket      = "TOKENA-TOKENB"
	demoOrderPrefix = "TEST_DEMO_"
	demoTick        = 2 * time.Second
	// 与 trade-svr etc/tradesvr.yaml 的 Sig 段保持一致，合约重部署后同步更新
	demoChainID   = 31337
	demoVaultAddr = "0xDc64a140Aa3E981100a9becA4E685f962f0cF6C9"
	// anvil 本地链参数与 2026-12-26 部署的确定性 token 地址（同
	// tests/integration/chain_e2e_helpers_test.go，合约重部署需同步）
	demoRPC    = "http://127.0.0.1:8545"
	demoTokenA = "0x5FbDB2315678afecb367f032d93F642f64180aa3"
	demoTokenB = "0xe7f1725E7734CE288F8367e1Bb143E90bb3F0512"
)

// demoWallet 演示账户：确定性派生（TEST_ 种子前缀），地址跨运行稳定
// （快照残单清理、排错时可直接复现同一地址）
type demoWallet struct {
	key   *ecdsa.PrivateKey
	addr  string
	nonce uint64 // 下单防重放，启动时从时间戳起跳，跨运行单调递增不重放
}

// newDemoWallet 按名字确定性派生钱包（与集成测试同款方案，命名空间不重叠）。
// nonce 用 UnixNano 起跳：服务端 nonce 防重放 TTL 1h，固定钱包重跑时从 0 递增
// 会撞上轮的 nonce 被拒单
func newDemoWallet(t *testing.T, name string) *demoWallet {
	t.Helper()
	for i := 0; i < 64; i++ {
		hash := crypto.Keccak256([]byte("TEST_WALLET_KEY_" + name + "_" + strconv.Itoa(i)))
		key, err := crypto.ToECDSA(hash)
		if err == nil {
			return &demoWallet{
				key:   key,
				addr:  strings.ToLower(crypto.PubkeyToAddress(key.PublicKey).Hex()),
				nonce: uint64(time.Now().UnixNano()),
			}
		}
	}
	t.Fatalf("derive demo wallet %s: exhausted retry", name)
	return nil
}

// demoSigner 测试签名器（域参数与服务端配置一致，否则验签必失败）
var demoSigner = func() *tradesig.Signer {
	s, err := tradesig.NewSigner(tradesig.Config{ChainID: demoChainID, VaultAddr: demoVaultAddr})
	if err != nil {
		panic("demo signer invalid: " + err.Error())
	}
	return s
}()

func newDemoRedis(t *testing.T) *redis.Redis {
	t.Helper()
	return redis.MustNewRedis(redis.RedisConf{Host: "127.0.0.1:6379", Type: "node"})
}

func newDemoTradeClient(t *testing.T) tradesvrclient.TradeSvr {
	t.Helper()
	cli := zrpc.MustNewClient(zrpc.RpcClientConf{
		Endpoints: []string{"127.0.0.1:8182"},
		NonBlock:  true,
	})
	return tradesvrclient.NewTradeSvr(cli)
}

// demoWaitReceipt 轮询交易回执（revert 即 Fatal）
func demoWaitReceipt(t *testing.T, ctx context.Context, cli *ethclient.Client, tx *types.Transaction, what string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		rc, err := cli.TransactionReceipt(ctx, tx.Hash())
		if err == nil && rc != nil {
			if rc.Status != 1 {
				t.Fatalf("%s: tx reverted, tx: %s", what, tx.Hash().Hex())
			}
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("%s: timeout waiting receipt, tx: %s", what, tx.Hash().Hex())
}

// demoSendETH deployer 给测试钱包付 gas
func demoSendETH(t *testing.T, ctx context.Context, cli *ethclient.Client,
	fromKey *ecdsa.PrivateKey, to common.Address) {
	t.Helper()
	from := crypto.PubkeyToAddress(fromKey.PublicKey)
	nonce, err := cli.PendingNonceAt(ctx, from)
	if err != nil {
		t.Fatalf("pending nonce: %v", err)
	}
	tx := types.NewTransaction(nonce, to, big.NewInt(1_000_000_000_000_000_000), 21000,
		big.NewInt(1_000_000_000), nil)
	signed, err := types.SignTx(tx, types.LatestSignerForChainID(big.NewInt(demoChainID)), fromKey)
	if err != nil {
		t.Fatalf("sign eth transfer: %v", err)
	}
	if err = cli.SendTransaction(ctx, signed); err != nil {
		t.Fatalf("send eth transfer: %v", err)
	}
	demoWaitReceipt(t, ctx, cli, signed, "eth transfer")
}

// fundOnChain 链上充值三步（同集成 settle_e2e 的 e2eFundOnChain）：deployer 转币
// → 钱包 approve Vault → vault.Deposit 发 DepositEvent → chain-svr 扫块入账。
// 必须走链上的原因见文件头注释：batchSettle 校验 Vault 真实托管余额
func fundOnChain(t *testing.T, ctx context.Context, cli *ethclient.Client,
	deployer *ecdsa.PrivateKey, w *demoWallet, token common.Address, amount *big.Int) {
	t.Helper()
	to := crypto.PubkeyToAddress(w.key.PublicKey)
	demoSendETH(t, ctx, cli, deployer, to)

	erc20T, err := erc20.NewIERC20MetadataTransactor(token, cli)
	if err != nil {
		t.Fatalf("new erc20 transactor: %v", err)
	}
	dOpts, err := bind.NewKeyedTransactorWithChainID(deployer, big.NewInt(demoChainID))
	if err != nil {
		t.Fatalf("new deployer opts: %v", err)
	}
	tx, err := erc20T.Transfer(dOpts, to, amount)
	if err != nil {
		t.Fatalf("erc20 transfer: %v", err)
	}
	demoWaitReceipt(t, ctx, cli, tx, "erc20 transfer")

	wOpts, err := bind.NewKeyedTransactorWithChainID(w.key, big.NewInt(demoChainID))
	if err != nil {
		t.Fatalf("new wallet opts: %v", err)
	}
	tx, err = erc20T.Approve(wOpts, common.HexToAddress(demoVaultAddr), amount)
	if err != nil {
		t.Fatalf("erc20 approve: %v", err)
	}
	demoWaitReceipt(t, ctx, cli, tx, "erc20 approve")

	vaultT, err := vault.NewVaultTransactor(common.HexToAddress(demoVaultAddr), cli)
	if err != nil {
		t.Fatalf("new vault transactor: %v", err)
	}
	tx, err = vaultT.Deposit(wOpts, token, amount)
	if err != nil {
		t.Fatalf("vault deposit: %v", err)
	}
	demoWaitReceipt(t, ctx, cli, tx, "vault deposit")
}

// waitCredited 等链上充值被 chain-svr 扫块、trade-svr 经 balance_flow 入账
// settled_available（Redis 值为 scale 1e8 大整数字符串，多轮充值累积后可超
// int64 范围，必须用 big.Int 解析，非 0 即可）
func waitCredited(t *testing.T, ctx context.Context, rdb *redis.Redis, wallet, token string) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		v, err := rdb.HgetCtx(ctx, fmt.Sprintf(consts.RedisKeyBalance, wallet, token), "settled_available")
		if err == nil && v != "" {
			if d, ok := new(big.Int).SetString(v, 10); ok && d.Sign() > 0 {
				return
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("timeout waiting %s %s credited (chain-svr running?)", wallet, token)
}

// randAmount [lo, hi] 区间两位小数金额
func randAmount(lo, hi float64) string {
	return fmt.Sprintf("%.2f", lo+rand.Float64()*(hi-lo))
}

// restingOrder 在簿挂单登记（含可能已成交的失效条目，撤单时一并清出）
type restingOrder struct {
	w  *demoWallet
	id string
}

// demoBook 演示盘口状态机：中枢价随机游走的双边阶梯 + 轮转吃单
type demoBook struct {
	t       *testing.T
	cli     tradesvrclient.TradeSvr
	makers  []*demoWallet
	takers  []*demoWallet
	resting []restingOrder // FIFO，最老在前，超 maxOpen 每轮撤 2 笔
	maxOpen int            // 在簿登记上限：长寿命（≈100s），深度图两侧攒得住
	mid     int64
	lo, hi   int64 // 中枢价游走边界（夹缝内缩 offMax+10），挂单永不越界穿越残单
	offMax   int64 // 挂单距中枢最大偏移（盘口夹缝半宽派生，≤150）
	runID    string
	seq     int
	placed  int
	cancels int
}

// place 下单：nonce 自增防重放，成功后按 track 决定是否登记进在簿列表。
// 任何失败只打日志不中断——演示容错优先，单笔失败不影响下一轮
func (b *demoBook) place(ctx context.Context, w *demoWallet, side, otype, price, amount string, track bool) {
	if track {
		b.placeTo(ctx, w, side, otype, price, amount, &b.resting)
		return
	}
	b.placeTo(ctx, w, side, otype, price, amount, nil)
}

// placeTo 下单并登记到指定列表（nil = 不登记）。响应 status 非 PENDING 视为
// 被拒（如冻结不足）——只看 gRPC err 会把拒单当成功，盘口会无声饿死
func (b *demoBook) placeTo(ctx context.Context, w *demoWallet, side, otype, price, amount string, list *[]restingOrder) {
	b.seq++
	oid := fmt.Sprintf("%s%s_%06d", demoOrderPrefix, b.runID, b.seq)
	w.nonce++
	params := tradesig.OrderParams{
		OrderID: oid, Wallet: w.addr, Market: demoMarket, Side: side,
		OrderType: otype, Price: price, Amount: amount, Nonce: w.nonce,
	}
	sig, err := demoSigner.SignOrder(w.key, params)
	if err != nil {
		b.t.Logf("demo sign order %s: %v", oid, err)
		return
	}
	rpcCtx := metadata.NewOutgoingContext(ctx, metadata.Pairs("wallet", w.addr))
	resp, err := b.cli.CreateOrder(rpcCtx, &tradesvrclient.CreateOrderRequest{
		OrderId: oid, Market: demoMarket, Side: side, Type: otype,
		Price: price, Amount: amount, Nonce: w.nonce, Signature: sig,
	})
	if err != nil {
		b.t.Logf("demo order %s %s %s@%s: %v", oid, side, amount, price, err)
		return
	}
	if resp.Status != "PENDING" {
		b.t.Logf("demo order %s %s %s@%s rejected, status: %s", oid, side, amount, price, resp.Status)
		return
	}
	b.placed++
	if list != nil {
		*list = append(*list, restingOrder{w: w, id: oid})
	}
}

// cancelOldest 撤掉普通在簿最老一条
func (b *demoBook) cancelOldest(ctx context.Context) {
	if len(b.resting) == 0 {
		return
	}
	ro := b.resting[0]
	b.resting = b.resting[1:]
	b.cancelOne(ctx, ro)
}

// cancelOne 撤单：任何错误（含已成交/已撤销）都视为终态——演示不区分失败
// 原因，失效条目按轮排空即可
func (b *demoBook) cancelOne(ctx context.Context, ro restingOrder) {
	sig, err := demoSigner.SignCancel(ro.w.key, tradesig.CancelParams{Wallet: ro.w.addr, OrderID: ro.id})
	if err != nil {
		b.t.Logf("demo sign cancel %s: %v", ro.id, err)
		return
	}
	rpcCtx := metadata.NewOutgoingContext(ctx, metadata.Pairs("wallet", ro.w.addr))
	if _, err := b.cli.CancelOrder(rpcCtx, &tradesvrclient.CancelOrderRequest{OrderId: ro.id, Signature: sig}); err != nil {
		b.t.Logf("demo cancel %s: %v", ro.id, err)
		return
	}
	b.cancels++
}

// trim 撤到登记数 <= cap，给新一轮挂单腾冻结额度并保持盘口换血
func (b *demoBook) trim(ctx context.Context, cap int) {
	for len(b.resting) > cap {
		b.cancelOldest(ctx)
	}
}

// demoFarBand 远档价位比例（× offMax，offMax 为盘口可用半宽）：近档固定 15 供
// 吃单成交，远档按比例铺开给深度图形体——中枢价漂移会把旧档漂进吃单射程，
// 远档足够远才能在被扫掉前保持盘口厚度
var demoFarBand = []float64{0.33, 0.66, 1.0}

// tick 一轮演示动作（每 2s）：
//  1. 中枢价均值回归（锚 50000 + 噪声 + 周期性跳动），夹在 [lo, hi] 内——
//     自由随机游走会连续数分钟单边漂移，把一侧档位反复送进吃单射程扫光
//  2. 双边对称下单：近档各 1（吃单每轮的对手盘）+ 远档各 2（深度形体，
//     量随档位放大），全部进同一个长寿命列表（maxOpen=300 ≈ 100s 寿命）
//  3. 修剪克制：只在超 maxOpen 时每轮撤最老 2 笔——老单早已 relay 完毕；
//     绝不撤新单（relay 未处理就撤的单会被 "canceled before relay" 跳过，
//     永不进撮合，盘口直接饿死）
//  4. 一对穿越盘口的吃单限价：maker 先入簿 taker 后到必成交（同 seed_test
//     的顺序保证），吃单价 mid±24 只吃近档，买单卖单成交节奏对称
func (b *demoBook) tick(ctx context.Context, n int) {
	step := (50000 - b.mid) / 25
	if step > 6 {
		step = 6
	}
	if step < -6 {
		step = -6
	}
	step += rand.Int63n(13) - 6
	if n%15 == 14 {
		step += rand.Int63n(41) - 20
	}
	b.mid += step
	if b.mid < b.lo {
		b.mid = b.lo
	}
	if b.mid > b.hi {
		b.mid = b.hi
	}

	if len(b.resting) > b.maxOpen {
		b.cancelOldest(ctx)
		b.cancelOldest(ctx)
	}

	// 近档：双边各 1，mid±15+j（0..8），吃单价 mid±24 恰好覆盖
	off := int64(15) + rand.Int63n(9)
	amt := randAmount(0.5, 2.5)
	b.place(ctx, b.makers[n%len(b.makers)], "sell", "limit",
		strconv.FormatInt(b.mid+off, 10), amt, true)
	b.place(ctx, b.makers[(n+1)%len(b.makers)], "buy", "limit",
		strconv.FormatInt(b.mid-off, 10), amt, true)

	// 远档：双边各 2，档位轮转（0.33/0.66/1.0 × offMax），量随档位放大——
	// 离吃单射程（±24 + 漂移）足够远，两侧深度形体持续存在
	for k := 0; k < 2; k++ {
		band := demoFarBand[(n+k)%len(demoFarBand)]
		foff := int64(float64(b.offMax) * band)
		foff += rand.Int63n(9)
		famt := randAmount(1.5, 5.0)
		if band == 1.0 {
			famt = randAmount(8, 20) // 最远档 = 深度墙
		}
		b.place(ctx, b.makers[(n*2+k)%len(b.makers)], "sell", "limit",
			strconv.FormatInt(b.mid+foff, 10), famt, true)
		b.place(ctx, b.makers[(n*2+k+1)%len(b.makers)], "buy", "limit",
			strconv.FormatInt(b.mid-foff, 10), famt, true)
	}

	// 吃单对：买穿卖一（mid+24 ≥ 最抖卖档 mid+23）、卖穿买一（mid-24）
	b.place(ctx, b.takers[n%len(b.takers)], "buy", "limit",
		strconv.FormatInt(b.mid+24, 10), randAmount(0.4, 1.2), false)
	b.place(ctx, b.takers[(n+1)%len(b.takers)], "sell", "limit",
		strconv.FormatInt(b.mid-24, 10), randAmount(0.4, 1.2), false)

	b.t.Logf("demo tick %d mid=%d open=%d placed=%d cancelReq=%d",
		n, b.mid, len(b.resting), b.placed, b.cancels)
}

// demoSnapshotEntry 撮合深度快照的最小解析结构（ex:match:snapshot:<market>，
// 列表头元素即最新一轮快照，每 2s 刷一次）
type demoSnapshotEntry struct {
	Bids []demoSnapshotLevel `json:"bids"`
	Asks []demoSnapshotLevel `json:"asks"`
}

type demoSnapshotLevel struct {
	Price  string             `json:"price"`
	Orders []demoSnapshotRule `json:"orders"`
}

type demoSnapshotRule struct {
	OrderID string `json:"order_id"`
	Wallet  string `json:"wallet"`
}

// demoReadSnapshot 读最新深度快照；空/解析失败返回 nil
func demoReadSnapshot(t *testing.T, ctx context.Context, rdb *redis.Redis) *demoSnapshotEntry {
	t.Helper()
	raw, err := rdb.LindexCtx(ctx, fmt.Sprintf(consts.RedisKeyOrderBookSnapshot, demoMarket), 0)
	if err != nil || raw == "" {
		return nil
	}
	var snap demoSnapshotEntry
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		t.Logf("demo snapshot parse err: %v", err)
		return nil
	}
	return &snap
}

// demoCancellableWallets 可再派生私钥的测试钱包集合（历史 demo + 集成 seed），
// 它们的残留挂单 demo 启动时尝试撤掉
func demoCancellableWallets(t *testing.T) map[string]*ecdsa.PrivateKey {
	t.Helper()
	names := []string{"DEMO_M0", "DEMO_M1", "DEMO_M2", "DEMO_M3", "DEMO_T0", "DEMO_T1",
		"SEED_SELLER", "SEED_BUYER"}
	m := make(map[string]*ecdsa.PrivateKey, len(names))
	for _, name := range names {
		w := newDemoWallet(t, name)
		m[w.addr] = w.key
	}
	return m
}

// cleanupResidualBook 撤掉快照里属于可派生测试钱包的残留挂单：历史 demo 残单
// 记录还在，可正常撤；集成 seed 残单记录已被 reset，API 404 清不掉（日志可见），
// 由 residualGap 夹缝定价避开。返回成功发出的撤单请求数
func cleanupResidualBook(t *testing.T, ctx context.Context, cli tradesvrclient.TradeSvr, rdb *redis.Redis) int {
	t.Helper()
	keys := demoCancellableWallets(t)
	snap := demoReadSnapshot(t, ctx, rdb)
	if snap == nil {
		return 0
	}
	n := 0
	for _, levels := range [][]demoSnapshotLevel{snap.Bids, snap.Asks} {
		for _, lv := range levels {
			for _, o := range lv.Orders {
				key, ok := keys[strings.ToLower(o.Wallet)]
				if !ok {
					continue
				}
				sig, serr := demoSigner.SignCancel(key, tradesig.CancelParams{Wallet: o.Wallet, OrderID: o.OrderID})
				if serr != nil {
					continue
				}
				rpcCtx := metadata.NewOutgoingContext(ctx, metadata.Pairs("wallet", o.Wallet))
				if _, cerr := cli.CancelOrder(rpcCtx, &tradesvrclient.CancelOrderRequest{OrderId: o.OrderID, Signature: sig}); cerr != nil {
					t.Logf("demo cleanup cancel %s: %v", o.OrderID, cerr)
					continue
				}
				n++
			}
		}
	}
	return n
}

// residualGap 探测「清不掉的」残留挂单价格夹缝 [最高买价, 最低卖价]：
// 排除可派生钱包的挂单（撤单已在途/已生效）；某侧无单以 600 宽度兜底，
// 两侧全空用 50000±300。demo 全程在此夹缝内定价，永不穿越毒残单
func residualGap(t *testing.T, ctx context.Context, rdb *redis.Redis) (int64, int64) {
	t.Helper()
	keys := demoCancellableWallets(t)
	var lo, hi int64 = math.MinInt64, math.MaxInt64
	if snap := demoReadSnapshot(t, ctx, rdb); snap != nil {
		for i, levels := range [][]demoSnapshotLevel{snap.Bids, snap.Asks} {
			for _, lv := range levels {
				p, perr := strconv.ParseInt(lv.Price, 10, 64)
				if perr != nil {
					continue
				}
				foreign := false
				for _, o := range lv.Orders {
					if _, ok := keys[strings.ToLower(o.Wallet)]; !ok {
						foreign = true
						break
					}
				}
				if !foreign {
					continue
				}
				if i == 0 && p > lo {
					lo = p
				}
				if i == 1 && p < hi {
					hi = p
				}
			}
		}
	}
	if lo == math.MinInt64 && hi == math.MaxInt64 {
		return 49700, 50300
	}
	if lo == math.MinInt64 {
		lo = hi - 600
	}
	if hi == math.MaxInt64 {
		hi = lo + 600
	}
	return lo, hi
}

// TestDashboardLiveDemo 主入口：链上充值 → 残单清理与夹缝探测 → 预热盘口 →
// 2s 一轮持续下单，Ctrl+C/SIGTERM 优雅退出（撤销全部在簿登记，尽量给
// TOKENA-TOKENB 留干净盘口——撮合内存簿不随环境重置清空）
func TestDashboardLiveDemo(t *testing.T) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rdb := newDemoRedis(t)
	cli := newDemoTradeClient(t)

	// 4 maker + 2 taker，固定钱包（地址跨运行稳定）
	var makers, takers []*demoWallet
	for _, name := range []string{"DEMO_M0", "DEMO_M1", "DEMO_M2", "DEMO_M3"} {
		makers = append(makers, newDemoWallet(t, name))
	}
	for _, name := range []string{"DEMO_T0", "DEMO_T1"} {
		takers = append(takers, newDemoWallet(t, name))
	}
	allWallets := append(append([]*demoWallet{}, makers...), takers...)

	// 链上充值：deployer（anvil #0，根 .env OPERATOR_PRIVATE_KEY）给每个钱包
	// TOKENA 100万 / TOKENB 500万，等 chain-svr 扫块入账后才开始下单
	if err := envcfg.Load(); err != nil {
		t.Fatalf("load .env: %v", err)
	}
	depKeyHex := strings.TrimPrefix(os.Getenv("OPERATOR_PRIVATE_KEY"), "0x")
	depKey, err := crypto.HexToECDSA(depKeyHex)
	if err != nil {
		t.Fatalf("parse OPERATOR_PRIVATE_KEY: %v", err)
	}
	chainCli, err := ethclient.Dial(demoRPC)
	if err != nil {
		t.Fatalf("dial %s: %v", demoRPC, err)
	}
	e18 := new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)
	amtA := new(big.Int).Mul(big.NewInt(1_000_000), e18)
	amtB := new(big.Int).Mul(big.NewInt(5_000_000), e18)
	for _, w := range allWallets {
		fundOnChain(t, ctx, chainCli, depKey, w, common.HexToAddress(demoTokenA), amtA)
		fundOnChain(t, ctx, chainCli, depKey, w, common.HexToAddress(demoTokenB), amtB)
		t.Logf("demo funded on-chain: %s", w.addr)
	}
	for _, w := range allWallets {
		waitCredited(t, ctx, rdb, w.addr, "TOKENA")
		waitCredited(t, ctx, rdb, w.addr, "TOKENB")
	}

	// 残单清理 + 夹缝探测（毒成交防御，见文件头注释）
	if n := cleanupResidualBook(t, ctx, cli, rdb); n > 0 {
		t.Logf("demo cleanup: %d residual cancel requests sent, settling 3s ...", n)
		time.Sleep(3 * time.Second)
	}
	gapLo, gapHi := residualGap(t, ctx, rdb)
	if gapHi-gapLo < 200 {
		t.Fatalf("residual book gap too narrow [%d, %d]: DEL ex:match:snapshot:TOKENA-TOKENB then restart match-svr to clear", gapLo, gapHi)
	}
	t.Logf("demo pricing inside residual gap [%d, %d]", gapLo, gapHi)

	// 挂单最大偏移：夹缝半宽派生（留 100 给中枢游走窗口），上限 150
	offMax := (gapHi - gapLo - 100) / 2
	if offMax > 150 {
		offMax = 150
	}
	book := &demoBook{
		t: t, cli: cli, makers: makers, takers: takers,
		maxOpen: 300, // 长寿命（6 单/轮 → ≈100s），深度图两侧攒得住
		mid:     50000,
		lo:      gapLo + offMax + 10,
		hi:      gapHi - offMax - 10,
		offMax:  offMax,
		runID:   strconv.FormatInt(time.Now().UnixNano(), 10),
	}
	if book.mid < book.lo {
		book.mid = book.lo
	}
	if book.mid > book.hi {
		book.mid = book.hi
	}

	// 预热双边 4 档（同 tick 档位结构），启动即有完整深度图
	warmOffs := []int64{15,
		int64(float64(book.offMax) * demoFarBand[0]),
		int64(float64(book.offMax) * demoFarBand[1]),
		book.offMax}
	for k, off := range warmOffs {
		book.place(ctx, book.makers[k%len(book.makers)], "sell", "limit",
			strconv.FormatInt(book.mid+off, 10), randAmount(0.5, 2.5), true)
		book.place(ctx, book.makers[(k+1)%len(book.makers)], "buy", "limit",
			strconv.FormatInt(book.mid-off, 10), randAmount(0.5, 2.5), true)
	}

	t.Logf("demo started: market=%s makers=%d takers=%d runID=%s",
		demoMarket, len(makers), len(takers), book.runID)
	t.Logf("watch dashboard on TOKENA-TOKENB (depth/trades/settlements), Ctrl+C to stop")

	ticker := time.NewTicker(demoTick)
	defer ticker.Stop()
	for n := 0; ; n++ {
		select {
		case <-ctx.Done():
			// 信号后 ctx 已取消，撤单要用全新 context
			t.Logf("interrupted, canceling %d resting orders ...", len(book.resting))
			cctx, ccancel := context.WithTimeout(context.Background(), 30*time.Second)
			book.trim(cctx, 0)
			ccancel()
			t.Logf("demo stopped: placed=%d cancelReq=%d", book.placed, book.cancels)
			return
		case <-ticker.C:
			book.tick(ctx, n)
		}
	}
}
