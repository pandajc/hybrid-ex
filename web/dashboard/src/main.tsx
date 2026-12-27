import React from 'react'
import ReactDOM from 'react-dom/client'
import { WagmiProvider } from 'wagmi'
import { MutationCache, QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { RainbowKitProvider, darkTheme } from '@rainbow-me/rainbowkit'
import { wagmiConfig } from './wagmi'
import { AuthProvider } from './hooks/useAuth'
import { ToastProvider, toast } from './components/Toast'
import { errMsg } from './lib/format'
import App from './App'
import './index.css'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: { retry: 1, refetchOnWindowFocus: false },
  },
  // 全局 mutation 错误 toast：覆盖 wagmi 签名类 mutation（用户拒绝签名/
  // 钱包未授权等）。轮询类 query 错误不打 toast（后端抖动会刷屏），仅页面
  // 内嵌态展示。调用点自行 toast 的（ApiError）注意与这里去重
  mutationCache: new MutationCache({
    onError: (error) => toast('error', errMsg(error)),
  }),
})

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <WagmiProvider config={wagmiConfig}>
      <QueryClientProvider client={queryClient}>
        {/* locale 锁 en-US：默认跟随浏览器语言，中文系统会渲染出中文按钮/菜单 */}
        <RainbowKitProvider theme={darkTheme()} locale="en-US">
          <ToastProvider>
            <AuthProvider>
              <App />
            </AuthProvider>
          </ToastProvider>
        </RainbowKitProvider>
      </QueryClientProvider>
    </WagmiProvider>
  </React.StrictMode>,
)
