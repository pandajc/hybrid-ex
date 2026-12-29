# hybrid-ex

简体中文 | [English](README_EN.md)

Hybrid exchange：match 与清算在链下、资产托管与最终结算在链上的交易系统。
相比 CEX，资产由链上 contract 托管而非平台内部账本，充值与提现直接在链上进出、均需用户本人签名授权，平台无法绕过签名动用资产，账目链上可验证；即使平台停止运营，用户也能在链上自助申请强制提现，取回全部托管资产。
相比 DEX，挂单、撤单与 match 全部在链下内存中完成，不出 gas、不等区块确认，成交速度对齐 CEX 水平；仅结算时把一批成交打包上链，gas 成本由整批摊薄。

> 本项目为个人学习项目，仅用于技术演示与交流，禁止用于生产环境、商业场景，未经许可不得二次分发或制作衍生作品。


## 演示

https://github.com/user-attachments/assets/40237851-f889-492d-a8a0-6717234227f7

> 内嵌播放不可用时，可直接打开 [docs/hybrid_ex_video.mp4](docs/hybrid_ex_video.mp4)。

## 产品功能

- **钱包登录**：连接钱包，EIP-191 personal_sign 验签换取 JWT
- **充值**：token 转入链上 Vault contract，扫链服务自动入账
- **交易**：深度与近期成交实时展示，支持限价 / 市价下单与撤单
- **提现**：EIP-712 签名授权，后端代为提交上链
- **强制提现**：链上自助申请，冷静期后直接从 Vault 取回全部托管资产，无需平台参与
- **资产与记录**：余额、订单、成交与链上结算记录实时可查

![产品使用流程](docs/product-flow.svg)

*（mermaid 源码：[docs/product-flow.md](docs/product-flow.md)）*

## 系统特性

- **混合架构**：链下内存订单簿（gostl 红黑树 + 价位链表）与 match engine 引擎池承接交易主链路；Vault / Settle 两个 contract 托管资金并完成最终结算
- **全链路签名**：下单、撤单、提现均携带用户 EIP-712 签名，gRPC 拦截器统一验签；结算批次由 operator EIP-712 签名授权，链上 contract 验签后执行；登录使用 EIP-191 personal_sign 换取 JWT
- **Redis Lua 原子账本**：冻结、清算、结算、提现等资金操作全部由 Lua 脚本原子完成，脚本内置 nonce 防重放、冻结切分，以及挂单数 / user pending / global pending 三维限额
- **事件驱动**：outbox 模式保证消息 at-least-once 且按序投递；消息按 market 路由到分区，接入新市场只需修改配置
- **Crash-safe match engine**：先发成交事件、再修改账本；定时快照持久化，恢复时加载快照并重放后续事件；撤单乱序窗口有兜底处理
- **双层幂等与对账**：DB 唯一键占位，Redis 幂等键兜底；清算三路并发执行，并有补偿扫描兜底；后台对账任务持续比对 DB 与 Redis，校验资金一致性
- **结算自愈**：上链前先模拟调用预检；上链 revert 后按错误解析出问题成交并剥离，剩余订单重组批次自动重提
- **统一信封**：common/err 分段错误码与 code/msg/data 响应信封，前端只接触业务码与友好文案

## 技术栈

