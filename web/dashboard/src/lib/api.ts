// api.ts api-svr HTTP 客户端：公开行情接口 + 登录态（JWT Bearer）个人数据接口
export interface TokenInfo {
  symbol: string
  name: string
  address: string
  decimals: number
}

export interface TokensResp {
  tokens: TokenInfo[]
  chain_id: number
  vault_addr: string
  domain_name: string
  domain_version: string
}

export interface DepthLevel {
  price: string
  total: string
  cumulative: string
  orders: number
}

export interface DepthData {
  market: string
  timestamp_ms: number
  sequence: number
  total_orders: number
  best_bid: string
  best_ask: string
  spread: string
  mid_price: string
  bids: DepthLevel[]
  asks: DepthLevel[]
}

export interface RecentTrade {
  trade_id: number
  trade_time_ms: number
  price: string
  amount: string
  quote_amount: string
  taker_side: string
}

export interface RecentSettlement {
  trade_id: number
  settled_time_ms: number
  tx_hash: string
}

export interface ChallengeResp {
  message: string
  nonce: string
  expire_at: number
}

export interface LoginResp {
  token: string
  address: string
  expire_at: number
}

export interface Balance {
  token: string
  settled_available: string
  settled_frozen: string
  pending_available: string
  pending_frozen: string
}

export interface MyOrder {
  order_id: string
  market: string
  side: number // 1 buy 2 sell
  type: number // 1 limit 2 market
  price: string
  amount: string
  remain_amount: string
  status: string
  created_at_ms: number
}

export interface MyTrade {
  trade_id: number
  market: string
  trade_time_ms: number
  price: string
  amount: string
  quote_amount: string
  side: number
  role: 'taker' | 'maker'
  order_id: string
  fee: string
  fee_token: string
  clear_status: number
  settle_status: number
}

// JWT 存取（localStorage 持久化，刷新页面免重签）
const TOKEN_KEY = 'hx_jwt'

export function loadToken(): string | null {
  return localStorage.getItem(TOKEN_KEY)
}

export function saveToken(token: string): void {
  localStorage.setItem(TOKEN_KEY, token)
}

export function clearToken(): void {
  localStorage.removeItem(TOKEN_KEY)
}

// ApiError 后端业务错误（信封 code != 0）：msg 已是用户可读文案，不携带
// 内部细节/堆栈
export class ApiError extends Error {
  readonly code: number
  constructor(code: number, msg: string) {
    super(msg)
    this.name = 'ApiError'
    this.code = code
  }
}

// 服务端兜底文案（System busy 等）统一从这里出，前端不给未知系统错误
// 展示任何内部细节
const GENERIC_ERROR = 'System busy, please try again later'

// FRIENDLY_MSGS 错误码 → 前端文案（与 common/err 码表对齐）。未知业务码
// （4xxxx）回退服务端短文案；未知/系统码一律兜底
const FRIENDLY_MSGS: Record<number, string> = {
  // 40000 不在此覆盖：参数校验的拒绝文案由服务端透传（带换算说明/可修正点），
  // 走下方 4xxxx 原文回退（120 字符上限内）
  40100: 'Sign in required',
  40101: 'Login challenge expired, please retry sign-in',
  40102: 'Signature verification failed',
  41000: 'Request rejected by business rules',
  41001: 'Insufficient balance for this order',
  41002: 'Duplicate order request',
  41003: 'Order signature verification failed',
  41004: 'Signature expired, please try again',
  41005: 'Order not found',
  41006: 'Market is not supported',
  41008: 'Request exceeds the allowed limit',
  41009: 'Account is frozen, please contact support',
  41010: 'Token is not supported',
  50000: GENERIC_ERROR,
  50100: 'Service temporarily unavailable, please try again later',
}

function friendlyMessage(code: number, raw?: string): string {
  const known = FRIENDLY_MSGS[code]
  if (known) return known
  if (code >= 40000 && code < 50000 && raw && raw.length <= 120) return raw
  return GENERIC_ERROR
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const headers: Record<string, string> = {
    ...(init?.headers as Record<string, string> | undefined),
  }
  const token = loadToken()
  if (token) headers['Authorization'] = `Bearer ${token}`
  const res = await fetch(path, { ...init, headers })

  // 信封 {code, msg, data}：以 body.code 为准（HTTP 状态仅参考）
  let body: unknown = null
  try {
    body = await res.json()
  } catch {
    // 非 JSON（网关层 502 等）
  }
  if (body && typeof body === 'object' && 'code' in (body as Record<string, unknown>)) {
    const env = body as { code: number; msg?: string; data?: T }
    if (env.code === 0) return env.data as T
    // JWT 失效：广播登出（useAuth 监听后清登录态，避免反复 401）
    if (env.code === 40100) window.dispatchEvent(new Event('hx-unauthorized'))
    throw new ApiError(env.code, friendlyMessage(env.code, env.msg))
  }
  if (!res.ok) throw new ApiError(50000, GENERIC_ERROR)
  return body as T
}

// ---------- public market data ----------
export const getMarkets = () => request<{ markets: string[] }>('/api/markets')
export const getDepth = (market: string) =>
  request<{ ready: boolean; data: DepthData | null }>(`/api/depth/${encodeURIComponent(market)}`)
export const getRecentTrades = (market: string) =>
  request<{ trades: RecentTrade[] }>(`/api/trades?market=${encodeURIComponent(market)}`)
export const getRecentSettlements = (market: string) =>
  request<{ settlements: RecentSettlement[] }>(`/api/settlements?market=${encodeURIComponent(market)}`)
export const getTokens = () => request<TokensResp>('/api/tokens')

// ---------- auth ----------
export const postChallenge = (address: string) =>
  request<ChallengeResp>('/api/auth/challenge', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ address }),
  })

export const postLogin = (address: string, nonce: string, signature: string) =>
  request<LoginResp>('/api/auth/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ address, nonce, signature }),
  })

// ---------- personal (JWT required) ----------
export const getMyBalances = () => request<{ balances: Balance[] }>('/api/me/balances')
export const getMyOrders = (market: string) =>
  request<{ orders: MyOrder[] }>(
    `/api/me/orders?limit=50${market ? `&market=${encodeURIComponent(market)}` : ''}`,
  )
export const getMyTrades = (market: string) =>
  request<{ trades: MyTrade[] }>(
    `/api/me/trades?limit=50${market ? `&market=${encodeURIComponent(market)}` : ''}`,
  )

// ---------- order actions ----------
export interface OrderRequest {
  order_id: string
  market: string
  side: string
  type: string
  price: string
  amount: string
  // uint64：JSON 数字形态（毫秒时间戳 < 2^53，安全）；签名内为 bigint
  nonce: number
  expire_at: number
  signature: string
}

export const postOrder = (order: OrderRequest) =>
  request<{ order_id: string; status: string }>('/api/order', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(order),
  })

export const postCancelOrder = (orderId: string, signature: string) =>
  request<{ order_id: string; status: string }>('/api/order/cancel', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ order_id: orderId, signature }),
  })
