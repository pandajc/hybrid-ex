// MyTrades.tsx 我的成交列表：我方视角（角色/方向/手续费）+ 清算与链上结算状态
// Amount/Fee 直出后端规范十进制串，不走 fmtAmount 固定 4 位——灰尘级成交
// （市价买小预算 0.000003998）会被舍入成 0，看起来像 bug
import { Panel, EmptyState, TradeStatusChip } from './Panel'
import { fmtPrice, fmtTime } from '../lib/format'
import type { MyTrade } from '../lib/api'

export function MyTrades({ trades }: { trades: MyTrade[] | null }) {
  return (
    <Panel title="My recent fills">
      {trades === null ? (
        <EmptyState message="Loading fills…" />
      ) : trades.length === 0 ? (
        <EmptyState message="No fills yet" />
      ) : (
        <div className="max-h-72 overflow-auto">
          <table className="sticky-head w-full text-xs">
            <thead>
              <tr className="text-right text-[11px] text-hx-dim">
                <th className="py-1 pr-2 text-left font-medium">Time</th>
                <th className="py-1 pr-2 text-left font-medium">Market</th>
                <th className="py-1 pr-2 text-left font-medium">Side</th>
                <th className="py-1 pr-2 text-left font-medium">Role</th>
                <th className="py-1 pr-2 font-medium">Price</th>
                <th className="py-1 pr-2 font-medium">Amount</th>
                <th className="py-1 pr-2 font-medium">Fee</th>
                <th className="py-1 font-medium">Status</th>
              </tr>
            </thead>
            <tbody>
              {trades.map((t) => (
                <tr key={t.trade_id} className="text-right hover:bg-white/5" title={`Trade ${t.trade_id} · order ${t.order_id}`}>
                  <td className="num py-0.5 pr-2 text-left text-hx-dim">{fmtTime(t.trade_time_ms)}</td>
                  <td className="py-0.5 pr-2 text-left">{t.market}</td>
                  <td className={`py-0.5 pr-2 text-left ${t.side === 1 ? 'text-hx-bid' : 'text-hx-ask'}`}>
                    {t.side === 1 ? 'Buy' : 'Sell'}
                  </td>
                  <td className="py-0.5 pr-2 text-left capitalize text-hx-dim">{t.role}</td>
                  <td className="num py-0.5 pr-2">{fmtPrice(t.price)}</td>
                  <td className="num py-0.5 pr-2" title={t.amount}>{t.amount}</td>
                  <td className="num py-0.5 pr-2 text-hx-dim">
                    {Number(t.fee) > 0 ? `${t.fee} ${t.fee_token}` : '—'}
                  </td>
                  <td className="py-0.5">
                    <TradeStatusChip clearStatus={t.clear_status} settleStatus={t.settle_status} />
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
