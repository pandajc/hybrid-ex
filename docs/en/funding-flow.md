# Funds In and Out: Deposit and Withdrawal

```mermaid
sequenceDiagram
    autonumber
    actor U as User wallet
    participant SC as Vault contract · on-chain
    participant CS as chain-svr
    participant KF as Kafka
    participant TS as trade-svr
    participant RD as Redis · Lua

    Note over U,RD: Deposit: on-chain deposit, scanner credits (credited funds are settled funds)
    U->>SC: approve + deposit
    SC-->>U: Deposit event
    CS->>SC: poll blocks, parse AddToken / Deposit events
    CS->>KF: balance_flow (located by txHash:logIndex)
    KF->>TS: BalanceConsumer
    TS->>TS: DB flow row insert (unique-key idempotency)
    TS->>RD: deposit: credit settled_available

    Note over U,RD: Withdrawal: user-signed authorization, backend submits on-chain
    U->>TS: Withdraw (via api-svr, EIP-712 authorization signature)
    TS->>TS: off-chain signature check (recovered address = login wallet)
    TS->>RD: freeze: settled_available → settled_frozen<br/>withdraw_tab(PENDING) + FREEZE flow row
    CS->>SC: withdrawByAdmin (user signature passed through)<br/>on-chain verification + withdrawId dedup + expireAt enforced
    alt On-chain success
        CS->>SC: scan block, parse WithdrawByAdminEvent
        CS->>KF: withdraw_done
        KF->>TS: WithdrawDoneConsumer
        TS->>RD: deduct settled_frozen, mark request DONE
    else On-chain revert (deterministic failure such as insufficient balance)
        CS->>KF: withdraw_failed
        KF->>TS: WithdrawFailedConsumer
        TS->>RD: auto-unfreeze settled_frozen → settled_available
    end
```
