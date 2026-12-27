// OrderForm.tsx 下单：限价/市价 + 买/卖，价格限 2 位小数、数量限 4 位小数；
// amount 语义跟随订单类型（与撮合引擎/冻结契约一致）：限价单与市价卖单为
// base 数量，市价买单为 quote 预算（引擎按 best ask 折算 base，spent=amount）。
// 提交前按 common/tradesig Order 类型 EIP-712 签名（钱包可见全部业务参数：
// 订单号/市场/方向/类型/价格/数量/nonce/过期时间）
import { useCallback, useEffect, useState } from 'react'
import { useAccount, useSignTypedData } from 'wagmi'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, postOrder } from '../lib/api'
import type { TokensResp } from '../lib/api'
import { buildOrderTypedData, type SigDomain } from '../lib/eip712'
import {
  AMOUNT_DECIMALS,
  PRICE_DECIMALS,
  clampDecimals,
  errMsg,
  isValidDecimal,
} from '../lib/format'
import { useAuth } from '../hooks/useAuth'
import { StatusChip } from './Panel'
import { toast } from './Toast'

type OrderType = 'limit' | 'market'
type Side = 'buy' | 'sell'

// SIGN_TTL_SECONDS 订单签名有效期：超时未成交订单自动失效（expireAt 入签）
const SIGN_TTL_SECONDS = 300

