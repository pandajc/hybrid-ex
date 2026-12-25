// typed_data.go Vault 合约常规提现的 EIP-712 类型定义与 message 组装（手写文件，
// 与 Vault.sol 的 EIP712("Vault", "1.0")/WITHDRAW_TYPEHASH 对应；abigen 重新生成
// vault.go 不会覆盖本文件）。
//
// 一份签名两端使用：用户对 Withdraw 提现授权签名，trade-svr 在冻结前链下验签
// （恢复地址 == metadata wallet），chain-svr 提交 withdrawByAdmin 交易时把同一份
// 签名原样透传给合约链上验签。签名覆盖提现单号/收款人/token/金额/过期时间，
// 后端不可篡改；owner 私钥泄露也无法伪造用户提现。
package vault

import (
	"crypto/ecdsa"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"

	"hybrid-ex/common/eip712"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
)

// 域参数：必须与 Vault.sol 构造函数 EIP712("Vault", "1.0") 一致
const (
	vaultDomainName    = "Vault"
	vaultDomainVersion = "1.0"

	// PrimaryTypeWithdraw 签名主类型
	PrimaryTypeWithdraw = "Withdraw"

	// WithdrawIDHexLen withdrawId 规范形态的长度（32 字节 hex，无 0x 前缀）
	WithdrawIDHexLen = 64
)

// withdrawTypes EIP-712 类型定义，字段名/顺序与 Vault.sol WITHDRAW_TYPEHASH 一致
func withdrawTypes() apitypes.Types {
	types := eip712.DomainTypes()
	types[PrimaryTypeWithdraw] = []apitypes.Type{
		{Name: "user", Type: "address"},
		{Name: "token", Type: "address"},
		{Name: "amount", Type: "uint256"},
		{Name: "withdrawId", Type: "bytes32"},
		{Name: "expireAt", Type: "uint256"},
	}
	return types
}

// NewWithdrawSigner 构造 Withdraw 签名器。key 传 nil 即纯验签器（trade-svr 只
// Recover 用）。chainID 为部署链 ID，vaultAddr 为 Vault 合约部署地址，二者与
// 合约域名不一致会导致 digest 不匹配（链上 recover 出错误地址，withdrawByAdmin 拒绝）
func NewWithdrawSigner(key *ecdsa.PrivateKey, chainID *big.Int, vaultAddr common.Address) *eip712.Signer {
	return eip712.NewSigner(key, eip712.Domain{
		Name:              vaultDomainName,
		Version:           vaultDomainVersion,
		ChainID:           chainID,
		VerifyingContract: vaultAddr,
	}, withdrawTypes(), PrimaryTypeWithdraw)
}

// WithdrawMessage Withdraw 签名 message（与合约 _hashWithdraw 等价）：
//   - user/token 按 EVM 地址（address 类型传十六进制字符串：geth apitypes 的类型
//     switch 只认字面 [20]byte，命名类型 common.Address 不匹配，勿直接传）；
//   - amount 为链上最小单位大数；expireAt 为 unix 秒（0 = 永不过期）。
func WithdrawMessage(user, token common.Address, amount *big.Int,
	withdrawId [32]byte, expireAt int64) apitypes.TypedDataMessage {
	return apitypes.TypedDataMessage{
		"user":       user.Hex(),
		"token":      token.Hex(),
		"amount":     amount,
		"withdrawId": withdrawId,
		"expireAt":   big.NewInt(expireAt),
	}
}

// ParseWithdrawID 提现单号字符串 → bytes32：接受 64 位 hex（0x 前缀可选，大小写
// 不敏感），统一规范为无前缀小写。withdrawId 在 DB（withdraw_tab 主键）、签名
// message、链上事件三处以同一规范形态流转，保证事件↔提现单精确关联
func ParseWithdrawID(s string) ([32]byte, error) {
	var id [32]byte
	raw := strings.TrimPrefix(strings.TrimPrefix(s, "0x"), "0X")
	raw = strings.ToLower(raw)
	if len(raw) != WithdrawIDHexLen {
		return id, fmt.Errorf("withdraw id must be %d hex chars, got %d: %q",
			WithdrawIDHexLen, len(raw), s)
	}
	b, err := hex.DecodeString(raw)
	if err != nil {
		return id, fmt.Errorf("decode withdraw id hex %q: %w", s, err)
	}
	copy(id[:], b)
	return id, nil
}

// WithdrawIDHex bytes32 → 规范 withdrawId 字符串（无 0x 前缀小写 hex，链上事件
// 还原与 DB 主键同形态）
func WithdrawIDHex(id [32]byte) string {
	return hex.EncodeToString(id[:])
}
