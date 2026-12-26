// extraroutes.go 手工注册的路由与登录态保护包装：登录态与 dashboard 个人
// 数据接口不进 api-svr.api（避免 goctl 整库重新生成覆盖手写 handler），
// apisvr.go 启动时调用 RegisterExtraRoutes 登记。
//
// 响应全部经 SetupErrorHandlers 的全局信封 {code, msg, data} 输出；错误经
// classify 归类（业务/系统分级，不外泄内部细节）。
//
// 身份链路：EIP-191 钱包签名登录 → JWT（claims.address）→ 受保护接口解析
// Bearer 注入 logic.CtxKeyWallet → logic 以 gRPC metadata 透传 trade-svr。
package handler

import (
	"context"
	"net/http"
	"strconv"

	xerr "hybrid-ex/common/err"
	"hybrid-ex/service/api-svr/internal/logic"
	"hybrid-ex/service/api-svr/internal/svc"
	"hybrid-ex/service/api-svr/internal/types"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/httpx"
	"google.golang.org/grpc/metadata"
)

// protected 登录态包装：解析 Bearer JWT，地址注入请求 context（与
// wallet header 时代的 CtxKeyWallet 注入同键，logic 无感）
func protected(svcCtx *svc.ServiceContext, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, err := authedCtx(svcCtx, r)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, xerr.New(xerr.CodeUnauthorized, ""))
			return
		}
		next(w, r.WithContext(ctx))
	}
}

// authedCtx 解析 Authorization: Bearer JWT，返回注入登录地址的请求 context。
// 下单/撤单/提现与 /api/me/* 同一登录态口径
func authedCtx(svcCtx *svc.ServiceContext, r *http.Request) (context.Context, error) {
	address, err := svcCtx.Auth.WalletFromRequest(r)
	if err != nil {
		return nil, err
	}
	return context.WithValue(r.Context(), logic.CtxKeyWallet{}, address), nil
}

// myWalletCtx 取 protected 注入的登录地址（handler 转发 logic 前使用）
func myWalletCtx(ctx context.Context) (string, bool) {
	return logic.WalletFromCtx(ctx)
}

// withWallet 登录地址透传下游（gRPC metadata，与下单同一身份口径，
// trade-svr WalletFromContext 读取）
func withWallet(ctx context.Context, wallet string) context.Context {
	return metadata.AppendToOutgoingContext(ctx, "wallet", wallet)
}

// queryLimit limit 查询参数解析：缺省/越界返回 0（logic 侧归一默认值）
func queryLimit(r *http.Request) int {
	n, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// RegisterExtraRoutes 手工路由登记（apisvr.go 调用）
func RegisterExtraRoutes(server *rest.Server, svcCtx *svc.ServiceContext) {
	authH := NewAuthHandler(svcCtx)
	server.AddRoutes([]rest.Route{
		{Method: http.MethodPost, Path: "/api/auth/challenge", Handler: authH.Challenge},
		{Method: http.MethodPost, Path: "/api/auth/login", Handler: authH.Login},
		{Method: http.MethodGet, Path: "/api/tokens", Handler: TokensHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/api/me/balances", Handler: protected(svcCtx, MyBalancesHandler(svcCtx))},
		{Method: http.MethodGet, Path: "/api/me/orders", Handler: protected(svcCtx, MyOrdersHandler(svcCtx))},
		{Method: http.MethodGet, Path: "/api/me/trades", Handler: protected(svcCtx, MyTradesHandler(svcCtx))},
	})
}

// TokensHandler GET /api/tokens：token 元数据 + 下单 EIP-712 签名域参数
func TokensHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := svcCtx.TradeSvr.ListTokens(r.Context(), &trade_svr.ListTokensReq{})
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err) // classify → 50100 upstream
			return
		}
		tokens := make([]types.TokenInfoResp, 0, len(resp.Tokens))
		for _, t := range resp.Tokens {
			tokens = append(tokens, types.TokenInfoResp{
				Symbol: t.Symbol, Name: t.Name, Address: t.Address, Decimals: t.Decimals,
			})
		}
		httpx.OkJsonCtx(r.Context(), w, types.TokensResp{
			Tokens:        tokens,
			ChainId:       resp.ChainId,
			VaultAddr:     resp.VaultAddr,
			DomainName:    resp.DomainName,
			DomainVersion: resp.DomainVersion,
		})
	}
}