export function OrderForm({ market, tokens, pickedPrice }: {
  market: string
  tokens: TokensResp | null
  pickedPrice: { price: string; seq: number } | null
}) {
  const { isLoggedIn } = useAuth()
  const { address } = useAccount()
  const { signTypedDataAsync } = useSignTypedData()
  const queryClient = useQueryClient()

  const [orderType, setOrderType] = useState<OrderType>('limit')
  const [side, setSide] = useState<Side>('buy')
  const [price, setPrice] = useState('')
  const [amount, setAmount] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [placed, setPlaced] = useState<string | null>(null)

  // 深度面板点击价格 → 回填（限价模式；seq 保证重复点击同价位也触发）
  useEffect(() => {
    if (pickedPrice) setPrice(clampDecimals(pickedPrice.price, PRICE_DECIMALS))
  }, [pickedPrice?.seq]) // eslint-disable-line react-hooks/exhaustive-deps

  const onSubmit = useCallback(async () => {
    setError(null)
    setPlaced(null)
    if (!tokens) {
      setError('Token metadata not loaded yet')
      return
    }
    if (!address) {
      setError('Connect your wallet first')
      return
    }
    if (!isValidDecimal(amount)) {
      setError('Amount must be a positive number')
      return
    }
    const trimmedPrice = clampDecimals(price, PRICE_DECIMALS)
    if (orderType === 'limit' && !isValidDecimal(trimmedPrice)) {
      setError('Price must be a positive number (up to 2 decimal places)')
      return
    }
    setBusy(true)
    try {
      const domain: SigDomain = {
        chain_id: tokens.chain_id,
        vault_addr: tokens.vault_addr,
        domain_name: tokens.domain_name,
        domain_version: tokens.domain_version,
      }
      const orderId = crypto.randomUUID()
      const nonce = BigInt(Date.now()) // uint64 毫秒时间戳，1h 防重放窗口内唯一
      const expireAt = BigInt(Math.floor(Date.now() / 1000) + SIGN_TTL_SECONDS)
      const typedData = buildOrderTypedData(domain, {
        orderId,
        wallet: address.toLowerCase(),
        market,
        side,
        orderType,
        price: orderType === 'limit' ? trimmedPrice : '',
        amount,
        nonce,
        expireAt,
      })
      // 钱包内可见完整业务参数的 EIP-712 签名
      const signature = await signTypedDataAsync(typedData)
      const resp = await postOrder({
        order_id: orderId,
        market,
        side,
        type: orderType,
        price: orderType === 'limit' ? trimmedPrice : '',
        amount,
        nonce: Number(nonce),
        expire_at: Number(expireAt),
        signature,
      })
      setPlaced(`Order placed · ${resp.order_id.slice(0, 8)}… · ${resp.status}`)
      toast('success', `Order placed (${resp.status})`)
      setAmount('')
      void queryClient.invalidateQueries({ queryKey: ['me'] })
    } catch (e) {
      // 钱包签名类错误已由全局 MutationCache toast，这里只补后端 ApiError
      if (e instanceof ApiError) toast('error', errMsg(e))
      setError(errMsg(e))
    } finally {
      setBusy(false)
    }
  }, [tokens, address, amount, price, orderType, side, market, signTypedDataAsync, queryClient])

  const disabled = busy || !isLoggedIn

  // 市场符号（TOKENA-TOKENB → base=TOKENA / quote=TOKENB）；市场未加载时兜底英文
  const [baseSymbol, quoteSymbol] = market.split('-')
  // 市价买单的 amount 是 quote 预算（花多少 quote），其余场景都是 base 数量——
  // 字段语义必须跟着切换，否则用户以为在按 base 数量买单（0.2 被当成 0.2 TOKENB
  // 预算，只买到 0.000004 base，看起来像 bug）
  const amountIsQuote = orderType === 'market' && side === 'buy'

  return (
    <div className="rounded-lg border border-hx-border bg-hx-panel p-3">
      <div className="mb-3 flex items-center justify-between">
        <h2 className="text-xs font-medium tracking-wide text-hx-dim uppercase">Place order · {market}</h2>
        {!isLoggedIn && <StatusChip tone="gray" label="Sign in to trade" />}
      </div>

      {/* 类型 tabs */}
      <div className="mb-3 flex rounded border border-hx-border">
        {(['limit', 'market'] as const).map((t) => (
          <button
            key={t}
            onClick={() => setOrderType(t)}
            className={`flex-1 py-1.5 text-xs capitalize ${orderType === t ? 'bg-white/10 text-hx-text' : 'text-hx-dim hover:text-hx-text'}`}
          >
            {t}
          </button>
        ))}
      </div>

      {/* 方向 */}
      <div className="mb-3 flex gap-2">
        <button
          onClick={() => setSide('buy')}
          className={`flex-1 rounded py-1.5 text-xs font-medium ${side === 'buy' ? 'bg-hx-bid/20 text-hx-bid ring-1 ring-hx-bid/40' : 'text-hx-dim hover:text-hx-bid'}`}
        >
          Buy
        </button>
        <button
          onClick={() => setSide('sell')}
          className={`flex-1 rounded py-1.5 text-xs font-medium ${side === 'sell' ? 'bg-hx-ask/20 text-hx-ask ring-1 ring-hx-ask/40' : 'text-hx-dim hover:text-hx-ask'}`}
        >
          Sell
        </button>
      </div>

      <Field
        label="Price"
        suffix="quote"
        value={price}
        placeholder={orderType === 'limit' ? '0.00' : 'Best market price'}
        disabled={orderType === 'market'}
        onChange={(v) => setPrice(clampDecimals(v, PRICE_DECIMALS))}
        hint={`Up to ${PRICE_DECIMALS} decimal places`}
      />
      <Field
        label="Amount"
        suffix={amountIsQuote ? (quoteSymbol || 'quote') : (baseSymbol || 'base')}
        value={amount}
        placeholder={amountIsQuote ? '0.00' : '0.0000'}
        onChange={(v) => setAmount(clampDecimals(v, AMOUNT_DECIMALS))}
        hint={amountIsQuote
          ? `Market buy spends up to this much ${quoteSymbol || 'quote'} at the best ask; minimum buy 0.001 ${baseSymbol || 'base'} equivalent`
          : `Up to ${AMOUNT_DECIMALS} decimal places`}
      />

      {error && <p className="mt-2 text-xs text-hx-ask">{error}</p>}
      {placed && <p className="mt-2 text-xs text-hx-bid">{placed}</p>}

      <button
        onClick={() => void onSubmit()}
        disabled={disabled}
        className={`mt-3 w-full rounded py-2 text-sm font-semibold disabled:opacity-40 ${
          side === 'buy' ? 'bg-hx-bid/80 text-white hover:bg-hx-bid' : 'bg-hx-ask/80 text-white hover:bg-hx-ask'
        }`}
      >
        {busy ? 'Waiting for signature…' : `${side === 'buy' ? 'Buy' : 'Sell'} ${orderType === 'limit' ? 'Limit' : 'Market'}`}
      </button>

      <p className="mt-2 text-[11px] leading-4 text-hx-dim">
        Submitting signs an EIP-712 message in your wallet (order details, nonce and expiry) and stays valid for {SIGN_TTL_SECONDS / 60} minutes.
      </p>
    </div>
  )
}

function Field({ label, value, placeholder, disabled, onChange, suffix, hint }: {
  label: string
  value: string
  placeholder: string
  disabled?: boolean
  onChange: (v: string) => void
  suffix?: string
  hint?: string
}) {
  return (
    <label className="mt-2 block">
      <span className="flex items-baseline justify-between text-xs text-hx-dim">
        {label}
        {suffix && <span className="text-[10px]">{suffix} token</span>}
      </span>
      <input
        value={value}
        placeholder={placeholder}
        disabled={disabled}
        inputMode="decimal"
        onChange={(e) => onChange(e.target.value)}
        className="num mt-1 w-full rounded border border-hx-border bg-hx-bg px-2 py-1.5 text-sm text-hx-text outline-none focus:border-sky-500/60 disabled:opacity-50"
      />
      {hint && <span className="mt-0.5 block text-[10px] text-hx-dim">{hint}</span>}
    </label>
  )
}
