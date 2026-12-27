// format.ts 展示格式化与小数位限制。
// 精度约定与旧页面一致：价格 2 位、数量 4 位（内部撮合 scale 10^8，UI 收紧）
export const PRICE_DECIMALS = 2
export const AMOUNT_DECIMALS = 4

export function fmtNum(v: string | number, decimals: number): string {
  const n = typeof v === 'string' ? Number(v) : v
  if (!Number.isFinite(n) || n === 0) return '-'
  return n.toLocaleString('en-US', {
    minimumFractionDigits: decimals,
    maximumFractionDigits: decimals,
  })
}

export function fmtPrice(v: string | number): string {
  return fmtNum(v, PRICE_DECIMALS)
}

export function fmtAmount(v: string | number): string {
  return fmtNum(v, AMOUNT_DECIMALS)
}

export function fmtTime(ms: number): string {
  return new Date(ms).toLocaleTimeString('en-US', { hour12: false })
}

export function shortHash(hash: string, head = 6, tail = 4): string {
  if (hash.length <= head + tail + 1) return hash
  return `${hash.slice(0, head)}…${hash.slice(-tail)}`
}

export function shortAddress(addr: string): string {
  return shortHash(addr, 6, 4)
}

// clampDecimals 输入小数位限制：超出 maxDecimals 的尾数直接截断。
// 必须保留「刚敲入的小数点」（输入含 '.' 但小数位还没数字）：否则受控输入
// 会在打点瞬间把 '.' 剥掉，用户永远无法继续输入小数（Amount/Price 都中招）
export function clampDecimals(input: string, maxDecimals: number): string {
  if (maxDecimals <= 0) return input.replace(/[^\d]/g, '')
  const m = input.match(new RegExp(`^(\\d*)(?:\\.(\\d{0,${maxDecimals}}))?`))
  if (!m) return ''
  const [, intPart, decPart] = m
  if (decPart === undefined || decPart === '') {
    return input.includes('.') ? `${intPart}.` : intPart
  }
  return `${intPart}.${decPart}`
}

// isValidDecimal 数字串校验（提交前检查）
export function isValidDecimal(v: string): boolean {
  return /^\d+(\.\d+)?$/.test(v) && Number(v) > 0
}

// sumDecimal 十进制串求和（余额 total 展示用）；toPrecision(12) 抹掉
// 浮点累加尾差（0.1+0.2 → "0.3"）
export function sumDecimal(...parts: string[]): string {
  const total = parts.reduce((acc, p) => acc + (Number(p) || 0), 0)
  return String(parseFloat(total.toPrecision(12)))
}

// errMsg 错误对象 → 用户可读消息（viem/wagmi 错误带 shortMessage 优先）
export function errMsg(e: unknown): string {
  const short = (e as { shortMessage?: string })?.shortMessage
  if (short) return short
  if (e instanceof Error) return e.message
  return String(e)
}
