// Package auth api-svr 登录态：EIP-191 钱包签名登录 + JWT 签发/校验。
//
// 流程：前端请求 challenge（服务端生成一次性 nonce 与提示消息）→ 钱包对消息
// personal_sign（EIP-191）→ login 提交签名 → 服务端恢复地址与声明地址比对
// → 下发 HS256 JWT（claims 含登录地址）。受保护接口解析 Authorization:
// Bearer，将地址注入请求 context（logic.CtxKeyWallet），logic 以 gRPC
// metadata 透传 trade-svr——身份链路：钱包签名 → JWT → metadata，全程不再
// 信任裸 wallet header。
package auth

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/golang-jwt/jwt/v5"
)

// claimsKey JWT claims 中的地址字段名（受保护接口据此还原登录身份）
const claimsAddressKey = "address"

// Manager 登录态管理器：JWT 签发/校验（并发安全，只读字段）
type Manager struct {
	secret []byte
	expire time.Duration
}

// NewManager 构造登录态管理器；secret 必须非空，expire 为 JWT 有效期
func NewManager(secret string, expire time.Duration) (*Manager, error) {
	if secret == "" {
		return nil, errors.New("auth access secret is empty")
	}
	if expire <= 0 {
		return nil, errors.New("auth access expire must be positive")
	}
	return &Manager{secret: []byte(secret), expire: expire}, nil
}

// Issue 给已通过 EIP-191 验签的地址签发 JWT，返回 token 与过期 unix 秒。
// 地址统一小写入 claims（与 Redis/DB 存储口径一致）
func (m *Manager) Issue(address string, now time.Time) (string, int64, error) {
	if !common.IsHexAddress(address) {
		return "", 0, fmt.Errorf("invalid wallet address %q", address)
	}
	addr := strings.ToLower(address)
	expireAt := now.Add(m.expire)
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		claimsAddressKey: addr,
		"iat":            now.Unix(),
		"exp":            expireAt.Unix(),
	})
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return "", 0, fmt.Errorf("sign jwt: %w", err)
	}
	return signed, expireAt.Unix(), nil
}

// Parse 校验 JWT 并返回登录地址（小写 hex）；过期/签名不符均拒绝
func (m *Manager) Parse(tokenStr string) (string, error) {
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method %v", t.Header["alg"])
		}
		return m.secret, nil
	})
	if err != nil {
		return "", fmt.Errorf("invalid token: %w", err)
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || !token.Valid {
		return "", errors.New("invalid token claims")
	}
	address, _ := claims[claimsAddressKey].(string)
	if !common.IsHexAddress(address) {
		return "", fmt.Errorf("invalid address claim %q", address)
	}
	return strings.ToLower(address), nil
}

// WalletFromRequest 从 Authorization: Bearer 提取并校验 JWT，返回登录地址。
// 缺失/非法均返回错误（调用方映射 401）
func (m *Manager) WalletFromRequest(r *http.Request) (string, error) {
	raw := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(raw) <= len(prefix) || !strings.EqualFold(raw[:len(prefix)], prefix) {
		return "", errors.New("missing bearer token")
	}
	return m.Parse(strings.TrimSpace(raw[len(prefix):]))
}
