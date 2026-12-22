// eip712_test.go 通用 EIP-712 签名器测试
package eip712

import (
	"bytes"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
)

const testKeyHex = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"

// permitTypes 测试用类型定义（仿 ERC20 permit 简化版）
func permitTypes() apitypes.Types {
	return apitypes.Types{
		"Permit": []apitypes.Type{
			{Name: "owner", Type: "address"},
			{Name: "spender", Type: "address"},
			{Name: "value", Type: "uint256"},
			{Name: "deadline", Type: "uint256"},
		},
	}
}

func newTestSigner(t *testing.T) *Signer {
	t.Helper()
	key, err := crypto.HexToECDSA(testKeyHex)
	if err != nil {
		t.Fatalf("parse key: %v", err)
	}
	return NewSigner(key, Domain{
		Name:              "Test",
		Version:           "1",
		ChainID:           big.NewInt(31337),
		VerifyingContract: common.HexToAddress("0xe7f1725E7734CE288F8367e1Bb143E90bb3F0512"),
	}, permitTypes(), "Permit")
}

func permitMsg() apitypes.TypedDataMessage {
	return apitypes.TypedDataMessage{
		// address 传十六进制字符串（common.Address 命名类型不被 apitypes 类型 switch 接受）
		"owner":    common.HexToAddress("0x1111111111111111111111111111111111111111").Hex(),
		"spender":  common.HexToAddress("0xe7f1725E7734CE288F8367e1Bb143E90bb3F0512").Hex(),
		"value":    big.NewInt(1000000),
		"deadline": big.NewInt(1700000000),
	}
}

// TestSignRecoverRoundtrip 签名→恢复往返：recover == 签名私钥地址
func TestSignRecoverRoundtrip(t *testing.T) {
	signer := newTestSigner(t)
	key, _ := crypto.HexToECDSA(testKeyHex)
	msg := permitMsg()
	sig, err := signer.Sign(msg)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if len(sig) != 65 {
		t.Fatalf("sig length %d, expect 65", len(sig))
	}
	if sig[64] != 27 && sig[64] != 28 {
		t.Fatalf("sig v %d, expect 27/28 (OZ ECDSA.recover compatible)", sig[64])
	}
	recovered, err := signer.Recover(msg, sig)
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if want := crypto.PubkeyToAddress(key.PublicKey); recovered != want {
		t.Fatalf("recovered %s, want %s", recovered, want)
	}
}

// TestRecoverDigestVFormats v 两种格式（geth 原生 {0,1} 与合约 {27,28}）均可恢复
func TestRecoverDigestVFormats(t *testing.T) {
	key, _ := crypto.HexToECDSA(testKeyHex)
	digest := crypto.Keccak256Hash([]byte("hybrid-ex digest test"))
	sig, err := SignDigest(digest, key)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	want := crypto.PubkeyToAddress(key.PublicKey)
	if got, err := RecoverDigest(digest, sig); err != nil || got != want {
		t.Fatalf("recover v=27: %v %s", err, got)
	}
	raw := make([]byte, 65)
	copy(raw, sig)
	raw[64] -= 27 // geth crypto.Sign 原生格式
	if got, err := RecoverDigest(digest, raw); err != nil || got != want {
		t.Fatalf("recover v=0: %v %s", err, got)
	}
	if _, err := RecoverDigest(digest, sig[:64]); err == nil {
		t.Fatal("expect error for short sig")
	}
	raw[64] = 99
	if _, err := RecoverDigest(digest, raw); err == nil {
		t.Fatal("expect error for invalid v")
	}
}

// TestDomainMismatch 域任一字段不同 digest 必须不同（域绑定链与合约的核心保证）
func TestDomainMismatch(t *testing.T) {
	base := Domain{Name: "Settle", Version: "1.0", ChainID: big.NewInt(31337),
		VerifyingContract: common.HexToAddress("0xe7f1725E7734CE288F8367e1Bb143E90bb3F0512")}
	types := permitTypes()
	msg := permitMsg()
	d1, err := Digest(base, types, "Permit", msg)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	mutated := []Domain{
		{Name: "SettleX", Version: "1.0", ChainID: base.ChainID, VerifyingContract: base.VerifyingContract},
		{Name: "Settle", Version: "2.0", ChainID: base.ChainID, VerifyingContract: base.VerifyingContract},
		{Name: "Settle", Version: "1.0", ChainID: big.NewInt(1), VerifyingContract: base.VerifyingContract},
		{Name: "Settle", Version: "1.0", ChainID: base.ChainID, VerifyingContract: common.HexToAddress("0x1234")},
	}
	for i, d := range mutated {
		dx, err := Digest(d, types, "Permit", msg)
		if err != nil {
			t.Fatalf("digest %d: %v", i, err)
		}
		if bytes.Equal(d1[:], dx[:]) {
			t.Fatalf("domain mutation %d must change digest", i)
		}
	}
	// 同域幂等
	d2, _ := Digest(base, types, "Permit", msg)
	if !bytes.Equal(d1[:], d2[:]) {
		t.Fatal("same domain must produce same digest")
	}
}
