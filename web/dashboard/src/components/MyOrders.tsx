// MyOrders.tsx 我的订单列表：状态徽章 + 撤单（CancelOrder EIP-712 签名）
import { useState } from 'react'
import { useSignTypedData } from 'wagmi'
import { useQueryClient } from '@tanstack/react-query'
import { Panel, EmptyState, OrderStatusChip } from './Panel'
import { ApiError, postCancelOrder } from '../lib/api'
import type { MyOrder } from '../lib/api'
import { buildCancelTypedData, type SigDomain } from '../lib/eip712'
import { errMsg, fmtAmount, fmtPrice, fmtTime } from '../lib/format'
import { useAuth } from '../hooks/useAuth'
import { toast } from './Toast'

function CancelButton({ order, wallet, domain, onDone, onError }: {
  order: MyOrder
  wallet: string
  domain: SigDomain | null
  onDone: () => void
  onError: (msg: string) => void
}) {
  const { signTypedDataAsync } = useSignTypedData()
  const [busy, setBusy] = useState(false)
  const cancellable = ['PENDING', 'RELAYING', 'SENT', 'PARTIAL_FILLED', 'CANCEL_REQUESTED']
  if (!cancellable.includes(order.status)) return null
  return (
    <button
      disabled={busy || !domain}
      onClick={async () => {
        if (!domain) return
        setBusy(true)
        try {
          const typedData = buildCancelTypedData(domain, order.order_id, wallet)
          const signature = await signTypedDataAsync(typedData)
          await postCancelOrder(order.order_id, signature)
          toast('success', 'Cancel requested')
          onDone()
        } catch (e) {
          if (e instanceof ApiError) toast('error', errMsg(e))
          onError(errMsg(e))
        } finally {
          setBusy(false)
        }
      }}
      className="rounded border border-hx-border px-1.5 py-0.5 text-[11px] text-hx-dim hover:text-hx-ask disabled:opacity-40"
    >
      {busy ? 'Signing…' : 'Cancel'}
    </button>
  )
}

export function MyOrders({ orders, domain }: {
  orders: MyOrder[] | null
  domain: SigDomain | null
}) {
  const queryClient = useQueryClient()
  const { jwtAddress } = useAuth()
  const [error, setError] = useState<string | null>(null)
  return (
    <Panel title="My recent orders">
      {error && <p className="mb-2 text-xs text-hx-ask">{error}</p>}
      {orders === null ? (
        <EmptyState message="Loading orders…" />
      ) : orders.length === 0 ? (
        <EmptyState message="No orders yet" />
      ) : (
        <div className="max-h-72 overflow-auto">
          <table className="sticky-head w-full text-xs">
            <thead>
              <tr className="text-right text-[11px] text-hx-dim">
                <th className="py-1 pr-2 text-left font-medium">Time</th>
                <th className="py-1 pr-2 text-left font-medium">Market</th>
                <th className="py-1 pr-2 text-left font-medium">Side</th>
                <th className="py-1 pr-2 text-left font-medium">Type</th>
                <th className="py-1 pr-2 font-medium">Price</th>
                <th className="py-1 pr-2 font-medium">Filled</th>
                <th className="py-1 pr-2 font-medium">Status</th>
                <th className="py-1 font-medium" />
              </tr>
            </thead>
            <tbody>
              {orders.map((o) => {
                const filled = Math.max(0, Number(o.amount) - Number(o.remain_amount))
                return (
                  <tr key={o.order_id} className="text-right hover:bg-white/5" title={o.order_id}>
                    <td className="num py-0.5 pr-2 text-left text-hx-dim">{fmtTime(o.created_at_ms)}</td>
                    <td className="py-0.5 pr-2 text-left">{o.market}</td>
                    <td className={`py-0.5 pr-2 text-left ${o.side === 1 ? 'text-hx-bid' : 'text-hx-ask'}`}>{o.side === 1 ? "Buy" : "Sell"}</td>
                    <td className="py-0.5 pr-2 text-left capitalize">{o.type === 1 ? 'Limit' : 'Market'}</td>
                    <td className="num py-0.5 pr-2">{o.type === 1 ? fmtPrice(o.price) : '—'}</td>
                    <td className="num py-0.5 pr-2">{fmtAmount(filled)} / {fmtAmount(o.amount)}</td>
                    <td className="py-0.5 pr-2"><OrderStatusChip status={o.status} /></td>
                    <td className="py-0.5">
                      <CancelButton
                        order={o}
                        wallet={(jwtAddress ?? '').toLowerCase()}
                        domain={domain}
                        onDone={() => void queryClient.invalidateQueries({ queryKey: ['me'] })}
                        onError={setError}
                      />
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
    </Panel>
  )
}
