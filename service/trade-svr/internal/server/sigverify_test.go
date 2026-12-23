package server

import (
	"context"
	"crypto/ecdsa"
	"testing"
	"time"

	"hybrid-ex/common/tradesig"
	"hybrid-ex/service/trade-svr/internal/svc"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// ===== 测试数据专用前缀/常量 =====
var (
	testSigKey     = mustTestKey("ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80") // anvil #0
	testSigKey2    = mustTestKey("5de4111afa1a4b94908f83103eb1f1706367c2e68ca870fc3fb9a804cdab365a") // anvil #2
	testSigWallet  = crypto.PubkeyToAddress(testSigKey.PublicKey).Hex()
	testSigSigner  = mustTestSigner()
	testOrderValid = "TEST_ORDER_INTERCEPT_1"
)

func mustTestKey(hexStr string) *ecdsa.PrivateKey {
	key, err := crypto.HexToECDSA(hexStr)
	if err != nil {
		panic("test private key invalid: " + err.Error())
	}
	return key
}

func mustTestSigner() *tradesig.Signer {
	s, err := tradesig.NewSigner(tradesig.Config{
		ChainID:   31337,
		VaultAddr: common.HexToAddress("0xDc64a140Aa3E981100a9becA4E685f962f0cF6C9").Hex(),
	})
	if err != nil {
		panic("test signer invalid: " + err.Error())
	}
	return s
}

// walletCtx metadata 中声明 wallet 的请求 context（服务端视角的 incoming）
func walletCtx(ctx context.Context, wallet string) context.Context {
	return metadata.NewIncomingContext(ctx, metadata.Pairs("wallet", wallet))
}

// handlerStub 记录是否被调用（验签失败时不应触达业务 handler）
type handlerStub struct {
	called bool
}

func (h *handlerStub) call(ctx context.Context, req any) (any, error) {
	h.called = true
	return "ok", nil
}

func TestSigVerifyInterceptor_CreateOrderPass(t *testing.T) {
	p := tradesig.OrderParams{
		OrderID:   testOrderValid,
		Wallet:    testSigWallet,
		Market:    "TOKENA-TOKENB",
		Side:      "buy",
		OrderType: "limit",
		Price:     "100",
		Amount:    "1",
		Nonce:     1,
		ExpireAt:  time.Now().Add(time.Hour).Unix(),
	}
	sig, err := testSigSigner.SignOrder(testSigKey, p)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	svcCtx := &svc.ServiceContext{SigSigner: testSigSigner}
	interceptor := NewSigVerifyInterceptor(svcCtx)

	req := &trade_svr.CreateOrderRequest{
		OrderId:   p.OrderID,
		Market:    p.Market,
		Side:      p.Side,
		Type:      p.OrderType,
		Price:     p.Price,
		Amount:    p.Amount,
		Nonce:     p.Nonce,
		ExpireAt:  p.ExpireAt,
		Signature: sig,
	}
	h := &handlerStub{}
	resp, err := interceptor(walletCtx(context.Background(), testSigWallet), req,
		&grpc.UnaryServerInfo{FullMethod: createOrderMethod}, h.call)
	if err != nil {
		t.Fatalf("valid signature should pass: %v", err)
	}
	if resp != "ok" || !h.called {
		t.Fatal("handler should be invoked")
	}
}

func TestSigVerifyInterceptor_CreateOrderRejects(t *testing.T) {
	svcCtx := &svc.ServiceContext{SigSigner: testSigSigner}
	interceptor := NewSigVerifyInterceptor(svcCtx)

	p := tradesig.OrderParams{
		OrderID:   testOrderValid,
		Wallet:    testSigWallet,
		Market:    "TOKENA-TOKENB",
		Side:      "buy",
		OrderType: "limit",
		Price:     "100",
		Amount:    "1",
		Nonce:     2,
		ExpireAt:  time.Now().Add(time.Hour).Unix(),
	}
	sig, err := testSigSigner.SignOrder(testSigKey, p)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	newReq := func() *trade_svr.CreateOrderRequest {
		return &trade_svr.CreateOrderRequest{
			OrderId:   p.OrderID,
			Market:    p.Market,
			Side:      p.Side,
			Type:      p.OrderType,
			Price:     p.Price,
			Amount:    p.Amount,
			Nonce:     p.Nonce,
			ExpireAt:  p.ExpireAt,
			Signature: sig,
		}
	}

	t.Run("冒用他人 wallet", func(t *testing.T) {
		h := &handlerStub{}
		_, err := interceptor(walletCtx(context.Background(), testWalletOf(testSigKey2)), newReq(),
			&grpc.UnaryServerInfo{FullMethod: createOrderMethod}, h.call)
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("expect Unauthenticated, got %v", err)
		}
		if h.called {
			t.Fatal("handler must not be invoked on rejection")
		}
	})

	t.Run("篡改数量", func(t *testing.T) {
		req := newReq()
		req.Amount = "999"
		h := &handlerStub{}
		_, err := interceptor(walletCtx(context.Background(), testSigWallet), req,
			&grpc.UnaryServerInfo{FullMethod: createOrderMethod}, h.call)
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("expect Unauthenticated, got %v", err)
		}
	})

	t.Run("签名过期", func(t *testing.T) {
		req := newReq()
		req.ExpireAt = time.Now().Add(-time.Minute).Unix()
		// 过期字段变化后原签名必然失配（expireAt 入签），预期同样拒绝
		h := &handlerStub{}
		_, err := interceptor(walletCtx(context.Background(), testSigWallet), req,
			&grpc.UnaryServerInfo{FullMethod: createOrderMethod}, h.call)
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("expect Unauthenticated, got %v", err)
		}
	})

	t.Run("缺失 metadata", func(t *testing.T) {
		h := &handlerStub{}
		_, err := interceptor(context.Background(), newReq(),
			&grpc.UnaryServerInfo{FullMethod: createOrderMethod}, h.call)
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("expect Unauthenticated, got %v", err)
		}
	})
}

