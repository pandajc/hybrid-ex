# Product Usage Flow

```mermaid
flowchart LR
    subgraph P1["1 · Sign up & Login"]
        direction TB
        A["Connect wallet"] --> B["Sign in<br/>EIP-191 personal_sign for a JWT"]
    end
    subgraph P2["2 · Deposit"]
        direction TB
        C["Transfer tokens to the Vault contract"] --> D["Chain scanner credits the balance"]
    end
    subgraph P3["3 · Trade"]
        direction TB
        E["Place order<br/>limit / market, EIP-712 signature"] --> F["Off-chain match fills the trade"]
        F --> G["Clearing<br/>balance and order update in real time"]
        E -.->|"Cancel"| K["Cancel order<br/>frozen funds return to balance"]
    end
    subgraph P4["4 · On-chain settlement"]
        direction TB
        H["Trade batch settles on-chain<br/>Settle contract"]
    end
    subgraph P5["5 · Withdraw"]
        direction TB
        I["Withdraw<br/>EIP-712 authorization, backend submits"] --> J["Tokens return to the wallet"]
    end
    P1 --> P2 --> P3 --> P4 --> P5
```
