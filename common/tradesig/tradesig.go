// Package tradesig 用户下单/撤单请求的 EIP-712 签名与验签。
//
// 签名主体是用户钱包（与 gRPC metadata 中 wallet 一致），验签方（trade-svr）
// 从签名恢复地址并比对 wallet，防伪造：metadata 里的 wallet 只是声明，
// signature 才是身份证明。域绑定链 ID 与 Vault 合约地址，签名跨链/跨部署不可重放。
//
// 类型定义（与 proto 字段对应，均为基础类型便于钱包展示）：
//
//	Order(orderId string, wallet address, market string, side string, type string,
//	      price string, amount string, nonce uint256, expireAt uint256)
//	CancelOrder(orderId string, wallet address)
//
// price/amount 按请求中的原始十进制字符串入签（不做数值规整），market 单 price 为
// 空串；expireAt 为 unix 秒，0 = 永不过期。nonce 语义与防重放见 lua.CreateOrder。
//
// 注意：本域仅链下验签使用（用户订单不上链验签），与 Settle 合约的
// EIP712("Settle","1.0") operator 域相互独立。
package tradesig

import (
	"crypto/ecdsa"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"

	"hybrid-ex/common/eip712"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
	"github.com/shopspring/decimal"
)

// DomainName/DomainVersion 默认域参数，与 VerifyingContract/ChainID 一起构成签名域，
// 改动需同步 trade-svr 配置与所有签名客户端
const (
	DomainName    = "hybrid-ex"
	DomainVersion = "1.0"

	// PrimaryTypeOrder / PrimaryTypeCancelOrder 签名主类型
	PrimaryTypeOrder       = "Order"
	PrimaryTypeCancelOrder = "CancelOrder"

	// SigHexPrefix 签名 0x hex 前缀（gRPC 字符串传输格式）
	SigHexPrefix = "0x"

	// sigLen 签名字节数：r(32) ‖ s(32) ‖ v(1)，v ∈ {27,28}
	sigLen = 65
)

// Config 签名域配置（来源 trade-svr 配置）
type Config struct {
	// ChainID 链 ID
	ChainID int64
	// VaultAddr Vault 合约地址（domain verifyingContract，绑定部署）
	VaultAddr string
	// DomainName / DomainVersion 覆盖默认域名的可选项，空串用默认
	DomainName    string
	DomainVersion string
}

// Signer 下单/撤单签名器：只做 Digest/Recover（无私钥），Sign 由客户端侧
// 用自身私钥完成。实例并发安全（只读字段）
type Signer struct {
	domain eip712.Domain
	order  *eip712.Signer
	cancel *eip712.Signer
}

// NewSigner 构造签名器；vaultAddr 需为合法 hex 地址（空地址合法——域绑定可选，
// 但签名/验签两侧必须一致）
func NewSigner(cfg Config) (*Signer, error) {
	if cfg.ChainID <= 0 {
		return nil, fmt.Errorf("chain id must be positive, got %d", cfg.ChainID)
	}
	vault := common.HexToAddress(cfg.VaultAddr)
	if cfg.VaultAddr != "" && !isSameAddrString(vault, cfg.VaultAddr) {
		return nil, fmt.Errorf("invalid vault address %q", cfg.VaultAddr)
	}
	name := cfg.DomainName
	if name == "" {
		name = DomainName
	}
	version := cfg.DomainVersion
	if version == "" {
		version = DomainVersion
	}
	domain := eip712.Domain{
		Name:              name,
		Version:           version,
		ChainID:           big.NewInt(cfg.ChainID),
		VerifyingContract: vault,
	}
	return &Signer{
		domain: domain,
		order:  eip712.NewSigner(nil, domain, orderTypes(), PrimaryTypeOrder),
		cancel: eip712.NewSigner(nil, domain, cancelTypes(), PrimaryTypeCancelOrder),
	}, nil
}

