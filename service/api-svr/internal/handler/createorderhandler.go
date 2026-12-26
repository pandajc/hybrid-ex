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

// CreateOrderHandler 下单入口：登录态（JWT）取钱包地址，业务身份不再信
// 裸 wallet header；订单字段与 EIP-712 签名在 body，透传 trade-svr
// CreateOrder RPC（common/tradesig Order 类型入签，trade-svr 拦截器验签）
func CreateOrderHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateOrderReq
		if err := httpx.Parse(r, &req); err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		ctx, err := authedCtx(svcCtx, r)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, xerr.New(xerr.CodeUnauthorized, ""))
			return
		}

		l := logic.NewCreateOrderLogic(ctx, svcCtx)
		resp, err := l.CreateOrder(&req)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
