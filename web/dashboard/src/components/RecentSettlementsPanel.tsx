// RecentSettlementsPanel.tsx 最近链上结算（点击 hash 复制）
import { useCallback, useState } from 'react'
import { Panel, EmptyState } from './Panel'
import { fmtTime, shortHash } from '../lib/format'
import type { RecentSettlement } from '../lib/api'

export function RecentSettlementsPanel({ settlements }: { settlements: RecentSettlement[] }) {
  const [copied, setCopied] = useState<string | null>(null)
  const copy = useCallback((hash: string) => {
    void navigator.clipboard?.writeText(hash)
    setCopied(hash)
    setTimeout(() => setCopied((cur) => (cur === hash ? null : cur)), 800)
  }, [])

  return (
    <Panel title="Settlements">
      {settlements.length === 0 ? (
        <EmptyState message="No settlements yet" />
      ) : (
        <div className="max-h-56 overflow-auto">
          <table className="sticky-head w-full text-xs">
            <thead>
              <tr className="text-left text-[11px] text-hx-dim">
                <th className="py-1 pr-2 font-medium">Time</th>
                <th className="py-1 pr-2 font-medium">Trade ID</th>
                <th className="py-1 font-medium">Tx hash</th>
              </tr>
            </thead>
            <tbody>
              {settlements.map((s) => (
                <tr key={`${s.trade_id}-${s.tx_hash}`} className="text-left hover:bg-white/5">
                  <td className="num py-0.5 pr-2 text-hx-dim">{fmtTime(s.settled_time_ms)}</td>
                  <td className="num py-0.5 pr-2">{s.trade_id}</td>
                  <td className="num py-0.5">
                    <button
                      className="text-sky-400 hover:underline"
                      onClick={() => copy(s.tx_hash)}
                      title={s.tx_hash}
                    >
                      {copied === s.tx_hash ? 'Copied' : shortHash(s.tx_hash)}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Panel>
  )
}
