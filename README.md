# hybrid-ex

> Hybrid exchange —— 链下 match、链上结算的混合架构交易系统参考实现。
> 交易核心（订单簿 / match engine / 资金账本）跑在链下拿性能，资产托管与最终结算跑在链上拿安全，中间用 Kafka 事件流串联，全链路 EIP-712 签名。

## 演示

<video src="docs/hybrid_ex_video.mp4" controls width="100%"></video>

*（若当前查看环境不支持内嵌播放，直接打开 [docs/hybrid_ex_video.mp4](docs/hybrid_ex_video.mp4)）*

## 系统特性

- **混合架构**：链下内存订单簿（gostl 红黑树 + 价位链表）与 match engine 引擎池承接高频路径；Vault / Settle 两个 contract 托管资金并完成最终结算
- **全链路签名**：下单 / 撤单 / 提现均 EIP-712 用户签名——链下 gRPC 一元拦截器 fail-closed 验签，链上 contract 二次验签（一份签名两端验证）；结算批次由 operator EIP-712 签名授权；登录用 EIP-191 personal_sign 换 JWT
- **Redis Lua 原子账本**：冻结 / 清算 / 结算 / 提现全是 Lua 脚本原子完成，内置 nonce 防重放、冻结切分、挂单数 / user pending / global pending 三维限额
- **事件驱动**：outbox 模式 at-least-once 保序投递；10 个 topic 按 market 分区路由，新市场改配置即可接入
- **Crash-safe match engine**：先发成交后改账本、定时快照持久化与恢复重放、撤单乱序窗口兜底
- **双层幂等 + 对账**：DB 唯一键占位 + Redis 幂等键兜底，清算三路并发 + 补偿扫描，后台 DB↔Redis 增量对账持续校验资金一致性
- **结算自愈**：上链前模拟调用预检，revert 按错误参数解析后坏单剥离、余单重组批自动重提
- **统一信封**：common/err 分段错误码 + code/msg/data 响应信封，前端只见友好文案与业务码

## 技术栈

| 分层 | 技术 | 说明 |
|---|---|---|
| 服务端 | Go 1.26 · go-zero v1.10 · gRPC + protobuf · kessoku | goctl 生成 REST/gRPC 骨架；kessoku 编译期依赖注入 |
| 消息 | Kafka 4.4（KRaft）· kafka-go | MQ 层 kafka / redis 双实现；market → partition 配置化路由 |
| 存储 | PostgreSQL（gorm + gorm gen + pgx）· Redis（go-redis v9） | gen 生成类型安全 DAO；Redis Lua Script 原子资金操作，hash-tag 预留 Cluster 分片 |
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

## 可靠性设计要点

- **幂等三层**：DB 占位先行（唯一键幂等）→ Redis 操作在事务闭包内执行（失败回滚占位）→ Redis 幂等键兜底「已执行但提交失败」窗口；资金变动走单事务闭包模式，状态推进走步进幂等模式
- **投递可靠**：outbox 落库与发送解耦，at-least-once + 下游幂等；Kafka 按 market 路由分区，match 与清算按市场并行扩容
- **一致性巡检**：后台对账任务游标增量扫描 DB 与 Redis，比对状态兼容矩阵与冻结深度（带容差），差异持续超阈值打日志告警、恢复报 resolved
- **失败自愈**：清算补偿扫描；结算 revert 剥离重组批；提现确定性 revert 自动解冻；卡单（SUBMITTING 超时）告警人工
- **fail-closed**：验签失败 / 参数非法一律拒绝；内部消费路径不经验签拦截器，互不影响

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