// orderTypes Order 主类型定义（字段名/顺序即 typehash 序列，改动即不兼容）
func orderTypes() apitypes.Types {
	types := eip712.DomainTypes()
	types[PrimaryTypeOrder] = []apitypes.Type{
		{Name: "orderId", Type: "string"},
		{Name: "wallet", Type: "address"},
		{Name: "market", Type: "string"},
		{Name: "side", Type: "string"},
		{Name: "type", Type: "string"},
		{Name: "price", Type: "string"},
		{Name: "amount", Type: "string"},
		{Name: "nonce", Type: "uint256"},
		{Name: "expireAt", Type: "uint256"},
	}
	return types
}

// cancelTypes CancelOrder 主类型定义
func cancelTypes() apitypes.Types {
	types := eip712.DomainTypes()
	types[PrimaryTypeCancelOrder] = []apitypes.Type{
		{Name: "orderId", Type: "string"},
		{Name: "wallet", Type: "address"},
	}
	return types
}

// OrderParams 下单签名参数（与 CreateOrderRequest 字段一一对应）
type OrderParams struct {
	OrderID   string
	Wallet    string // EVM 地址，任意大小写（入签统一小写）
	Market    string
	Side      string // buy / sell
	OrderType string // limit / market
	Price     string // 市价单为空串
	Amount    string
	Nonce     uint64
	// ExpireAt 签名过期时间（unix 秒），0 = 永不过期
	ExpireAt int64
}

// CancelParams 撤单签名参数
type CancelParams struct {
	Wallet  string
	OrderID string
}

// SignOrder 对下单参数签名，返回 0x 前缀 65 字节 hex
func (s *Signer) SignOrder(key *ecdsa.PrivateKey, p OrderParams) (string, error) {
	msg, err := p.message()
	if err != nil {
		return "", err
	}
	digest, err := s.order.Digest(msg)
	if err != nil {
		return "", fmt.Errorf("order digest: %w", err)
	}
	sig, err := eip712.SignDigest(digest, key)
	if err != nil {
		return "", err
	}
	return SigHexPrefix + common.Bytes2Hex(sig), nil
}

// RecoverOrder 从下单签名恢复签名地址
func (s *Signer) RecoverOrder(p OrderParams, sigHex string) (common.Address, error) {
	msg, err := p.message()
	if err != nil {
		return common.Address{}, err
	}
	sig, err := decodeSig(sigHex)
	if err != nil {
		return common.Address{}, err
	}
	return s.order.Recover(msg, sig)
}

// VerifyOrder 验证下单签名：恢复地址与 wallet 一致（hex 大小写不敏感），
// 且签名未过期。返回 nil 表示验证通过
func (s *Signer) VerifyOrder(p OrderParams, sigHex string, now time.Time) error {
	recovered, err := s.RecoverOrder(p, sigHex)
	if err != nil {
		return err
	}
	if !isSameAddrString(recovered, p.Wallet) {
		return fmt.Errorf("signature signer %s mismatch wallet %s", recovered.Hex(), p.Wallet)
	}
	return CheckExpire(p.ExpireAt, now)
}

// SignCancel 对撤单参数签名，返回 0x 前缀 65 字节 hex
func (s *Signer) SignCancel(key *ecdsa.PrivateKey, p CancelParams) (string, error) {
	msg, err := p.message()
	if err != nil {
		return "", err
	}
	digest, err := s.cancel.Digest(msg)
	if err != nil {
		return "", fmt.Errorf("cancel digest: %w", err)
	}
	sig, err := eip712.SignDigest(digest, key)
	if err != nil {
		return "", err
	}
	return SigHexPrefix + common.Bytes2Hex(sig), nil
}

// RecoverCancel 从撤单签名恢复签名地址
func (s *Signer) RecoverCancel(p CancelParams, sigHex string) (common.Address, error) {
	msg, err := p.message()
	if err != nil {
		return common.Address{}, err
	}
	sig, err := decodeSig(sigHex)
	if err != nil {
		return common.Address{}, err
	}
	return s.cancel.Recover(msg, sig)
}

