// RecentTradesPanel.tsx 最近成交流水（公开行情）：含 Trade ID，可与
// Settlements 面板中同一笔成交的链上批次对上。
// Amount/Quote 直出后端规范十进制串：固定 4 位舍入会把市价买小预算的灰尘成交
// （amount=0.000003998）显示成 0，看起来像 bug。Price 仍按 2 位格式化
import { Panel, EmptyState } from './Panel'
import { fmtPrice, fmtTime } from '../lib/format'
import type { RecentTrade } from '../lib/api'

export function RecentTradesPanel({ trades }: { trades: RecentTrade[] }) {
  return (
    <Panel title="Recent trades">
      {trades.length === 0 ? (
        <EmptyState message="No trades yet" />
      ) : (
        <div className="max-h-56 overflow-auto">
          <table className="sticky-head w-full text-xs">
            <thead>
              <tr className="text-right text-[11px] text-hx-dim">
                <th className="py-1 pr-2 text-left font-medium">Trade ID</th>
                <th className="py-1 pr-2 text-left font-medium">Time</th>
                <th className="py-1 pr-2 font-medium">Price</th>
                <th className="py-1 pr-2 font-medium">Amount</th>
                <th className="py-1 font-medium">Quote</th>
              </tr>
            </thead>
            <tbody>
              {trades.map((t) => (
                <tr key={t.trade_id} className="text-right hover:bg-white/5">
                  <td className="num py-0.5 pr-2 text-left text-hx-dim" title={String(t.trade_id)}>
                    {t.trade_id}
                  </td>
                  <td className="num py-0.5 pr-2 text-left text-hx-dim">{fmtTime(t.trade_time_ms)}</td>
                  <td className={`num py-0.5 pr-2 ${t.taker_side === 'BUY' ? 'text-hx-bid' : 'text-hx-ask'}`}>
                    {fmtPrice(t.price)}
                  </td>
                  <td className="num py-0.5 pr-2" title={t.amount}>{t.amount}</td>
                  <td className="num py-0.5" title={t.quote_amount}>{t.quote_amount}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Panel>
  )
}
