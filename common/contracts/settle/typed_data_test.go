// typed_data_test.go SettlementBatch EIP-712 签名测试：digest 与签名均以
// 合约编码分步手算值（与 Solidity _hashTrade/_hashBatch/_hashTypedDataV4 同构）
// 为 fixture 交叉验证，证明 Go 侧 domain/类型定义/编码与合约一致
package settle

import (
	"math/big"
	"testing"

	"hybrid-ex/common/eip712"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// testKeyHex anvil 默认账户 #0 私钥（本地开发 operator）
const testKeyHex = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"

// testSettleAddr 测试 Settle contract 地址（任意固定值，与 fixture 计算输入一致）
var testSettleAddr = common.HexToAddress("0xe7f1725E7734CE288F8367e1Bb143E90bb3F0512")

// testBatch 固定测试批次（batchId=0x..01，两笔成交，与 fixture 计算输入一致）
func testBatch() ([32]byte, []SettleTrade, *big.Int) {
	trades := []SettleTrade{
		{
			TradeId:     TradeIDToBytes32(1001),
			Maker:       common.HexToAddress("0x1111111111111111111111111111111111111111"),
			Taker:       common.HexToAddress("0x2222222222222222222222222222222222222222"),
			BaseToken:   common.HexToAddress("0x3333333333333333333333333333333333333333"),
			QuoteToken:  common.HexToAddress("0x4444444444444444444444444444444444444444"),
			BaseAmount:  big.NewInt(5000000000),
			QuoteAmount: big.NewInt(1234500000000),
			MakerFee:    big.NewInt(1234500000),
			TakerFee:    big.NewInt(2469000000),
			IsBuy:       true,
		},
		{
			TradeId:     TradeIDToBytes32(1002),
			Maker:       common.HexToAddress("0x1111111111111111111111111111111111111111"),
			Taker:       common.HexToAddress("0x5555555555555555555555555555555555555555"),
			BaseToken:   common.HexToAddress("0x3333333333333333333333333333333333333333"),
			QuoteToken:  common.HexToAddress("0x4444444444444444444444444444444444444444"),
			BaseAmount:  big.NewInt(7000000000),
			QuoteAmount: big.NewInt(1728300000000),
			MakerFee:    big.NewInt(0),
			TakerFee:    big.NewInt(0),
			IsBuy:       false,
		},
	}
	return common.HexToHash("0x0000000000000000000000000000000000000000000000000000000000000001"), trades, big.NewInt(1700000000)
}

// contractDigest 合约侧权威 digest：contracts/test/SettleEip712.t.sol 用与
// Settle.sol 完全相同的逐字段拼接逻辑算出（vm 侧固化，改输入需同步重跑 forge test）
const contractDigest = "0xcfe20ffefc2f289c3bf5eb2ff74f051ee0a2f0e0fcc4d4d46c941923849f95e5"

// forgeSigOfContractDigest forge 测试 vm.sign 对同一 digest 的签名（外部实现产出，
// v=27/28 格式）
const forgeSigOfContractDigest = "0x4fe352a948828c85086ba0fc93f804d79a38e51bf71b9498cf2c7421651dccc8" +
	"2b441e35790e8c877918e8cc4fa395fd174a112093487fafd02dcd3b6e1167991b"

// TestDigestAgainstContractEncoding Go digest 必须与合约编码手算值一致
func TestDigestAgainstContractEncoding(t *testing.T) {
	key, err := crypto.HexToECDSA(testKeyHex)
	if err != nil {
		t.Fatalf("parse key: %v", err)
	}
	signer := NewBatchSigner(key, big.NewInt(31337), testSettleAddr)
	batchId, trades, ts := testBatch()
	msg, err := BatchMessage(batchId, trades, ts)
	if err != nil {
		t.Fatalf("batch message: %v", err)
	}
	digest, err := signer.Digest(msg)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if digest.Hex() != contractDigest {
		t.Fatalf("digest mismatch:\n got: %s\nwant: %s", digest.Hex(), contractDigest)
	}
}

// TestCastSigRecoversOperator cast 对同一 digest 的签名（外部实现产出）在 Go 侧
// 恢复出 operator 地址：证明 digest 与验签两侧互通。注：geth 与 cast 的 ECDSA
// nonce 算法不同，签名字节不逐位一致，以恢复地址为准
func TestCastSigRecoversOperator(t *testing.T) {
	key, _ := crypto.HexToECDSA(testKeyHex)
	operator := crypto.PubkeyToAddress(key.PublicKey)
	digest := common.HexToHash(contractDigest)
	got, err := eip712.RecoverDigest(digest, common.FromHex(forgeSigOfContractDigest))
	if err != nil {
		t.Fatalf("recover forge sig: %v", err)
	}
	if got != operator {
		t.Fatalf("cast sig recovers %s, want operator %s", got, operator)
	}
	// 本侧签名对同一 digest 亦可恢复
	signer := NewBatchSigner(key, big.NewInt(31337), testSettleAddr)
	batchId, trades, ts := testBatch()
	msg, err := BatchMessage(batchId, trades, ts)
	if err != nil {
		t.Fatalf("batch message: %v", err)
	}
	sig, err := signer.Sign(msg)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if got, err = eip712.RecoverDigest(digest, sig); err != nil || got != operator {
		t.Fatalf("own sig recovers %s err %v, want %s", got, err, operator)
	}
}

// TestRecover 签名恢复：Go 侧 recover == operator 地址；域名不一致恢复出错误地址
func TestRecover(t *testing.T) {
	key, _ := crypto.HexToECDSA(testKeyHex)
	signer := NewBatchSigner(key, big.NewInt(31337), testSettleAddr)
	batchId, trades, ts := testBatch()
	msg, _ := BatchMessage(batchId, trades, ts)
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
	other := NewBatchSigner(key, big.NewInt(31337), common.HexToAddress("0x1234"))
	otherSig, err := other.Sign(msg)
	if err != nil {
		t.Fatalf("sign with other domain: %v", err)
	}
	if got, err := signer.Recover(msg, otherSig); err != nil || got == want {
		t.Fatalf("mismatched domain must recover different address, got %s err %v", got, err)
	}
}

// TestTradeIDRoundtrip 成交 ID 与 bytes32 往返无损
func TestTradeIDRoundtrip(t *testing.T) {
	for _, id := range []int64{0, 1, 1001, 1<<62 - 1} {
		if got := Bytes32ToTradeID(TradeIDToBytes32(id)); got != id {
			t.Fatalf("roundtrip %d -> %d", id, got)
		}
	}
}
