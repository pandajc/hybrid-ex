// DepthPanel.tsx 市场深度：单一对称表格（背靠背柱形）。
// 布局 [Bid Amount | Bid Price ‖ Ask Price | Ask Amount]，bids 柱形锚定在
// 中缝右缘向左生长，asks 锚定在中缝左缘向右生长，两侧共享同一比例尺——
// 对称且柱形背靠背。旧版 canvas 固定内边距会在窄屏文字压条，DOM 布局无此
// 问题；行可点击回填下单价格。
import type { CSSProperties } from 'react'
import { Panel, EmptyState } from './Panel'
import { fmtAmount, fmtPrice } from '../lib/format'
import type { DepthData } from '../lib/api'

const ROWS = 12

// barStyle 背景渐变模拟柱形：anchor 'right' 柱形贴右缘向左生长（bid 侧），
// 'left' 贴左缘向右生长（ask 侧）；ratio ∈ (0,1] 为共享比例尺下的占比
function barStyle(ratio: number, anchor: 'left' | 'right'): CSSProperties {
  const pct = Math.max(ratio * 100, 1.5)
  const color = anchor === 'right' ? 'rgba(38,166,154,0.16)' : 'rgba(239,83,80,0.16)'
  return { background: `linear-gradient(to ${anchor}, ${color} 0%, ${color} ${pct}%, transparent ${pct}%)` }
}

export function DepthPanel({ depth, loading, onPickPrice }: {
  depth: DepthData | null
  loading: boolean
  onPickPrice: (price: string) => void
}) {
  if (!depth) {
    return (
      <Panel title="Market depth">
        <EmptyState message={loading ? 'Loading depth…' : 'Waiting for the first depth snapshot…'} />
      </Panel>
    )
  }
  const bids = depth.bids.slice(0, ROWS)
  const asks = depth.asks.slice(0, ROWS)
  // 两侧共享比例尺：柱长只反映绝对量，左右视觉对称
  const maxTotal = Math.max(
    ...bids.map((l) => Number(l.total)),
    ...asks.map((l) => Number(l.total)),
    Number.MIN_VALUE,
  )
  return (
    <Panel title={`Market depth · ${depth.market} · click a price to fill the order form`}>
      <div className="overflow-x-auto">
        <table className="w-full min-w-[340px] border-collapse text-xs">
          <thead>
            <tr className="text-[11px] text-hx-dim">
              <th className="py-1 text-left font-medium">Amount</th>
              <th className="py-1 pr-2 text-right font-medium">Bid</th>
              <th className="border-l border-hx-border py-1 pl-2 text-left font-medium">Ask</th>
              <th className="py-1 text-right font-medium">Amount</th>
            </tr>
          </thead>
          <tbody>
            {Array.from({ length: ROWS }, (_, i) => {
              const bid = bids[i]
              const ask = asks[i]
              return (
                <tr key={i} className="hover:bg-white/5">
                  <td
                    className="num w-[32%] py-0.5 text-left cursor-pointer"
                    style={bid ? barStyle(Number(bid.total) / maxTotal, 'right') : undefined}
                    onClick={bid ? () => onPickPrice(bid.price) : undefined}
                    title={bid ? `Amount ${bid.total} · Cumulative ${bid.cumulative} · Orders ${bid.orders}` : undefined}
                  >
                    {bid ? fmtAmount(bid.total) : ''}
                  </td>
                  <td
                    className={`num w-[18%] py-0.5 pr-2 text-right cursor-pointer ${bid ? 'text-hx-bid' : 'opacity-40'}`}
                    onClick={bid ? () => onPickPrice(bid.price) : undefined}
                  >
                    {bid ? fmtPrice(bid.price) : '—'}
                  </td>
                  <td
                    className={`num w-[18%] border-l border-hx-border py-0.5 pl-2 text-left cursor-pointer ${ask ? 'text-hx-ask' : 'opacity-40'}`}
                    onClick={ask ? () => onPickPrice(ask.price) : undefined}
                  >
                    {ask ? fmtPrice(ask.price) : '—'}
                  </td>
                  <td
                    className="num w-[32%] py-0.5 text-right cursor-pointer"
                    style={ask ? barStyle(Number(ask.total) / maxTotal, 'left') : undefined}
                    onClick={ask ? () => onPickPrice(ask.price) : undefined}
                    title={ask ? `Amount ${ask.total} · Cumulative ${ask.cumulative} · Orders ${ask.orders}` : undefined}
                  >
                    {ask ? fmtAmount(ask.total) : ''}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </Panel>
  )
}
