// TokenBalances.tsx 登录用户余额：单 token 视图 + 下拉切换（token 数量增长
// 不挤页面）。四字段直出后端 ex:bal 口径，配友好文案与悬浮说明，total 为
// 四项之和。默认选中「首个有余额的 token」，无余额则取第一个。
import { useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import { Panel, EmptyState, StatusChip } from './Panel'
import { shortAddress, sumDecimal } from '../lib/format'
import { useAuth } from '../hooks/useAuth'
import type { Balance, TokenInfo } from '../lib/api'

// 四字段余额的展示语义（与 common/lua/ex.lua FLD_* 对齐，文案面向用户）
const FIELDS: { key: keyof Balance; label: string; hint: string }[] = [
  { key: 'settled_available', label: 'Ready to trade', hint: 'Settled funds, free to place orders or withdraw' },
  { key: 'settled_frozen', label: 'Locked (settled)', hint: 'Held by your open orders, from settled funds' },
  { key: 'pending_available', label: 'Incoming', hint: 'Received from recent fills, waiting for on-chain settlement' },
  { key: 'pending_frozen', label: 'Locked (incoming)', hint: 'Held by your open orders, from not-yet-settled funds' },
]

function totalOf(b: Balance): number {
  return Number(sumDecimal(
    b.settled_available,
    b.settled_frozen,
    b.pending_available,
    b.pending_frozen,
  ))
}

export function TokenBalances({ balances, tokens }: { balances: Balance[] | null; tokens: TokenInfo[] }) {
  const { isLoggedIn } = useAuth()
  const [picked, setPicked] = useState<string>('')

  const active = useMemo(() => {
    if (!balances?.length) return null
    return (
      balances.find((b) => b.token === picked) ??
      balances.find((b) => totalOf(b) > 0) ??
      balances[0]
    )
  }, [balances, picked])

  const token = active ? tokens.find((t) => t.symbol === active.token) : undefined

  return (
    <Panel
      title="My balances"
      actions={balances && balances.length > 0 ? (
        <select
          value={active?.token ?? ''}
          onChange={(e) => setPicked(e.target.value)}
          className="rounded border border-hx-border bg-hx-bg px-2 py-1 text-xs text-hx-text"
          aria-label="Select token"
        >
          {balances.map((b) => (
            <option key={b.token} value={b.token}>{b.token}</option>
          ))}
        </select>
      ) : undefined}
    >
      {!isLoggedIn ? (
        <EmptyState message="Connect your wallet and sign in to see your balances" />
      ) : balances === null ? (
        <EmptyState message="Loading balances…" />
      ) : !active ? (
        <EmptyState message="No balance records yet" />
      ) : (
        <div className="flex flex-col gap-2">
          <div className="flex items-baseline justify-between">
            <span className="text-sm font-semibold">{active.token}</span>
            {token && (
              <span className="num text-[10px] text-hx-dim" title={`${token.name} · ${token.address}`}>
                {shortAddress(token.address)}
              </span>
            )}
          </div>
          <dl className="grid grid-cols-2 gap-x-3 gap-y-2">
            {FIELDS.map((f) => (
              <div key={f.key} className="rounded border border-hx-border bg-hx-bg p-2" title={f.hint}>
                <dt className="cursor-help text-[11px] text-hx-dim">{f.label}</dt>
                <dd className="num mt-0.5 text-sm">{active[f.key]}</dd>
              </div>
            ))}
          </dl>
          <div className="flex items-baseline justify-between rounded border border-hx-border bg-hx-bg p-2">
            <span className="text-[11px] text-hx-dim" title="Sum of the four fields above">Total</span>
            <span className="num text-sm font-medium">{sumDecimal(
              active.settled_available,
              active.settled_frozen,
              active.pending_available,
              active.pending_frozen,
            )}</span>
          </div>
          <p className="text-[10px] leading-4 text-hx-dim">
            Balances update as fills clear and settle on-chain. Hover a field for details.
          </p>
        </div>
      )}
    </Panel>
  )
}

export function SignedInGate({ label, children }: { label: string; children: ReactNode }) {
  const { isLoggedIn } = useAuth()
  if (isLoggedIn) return <>{children}</>
  return (
    <Panel title={label}>
      <div className="flex flex-col items-center gap-2 py-4">
        <StatusChip tone="gray" label="Private" />
        <EmptyState message="Sign in with your wallet to view this section" />
      </div>
    </Panel>
  )
}
