import { createConfig, http } from 'wagmi'
import { defineChain } from 'viem'
import { RainbowKitProvider, connectorsForWallets } from '@rainbow-me/rainbowkit'
import {
  injectedWallet,
  metaMaskWallet,
  rabbyWallet,
  coinbaseWallet,
  walletConnectWallet,
} from '@rainbow-me/rainbowkit/wallets'

// 本地 anvil（docker-compose ex-anvil，8545）。token/Vault 部署见 contracts/script/Deploy.s.sol
export const anvil = defineChain({
  id: 31_337,
  name: 'Anvil Local',
  nativeCurrency: { name: 'Ether', symbol: 'ETH', decimals: 18 },
  rpcUrls: {
    default: { http: ['http://localhost:8545'] },
  },
  testnet: true,
})

// WalletConnect 仅移动端扫码用：未配置真实 projectId 时不登记（占位 id 是坑，
// 会把用户引到必失败的路由上）。注入式钱包本地开发不依赖它
const wcProjectId = import.meta.env.VITE_WALLETCONNECT_PROJECT_ID

const connectors = connectorsForWallets(
  [
    {
      // injectedWallet 排第一：按 EIP-6963/window.ethereum 自动探测实际安装的
      // 钱包扩展，避免「选了 MetaMask 但应答的是 Coinbase/OKX 等其它注入实现」
      // 导致签名请求被无弹窗拒绝（4100 unauthorized）
      groupName: 'Browser Wallets',
      wallets: [injectedWallet, metaMaskWallet, rabbyWallet, coinbaseWallet],
    },
    ...(wcProjectId
      ? [{ groupName: 'Mobile', wallets: [walletConnectWallet] }]
      : []),
  ],
  // options 的 projectId 为 coinbaseWallet/WC 等必需参数；未配置 WC 时填占位值
  { appName: 'Hybrid Exchange', projectId: wcProjectId ?? 'hybrid-ex-local-dev' },
)

export const wagmiConfig = createConfig({
  chains: [anvil],
  connectors,
  transports: {
    [anvil.id]: http('http://localhost:8545'),
  },
})

export { RainbowKitProvider }
