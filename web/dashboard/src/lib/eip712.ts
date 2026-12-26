// eip712.ts 下单/撤单 EIP-712 类型化数据构造。
// 类型与 common/tradesig 严格对齐（字段名/顺序即 typehash 序列，改动即不兼容）：
//   Order(orderId, wallet, market, side, type, price, amount, nonce, expireAt)
//   CancelOrder(orderId, wallet)
// 域参数（name/version/chainId/verifyingContract）由后端 /api/tokens 下发，
// 前端不硬编码（随 Vault 部署更新）。
import type { TokensResp } from './api'

export interface SigDomain {
  chain_id: number
  vault_addr: string
  domain_name: string
  domain_version: string
}

export function toSigDomain(tokens: TokensResp): SigDomain {
  return {
    chain_id: tokens.chain_id,
    vault_addr: tokens.vault_addr,
    domain_name: tokens.domain_name,
    domain_version: tokens.domain_version,
  }
}

// 业务类型定义不含 EIP712Domain：viem 按 domain 对象自动补齐该类型
//（手动携带反而可能触发 viem 的一致性校验冲突），序列化结果与
// common/eip712 的标准 EIP-712 编码一致
const ORDER_TYPES = {
  Order: [
    { name: 'orderId', type: 'string' },
    { name: 'wallet', type: 'address' },
    { name: 'market', type: 'string' },
    { name: 'side', type: 'string' },
    { name: 'type', type: 'string' },
    { name: 'price', type: 'string' },
    { name: 'amount', type: 'string' },
    { name: 'nonce', type: 'uint256' },
    { name: 'expireAt', type: 'uint256' },
  ],
}

const CANCEL_TYPES = {
  CancelOrder: [
    { name: 'orderId', type: 'string' },
    { name: 'wallet', type: 'address' },
  ],
}

function domain(d: SigDomain) {
  return {
    name: d.domain_name,
    version: d.domain_version,
    chainId: d.chain_id,
    verifyingContract: d.vault_addr as `0x${string}`,
  }
}

export interface OrderMessage {
  orderId: string
  wallet: string // 小写 hex（服务端入签口径）
  market: string
  side: 'buy' | 'sell'
  orderType: 'limit' | 'market'
  price: string // 市价单为空串（原始十进制串入签，不做数值规整）
  amount: string
  nonce: bigint
  expireAt: bigint // unix 秒，0 = 永不过期
}

export function buildOrderTypedData(d: SigDomain, o: OrderMessage) {
  return {
    types: ORDER_TYPES,
    primaryType: 'Order' as const,
    domain: domain(d),
    message: {
      orderId: o.orderId,
      wallet: o.wallet as `0x${string}`,
      market: o.market,
      side: o.side,
      type: o.orderType,
      price: o.price,
      amount: o.amount,
      nonce: o.nonce,
      expireAt: o.expireAt,
    },
  }
}

export function buildCancelTypedData(d: SigDomain, orderId: string, wallet: string) {
  return {
    types: CANCEL_TYPES,
    primaryType: 'CancelOrder' as const,
    domain: domain(d),
    message: {
      orderId,
      wallet: wallet.toLowerCase() as `0x${string}`,
    },
  }
}
