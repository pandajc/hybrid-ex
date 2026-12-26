package auth

import (
	"crypto/ecdsa"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
)

// testKey anvil #0 公开测试私钥（.env.example ANVIL_KEY_0 同款，仅测试用）
func testKey(t *testing.T) *ecdsa.PrivateKey {
	key, err := crypto.HexToECDSA("ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80")
	if err != nil {
		t.Fatalf("parse key: %v", err)
	}
	return key
}

func TestChallengeCreatePeekConsume(t *testing.T) {
	store := NewChallengeStore()
	now := time.Now()
	addr := "0x70997970C51812dc3A010C7d01b50e0d17dc79C8"

	c := store.Create(addr, now)
	if c.Message == "" || c.Nonce == "" {
		t.Fatal("challenge missing message/nonce")
	}
	// 消息需明确告知用户即将登录 Hybrid Exchange（站点提示入签）
	if !strings.Contains(c.Message, "Hybrid Exchange") {
		t.Fatal("message should mention Hybrid Exchange")
	}
	// 地址大小写不敏感
	if msg, ok := store.Peek(c.Nonce, strings.ToLower(addr), now); !ok || msg != c.Message {
		t.Fatal("peek should return message for same address (case-insensitive)")
	}
	// 地址不匹配拒绝
	if _, ok := store.Peek(c.Nonce, "0x14dC79964da2C08b23698B3D3cc7Ca32190d7550", now); ok {
		t.Fatal("peek with different address should fail")
	}
	// 过期拒绝
	if _, ok := store.Peek(c.Nonce, addr, now.Add(challengeTtl+time.Minute)); ok {
		t.Fatal("expired challenge should fail")
	}
	// 消费一次性
	if !store.Consume(c.Nonce, now) {
		t.Fatal("consume should succeed once")
	}
	if store.Consume(c.Nonce, now) {
		t.Fatal("consume twice should fail")
	}
	if _, ok := store.Peek(c.Nonce, addr, now); ok {
		t.Fatal("peek after consume should fail")
	}
}

func TestIssueParse(t *testing.T) {
	mgr, err := NewManager("test-secret", time.Hour)
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	now := time.Now()
	addr := "0x70997970C51812dc3A010C7d01b50e0d17dc79C8"
	token, expireAt, err := mgr.Issue(addr, now)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if expireAt != now.Add(time.Hour).Unix() {
		t.Fatalf("expireAt = %d, want %d", expireAt, now.Add(time.Hour).Unix())
	}
	got, err := mgr.Parse(token)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got != strings.ToLower(addr) {
		t.Fatalf("address = %q, want %q", got, strings.ToLower(addr))
	}
	// 过期拒绝
	expired, _, _ := mgr.Issue(addr, now.Add(-2*time.Hour))
	if _, err := mgr.Parse(expired); err == nil {
		t.Fatal("expired token should be rejected")
	}
	// 密钥不符拒绝
	other, _ := NewManager("other-secret", time.Hour)
	forged, _, _ := other.Issue(addr, now)
	if _, err := mgr.Parse(forged); err == nil {
		t.Fatal("foreign-signed token should be rejected")
	}
	// 非地址 claims 拒绝
	if _, err := mgr.Parse("not-a-token"); err == nil {
		t.Fatal("garbage token should be rejected")
	}
}

func TestVerifyPersonalSign(t *testing.T) {
	key := testKey(t)
	from := crypto.PubkeyToAddress(key.PublicKey).Hex()
	message := "Hybrid Exchange - Wallet Sign-in\nWallet: " + from + "\n"
	hash := crypto.Keccak256Hash(
		[]byte("\x19Ethereum Signed Message:\n" + itoa(len(message)) + message))

	// v ∈ {27,28} 形态（钱包 personal_sign 输出）
	sig := signWithV(key, hash, 27)
	if err := VerifyPersonalSign(message, sig, from); err != nil {
		t.Fatalf("verify v=27: %v", err)
	}
	// v ∈ {0,1} 形态同样可验
	sig = signWithV(key, hash, 0)
	if err := VerifyPersonalSign(message, sig, from); err != nil {
		t.Fatalf("verify v=0: %v", err)
	}
	// 别的地址验不过
	if err := VerifyPersonalSign(message, sig, "0x14dC79964da2C08b23698B3D3cc7Ca32190d7550"); err == nil {
		t.Fatal("other address should be rejected")
	}
	// 篡改消息验不过
	if err := VerifyPersonalSign(message+"x", sig, from); err == nil {
		t.Fatal("tampered message should be rejected")
	}
}

func signWithV(key *ecdsa.PrivateKey, hash [32]byte, vBase byte) string {
	sig, err := crypto.Sign(hash[:], key)
	if err != nil {
		panic(err)
	}
	if vBase == 27 {
		// crypto.Sign 输出 v ∈ {0,1}；+27 模拟钱包 personal_sign 的 27/28 形态
		sig[64] += 27
	}
	return "0x" + hex.EncodeToString(sig)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