// VerifyCancel 验证撤单签名：恢复地址与 wallet 一致（hex 大小写不敏感）
func (s *Signer) VerifyCancel(p CancelParams, sigHex string) error {
	recovered, err := s.RecoverCancel(p, sigHex)
	if err != nil {
		return err
	}
	if !isSameAddrString(recovered, p.Wallet) {
		return fmt.Errorf("signature signer %s mismatch wallet %s", recovered.Hex(), p.Wallet)
	}
	return nil
}

// CheckExpire 签名过期检查：expireAt 为 0 视为永不过期，否则必须晚于 now
func CheckExpire(expireAt int64, now time.Time) error {
	if expireAt == 0 {
		return nil
	}
	if now.Unix() >= expireAt {
		return fmt.Errorf("signature expired at %d, now %d", expireAt, now.Unix())
	}
	return nil
}

// message 下单签名 message（EIP-712 字段值形态见 eip712 包注释：
// address 用小写 hex 字符串，uint256 用 *big.Int）
func (p *OrderParams) message() (apitypes.TypedDataMessage, error) {
	if p.OrderID == "" || p.Wallet == "" || p.Market == "" || p.Side == "" ||
		p.OrderType == "" || p.Amount == "" {
		return nil, &ParamError{Msg: fmt.Sprintf("order params missing required fields: %+v", p)}
	}
	wallet, err := normalizeWallet(p.Wallet)
	if err != nil {
		return nil, &ParamError{Msg: err.Error()}
	}
	if p.Price != "" {
		if _, err = decimal.NewFromString(p.Price); err != nil {
			return nil, &ParamError{Msg: fmt.Sprintf("invalid price %q: %v", p.Price, err)}
		}
	}
	if _, err = decimal.NewFromString(p.Amount); err != nil {
		return nil, &ParamError{Msg: fmt.Sprintf("invalid amount %q: %v", p.Amount, err)}
	}
	return apitypes.TypedDataMessage{
		"orderId":  p.OrderID,
		"wallet":   wallet,
		"market":   p.Market,
		"side":     p.Side,
		"type":     p.OrderType,
		"price":    p.Price,
		"amount":   p.Amount,
		"nonce":    new(big.Int).SetUint64(p.Nonce),
		"expireAt": big.NewInt(p.ExpireAt),
	}, nil
}

// message 撤单签名 message
func (p *CancelParams) message() (apitypes.TypedDataMessage, error) {
	if p.OrderID == "" || p.Wallet == "" {
		return nil, &ParamError{Msg: fmt.Sprintf("cancel params missing required fields: %+v", p)}
	}
	wallet, err := normalizeWallet(p.Wallet)
	if err != nil {
		return nil, &ParamError{Msg: err.Error()}
	}
	return apitypes.TypedDataMessage{
		"orderId": p.OrderID,
		"wallet":  wallet,
	}, nil
}

// normalizeWallet 校验 EVM 地址并统一小写入签形态
func normalizeWallet(wallet string) (string, error) {
	if !common.IsHexAddress(wallet) {
		return "", fmt.Errorf("invalid wallet address %q", wallet)
	}
	return strings.ToLower(wallet), nil
}

// isSameAddrString 地址等值比较（hex 大小写不敏感）
func isSameAddrString(a common.Address, b string) bool {
	return strings.EqualFold(a.Hex(), b)
}

// decodeSig 解析 0x 前缀 65 字节签名 hex
func decodeSig(sigHex string) ([]byte, error) {
	raw := strings.TrimPrefix(sigHex, SigHexPrefix)
	raw = strings.TrimPrefix(raw, "0X")
	b, err := hex.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("decode signature hex: %w", err)
	}
	if len(b) != sigLen {
		return nil, fmt.Errorf("invalid signature length %d, expect %d", len(b), sigLen)
	}
	return b, nil
}

// ParamError 入参非法（必填字段缺失/地址/价格/数量解析失败）：与「签名本身
// 不符」区分——验签方据此归类为参数错误（gRPC InvalidArgument）而非验签失败
// （Unauthenticated），网关侧进而映射为 40000 而非 41003
type ParamError struct{ Msg string }

func (e *ParamError) Error() string { return e.Msg }
