# 资金进出：充值与提现

```mermaid
sequenceDiagram
    autonumber
    actor U as 用户钱包
    participant SC as Vault contract · 链上
    participant CS as chain-svr
    participant KF as Kafka
    participant TS as trade-svr
    participant RD as Redis · Lua

    Note over U,RD: 充值：链上存入，扫链入账（入账即为已结算资金）
    U->>SC: approve + deposit
    SC-->>U: Deposit 事件
    CS->>SC: 轮询扫块，解析 AddToken / Deposit 事件
    CS->>KF: balance_flow（txHash:logIndex 定位）
    KF->>TS: BalanceConsumer
    TS->>TS: DB 流水占位（唯一键幂等）
    TS->>RD: deposit：入 settled_available

    Note over U,RD: 提现：用户签名授权，后端代提
    U->>TS: Withdraw（经 api-svr 转发，EIP-712 授权签名）
    TS->>TS: 链下验签（恢复地址 = 登录钱包）
    TS->>RD: freeze：settled_available → settled_frozen<br/>withdraw_tab(PENDING) + FREEZE 流水
    CS->>SC: withdrawByAdmin（透传用户签名）<br/>链上二次验签 + withdrawId 防重 + expireAt 强制
    alt 链上成功
        CS->>SC: 扫块解析 WithdrawByAdminEvent
        CS->>KF: withdraw_done
        KF->>TS: WithdrawDoneConsumer
        TS->>RD: 实扣 settled_frozen，单置 DONE
    else 链上 revert（余额不足等确定性失败）
        CS->>KF: withdraw_failed
        KF->>TS: WithdrawFailedConsumer
        TS->>RD: 自动解冻 settled_frozen → settled_available
    end
```