| 分层 | 技术 | 说明 |
|---|---|---|
| 服务端 | Go 1.26 · go-zero v1.10 · gRPC + protobuf · kessoku | goctl 生成 REST/gRPC 骨架；kessoku 编译期依赖注入 |
| 消息 | Kafka 4.4（KRaft）· kafka-go | MQ 层 kafka / redis 双实现；market → partition 配置化路由 |
| 存储 | PostgreSQL（gorm + gorm gen + pgx）· Redis（go-redis v9） | gen 生成类型安全 DAO；Redis Lua 脚本原子资金操作，hash-tag 预留 Cluster 分片 |
| 链上 | Solidity · Foundry（forge / anvil / script）· OpenZeppelin | Vault / Settle / Token 三个 contract；anvil 本地链可替换为任意 EVM 链 |
| 链上交互 | JSON-RPC 客户端 · abigen 类型化绑定 | 事件解析、交易提交、WaitMined 回执等待；绑定生成流程见 contracts/README.md |
| 签名体系 | EIP-712 · EIP-191 · golang-jwt | 用户单签、operator 结算签名、钱包登录态 |
| 前端 | React 18 · TypeScript · Vite 6 · Tailwind 4 · wagmi / viem · RainbowKit · TanStack Query | 钱包连接与登录、深度面板、限价 / 市价下单、资产与订单面板 |
| 基础库 | shopspring/decimal · sonyflake · gostl · OpenTelemetry | 高精度十进制账本（与 DB NUMERIC(38,18) 口径对齐）、分布式成交 ID、红黑树订单簿、链路追踪 |
| 测试 | go test · forge test · tests/integration E2E | Lua 脚本 / 验签 / 清算纯函数单测，contract 全量用例，13 个端到端用例 |

## 架构总览

![架构总览](docs/architecture.svg)

*（mermaid 源码：[docs/architecture.md](docs/architecture.md)）*

## 主流程

### 交易主链路：下单 → match → 清算 → 上链结算 → 终态

![交易主链路时序图](docs/order-lifecycle.svg)

*（mermaid 源码：[docs/order-lifecycle.md](docs/order-lifecycle.md)）*

### 资金进出：充值与提现

![资金进出时序图](docs/funding-flow.svg)

*（mermaid 源码：[docs/funding-flow.md](docs/funding-flow.md)）*

### 强制提现：平台异常时的自助退出通道

常规提现由后端代为上链提交，依赖平台在线。强制提现把退出通道完全交给用户本人，所有动作都发生在链上：

1. 用户随时可以直接对 Vault contract 调用 `applyForceWithdraw` 申请，仅需本人钱包签名，无需后端参与；
2. 扫链服务监听到申请事件后，链下立即冻结该账户并撤销其全部挂单，不再产生新的链上敞口，链上托管余额成为资产的最终口径；
3. 冷静期（3 天）过后，用户调用 `forceWithdraw` 一次性取回全部托管余额，交易由用户自己的钱包签名提交。

整条通道不经过平台：后端停摆、operator 私钥泄露都不影响用户取回资产，托管资金不会因项目方失联而被困。

## 可靠性设计要点

- **幂等三层**：先以 DB 唯一键占位；Redis 操作在事务闭包内执行，失败即回滚占位；Redis 幂等键兜底「已执行成功但事务提交失败」的窗口。资金变动走单事务闭包模式，状态推进走步进幂等模式
- **投递可靠**：outbox 落库与消息发送解耦，at-least-once 投递配合下游幂等；Kafka 按 market 路由分区，match 与清算可按市场并行扩容
- **一致性巡检**：后台对账任务按游标增量扫描 DB 与 Redis，比对状态兼容矩阵与冻结深度（含容差）；差异持续超过阈值记录日志告警，恢复后标记 resolved
- **失败自愈**：清算有补偿扫描；结算 revert 后剥离问题成交、重组批次重提；提现确定性 revert 自动解冻；卡单（SUBMITTING 超时）记录告警并转人工处理
- **fail-closed**：验签失败或参数非法一律拒绝；内部消费路径不经过验签拦截器，互不影响

## API 一览

| 方法 | 路径 | 说明 | 鉴权 |
|---|---|---|---|
| GET | /api/markets | 市场列表 | - |
| GET | /api/depth/:market | 盘口深度 + 最新成交 | - |
| GET | /api/trades | 近期成交 | - |
| GET | /api/settlements | 近期链上结算（tx hash + 确认时间） | - |
| GET | /api/tokens | token 元数据 + EIP-712 签名域参数 | - |
| POST | /api/auth/challenge | 登录挑战（服务端一次性 nonce） | - |
| POST | /api/auth/login | EIP-191 验签换 JWT | - |
| GET | /api/me/balances · /orders · /trades | 我的资产 / 订单 / 成交 | JWT |
| POST | /api/order | 下单（EIP-712 签名） | JWT |
| POST | /api/order/cancel | 撤单（EIP-712 签名） | JWT |
| POST | /api/withdraw | 提现（EIP-712 授权，后端代提） | JWT |

