package consts

const (
	// RedisKeyOrderBookSnapshot 撮合引擎订单簿快照 key：fmt.Sprintf(..., market)
	// list 结构：LPUSH 最新在前，LTRIM 只保留最近 snapshotKeepCount 条，恢复取 LINDEX 0
	RedisKeyOrderBookSnapshot = "ex:match:snapshot:%[1]s"

	// RedisKeyOrder 订单记录 key：fmt.Sprintf(RedisKeyOrder, user, orderId)
	// hash tag 只包 user，与该用户余额 key 同 slot，Cluster 下可进同一个多 key 脚本
	RedisKeyOrder = "ex:order:{%[1]s}:%[2]s"

	// RedisKeyBalance 用户单个 token 的余额 hash：fmt.Sprintf(RedisKeyBalance, user, token)
	// 字段见 common/lua/ex.lua 的 FLD_*：settled_available/settled_frozen/pending_available/
	// pending_frozen/pending_total/version/updated_at
	// hash tag 只包 user，保证同一用户不同 token 落在同一 slot，不同用户分散到不同节点
	RedisKeyBalance = "ex:bal:{%[1]s}:%[2]s"

	// RedisKeyNonce 下单防重放 nonce key：fmt.Sprintf(RedisKeyNonce, user, nonce)
	// hash tag 只包 user，与余额/订单 key 同 slot（create_order 多 key 脚本要求）
	RedisKeyNonce = "ex:nonce:{%[1]s}:%[2]s"

	// RedisKeyOrderFreeze 订单冻结记录 key：fmt.Sprintf(RedisKeyOrderFreeze, user, orderId)
	// 与 RedisKeyOrder 同 slot（后缀不影响 hash tag）
	// 字段见 ex.lua create_order：order_id/token/settled_amount/pending_amount
	RedisKeyOrderFreeze = RedisKeyOrder + ":freeze"

	// RedisKeyUserPending 用户 pending 总额 key（create_order 限额检查 TODO 用）
	RedisKeyUserPending = "ex:pending:{%[1]s}"

	// RedisKeyGlobalPending 全局 pending 总额 key（create_order 限额检查 TODO 用）
	// 全局 key 无法与用户 key 同 slot，Cluster 下 Lua 脚本启用限额前需拆分
	RedisKeyGlobalPending = "ex:pending:global"

	// RedisKeyUserOpenOrders 用户挂单集合 key（create_order 挂单数限制 TODO 用）
	RedisKeyUserOpenOrders = "ex:open_orders:{%[1]s}"

	// RedisKeyOutboxPending 订单 outbox pending list（全局）
	// create_order RPUSH 的投递队列，relay LRANGE 窥探队首 + LPOP 确认消费，
	// 把订单记录搬运到撮合 MQ
	RedisKeyOutboxPending = "ex:outbox:order:pending"

	// RedisKeyOutboxCancelPending 取消订单 outbox pending list（全局）：
	// cancel_order Lua 对 RELAYING/SENT 订单压入，cancel relay 消费发撮合引擎
	RedisKeyOutboxCancelPending = "ex:outbox:cancel:pending"

	// RedisKeyOutboxSequence 订单投递序列号计数器（全局，INCR 分配）
	// relay 发撮合 MQ 前分配，全局单调递增（对单个 market 也单调），用于撮合侧幂等
	RedisKeyOutboxSequence = "ex:outbox:order:seq"

	// RedisKeyUserFrozen 用户冻结标记 key：fmt.Sprintf(RedisKeyUserFrozen, wallet)
	// 用户链上强制提现（forceWithdraw）事件触发时置 1，无 TTL 永久生效；
	// 有标记的用户禁止再下单，解冻需人工删除该 key（链上提现后账户状态需人工核对）
	RedisKeyUserFrozen = "ex:frozen:{%[1]s}"
)
