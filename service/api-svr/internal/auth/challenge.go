// challenge.go 登录挑战：服务端下发一次性 nonce 与签名提示消息，钱包
// EIP-191 personal_sign 该消息后凭签名换 JWT。两段式生命周期：
// Peek（验签需要原始消息，只读校验）→ Consume（验签通过后一次性消费，
// 防止挑战被重复使用重放登录）。
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"
)

// challengeTtl 挑战有效期：超时未提交签名即失效
const challengeTtl = 5 * time.Minute

// Challenge 登录挑战条目
type Challenge struct {
	Message  string
	Nonce    string
	ExpireAt int64 // unix 秒
}

type challengeEntry struct {
	address  string
	message  string
	expireAt time.Time
}

// ChallengeStore 挑战一次性存储（单实例内存版；api-svr 无状态多实例部署时
// 换 Redis 存储即可，接口不变）
type ChallengeStore struct {
	mu sync.Mutex
	m  map[string]challengeEntry
}

// NewChallengeStore 构造挑战存储
func NewChallengeStore() *ChallengeStore {
	return &ChallengeStore{m: make(map[string]challengeEntry)}
}

// Create 生成挑战：随机 nonce + 标准化提示消息（明确告知用户即将登录
// Hybrid Exchange 网站，地址/nonce/时间戳入签防止消息跨站重放）
func (s *ChallengeStore) Create(address string, now time.Time) Challenge {
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	nonceHex := hex.EncodeToString(nonce)
	message := fmt.Sprintf(
		"Hybrid Exchange - Wallet Sign-in\n"+
			"\n"+
			"You are about to sign in to the Hybrid Exchange web dashboard.\n"+
			"This signature only proves that you own this wallet. It does not\n"+
			"authorize any token transfers or transactions.\n"+
			"\n"+
			"Wallet: %s\n"+
			"Nonce: %s\n"+
			"Issued: %d\n",
		address, nonceHex, now.Unix(),
	)
	expire := now.Add(challengeTtl)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[nonceHex] = challengeEntry{address: address, message: message, expireAt: expire}
	return Challenge{Message: message, Nonce: nonceHex, ExpireAt: expire.Unix()}
}

// Peek 读取有效挑战（不消费）：nonce 存在、地址匹配且未过期时返回消息，
// 供登录验签使用；无效挑战返回 false
func (s *ChallengeStore) Peek(nonce, address string, now time.Time) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.m[nonce]
	if !ok || !entry.expireAt.After(now) || !strings.EqualFold(entry.address, address) {
		return "", false
	}
	return entry.message, true
}

// Consume 消费挑战（一次性删除）；验签通过后调用
func (s *ChallengeStore) Consume(nonce string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.m[nonce]
	if !ok {
		return false
	}
	delete(s.m, nonce)
	return entry.expireAt.After(now)
}
