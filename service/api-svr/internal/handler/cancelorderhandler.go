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

// CancelOrderHandler 撤单入口：wallet 走 HTTP header（身份真伪由 trade-svr 的
// gRPC 验签拦截器 fail-closed 确认），订单号与 EIP-712 签名在 body，
// 透传 trade-svr CancelOrder RPC（common/tradesig CancelOrder 类型入签）
func CancelOrderHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CancelOrderReq
		if err := httpx.Parse(r, &req); err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		wallet := r.Header.Get("wallet")
		if wallet == "" {
			httpx.ErrorCtx(r.Context(), w, fmt.Errorf("wallet header is required"))
			return
		}

		l := logic.NewCancelOrderLogic(context.WithValue(r.Context(), logic.CtxKeyWallet{}, wallet), svcCtx)
		resp, err := l.CancelOrder(&req)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
