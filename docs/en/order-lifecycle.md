# Trading Path: Order → Match → Clear → On-chain Settlement → Final State

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant FE as web/dashboard
    participant API as api-svr · REST 8181
    participant TS as trade-svr · gRPC 8182
    participant RD as Redis · Lua
    participant KF as Kafka
    participant MS as match-svr · gRPC 8183
    participant CS as chain-svr
    participant SC as Vault + Settle · on-chain

    U->>FE: Browse market / place order (EIP-712 signature)
    FE->>API: POST /api/order (JWT)
    API->>TS: gRPC CreateOrder (signature passed through)
    Note over TS: Interceptor verifies the EIP-712 signature<br/>recovered address vs wallet + expiry check, fail-closed
    TS->>RD: create_order · atomic Lua<br/>nonce replay protection / 3-field limit checks<br/>freeze funds / register order / write outbox
    TS->>TS: outbox relay<br/>order row into PG + at-least-once in-order delivery
    TS->>KF: limit_order / market_order (market partition routing)
    KF->>MS: consume orders (cancel_order first)
    MS->>MS: matching engine<br/>order book = red-black tree + price-level list
    MS->>KF: match_trade (sonyflake trade ID)
    MS->>MS: depth hub update + periodic snapshot
    KF->>TS: consume trades
    TS->>RD: clear_trade · Lua<br/>deduct freeze / credit net amounts / fee accounting
    TS->>TS: three-way concurrent clearing<br/>trade_tab + op rows + balance flows<br/>DB unique key + Redis idempotency key, dual layer
    Note over TS: clearing done, awaiting settlement (settle_status=0)
    CS->>CS: settlement scanner batches cleared trades<br/>deterministic batchId + settle_batch_tab insert
    CS->>SC: operator EIP-712 signature<br/>dry-run precheck (strip bad trades, re-batch) → batchSettle
    SC-->>CS: transaction receipt (WaitMined)
    CS->>SC: scan blocks, parse BatchSettleEvent
    CS->>KF: settle_done
    KF->>TS: SettleDoneConsumer (3-layer idempotency)
    TS->>RD: settle · Lua: balance pending → settled
    TS->>TS: trade / order SETTLED final state + SETTLE flow rows
    FE->>API: poll GET /api/me/*
    API-->>U: order final state / trade details / settled available balance
```
