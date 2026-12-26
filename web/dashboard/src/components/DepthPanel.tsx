// DepthPanel.tsx 市场深度：单一对称表格，柱形根部钉在中缝。
// [Bid Amount | Bid Price ‖ Ask Price | Ask Amount] 四列文字叠在整行背景
// 柱形上：bid 柱从中缝向左生长、ask 柱从中缝向右生长，两侧共享同一比例尺，
// 根部在 50% 处相接（背靠背）。行背景用 backgroundImage 实现（不与 hover 的
// background-color 冲突，hover 高亮仍可见）；行可点击回填下单价格。
import type { CSSProperties } from 'react'
import { Panel, EmptyState } from './Panel'
import { fmtAmount, fmtPrice } from '../lib/format'
import type { DepthData } from '../lib/api'

const ROWS = 12

const BID_BAR = 'rgba(38,166,154,0.16)'
const ASK_BAR = 'rgba(239,83,80,0.16)'

// rowStyle 整行柱形背景：根部钉在行宽 50% 的中缝，bid 段 [50-bidLen, 50]%、
// ask 段 [50, 50+askLen]%，各自向外伸展（单条 linear-gradient 四段硬边拼出
// 两个独立色块）。ratio ∈ (0,1] 为共享比例尺下的占比，柱长最多各占半幅
function rowStyle(bidRatio: number, askRatio: number): CSSProperties {
  const bidLen = bidRatio > 0 ? Math.max(bidRatio * 50, 1) : 0
  const askLen = askRatio > 0 ? Math.max(askRatio * 50, 1) : 0
  const backgroundImage =
    `linear-gradient(to right,` +
    ` transparent 0%, transparent ${50 - bidLen}%,` +
    ` ${BID_BAR} ${50 - bidLen}%, ${BID_BAR} 50%,` +
    ` ${ASK_BAR} 50%, ${ASK_BAR} ${50 + askLen}%,` +
    ` transparent ${50 + askLen}%, transparent 100%)`
  return { backgroundImage }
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
        <table className="w-full min-w-[340px] text-xs">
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
                <tr
                  key={i}
                  className="hover:bg-white/5"
                  style={rowStyle(
                    bid ? Number(bid.total) / maxTotal : 0,
                    ask ? Number(ask.total) / maxTotal : 0,
                  )}
                >
                  <td
                    className="num w-[32%] py-0.5 text-left cursor-pointer"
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
