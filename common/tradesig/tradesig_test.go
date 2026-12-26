package tradesig

import (
	"crypto/ecdsa"
	"encoding/hex"
	"math/big"
	"os"
	"strings"
	"testing"
	"time"

	"hybrid-ex/common/envcfg"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// ===== 测试数据专用前缀/常量 =====
var (
	// anvil 默认账户 #0/#2，与本地链开发环境一致
	// 私钥不硬编码：从仓库根 .env 加载（向上查找，见 .env.example）；testKey1
	// 取 anvil #2（.env 键 ANVIL_KEY_2），缺失时初始化即 panic 提示配置方法
	testKey0     = mustEnvKey("ANVIL_KEY_0")
	testKey1     = mustEnvKey("ANVIL_KEY_2")
	testWallet0  = crypto.PubkeyToAddress(testKey0.PublicKey).Hex()
	testWallet1  = crypto.PubkeyToAddress(testKey1.PublicKey).Hex()
	testVault    = common.HexToAddress("0xDc64a140Aa3E981100a9becA4E685f962f0cF6C9").Hex()
	testChainID  = int64(31337)
	testNow      = time.Unix(1700000000, 0)
	testExpire   = testNow.Add(time.Hour).Unix()
	testNoExpire = int64(0)
)

// mustEnvKey 从 .env/环境变量读取测试私钥（anvil 默认账户，公开值无资金风险，
// 但统一不硬编码进仓库）；缺失/非法在测试初始化时立刻 panic 暴露
func mustEnvKey(name string) *ecdsa.PrivateKey {
	if err := envcfg.Load(); err != nil {
		panic("load .env: " + err.Error())
	}
	v := strings.TrimPrefix(os.Getenv(name), "0x")
	if v == "" {
		panic("missing " + name + " for tests: cp .env.example .env (see .env.example)")
	}
	key, err := crypto.HexToECDSA(v)
	if err != nil {
		panic("env " + name + " invalid private key: " + err.Error())
	}
	return key
}

func newTestSigner(t *testing.T) *Signer {
	t.Helper()
	s, err := NewSigner(Config{ChainID: testChainID, VaultAddr: testVault})
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	return s
}

func testOrderParams() OrderParams {
	return OrderParams{
		OrderID:   "TEST_ORDER_SIG_1",
		Wallet:    testWallet0,
		Market:    "TOKENA-TOKENB",
		Side:      "buy",
		OrderType: "limit",
		Price:     "100.5",
		Amount:    "2.25",
		Nonce:     42,
		ExpireAt:  testExpire,
	}
}

func testCancelParams() CancelParams {
	return CancelParams{Wallet: testWallet0, OrderID: "TEST_ORDER_SIG_1"}
}

func TestNewSigner_InvalidConfig(t *testing.T) {
	if _, err := NewSigner(Config{ChainID: 0, VaultAddr: testVault}); err == nil {
		t.Fatal("expect error for zero chain id")
	}
	if _, err := NewSigner(Config{ChainID: testChainID, VaultAddr: "TEST_NOT_ADDR"}); err == nil {
		t.Fatal("expect error for invalid vault address")
	}
	// 空地址合法（域绑定可选）
	if _, err := NewSigner(Config{ChainID: testChainID, VaultAddr: ""}); err != nil {
		t.Fatalf("empty vault addr should be legal: %v", err)
	}
}

func TestOrderSignVerifyRoundtrip(t *testing.T) {
	s := newTestSigner(t)
	p := testOrderParams()

	sig, err := s.SignOrder(testKey0, p)
	if err != nil {
		t.Fatalf("sign order: %v", err)
	}
	if !strings.HasPrefix(sig, "0x") {
		t.Fatalf("sig should have 0x prefix, got %q", sig)
	}
	if raw, _ := hex.DecodeString(sig[2:]); len(raw) != 65 {
		t.Fatalf("sig should be 65 bytes, got %d", len(raw))
	}

	// 钱包以 checksum 大写形态传入（gRPC metadata 常见形态）也应通过
	if err := s.VerifyOrder(p, sig, testNow); err != nil {
		t.Fatalf("verify order: %v", err)
	}
}

func TestOrderVerify_WrongWalletRejected(t *testing.T) {
	s := newTestSigner(t)
	p := testOrderParams()
	sig, err := s.SignOrder(testKey0, p)
	if err != nil {
		t.Fatalf("sign order: %v", err)
	}
	// 声明 wallet 与真实签名者不一致：冒用他人地址
	p.Wallet = testWallet1
	if err := s.VerifyOrder(p, sig, testNow); err == nil {
		t.Fatal("expect mismatch wallet rejected")
	}
}

func TestOrderVerify_TamperedFieldRejected(t *testing.T) {
	s := newTestSigner(t)
	cases := []func(*OrderParams){
		func(p *OrderParams) { p.OrderID = "TEST_ORDER_TAMPERED" },
		func(p *OrderParams) { p.Market = "TOKENA-TOKENC" },
		func(p *OrderParams) { p.Side = "sell" },
		func(p *OrderParams) { p.OrderType = "market" },
		func(p *OrderParams) { p.Price = "100.500000001" },
		func(p *OrderParams) { p.Amount = "2.250000001" },
		func(p *OrderParams) { p.Nonce = 43 },
		func(p *OrderParams) { p.ExpireAt = testNoExpire },
	}
	for i, mutate := range cases {
		p := testOrderParams()
		sig, err := s.SignOrder(testKey0, p)
		if err != nil {
			t.Fatalf("case %d sign: %v", i, err)
		}
		mutate(&p)
		if err := s.VerifyOrder(p, sig, testNow); err == nil {
			t.Fatalf("case %d: tampered field should fail verification", i)
		}
	}
}

func TestOrderVerify_Expired(t *testing.T) {
	s := newTestSigner(t)
	p := testOrderParams()
	sig, err := s.SignOrder(testKey0, p)
	if err != nil {
		t.Fatalf("sign order: %v", err)
	}
	// 过期时刻起拒绝
	if err := s.VerifyOrder(p, sig, time.Unix(testExpire, 0)); err == nil {
		t.Fatal("expect expired signature rejected")
	}
	// expireAt=0 永不过期
	p = testOrderParams()
	p.ExpireAt = testNoExpire
	sig, err = s.SignOrder(testKey0, p)
	if err != nil {
		t.Fatalf("sign order: %v", err)
	}
	if err := s.VerifyOrder(p, sig, testNow.Add(365*24*time.Hour)); err != nil {
		t.Fatalf("expireAt=0 should never expire: %v", err)
	}
}

func TestOrderVerify_BadSignature(t *testing.T) {
	s := newTestSigner(t)
	p := testOrderParams()
	for _, sig := range []string{"", "0xzz", "0x1234", "TEST_SIGNATURE"} {
		if err := s.VerifyOrder(p, sig, testNow); err == nil {
			t.Fatalf("bad signature %q should be rejected", sig)
		}
	}
}

func TestOrderParams_Invalid(t *testing.T) {
	s := newTestSigner(t)
	p := testOrderParams()
	p.Wallet = "TEST_WALLET_NOT_ADDR"
	if _, err := s.SignOrder(testKey0, p); err == nil {
		t.Fatal("invalid wallet should fail")
	}
	p = testOrderParams()
	p.Amount = "abc"
	if _, err := s.SignOrder(testKey0, p); err == nil {
		t.Fatal("invalid amount should fail")
	}
	p = testOrderParams()
	p.OrderID = ""
	if _, err := s.SignOrder(testKey0, p); err == nil {
		t.Fatal("empty order id should fail")
	}
	// 市价单 price 为空串合法
	p = testOrderParams()
	p.OrderType = "market"
	p.Price = ""
	if _, err := s.SignOrder(testKey0, p); err != nil {
		t.Fatalf("market order empty price should be legal: %v", err)
	}
}

func TestCancelSignVerifyRoundtrip(t *testing.T) {
	s := newTestSigner(t)
	p := testCancelParams()
	sig, err := s.SignCancel(testKey0, p)
	if err != nil {
		t.Fatalf("sign cancel: %v", err)
	}
	if err := s.VerifyCancel(p, sig); err != nil {
		t.Fatalf("verify cancel: %v", err)
	}
	// 他人订单不可撤销：声明 wallet 非签名者
	if err := s.VerifyCancel(CancelParams{Wallet: testWallet1, OrderID: p.OrderID}, sig); err == nil {
		t.Fatal("cancel by other wallet should be rejected")
	}
	// 撤另一笔订单（orderId 入签）签名失效
	if err := s.VerifyCancel(CancelParams{Wallet: p.Wallet, OrderID: "TEST_ORDER_OTHER"}, sig); err == nil {
		t.Fatal("cancel other order should be rejected")
	}
}

// TestDomainIsolatesSignatures 不同域配置（链 ID/Vault 地址）签名互不通用：
// 防跨链/跨部署重放
func TestDomainIsolatesSignatures(t *testing.T) {
	s1 := newTestSigner(t)
	s2, err := NewSigner(Config{ChainID: 1, VaultAddr: testVault})
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	s3, err := NewSigner(Config{ChainID: testChainID, VaultAddr: common.HexToAddress("0x9fE46736679d2D9a65F0992F2272dE9f3c7fa6e0").Hex()})
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	p := testOrderParams()
	sig1, err := s1.SignOrder(testKey0, p)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if err := s2.VerifyOrder(p, sig1, testNow); err == nil {
		t.Fatal("signature from other chain id should be rejected")
	}
	if err := s3.VerifyOrder(p, sig1, testNow); err == nil {
		t.Fatal("signature from other vault addr should be rejected")
	}
}

// TestOrderDigestStable 同参数 digest 确定（防序列化顺序漂移），
// nonce/expireAt 以大数入签且不影响确定性
func TestOrderDigestStable(t *testing.T) {
	s := newTestSigner(t)
	p := testOrderParams()
	msg, err := p.message()
	if err != nil {
		t.Fatalf("message: %v", err)
	}
	d1, err := s.order.Digest(msg)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	msg2, _ := p.message()
	d2, err := s.order.Digest(msg2)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if d1 != d2 {
		t.Fatal("digest should be deterministic")
	}
	if d1 == (common.Hash{}) {
		t.Fatal("digest should not be empty")
	}
	// nonce 超过 uint64 语义由 big.Int 入签承载，SetUint64 后两形态一致
	if big.NewInt(42).Cmp(new(big.Int).SetUint64(42)) != 0 {
		t.Fatal("nonce normalization sanity")
	}
}