## 目录结构

```
hybrid-ex/
├── common/                  # 公共库
│   ├── contracts/           # abigen 生成的 Vault / Settle / ERC20 Go 绑定
│   ├── dao/                 # gorm gen 生成 DAO + 手写扩展（幂等 / 翻页）
│   ├── eip712/              # EIP-712 typed data 通用库
│   ├── tradesig/            # 下单 / 撤单 EIP-712 类型、验签与过期检查
│   ├── lua/                 # Redis Lua 脚本（下单 / 清算 / 提现 / 结算 / 限额）与 Go 封装
│   ├── mq/                  # kafka / redis 双实现 + 分区路由 + 消息定义
│   ├── err/                 # 分段错误码与统一信封
│   ├── snowflake/           # sonyflake 分布式成交 ID
│   └── envcfg/              # .env 加载（真实环境变量优先）
├── contracts/               # Solidity + Foundry
│   ├── src/                 # Vault / Settle / Token
│   ├── test/                # forge 用例（验签 / 幂等 / 重入 / 费用）
│   └── script/              # 一键部署 Deploy.s.sol / 费用探测
├── service/
│   ├── api-svr/             # REST 网关 8181（goctl .api 生成）
│   ├── trade-svr/           # 交易核心 8182（下单 / 清算 / 提现 / 对账）
│   ├── match-svr/           # match engine 8183（订单簿 / 快照 / 深度）
│   └── chain-svr/           # 扫链与上链（结算 / 提现代提）
├── web/dashboard/           # React 前端（Vite + wagmi + RainbowKit）
├── tests/integration/       # 端到端集成测试（下单 / 撤单 / 结算 / 提现 / 快照恢复）
└── docs/
```

## 快速开始

### 0. 环境与私钥

依赖：Go 1.26+、Node 20+、Foundry（forge / anvil）、Docker、本地 PostgreSQL 与 Redis。

```bash
cp .env.example .env            # Go 服务与 Go 测试用（envcfg 向上查找自动加载）
cp .env.example contracts/.env  # Foundry 用（forge 自动加载所在目录 .env）
```

- 私钥一律外置 `.env`（已 gitignore），真实环境变量优先于文件，部署系统注入即可覆盖；
- 模板键均为本地开发链默认值：chain-svr 读 `OPERATOR_PRIVATE_KEY`，Foundry 部署 / 测试读
  `PRIVATE_KEY`、`ANVIL_KEY_0/1/2`、`PROBE_MAKER_KEY`、`PROBE_TAKER_KEY`；
- 严禁提交真实私钥。

### 1. 基础设施

```bash
docker compose up -d   # Kafka 4.4（localhost:9092）+ 本地 EVM 链 anvil（localhost:8545）
# PostgreSQL 与 Redis 默认连 127.0.0.1，见 service/*/etc/*.yaml
```

### 2. 建表与 contract 部署

```bash
# 按 service/*/sql/ 下的 DDL 存档初始化数据库
cd contracts
forge install
forge script script/Deploy.s.sol --rpc-url http://127.0.0.1:8545 --broadcast
cd ..
# 部署出的 Vault / Settle / Token 地址需同步到 chain-svr 与 trade-svr 的 etc/*.yaml
```

### 3. 构建并启动服务

```bash
make                    # 全部构建到 bin/
# 建议启动顺序：chain-svr → match-svr → trade-svr → api-svr
make run chain-svr      # 或 setsid ./bin/xxx 后台启动
```

### 4. 前端

```bash
cd web/dashboard
npm install && npm run dev   # http://localhost:5173（/api 代理到 api-svr 8181）
```

## 测试

```bash
go test ./...                       # 单元测试（Lua 脚本 / 验签 / auth / DAO / 清算纯函数）
cd contracts && forge test          # contract 用例（验签 / 幂等 / 重入 / 费用）
go test ./tests/integration/... -v  # 端到端（需全套本地环境与四服务在线）
```
