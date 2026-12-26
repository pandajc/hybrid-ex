// authhandler.go 登录态入口：challenge 下发 → EIP-191 personal_sign 验签
// → JWT 下发。登录只认签名恢复地址，与裸 wallet header 无关。
// 错误统一走 common/err 业务码（401xx 段），响应经全局信封包装。
package handler

import (
	"net/http"
	"strings"
	"time"

	xerr "hybrid-ex/common/err"
	"hybrid-ex/service/api-svr/internal/auth"
	"hybrid-ex/service/api-svr/internal/svc"
	"hybrid-ex/service/api-svr/internal/types"

	"github.com/zeromicro/go-zero/rest/httpx"
)

// AuthHandler 登录态 handler：持有 JWT 管理器与挑战存储
type AuthHandler struct {
	svcCtx *svc.ServiceContext
}

// NewAuthHandler 构造登录态 handler
func NewAuthHandler(svcCtx *svc.ServiceContext) *AuthHandler {
	return &AuthHandler{svcCtx: svcCtx}
}

// Challenge POST /api/auth/challenge：为声明地址生成一次性登录挑战
func (h *AuthHandler) Challenge(w http.ResponseWriter, r *http.Request) {
	var req types.ChallengeReq
	if err := httpx.Parse(r, &req); err != nil || req.Address == "" {
		httpx.ErrorCtx(r.Context(), w, xerr.Param("address is required"))
		return
	}
	c := h.svcCtx.Challenges.Create(req.Address, time.Now())
	httpx.OkJsonCtx(r.Context(), w, types.ChallengeResp{
		Message:  c.Message,
		Nonce:    c.Nonce,
		ExpireAt: c.ExpireAt,
	})
}

// Login POST /api/auth/login：挑战有效（Peek）→ EIP-191 验签 → 一次性消费
// （Consume）→ 签发 JWT。验签失败不消费挑战，用户可直接重试
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req types.LoginReq
	if err := httpx.Parse(r, &req); err != nil || req.Address == "" ||
		req.Nonce == "" || req.Signature == "" {
		httpx.ErrorCtx(r.Context(), w, xerr.Param("address, nonce and signature are required"))
		return
	}
	now := time.Now()
	message, ok := h.svcCtx.Challenges.Peek(req.Nonce, req.Address, now)
	if !ok {
		httpx.ErrorCtx(r.Context(), w, xerr.New(xerr.CodeInvalidChallenge, ""))
		return
	}
	if err := auth.VerifyPersonalSign(message, req.Signature, req.Address); err != nil {
		// 验签失败不消费挑战；原因（签名不符/地址不匹配）仅日志，对外固定文案
		httpx.ErrorCtx(r.Context(), w, xerr.NewCause(xerr.CodeBadLoginSignature, "", err))
		return
	}
	if !h.svcCtx.Challenges.Consume(req.Nonce, now) {
		httpx.ErrorCtx(r.Context(), w, xerr.New(xerr.CodeInvalidChallenge, ""))
		return
	}
	token, expireAt, err := h.svcCtx.Auth.Issue(req.Address, now)
	if err != nil {
		httpx.ErrorCtx(r.Context(), w, xerr.Internal(err))
		return
	}
	httpx.OkJsonCtx(r.Context(), w, types.LoginResp{
		Token:    token,
		Address:  strings.ToLower(req.Address),
		ExpireAt: expireAt,
	})
}
