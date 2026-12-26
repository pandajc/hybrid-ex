// Header.tsx 顶栏：品牌/市场切换/行情摘要/钱包连接与登录
import { ConnectButton } from '@rainbow-me/rainbowkit'
import { useAuth } from '../hooks/useAuth'
import { fmtPrice, shortAddress } from '../lib/format'
import type { DepthData } from '../lib/api'

function Stat({ label, value, tone = '' }: { label: string; value: string; tone?: string }) {
  return (
    <div className="flex items-center gap-1 rounded-full border border-hx-border bg-hx-bg px-2.5 py-0.5 text-xs">
      <span className="text-hx-dim">{label}</span>
      <span className={`num font-medium ${tone || 'text-hx-text'}`}>{value}</span>
    </div>
  )
}

export function Header({ market, markets, depth, onMarketChange }: {
  market: string
  markets: string[]
  depth: DepthData | null
  onMarketChange: (m: string) => void
}) {
  const { isLoggedIn, jwtAddress, logout } = useAuth()
  const ready = depth !== null

  return (
    <header className="sticky top-0 z-10 flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-hx-border bg-hx-panel px-4 py-2.5">
      <h1 className="text-sm font-semibold tracking-wide">
        Hybrid Exchange
        <span className="ml-2 rounded bg-white/5 px-1.5 py-0.5 text-[10px] font-normal text-hx-dim">DASHBOARD</span>
      </h1>

      <select
        value={market}
        onChange={(e) => onMarketChange(e.target.value)}
        className="rounded border border-hx-border bg-hx-bg px-2 py-1 text-xs text-hx-text"
        aria-label="Select market"
      >
        {markets.length === 0 && <option value="">Loading markets…</option>}
        {markets.map((m) => (
          <option key={m} value={m}>{m}</option>
        ))}
      </select>

      <div className="flex flex-wrap items-center gap-2">
        <Stat label="Best bid" value={ready ? fmtPrice(depth!.best_bid) : '-'} tone="text-hx-bid" />
        <Stat label="Best ask" value={ready ? fmtPrice(depth!.best_ask) : '-'} tone="text-hx-ask" />
        <Stat label="Mid" value={ready ? fmtPrice(depth!.mid_price) : '-'} />
        <Stat label="Spread" value={ready ? fmtPrice(depth!.spread) : '-'} />
        {/* 次要统计小屏隐藏，避免顶栏挤成多行 */}
        <div className="hidden md:flex items-center gap-2">
          <Stat label="Open orders" value={ready ? String(depth!.total_orders) : '-'} />
          <Stat label="Seq" value={ready ? String(depth!.sequence) : '-'} />
        </div>
      </div>

      <div className="ml-auto flex items-center gap-2">
        {isLoggedIn ? (
          <div className="flex items-center gap-2">
            <span className="text-xs text-hx-dim">
              Signed in as <span className="num text-hx-text">{shortAddress(jwtAddress ?? '')}</span>
            </span>
            <button
              onClick={logout}
              className="rounded border border-hx-border px-2 py-1 text-xs text-hx-dim hover:text-hx-text"
            >
              Sign out
            </button>
          </div>
        ) : (
          <SignInButton />
        )}
        <ConnectButton showBalance={false} chainStatus="icon" />
      </div>
    </header>
  )
}

// SignInButton 登录重试入口：仅在「已连接但未登录」时出现——正常路径由
// 连接后自动签名覆盖，这里承接两种场景：自动签名被用户拒绝后的重试、
// 刷新页面恢复连接但 JWT 失效后的补签。未连接时不渲染（避免与 Connect
// 按钮并列造成困惑），失败原因就地展示
function SignInButton() {
  const { login, loginPending, loginError, walletAddress } = useAuth()
  if (!walletAddress) return null
  return (
    <div className="flex flex-col items-end gap-1">
      <button
        onClick={() => void login()}
        disabled={loginPending}
        className="rounded border border-sky-500/40 bg-sky-500/10 px-3 py-1 text-xs text-sky-300 hover:bg-sky-500/20 disabled:opacity-50"
      >
        {loginPending ? 'Waiting for signature…' : loginError ? 'Retry sign-in' : 'Sign in'}
      </button>
      {loginError && (
        <span className="max-w-64 text-right text-[11px] leading-4 text-hx-ask" role="alert">
          {loginError}
        </span>
      )}
    </div>
  )
}
