// Panel.tsx 共享面板容器与状态徽章
import type { ReactNode } from 'react'

// actions 可选：标题右侧的操作区（如 token 切换下拉）
export function Panel({ title, actions, children, className = '' }: {
  title: string
  actions?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <section className={`rounded-lg border border-hx-border bg-hx-panel p-3 ${className}`}>
      <div className="mb-2 flex items-center justify-between gap-2">
        <h2 className="text-xs font-medium tracking-wide text-hx-dim uppercase">{title}</h2>
        {actions}
      </div>
      {children}
    </section>
  )
}

// EmptyState 面板空态（明确文案，不用破折号占位）
export function EmptyState({ message }: { message: string }) {
  return <div className="py-4 text-center text-xs text-hx-dim">{message}</div>
}

// StatusChip 语义化状态徽章：状态用颜色区分，文案用友好英文
const CHIP_STYLES: Record<string, string> = {
  green: 'bg-emerald-500/15 text-emerald-400 border-emerald-500/30',
  blue: 'bg-sky-500/15 text-sky-400 border-sky-500/30',
  amber: 'bg-amber-500/15 text-amber-400 border-amber-500/30',
  red: 'bg-red-500/15 text-red-400 border-red-500/30',
  gray: 'bg-white/5 text-hx-dim border-white/10',
  teal: 'bg-teal-500/15 text-teal-300 border-teal-500/30',
}

export function StatusChip({ tone, label }: { tone: keyof typeof CHIP_STYLES; label: string }) {
  return (
    <span className={`inline-block rounded border px-1.5 py-0.5 text-[11px] leading-4 whitespace-nowrap ${CHIP_STYLES[tone]}`}>
      {label}
    </span>
  )
}

// 订单状态 → 徽章（consts.OrderStatus 友好化）
export function OrderStatusChip({ status }: { status: string }) {
  const map: Record<string, { tone: keyof typeof CHIP_STYLES; label: string }> = {
    PENDING: { tone: 'blue', label: 'Queued' },
    RELAYING: { tone: 'blue', label: 'Submitting' },
    SENT: { tone: 'blue', label: 'On the book' },
    CANCEL_REQUESTED: { tone: 'amber', label: 'Cancelling' },
    PARTIAL_FILLED: { tone: 'amber', label: 'Partially filled' },
    FILLED: { tone: 'green', label: 'Filled' },
    CANCELED: { tone: 'gray', label: 'Cancelled' },
    SETTLED: { tone: 'teal', label: 'Done' },
  }
  const chip = map[status] ?? { tone: 'gray' as const, label: status || 'Unknown' }
  return <StatusChip tone={chip.tone} label={chip.label} />
}

// 成交状态 → 徽章（clear_status 状态机 + 链上结算状态）
export function TradeStatusChip({ clearStatus, settleStatus }: { clearStatus: number; settleStatus: number }) {
  if (clearStatus === 3) return <StatusChip tone="red" label="Clearing failed" />
  if (settleStatus === 1) return <StatusChip tone="teal" label="Settled on-chain" />
  if (clearStatus === 2) return <StatusChip tone="amber" label="Cleared, settling" />
  return <StatusChip tone="blue" label="Clearing" />
}
