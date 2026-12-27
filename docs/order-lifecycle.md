# 交易主链路：下单 → match → 清算 → 上链结算 → 终态

```mermaid
sequenceDiagram
    autonumber
    actor U as 用户
    participant FE as web/dashboard
    participant API as api-svr · REST 8181
    participant TS as trade-svr · gRPC 8182
    participant RD as Redis · Lua
    participant KF as Kafka
    participant MS as match-svr · gRPC 8183
    participant CS as chain-svr
    participant SC as Vault + Settle · 链上

    U->>FE: 浏览行情 / 下单（EIP-712 签名）
    FE->>API: POST /api/order（JWT）
    API->>TS: gRPC CreateOrder（透传签名）
    Note over TS: 一元拦截器 EIP-712 验签<br/>恢复地址比对钱包 + 过期检查，fail-closed
    TS->>RD: create_order · Lua 原子<br/>nonce 防重放 / 限额三字段检查<br/>冻结资金 / 登记订单 / 写 outbox
    TS->>TS: outbox relay<br/>订单落库 PG + at-least-once 保序投递
    TS->>KF: limit_order / market_order（market 分区路由）
    KF->>MS: 消费订单（cancel_order 优先）
    MS->>MS: match engine 匹配<br/>订单簿 = rbtree + 价位链表
    MS->>KF: match_trade（sonyflake 成交 ID）
    MS->>MS: depth hub 更新 + 定时快照
    KF->>TS: 消费成交
    TS->>RD: clear_trade · Lua<br/>扣冻结 / 入净额 / 手续费记账
    TS->>TS: 三路并发清算<br/>trade_tab + 占位表 + 流水<br/>DB 唯一键 + Redis 幂等键 双层幂等
    Note over TS: 清算完成，进入待结算（settle_status=0）
    CS->>CS: settlement scanner 扫已清算成交组批<br/>batchId 确定性生成 + settle_batch_tab 落库
    CS->>SC: operator EIP-712 签名<br/>模拟调用预检（坏单剥离重组）→ batchSettle
    SC-->>CS: 交易回执（WaitMined）
    CS->>SC: 扫块解析 BatchSettleEvent
    CS->>KF: settle_done
    KF->>TS: SettleDoneConsumer（三层幂等）
    TS->>RD: settle · Lua：余额 pending → settled
    TS->>TS: 成交 / 订单 SETTLED 终态 + SETTLE 流水
    FE->>API: 轮询 GET /api/me/*
    API-->>U: 订单终态 / 成交明细 / 已结算可用余额
```