func TestSigVerifyInterceptor_CancelOrder(t *testing.T) {
	svcCtx := &svc.ServiceContext{SigSigner: testSigSigner}
	interceptor := NewSigVerifyInterceptor(svcCtx)

	p := tradesig.CancelParams{Wallet: testSigWallet, OrderID: testOrderValid}
	sig, err := testSigSigner.SignCancel(testSigKey, p)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	t.Run("有效签名", func(t *testing.T) {
		h := &handlerStub{}
		_, err := interceptor(walletCtx(context.Background(), testSigWallet),
			&trade_svr.CancelOrderRequest{OrderId: p.OrderID, Signature: sig},
			&grpc.UnaryServerInfo{FullMethod: cancelOrderMethod}, h.call)
		if err != nil {
			t.Fatalf("valid cancel sig should pass: %v", err)
		}
	})

	t.Run("无签名", func(t *testing.T) {
		h := &handlerStub{}
		_, err := interceptor(walletCtx(context.Background(), testSigWallet),
			&trade_svr.CancelOrderRequest{OrderId: p.OrderID},
			&grpc.UnaryServerInfo{FullMethod: cancelOrderMethod}, h.call)
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("missing cancel sig expect Unauthenticated, got %v", err)
		}
	})
}

func TestSigVerifyInterceptor_BypassAndFailClosed(t *testing.T) {
	h := &handlerStub{}
	interceptor := NewSigVerifyInterceptor(&svc.ServiceContext{SigSigner: testSigSigner})

	t.Run("非交易方法不拦截", func(t *testing.T) {
		_, err := interceptor(walletCtx(context.Background(), testSigWallet), &trade_svr.Request{Ping: "test"},
			&grpc.UnaryServerInfo{FullMethod: "/trade_svr.Trade_svr/Ping"}, h.call)
		if err != nil {
			t.Fatalf("ping should bypass verification: %v", err)
		}
	})

	t.Run("验签器未装配 fail-closed", func(t *testing.T) {
		blocked := NewSigVerifyInterceptor(&svc.ServiceContext{})
		h := &handlerStub{}
		_, err := blocked(walletCtx(context.Background(), testSigWallet), &trade_svr.CreateOrderRequest{},
			&grpc.UnaryServerInfo{FullMethod: createOrderMethod}, h.call)
		if status.Code(err) != codes.Internal {
			t.Fatalf("expect Internal when verifier missing, got %v", err)
		}
	})
}

func testWalletOf(key *ecdsa.PrivateKey) string {
	return crypto.PubkeyToAddress(key.PublicKey).Hex()
}
