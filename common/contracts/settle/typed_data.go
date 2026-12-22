// typed_data.go Settle 合约的 EIP-712 类型定义与 message 组装（手写文件，
// 与 Settle.sol 的 EIP712("Settle", "1.0")/TRADE_TYPEHASH/BATCH_TYPEHASH 对应；
// abigen 重新生成 settle.go 不会覆盖本文件）
package settle

import (
	"crypto/ecdsa"
	"encoding/binary"
	"fmt"
	"math/big"

	"hybrid-ex/common/eip712"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
)

// 域参数：必须与 Settle.sol 构造函数 EIP712("Settle", "1.0") 一致
const (
	settleDomainName    = "Settle"
	settleDomainVersion = "1.0"

	// PrimaryTypeBatch 签名主类型
	PrimaryTypeBatch = "SettlementBatch"
)

// batchTypes EIP-712 类型定义，字段名/顺序与 Settle.sol 的 TYPEHASH 定义一致。
// 注意 SettlementBatch.trades 用 bytes32 tradesHash（合约先算 trades 聚合哈希再进
// typehash，BATCH_TYPEHASH 是 "SettlementBatch(bytes32 batchId,bytes32 tradesHash,
// uint256 timestamp)"），不是 EIP-712 规范的嵌套数组写法 "Trade[] trades"——二者
// 生成的 typehash 字符串不同，必须与合约侧完全一致
func batchTypes() apitypes.Types {
	types := eip712.DomainTypes()
	types["SettlementBatch"] = []apitypes.Type{
		{Name: "batchId", Type: "bytes32"},
		{Name: "tradesHash", Type: "bytes32"},
		{Name: "timestamp", Type: "uint256"},
	}
	types["Trade"] = []apitypes.Type{
		{Name: "tradeId", Type: "bytes32"},
		{Name: "maker", Type: "address"},
		{Name: "taker", Type: "address"},
		{Name: "baseToken", Type: "address"},
		{Name: "quoteToken", Type: "address"},
		{Name: "baseAmount", Type: "uint256"},
		{Name: "quoteAmount", Type: "uint256"},
		{Name: "makerFee", Type: "uint256"},
		{Name: "takerFee", Type: "uint256"},
		{Name: "isBuy", Type: "bool"},
	}
	return types
}

// NewBatchSigner 构造 SettlementBatch 签名器（operator 身份），用于：
//   - SettlementScanner 组批后对 batch 签名（operatorSig），随 batchSettle 提交；
//   - 链下验签场景复用（recover == operator 校验）。
//
// chainID 为部署链 ID，settleAddr 为 Settle 合约部署地址，二者与合约域名不一致
// 会导致链上 recover 出错误地址（batchSettle 拒绝）
func NewBatchSigner(key *ecdsa.PrivateKey, chainID *big.Int, settleAddr common.Address) *eip712.Signer {
	return eip712.NewSigner(key, eip712.Domain{
		Name:              settleDomainName,
		Version:           settleDomainVersion,
		ChainID:           chainID,
		VerifyingContract: settleAddr,
	}, batchTypes(), PrimaryTypeBatch)
}

// TradeIDToBytes32 成交 ID（int64）→ bytes32（大端左填充）：
// 链上 tradeId 幂等键的确定性编码，链下可无损还原
func TradeIDToBytes32(id int64) [32]byte {
	var h [32]byte
	binary.BigEndian.PutUint64(h[24:], uint64(id))
	return h
}

// Bytes32ToTradeID bytes32 → 成交 ID（TradeIDToBytes32 的逆变换）
func Bytes32ToTradeID(h [32]byte) int64 {
	return int64(binary.BigEndian.Uint64(h[24:]))
}

// BatchMessage SettlementBatch → EIP-712 message（与合约 _hashBatch 等价）：
//   - 每笔 Trade 先做 hashStruct（TRADE_TYPEHASH 编码，等价 _hashTrade）；
//   - tradesHash = keccak256(concat(tradeHash))，等价合约的
//     keccak256(abi.encodePacked(tradeHashes))；
//   - operatorSig 不在 BATCH_TYPEHASH 中（签名对象本身），不进 message。
func BatchMessage(batchId [32]byte, trades []SettleTrade, timestamp *big.Int) (apitypes.TypedDataMessage, error) {
	// 仅用于 Trade hashStruct（不涉及 domain），但 geth validate 要求域字段存在，
	// 填合约域参数占位
	td := apitypes.TypedData{Types: batchTypes(), Domain: apitypes.TypedDataDomain{
		Name: settleDomainName, Version: settleDomainVersion,
	}}
	tradeHashes := make([]byte, 0, len(trades)*32)
	for _, t := range trades {
		h, err := td.HashStruct("Trade", tradeMessage(t))
		if err != nil {
			return nil, fmt.Errorf("hash trade %d: %w", Bytes32ToTradeID(t.TradeId), err)
		}
		tradeHashes = append(tradeHashes, h...)
	}
	return apitypes.TypedDataMessage{
		"batchId":    batchId,
		"tradesHash": crypto.Keccak256(tradeHashes),
		"timestamp":  timestamp,
	}, nil
}

// tradeMessage Trade → EIP-712 message（hashStruct 用，字段名/顺序由 Trade 类型定义决定）
func tradeMessage(t SettleTrade) apitypes.TypedDataMessage {
	return apitypes.TypedDataMessage{
		"tradeId": t.TradeId,
		// address 类型传十六进制字符串：geth apitypes 的类型 switch 只认字面
		// [20]byte，命名类型 common.Address 不匹配（bytes32/uint256 无此问题）
		"maker":       t.Maker.Hex(),
		"taker":       t.Taker.Hex(),
		"baseToken":   t.BaseToken.Hex(),
		"quoteToken":  t.QuoteToken.Hex(),
		"baseAmount":  t.BaseAmount,
		"quoteAmount": t.QuoteAmount,
		"makerFee":    t.MakerFee,
		"takerFee":    t.TakerFee,
		"isBuy":       t.IsBuy,
	}
}
