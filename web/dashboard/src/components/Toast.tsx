// Toast.tsx 轻量 toast 系统（无第三方依赖）：右下角堆叠、自动消失、可手动
// 关闭。错误与操作结果（下单/撤单/登录成功）双通道展示——页面内嵌提示保留，
// toast 补充即时反馈。
// 模块级 emitter：非组件上下文（react-query mutationCache onError、hooks 里
// 的 catch）也能直接调 toast()，不必层层传 context。
import { createContext, useCallback, useContext, useMemo, useRef, useState } from 'react'
import type { ReactNode } from 'react'

export type ToastTone = 'error' | 'success' | 'info'

interface ToastItem {
  id: number
  tone: ToastTone
  text: string
}

const TONE_STYLES: Record<ToastTone, string> = {
  error: 'border-red-500/40 bg-red-500/15 text-red-300',
  success: 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300',
  info: 'border-sky-500/40 bg-sky-500/15 text-sky-300',
}

const MAX_VISIBLE = 4

const ToastContext = createContext<{ push: (tone: ToastTone, text: string) => void } | null>(null)

// 模块级 emitter：ToastProvider 挂载时注册，卸载时置空
let externalPush: ((tone: ToastTone, text: string) => void) | null = null

// toast 组件树外的快捷入口（main.tsx 的 mutationCache onError 等）
export function toast(tone: ToastTone, text: string): void {
  externalPush?.(tone, text)
}

export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([])
  const seq = useRef(0)

  const push = useCallback((tone: ToastTone, text: string) => {
    const id = ++seq.current
    setItems((cur) => {
      const next = [...cur, { id, tone, text }]
      // 超出上限丢最旧的，避免错误风暴刷屏
      return next.length > MAX_VISIBLE ? next.slice(next.length - MAX_VISIBLE) : next
    })
    // 错误停留久一点（6s），success/info 短（4s）
    window.setTimeout(() => {
      setItems((cur) => cur.filter((t) => t.id !== id))
    }, tone === 'error' ? 6000 : 4000)
  }, [])

  // emitter 注册（StrictMode 双挂载会重复执行，直接覆盖无副作用）
  externalPush = push

  const dismiss = useCallback((id: number) => {
    setItems((cur) => cur.filter((t) => t.id !== id))
  }, [])

  const value = useMemo(() => ({ push }), [push])

  return (
    <ToastContext.Provider value={value}>
      {children}
      <div className="fixed bottom-4 right-4 z-50 flex w-80 flex-col gap-2" aria-live="polite">
        {items.map((t) => (
          <div
            key={t.id}
            role="alert"
            className={`flex items-start justify-between gap-2 rounded border px-3 py-2 text-xs leading-4 shadow-lg backdrop-blur ${TONE_STYLES[t.tone]}`}
          >
            <span className="whitespace-normal break-words">{t.text}</span>
            <button
              onClick={() => dismiss(t.id)}
              className="shrink-0 opacity-60 hover:opacity-100"
              aria-label="Dismiss"
            >
              ×
            </button>
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  )
}

// useToast 组件内的 toast 入口
export function useToast(): { push: (tone: ToastTone, text: string) => void } {
  const ctx = useContext(ToastContext)
  if (!ctx) throw new Error('useToast must be used within ToastProvider')
  return ctx
}
