// typed_data_test.go Withdraw EIP-712 签名测试：digest 与签名均以合约编码分步
// 手算值（VaultEip712.t.sol 固化的权威 fixture）为基准交叉验证，证明 Go 侧
// domain/类型定义/编码与 Vault.sol 一致
package vault

import (
	"math/big"
	"testing"

	"hybrid-ex/common/eip712"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// testKeyHex anvil 默认账户 #0 私钥（本地开发测试用户）
const testKeyHex = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"

// testVaultAddr 测试 Vault contract 地址（任意固定值，与 fixture 计算输入一致）
var testVaultAddr = common.HexToAddress("0x5FbDB2315678afecb367f032d93F642f64180aa3")

// testWithdraw 固定测试提现参数（与 VaultEip712.t.sol 的固定输入完全一致）
func testWithdraw() (common.Address, common.Address, *big.Int, [32]byte, int64) {
	return common.HexToAddress("0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266"), // user
		common.HexToAddress("0x1111111111111111111111111111111111111111"), // token
		big.NewInt(1234500000000), // amount（链上最小单位）
		[32]byte{31: 0x64}, // withdrawId（= 100）
		1800000000 // expireAt
}

// contractDigest 合约侧权威 digest：contracts/test/VaultEip712.t.sol 用与
// Vault.sol 完全相同的逐字段拼接逻辑算出（vm 侧固化，改输入需同步重跑 forge test）
const contractDigest = "0x339bb7e3335824859acf908aaa3585e3f8a805a628efca99c6b2e8f1c7ce2a71"

// forgeSigOfContractDigest forge 测试 vm.sign 对同一 digest 的签名（外部实现产出，
// v=27/28 格式）
const forgeSigOfContractDigest = "0x363ed63da9835e5649dcb2cd03d137c35a5ecc8a77a8e01764ebc275d0e9f0c9" +
	"4623535f602d8d9ebc4de6592957ae3188e70ad3ad206f49ba138c725b3cfb83" +
	"1b"

// TestDigestAgainstContractEncoding Go digest 必须与合约编码手算值一致
func TestDigestAgainstContractEncoding(t *testing.T) {
	key, err := crypto.HexToECDSA(testKeyHex)
	if err != nil {
		t.Fatalf("parse key: %v", err)
	}
	signer := NewWithdrawSigner(key, big.NewInt(31337), testVaultAddr)
	user, token, amount, id, expireAt := testWithdraw()
	msg := WithdrawMessage(user, token, amount, id, expireAt)
	digest, err := signer.Digest(msg)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if digest.Hex() != contractDigest {
		t.Fatalf("digest mismatch:\n got: %s\nwant: %s", digest.Hex(), contractDigest)
	}
}

// TestForgeSigRecoversUser forge 对权威 digest 的签名（外部实现产出）在 Go 侧
// 恢复出用户地址：证明 digest 与验签两侧互通。注：geth 与 forge 的 ECDSA nonce
// 算法不同，签名字节不逐位一致，以恢复地址为准
func TestForgeSigRecoversUser(t *testing.T) {
	key, _ := crypto.HexToECDSA(testKeyHex)
	user := crypto.PubkeyToAddress(key.PublicKey)
	digest := common.HexToHash(contractDigest)
	got, err := eip712.RecoverDigest(digest, common.FromHex(forgeSigOfContractDigest))
	if err != nil {
		t.Fatalf("recover forge sig: %v", err)
	}
	if got != user {
		t.Fatalf("forge sig recovers %s, want user %s", got, user)
	}
	// 本侧签名对同一 digest 亦可恢复
	signer := NewWithdrawSigner(key, big.NewInt(31337), testVaultAddr)
	user, token, amount, id, expireAt := testWithdraw()
	msg := WithdrawMessage(user, token, amount, id, expireAt)
	sig, err := signer.Sign(msg)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if got, err = eip712.RecoverDigest(digest, sig); err != nil || got != user {
		t.Fatalf("own sig recovers %s err %v, want %s", got, err, user)
	}
}

// TestRecover 签名恢复：Go 侧 recover == 用户地址；域参数不一致恢复出错误地址
func TestRecover(t *testing.T) {
	key, _ := crypto.HexToECDSA(testKeyHex)
	signer := NewWithdrawSigner(key, big.NewInt(31337), testVaultAddr)
	user, token, amount, id, expireAt := testWithdraw()
	msg := WithdrawMessage(user, token, amount, id, expireAt)
	sig, err := signer.Sign(msg)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	recovered, err := signer.Recover(msg, sig)
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	want := crypto.PubkeyToAddress(key.PublicKey)
	if recovered != want {
		t.Fatalf("recovered %s, want %s", recovered, want)
	}
	// 域不一致（verifyingContract 不同）：digest 不同 → 恢复出另一个地址（链上校验拒绝）
	other := NewWithdrawSigner(key, big.NewInt(31337), common.HexToAddress("0x1234"))
	otherSig, err := other.Sign(msg)
	if err != nil {
		t.Fatalf("sign with other domain: %v", err)
	}
	if got, err := signer.Recover(msg, otherSig); err != nil || got == want {
		t.Fatalf("mismatched domain must recover different address, got %s err %v", got, err)
	}
}

// TestWithdrawIDRoundtrip 提现单号 hex ↔ bytes32 往返无损（大小写/0x 前缀归一）
func TestWithdrawIDRoundtrip(t *testing.T) {
	id, err := ParseWithdrawID("0x0000000000000000000000000000000000000000000000000000000000000064")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := WithdrawIDHex(id); got != "0000000000000000000000000000000000000000000000000000000000000064" {
		t.Fatalf("hex form mismatch: %s", got)
	}
	// 大写 + 无前缀 同样接受，规范到同一形态
	id2, err := ParseWithdrawID("0000000000000000000000000000000000000000000000000000000000000064")
	if err != nil {
		t.Fatalf("parse bare: %v", err)
	}
	if id != id2 {
		t.Fatalf("normalize mismatch: %v vs %v", id, id2)
	}
	if _, err := ParseWithdrawID("0x1234"); err == nil {
		t.Fatalf("short id must be rejected")
	}
	if _, err := ParseWithdrawID("zz00000000000000000000000000000000000000000000000000000000000064"); err == nil {
		t.Fatalf("non-hex id must be rejected")
	}
}
