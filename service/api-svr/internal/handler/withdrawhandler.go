// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package handler

import (
	"net/http"

	xerr "hybrid-ex/common/err"

	"github.com/zeromicro/go-zero/rest/httpx"
	"hybrid-ex/service/api-svr/internal/logic"
	"hybrid-ex/service/api-svr/internal/svc"
	"hybrid-ex/service/api-svr/internal/types"
)

// WithdrawHandler 常规提现入口：登录态（JWT）取钱包地址，业务身份不再信
// 裸 wallet header；签名/单号/金额在 body，透传 trade-svr Withdraw RPC
// （Vault 域 EIP-712 验签仍在 trade-svr）
func WithdrawHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.WithdrawReq
		if err := httpx.Parse(r, &req); err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		ctx, err := authedCtx(svcCtx, r)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, xerr.New(xerr.CodeUnauthorized, ""))
			return
		}

		l := logic.NewWithdrawLogic(ctx, svcCtx)
		resp, err := l.Withdraw(&req)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
