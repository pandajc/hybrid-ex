// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package handler

import (
	"context"
	"fmt"
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	"hybrid-ex/service/api-svr/internal/logic"
	"hybrid-ex/service/api-svr/internal/svc"
	"hybrid-ex/service/api-svr/internal/types"
)

// WithdrawHandler 常规提现入口：wallet 走 HTTP header（身份真伪由 trade-svr 的
// Withdraw EIP-712 验签确认），签名/单号/金额在 body，透传 trade-svr Withdraw RPC
func WithdrawHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.WithdrawReq
		if err := httpx.Parse(r, &req); err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		wallet := r.Header.Get("wallet")
		if wallet == "" {
			httpx.ErrorCtx(r.Context(), w, fmt.Errorf("wallet header is required"))
			return
		}

		l := logic.NewWithdrawLogic(context.WithValue(r.Context(), logic.CtxKeyWallet{}, wallet), svcCtx)
		resp, err := l.Withdraw(&req)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
