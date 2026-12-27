# 架构总览

```mermaid
flowchart TB
    subgraph Client["客户端"]
        U(["用户钱包"])
        FE["web/dashboard<br/>React 18 + Vite<br/>wagmi / viem / RainbowKit"]
    end

    subgraph Edge["网关"]
        API["api-svr · REST 8181<br/>go-zero goctl 生成<br/>JWT 登录态 / 统一响应信封"]
    end

    subgraph Svc["核心服务 · go-zero gRPC"]
        TS["trade-svr · 8182<br/>EIP-712 验签拦截器 fail-closed<br/>outbox relay / 清算 / 提现 / 对账"]
        MS["match-svr · 8183<br/>match engine 引擎池 · 限价/市价<br/>订单簿 gostl 红黑树<br/>定时快照 / depth hub / 可视化 8185"]
        CS["chain-svr<br/>扫链事件解析<br/>结算组批 + operator 签名上链<br/>提现代提 / revert 剥离重组"]
    end

    subgraph MW["中间件"]
        RD[("Redis<br/>Lua 原子账本<br/>余额 / 冻结 / 幂等键 / outbox")]
        PG[("PostgreSQL<br/>gorm + gen DAO<br/>订单 / 成交 / 流水 / 结算批")]
        KF[["Kafka 4.4<br/>10 topics · market 分区路由"]]
    end

    subgraph Chain["链上 · EVM（anvil 本地链，可替换）"]
        VAULT["Vault contract<br/>deposit / withdrawByAdmin / settleTransfer"]
        SETTLE["Settle contract<br/>batchSettle + operator EIP-712 验签<br/>tradeId / batchId 双重幂等"]
    end

    U -- "EIP-191 登录 / EIP-712 签单" --> FE
    FE -- "HTTP + JWT" --> API
    API -- "gRPC 转发" --> TS
    API -- "GetDepth / GetMarkets" --> MS
    TS --> RD
    TS --> PG
    MS --> RD
    MS -. "快照持久化 / 恢复" .-> MS
    TS -- "limit / market / cancel_order" --> KF
    KF -- "订单消费（cancel 优先）" --> MS
    MS -- "match_trade / order_cancel_result" --> KF
    KF -- "成交 / 取消结果" --> TS
    CS --> PG
    CS --> RD
    CS -- "balance_flow / force_withdraw<br/>settle_done / withdraw_done / withdraw_failed" --> KF
    KF -- "入账 / 终态回执" --> TS
    CS -- "JSON-RPC 扫块解析事件" --> VAULT
    CS -- "batchSettle / withdrawByAdmin 交易" --> SETTLE
    U -. "approve + deposit" .-> VAULT
```
