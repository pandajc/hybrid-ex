import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// 独立前端服务：dev 端口 5173（项目内 8181-8188 已被后端/工具占用），
// /api 代理到 api-svr 8181 避免跨域；anvil RPC 8545 由钱包直连
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8181',
        changeOrigin: true,
      },
    },
  },
})
