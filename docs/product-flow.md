# 产品使用流程

```mermaid
flowchart LR
    subgraph P1["1 · 开户登录"]
        direction TB
        A["连接钱包"] --> B["签名登录<br/>EIP-191 personal_sign 换 JWT"]
    end
    subgraph P2["2 · 充值"]
        direction TB
        C["token 转入 Vault contract"] --> D["扫链自动入账"]
    end
    subgraph P3["3 · 交易"]
        direction TB
        E["下单<br/>限价 / 市价，EIP-712 签名"] --> F["链下 match 成交"]
        F --> G["清算入账<br/>余额与订单实时更新"]
        E -.->|"主动撤单"| K["撤单<br/>冻结退回余额"]
    end
    subgraph P4["4 · 链上结算"]
        direction TB
        H["成交批次上链<br/>Settle contract"]
    end
    subgraph P5["5 · 出金"]
        direction TB
        I["提现<br/>EIP-712 授权，后端代提"] --> J["token 回到钱包"]
    end
    P1 --> P2 --> P3 --> P4 --> P5
```
