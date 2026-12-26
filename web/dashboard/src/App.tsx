// App.tsx dashboard 主布局与数据轮询：
//   公开行情：深度/最近成交 5s，链上结算 15s（结算天然低频）
//   个人数据（仅登录后启用）：余额/订单/成交 10s
//   token/市场元数据：60s。react-query 默认 refetchIntervalInBackground=false，
//   页面切到后台时轮询自动暂停，不会白打请求
import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Header } from './components/Header'
import { DepthPanel } from './components/DepthPanel'
import { RecentTradesPanel } from './components/RecentTradesPanel'
import { RecentSettlementsPanel } from './components/RecentSettlementsPanel'
import { OrderForm } from './components/OrderForm'
import { TokenBalances, SignedInGate } from './components/TokenBalances'
import { MyOrders } from './components/MyOrders'
import { MyTrades } from './components/MyTrades'
import { useAuth } from './hooks/useAuth'
import { getDepth, getMarkets, getMyBalances, getMyOrders, getMyTrades, getRecentSettlements, getRecentTrades, getTokens } from './lib/api'
import { toSigDomain, type SigDomain } from './lib/eip712'

export default function App() {
  const { isLoggedIn } = useAuth()
  const [market, setMarket] = useState('')
  // 深度面板点击的价格（seq 保证重复点击同一价位也能触发回填）
  const [pickedPrice, setPickedPrice] = useState<{ price: string; seq: number } | null>(null)

  // token 元数据 + 签名域（下单签名依赖，低频刷新即可）
  const tokensQuery = useQuery({ queryKey: ['tokens'], queryFn: getTokens, refetchInterval: 60_000 })
  const marketsQuery = useQuery({ queryKey: ['markets'], queryFn: getMarkets, refetchInterval: 60_000 })

  const markets = marketsQuery.data?.markets ?? []
  const activeMarket = market && markets.includes(market) ? market : (markets[0] ?? '')

  const depthQuery = useQuery({
    queryKey: ['depth', activeMarket],
    queryFn: () => getDepth(activeMarket),
    enabled: !!activeMarket,
    refetchInterval: 5_000,
  })
  const tradesQuery = useQuery({
    queryKey: ['trades', activeMarket],
    queryFn: () => getRecentTrades(activeMarket),
    enabled: !!activeMarket,
    refetchInterval: 5_000,
  })
  const settlementsQuery = useQuery({
    queryKey: ['settlements', activeMarket],
    queryFn: () => getRecentSettlements(activeMarket),
    enabled: !!activeMarket,
    refetchInterval: 15_000,
  })

  // 个人数据（JWT 登录后轮询；登出自动停用）
  const balancesQuery = useQuery({
    queryKey: ['me', 'balances'],
    queryFn: getMyBalances,
    enabled: isLoggedIn,
    refetchInterval: 10_000,
  })
  const myOrdersQuery = useQuery({
    queryKey: ['me', 'orders', activeMarket],
    queryFn: () => getMyOrders(activeMarket),
    enabled: isLoggedIn,
    refetchInterval: 10_000,
  })
  const myTradesQuery = useQuery({
    queryKey: ['me', 'trades', activeMarket],
    queryFn: () => getMyTrades(activeMarket),
    enabled: isLoggedIn,
    refetchInterval: 10_000,
  })

  const sigDomain: SigDomain | null = useMemo(
    () => (tokensQuery.data ? toSigDomain(tokensQuery.data) : null),
    [tokensQuery.data],
  )

  return (
    <div className="min-h-screen">
      <Header
        market={activeMarket}
        markets={markets}
        depth={depthQuery.data?.ready ? depthQuery.data.data : null}
        onMarketChange={setMarket}
      />

      {!tokensQuery.data && (
        <div className="px-4 py-2 text-xs text-hx-dim">
          Connecting to api-svr… make sure api-svr is running on 127.0.0.1:8181.
        </div>
      )}

      <main className="mx-auto grid max-w-[1500px] grid-cols-1 gap-3 p-3 lg:grid-cols-[1fr_360px]">
        {/* 左列：深度 → 成交/结算并列 → 我的订单/我的成交并列（md 起两栏，窄屏堆叠） */}
        <div className="flex flex-col gap-3">
          <DepthPanel
            depth={depthQuery.data?.ready ? depthQuery.data.data : null}
            loading={depthQuery.isLoading}
            onPickPrice={(p) => setPickedPrice({ price: p, seq: Date.now() })}
          />
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <RecentTradesPanel trades={tradesQuery.data?.trades ?? []} />
            <RecentSettlementsPanel settlements={settlementsQuery.data?.settlements ?? []} />
          </div>
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <SignedInGate label="My recent orders">
              <MyOrders orders={myOrdersQuery.data?.orders ?? null} domain={sigDomain} />
            </SignedInGate>
            <SignedInGate label="My recent fills">
              <MyTrades trades={myTradesQuery.data?.trades ?? null} />
            </SignedInGate>
          </div>
        </div>

        {/* 右列：下单 + 余额 */}
        <div className="flex flex-col gap-3">
          <OrderForm
            market={activeMarket}
            tokens={tokensQuery.data ?? null}
            pickedPrice={pickedPrice}
          />
          <TokenBalances balances={balancesQuery.data?.balances ?? null} tokens={tokensQuery.data?.tokens ?? []} />
        </div>
      </main>

      <footer className="mx-auto max-w-[1500px] px-3 pb-4 text-[11px] leading-4 text-hx-dim">
        Market data polls every 5s (settlements 15s) via api-svr; polling pauses while the tab is in
        the background. Personal sections require EIP-191 sign-in and poll every 10s. Orders are
        signed with EIP-712 (order details, nonce and expiry
        visible in your wallet).
      </footer>
    </div>
  )
}
