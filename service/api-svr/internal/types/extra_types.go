// extra_types.go 手工路由（handler/extraroutes.go）的请求/响应类型。
// 登录态与 dashboard 个人数据接口不进 api-svr.api（避免 goctl 整库重新生成
// 覆盖手写 handler），类型随路由一起手工维护
package types

// ChallengeReq 登录挑战请求：仅声明地址，真伪由后续签名证明
type ChallengeReq struct {
	Address string `json:"address"`
}

// ChallengeResp 登录挑战：message 为 EIP-191 personal_sign 对象（内含
// 站点提示/地址/nonce/时间戳），expireAt 为挑战过期 unix 秒
type ChallengeResp struct {
	Message  string `json:"message"`
	Nonce    string `json:"nonce"`
	ExpireAt int64  `json:"expire_at"`
}

// LoginReq 登录提交：challenge 下发的 nonce + 钱包对 message 的 personal_sign
type LoginReq struct {
	Address   string `json:"address"`
	Nonce     string `json:"nonce"`
	Signature string `json:"signature"`
}

// LoginResp 登录成功：JWT 与过期时间（unix 秒），后续请求走
// Authorization: Bearer
type LoginResp struct {
	Token    string `json:"token"`
	Address  string `json:"address"`
	ExpireAt int64  `json:"expire_at"`
}

// TokenInfoResp token 元数据（trade-svr token_tab + NATIVE 内置）
type TokenInfoResp struct {
	Symbol   string `json:"symbol"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	Decimals int32  `json:"decimals"`
}

// TokensResp token 列表 + 下单 EIP-712 签名域参数（前端签名与 trade-svr
// 验签两侧共用，前端不硬编码域）
type TokensResp struct {
	Tokens        []TokenInfoResp `json:"tokens"`
	ChainId       int64           `json:"chain_id"`
	VaultAddr     string          `json:"vault_addr"`
	DomainName    string          `json:"domain_name"`
	DomainVersion string          `json:"domain_version"`
}

// BalanceResp 单 token 四字段余额（人读十进制串）
type BalanceResp struct {
	Token            string `json:"token"`
	SettledAvailable string `json:"settled_available"`
	SettledFrozen    string `json:"settled_frozen"`
	PendingAvailable string `json:"pending_available"`
	PendingFrozen    string `json:"pending_frozen"`
}

type BalancesResp struct {
	Balances []BalanceResp `json:"balances"`
}

// MyOrderResp 我的订单（order_tab）
type MyOrderResp struct {
	OrderId      string `json:"order_id"`
	Market       string `json:"market"`
	Side         int32  `json:"side"` // 1 buy 2 sell
	Type         int32  `json:"type"` // 1 limit 2 market
	Price        string `json:"price"`
	Amount       string `json:"amount"`
	RemainAmount string `json:"remain_amount"`
	Status       string `json:"status"`
	CreatedAtMs  int64  `json:"created_at_ms"`
}

type MyOrdersResp struct {
	Orders []MyOrderResp `json:"orders"`
}

// MyTradeResp 我的成交（trade_tab 我方视角）
type MyTradeResp struct {
	TradeId      int64  `json:"trade_id"`
	Market       string `json:"market"`
	TradeTimeMs  int64  `json:"trade_time_ms"`
	Price        string `json:"price"`
	Amount       string `json:"amount"`
	QuoteAmount  string `json:"quote_amount"`
	Side         int32  `json:"side"`          // 我方方向 1 buy 2 sell
	Role         string `json:"role"`          // taker / maker
	OrderId      string `json:"order_id"`      // 我方订单号
	Fee          string `json:"fee"`           // 我方手续费（收到 token 计价）
	FeeToken     string `json:"fee_token"`     // 手续费 token 符号
	ClearStatus  int32  `json:"clear_status"`  // 1 clearing 2 cleared 3 failed
	SettleStatus int32  `json:"settle_status"` // 0 未上链 1 已上链
}

type MyTradesResp struct {
	Trades []MyTradeResp `json:"trades"`
}

// MyOrdersReqQuery / MyTradesReqQuery GET 查询参数（logic 从 URL 解析）
type MyListQuery struct {
	Market string
	Limit  int
}
