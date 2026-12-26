// eip191.go EIP-191 personal_sign 签名恢复：登录验签（与下单的 EIP-712
// tradesig 域相互独立，见 common/tradesig）。
package auth

import (
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// VerifyPersonalSign 校验 EIP-191 personal_sign 签名：签名必须恢复出与
// 声明地址一致的地址（hex 大小写不敏感）。签名形态为钱包 personal_sign
// 输出的 65 字节 hex（v ∈ {27,28}，自动归一为恢复位）
func VerifyPersonalSign(message, sigHex, address string) error {
	if !common.IsHexAddress(address) {
		return fmt.Errorf("invalid wallet address %q", address)
	}
	sig, err := decodeSig(sigHex)
	if err != nil {
		return err
	}
	// EIP-191：keccak256("\x19Ethereum Signed Message:\n" + len(message) + message)
	hash := accounts.TextHash([]byte(message))
	recovered, err := recoverAddress(hash, sig)
	if err != nil {
		return err
	}
	if !strings.EqualFold(recovered.Hex(), address) {
		return fmt.Errorf("signature signer %s mismatch address %s", recovered.Hex(), address)
	}
	return nil
}

// recoverAddress 从 (hash, sig) 恢复签名地址，v 兼容 27/28 与 0/1 形态
//（钱包 personal_sign 输出 27/28，go-ethereum crypto.Sign 输出 0/1）
func recoverAddress(hash []byte, sig []byte) (common.Address, error) {
	sig = append([]byte(nil), sig...) // 不改调用方切片
	v := sig[64]
	if v >= 27 {
		v -= 27
	}
	if v > 1 {
		return common.Address{}, fmt.Errorf("invalid signature recovery id %d", sig[64])
	}
	sig[64] = v
	pub, err := crypto.SigToPub(hash, sig)
	if err != nil {
		return common.Address{}, fmt.Errorf("recover pubkey: %w", err)
	}
	return crypto.PubkeyToAddress(*pub), nil
}

// decodeSig 解析 0x 前缀 65 字节签名 hex
func decodeSig(sigHex string) ([]byte, error) {
	raw := strings.TrimPrefix(strings.TrimPrefix(sigHex, "0x"), "0X")
	sig, err := hex.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("decode signature hex: %w", err)
	}
	if len(sig) != 65 {
		return nil, fmt.Errorf("invalid signature length %d, expect 65", len(sig))
	}
	return sig, nil
}
