// Package eip712 EIP-712 结构化数据签名/验签的通用实现：
//   - Digest：构造 typed-data digest（keccak256(0x1901 ‖ domainSeparator ‖ hashStruct)），
//     与 Solidity 侧 OZ EIP712._hashTypedDataV4(structHash) 一致，无 eth_sign 的
//     \x19Ethereum Signed Message 前缀；
//   - Sign：secp256k1 签名，v ∈ {27,28}，可直接传给合约 OZ ECDSA.recover；
//   - Recover：本地从签名恢复地址（与合约 recover 等价），用于链下验签。
//
// 具体合约的类型定义（Types）与 message 组装由调用方提供（如
// common/contracts/settle 的 SettlementBatch）。message 的字段值形态：
//   - address：十六进制字符串（geth apitypes 的类型 switch 只认字面 [20]byte，
//     命名类型 common.Address 不匹配，勿直接传）
//   - bytes32：common.Hash / [32]byte / "0x..." 字符串
//   - uint256：*big.Int / *math.HexOrDecimal256
//   - bool：bool
package eip712

import (
	"crypto/ecdsa"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
)

// Domain EIP-712 域：绑定签名到特定链与合约，对应 Solidity 侧 OZ EIP712
// 构造参数（name/version）与部署环境（chainId/verifyingContract），任一项与
// 合约侧不一致 digest 即不匹配（签名必然 recover 失败）
type Domain struct {
	Name              string
	Version           string
	ChainID           *big.Int
	VerifyingContract common.Address
}

// DomainTypes 默认 EIP712Domain 类型定义（OZ EIP712 默认四字段，无 salt）。
// 调用方 Types 未定义 EIP712Domain 时自动注入
func DomainTypes() apitypes.Types {
	return apitypes.Types{
		"EIP712Domain": []apitypes.Type{
			{Name: "name", Type: "string"},
			{Name: "version", Type: "string"},
			{Name: "chainId", Type: "uint256"},
			{Name: "verifyingContract", Type: "address"},
		},
	}
}

// Signer EIP-712 签名器：固定私钥 + domain + 类型定义 + 主类型。
// 对同构消息反复签名/验签的场景（如结算 operator）复用同一实例，并发安全
// （只读字段）
type Signer struct {
	key         *ecdsa.PrivateKey
	domain      Domain
	types       apitypes.Types
	primaryType string
}

// NewSigner 构造签名器；types 未定义 EIP712Domain 时注入默认域类型
func NewSigner(key *ecdsa.PrivateKey, domain Domain, types apitypes.Types, primaryType string) *Signer {
	return &Signer{key: key, domain: domain, types: withDomainTypes(types), primaryType: primaryType}
}

// withDomainTypes types 未定义 EIP712Domain 时注入默认域类型（返回副本，不改入参）
func withDomainTypes(types apitypes.Types) apitypes.Types {
	if types["EIP712Domain"] != nil {
		return types
	}
	merged := make(apitypes.Types, len(types)+1)
	for k, v := range types {
		merged[k] = v
	}
	merged["EIP712Domain"] = DomainTypes()["EIP712Domain"]
	return merged
}

// BuildTypedData 组装 apitypes.TypedData。导出用于调试与交叉验证
// （MarshalJSON 后可直接喂给 cast sign-typed-data / 钱包展示）
func (s *Signer) BuildTypedData(message apitypes.TypedDataMessage) apitypes.TypedData {
	return apitypes.TypedData{
		Types:       s.types,
		PrimaryType: s.primaryType,
		Domain:      buildDomain(s.domain),
		Message:     message,
	}
}

// Digest 计算 typed-data digest（不含签名动作）
func (s *Signer) Digest(message apitypes.TypedDataMessage) (common.Hash, error) {
	return Digest(s.domain, s.types, s.primaryType, message)
}

// Sign 对 message 做 EIP-712 签名，返回 65 字节 [r(32) ‖ s(32) ‖ v(1)]，
// v ∈ {27,28}（OZ ECDSA.recover 兼容格式）。geth secp256k1 签名自带 low-s
// 规范化，满足 OZ 对 s 值的防重放校验
func (s *Signer) Sign(message apitypes.TypedDataMessage) ([]byte, error) {
	digest, err := s.Digest(message)
	if err != nil {
		return nil, err
	}
	return SignDigest(digest, s.key)
}

// Recover 本地验签：从签名恢复地址（与合约 ECDSA.recover(_hashTypedDataV4(...), sig)
// 等价），比对 recovered == operator 判断签名有效性
func (s *Signer) Recover(message apitypes.TypedDataMessage, sig []byte) (common.Address, error) {
	digest, err := s.Digest(message)
	if err != nil {
		return common.Address{}, err
	}
	return RecoverDigest(digest, sig)
}

// Digest 计算 typed-data digest：keccak256(0x1901 ‖ domainSeparator ‖ hashStruct(message))，
// 与 Solidity 侧 _hashTypedDataV4(structHash) 一致（domainSeparator =
// hashStruct(EIP712Domain)，geth TypedDataAndHash 的完整流程）
func Digest(domain Domain, types apitypes.Types, primaryType string, message apitypes.TypedDataMessage) (common.Hash, error) {
	td := apitypes.TypedData{
		Types:       withDomainTypes(types),
		PrimaryType: primaryType,
		Domain:      buildDomain(domain),
		Message:     message,
	}
	h, _, err := apitypes.TypedDataAndHash(td)
	if err != nil {
		return common.Hash{}, fmt.Errorf("hash typed data %s: %w", primaryType, err)
	}
	return common.Hash(h), nil
}

// SignDigest 对 32 字节 digest 直接签名（不做任何 EIP-191/EIP-712 预处理），
// 返回 65 字节签名，v ∈ {27,28}
func SignDigest(digest common.Hash, key *ecdsa.PrivateKey) ([]byte, error) {
	sig, err := crypto.Sign(digest[:], key) // v ∈ {0,1}
	if err != nil {
		return nil, fmt.Errorf("sign digest: %w", err)
	}
	sig[64] += 27
	return sig, nil
}

// RecoverDigest 从 digest + 65 字节签名恢复地址。v 兼容两种格式：
// {0,1}（geth crypto.Sign 原生）与 {27,28}（合约/OZ 格式）
func RecoverDigest(digest common.Hash, sig []byte) (common.Address, error) {
	if len(sig) != 65 {
		return common.Address{}, fmt.Errorf("invalid signature length %d, expect 65", len(sig))
	}
	sigCopy := make([]byte, 65)
	copy(sigCopy, sig)
	if sigCopy[64] >= 27 {
		sigCopy[64] -= 27
	}
	if sigCopy[64] > 1 {
		return common.Address{}, fmt.Errorf("invalid signature v %d", sig[64])
	}
	pub, err := crypto.SigToPub(digest[:], sigCopy)
	if err != nil {
		return common.Address{}, fmt.Errorf("sig to pub: %w", err)
	}
	return crypto.PubkeyToAddress(*pub), nil
}

// buildDomain Domain → apitypes 域结构（ChainId 转大数表示，支持超过 int64 的链 ID）
func buildDomain(domain Domain) apitypes.TypedDataDomain {
	h := math.HexOrDecimal256(*domain.ChainID)
	return apitypes.TypedDataDomain{
		Name:              domain.Name,
		Version:           domain.Version,
		ChainId:           &h,
		VerifyingContract: domain.VerifyingContract.Hex(),
	}
}