// MyBalancesHandler GET /api/me/balances：登录用户各 token 四字段余额
func MyBalancesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		wallet, ok := myWalletCtx(r.Context())
		if !ok {
			httpx.ErrorCtx(r.Context(), w, xerr.New(xerr.CodeUnauthorized, ""))
			return
		}
		resp, err := svcCtx.TradeSvr.GetBalances(withWallet(r.Context(), wallet), &trade_svr.GetBalancesReq{})
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		balances := make([]types.BalanceResp, 0, len(resp.Balances))
		for _, b := range resp.Balances {
			balances = append(balances, types.BalanceResp{
				Token:            b.Token,
				SettledAvailable: b.SettledAvailable,
				SettledFrozen:    b.SettledFrozen,
				PendingAvailable: b.PendingAvailable,
				PendingFrozen:    b.PendingFrozen,
			})
		}
		httpx.OkJsonCtx(r.Context(), w, types.BalancesResp{Balances: balances})
	}
}

// MyOrdersHandler GET /api/me/orders：登录用户订单列表（可选 market/limit 过滤）
func MyOrdersHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		wallet, ok := myWalletCtx(r.Context())
		if !ok {
			httpx.ErrorCtx(r.Context(), w, xerr.New(xerr.CodeUnauthorized, ""))
			return
		}
		resp, err := svcCtx.TradeSvr.GetMyOrders(withWallet(r.Context(), wallet), &trade_svr.MyOrdersReq{
			Market: r.URL.Query().Get("market"),
			Limit:  int32(queryLimit(r)),
		})
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		orders := make([]types.MyOrderResp, 0, len(resp.Orders))
		for _, o := range resp.Orders {
			orders = append(orders, types.MyOrderResp{
				OrderId: o.OrderId, Market: o.Market, Side: o.Side, Type: o.Type,
				Price: o.Price, Amount: o.Amount, RemainAmount: o.RemainAmount,
				Status: o.Status, CreatedAtMs: o.CreatedAtMs,
			})
		}
		httpx.OkJsonCtx(r.Context(), w, types.MyOrdersResp{Orders: orders})
	}
}

// MyTradesHandler GET /api/me/trades：登录用户成交列表（可选 market/limit 过滤）
func MyTradesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		wallet, ok := myWalletCtx(r.Context())
		if !ok {
			httpx.ErrorCtx(r.Context(), w, xerr.New(xerr.CodeUnauthorized, ""))
			return
		}
		resp, err := svcCtx.TradeSvr.GetMyTrades(withWallet(r.Context(), wallet), &trade_svr.MyTradesReq{
			Market: r.URL.Query().Get("market"),
			Limit:  int32(queryLimit(r)),
		})
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		trades := make([]types.MyTradeResp, 0, len(resp.Trades))
		for _, t := range resp.Trades {
			trades = append(trades, types.MyTradeResp{
				TradeId: t.TradeId, Market: t.Market, TradeTimeMs: t.TradeTimeMs,
				Price: t.Price, Amount: t.Amount, QuoteAmount: t.QuoteAmount,
				Side: t.Side, Role: t.Role, OrderId: t.OrderId,
				Fee: t.Fee, FeeToken: t.FeeToken,
				ClearStatus: t.ClearStatus, SettleStatus: t.SettleStatus,
			})
		}
		httpx.OkJsonCtx(r.Context(), w, types.MyTradesResp{Trades: trades})
	}
}
