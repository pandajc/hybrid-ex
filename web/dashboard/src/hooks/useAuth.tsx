// useAuth.tsx 登录态：EIP-191 personal_sign 登录（challenge → 签名 → 换 JWT），
// JWT 存 localStorage，钱包账户切换自动登出。连接成功后自动发起签名（一次点击
// 完成「连接 + 登录」，签名弹窗紧随连接确认弹出）；拒绝后不自动重试，由用户
// 手动点 Sign in。
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { useAccount, useSignMessage } from 'wagmi'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, clearToken, loadToken, postChallenge, postLogin, saveToken } from '../lib/api'
import { toast } from '../components/Toast'

const ADDR_KEY = 'hx_jwt_addr'

interface AuthState {
  // isLoggedIn 钱包当前连接地址与 JWT 登录地址一致（不一致视为未登录）
  isLoggedIn: boolean
  jwtAddress: string | null
  walletAddress: string | null
  loginPending: boolean
  // loginError 最近一次登录失败的用户可读原因（拒绝签名/钱包未授权/网络等）
  loginError: string | null
  login: () => Promise<void>
  logout: () => void
}

const AuthContext = createContext<AuthState | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const { address, isConnected, isConnecting, isReconnecting } = useAccount()
  const { signMessageAsync } = useSignMessage()
  const queryClient = useQueryClient()
  const [jwtAddress, setJwtAddress] = useState<string | null>(null)
  const [loginPending, setLoginPending] = useState(false)

  // 刷新页面恢复登录态（token 有效性由后端接口自然校验，401 时用户重登）
  useEffect(() => {
    const saved = localStorage.getItem(ADDR_KEY)
    if (saved && loadToken()) setJwtAddress(saved)
  }, [])

  const logout = useCallback(() => {
    clearToken()
    localStorage.removeItem(ADDR_KEY)
    setJwtAddress(null)
    queryClient.removeQueries({ queryKey: ['me'] })
  }, [queryClient])

  // 请求层发现 JWT 失效（40100）时广播登出，这里统一清登录态
  useEffect(() => {
    const onUnauthorized = () => logout()
    window.addEventListener('hx-unauthorized', onUnauthorized)
    return () => window.removeEventListener('hx-unauthorized', onUnauthorized)
  }, [logout])

  // 钱包断开或切换账户 → 登出（登录态与钱包地址强绑定）
  useEffect(() => {
    if (!isConnected || !address) {
      if (jwtAddress) logout()
      return
    }
    if (jwtAddress && address.toLowerCase() !== jwtAddress.toLowerCase()) {
      logout()
    }
  }, [isConnected, address, jwtAddress, logout])

  const [loginError, setLoginError] = useState<string | null>(null)

  const login = useCallback(async () => {
    if (!address) throw new Error('Connect your wallet first')
    setLoginPending(true)
    setLoginError(null)
    try {
      // 1. 服务端下发挑战（提示消息含站点名/地址/nonce/时间戳）
      const challenge = await postChallenge(address)
      // 2. 钱包 EIP-191 personal_sign：用户在钱包里可直接看到登录提示全文
      const signature = await signMessageAsync({ message: challenge.message })
      // 3. 提交换 JWT
      const resp = await postLogin(address, challenge.nonce, signature)
      saveToken(resp.token)
      localStorage.setItem(ADDR_KEY, resp.address)
      setJwtAddress(resp.address)
      queryClient.invalidateQueries({ queryKey: ['me'] })
      toast('success', 'Signed in successfully')
    } catch (e) {
      // 钱包拒绝/未授权/后端错误都要落到 UI（不能让 promise 变成 Uncaught rejection）
      const msg = describeLoginError(e)
      setLoginError(msg)
      // 后端错误（ApiError）在这里 toast；钱包签名类错误已由 main.tsx 的
      // MutationCache 全局 toast，避免同一错误弹两次
      if (e instanceof ApiError) toast('error', msg)
    } finally {
      setLoginPending(false)
    }
  }, [address, signMessageAsync, queryClient])

  // 连接成功且未登录 → 自动发起登录签名（ref 按 address 记账防重弹：拒绝/
  // 失败后不再自动重试，用户手动点 Sign in 或重连后再触发）。
  // 仅限用户本次主动点击 Connect（isConnecting）触发的连接；页面刷新时 wagmi
  // 静默重连（isReconnecting）不算——未登录状态下每次刷新都弹签名窗太吓人
  const isLoggedIn =
    !!jwtAddress && !!address && address.toLowerCase() === jwtAddress.toLowerCase()
  const userInitiatedRef = useRef(false)
  const autoTriedRef = useRef<string | null>(null)
  useEffect(() => {
    if (isConnecting) userInitiatedRef.current = true
    if (isReconnecting) userInitiatedRef.current = false
  }, [isConnecting, isReconnecting])
  useEffect(() => {
    if (!isConnected || !address || !userInitiatedRef.current) return
    if (isLoggedIn || loginPending) return
    if (autoTriedRef.current === address) return
    autoTriedRef.current = address
    void login()
  }, [isConnected, address, isLoggedIn, loginPending, login])

  const value = useMemo<AuthState>(() => {
    return {
      isLoggedIn,
      jwtAddress,
      walletAddress: address ?? null,
      loginPending,
      loginError,
      login,
      logout,
    }
  }, [isLoggedIn, jwtAddress, address, loginPending, loginError, login, logout])

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}

// describeLoginError 钱包/网络错误 → 用户可读提示。
// 常见两类的识别不依赖 viem 错误类导入（name/message 双保险，跨版本稳）：
//   UserRejectedRequestError(4001)：用户在钱包里点了拒绝；
//   UnauthorizedProviderError(4100)：站点对当前账户没有签名授权——多为连接态
//   过期（MetaMask 里切了账户/清了站点权限/wagmi 缓存了旧地址），需重连钱包
export function describeLoginError(e: unknown): string {
  const err = e as { name?: string; shortMessage?: string; message?: string; code?: number }
  const text = `${err?.shortMessage ?? ''} ${err?.message ?? ''}`
  if (err?.name === 'UserRejectedRequestError' || /user rejected|rejected the request/i.test(text)) {
    return 'Signature request declined in your wallet. Click Sign in to try again.'
  }
  if (err?.name === 'UnauthorizedProviderError' || err?.code === 4100 || /not been authorized/i.test(text)) {
    return 'Your wallet did not authorize this site for signing (no popup appeared). Disconnect, reconnect via "Browser Wallet" in the connect menu, then sign in again.'
  }
  const short = err?.shortMessage
  return short || err?.message || 'Sign-in failed. Please try again.'
}
