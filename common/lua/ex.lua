#!lua name=exlib

local FLD_SETTLED_AVAILABLE = 'settled_available'
local FLD_SETTLED_FROZEN = 'settled_frozen'
local FLD_PENDING_AVAILABLE = 'pending_available'
local FLD_PENDING_FROZEN = 'pending_frozen'
local FLD_PENDING_TOTAL = 'pending_total'
local FLD_BALANCE = 'balance'
local FLD_VERSION = 'version'
local FLD_UPDATED_AT = 'updated_at'


-- 初始化余额，now 为初始化时的 updated_at
local function init_balance_if_not_exist(key, now)
    local exists = redis.call('EXISTS', key)
    if exists ~= 1 then
        redis.call('HSET', key,
        FLD_SETTLED_AVAILABLE, '0',
        FLD_SETTLED_FROZEN, '0',
        FLD_PENDING_AVAILABLE, '0',
        FLD_PENDING_FROZEN, '0',
        FLD_PENDING_TOTAL, '0',
        FLD_VERSION, '1',
        FLD_UPDATED_AT, now
    )
    end
end

-- 读取或初始化余额，now 为初始化时的 updated_at
local function get_or_init_balance(key, now)
    init_balance_if_not_exist(key, now)
    return redis.call('HGETALL', key)
end

-- 对指定字段做浮点增量
local function incrbyfloat(key, field, amount)
    redis.call('HINCRBYFLOAT', key, field, amount)
end

local function update_balance_version_and_time(key, updated_at)
    redis.call('HINCRBY', key, FLD_VERSION, 1)
    redis.call('HSET', key, FLD_UPDATED_AT, updated_at)
end

local function hget_and_to_number(key, field)
    return tonumber(redis.call('HGET', key, field) or '0') or 0
end


-- 充值 from = '', to = 'settled_available'
-- 提现冻结 from = 'settled_available', to = 'settled_frozen'
-- 提现回滚 from = 'settled_frozen', to = 'settled_available'
-- 提现结算 from = 'settled_frozen', to = ''
-- 冻结 from = 'pending_available', to = 'pending_frozen' 也可以是settled
-- 解冻 from = 'pending_frozen', to = 'pending_available' 也可以是settled
-- 成交 from = 'pending_frozen', to = 'pending_available'
-- 成交结算 from = 'pending_available', to = 'settled_available'
-- transfers = {{from, to, amount}, ...}，先全部校验再全部执行，余额不足返回错误信息，成功返回 nil
local function transfer_fields(key, transfers, now)
    for _, t in ipairs(transfers) do
        local from = t[1]
        if from ~= '' then
            local from_bal = tonumber(redis.call('HGET', key, from) or '0') or 0
            if from_bal < t[3] then
                return 'insufficient balance for ' .. from
            end
        end
    end
    for _, t in ipairs(transfers) do
        local from, to, amount = t[1], t[2], t[3]
        if from ~= '' then
            incrbyfloat(key, from, -amount)
        end
        if to ~= '' then
            init_balance_if_not_exist(key, now)
            incrbyfloat(key, to, amount)
        end
    end
end

-- 客户端入口：args = from1, to1, amount1, ..., fromN, toN, amountN, updated_at, idempotency_key, idempotency_ttl(ms)
-- 幂等控制：幂等键存于 余额key:idem:{idempotency_key}（PX idempotency_ttl 过期），
-- 命中则直接返回 duplicate；转账失败（余额不足）不标记幂等键，可充值后用同一键重试
local function transfer_field_balance(keys, args)
    local key = keys[1]
    local n = #args
    local idem_redis_key = key .. ':idem:' .. args[n - 1]
    local idem_ttl = tonumber(args[n]) or 0
    local now = args[n - 2]
    local len = (n - 2) / 3
    local transfers = {}
    for i = 1, len do
        transfers[i] = {args[i*3-2], args[i*3-1], tonumber(args[i*3]) or 0}
    end

    if redis.call('EXISTS', idem_redis_key) == 1 then
        return {ok = 'duplicate'}
    end
    local err = transfer_fields(key, transfers, now)
    if err then
        return {err = err}
    end
    update_balance_version_and_time(key, now)
    redis.call('SET', idem_redis_key, '1', 'PX', idem_ttl)
    return {ok = 'success'}
end

-- todo 下单冻结余额
local function create_order(keys, args)
    -- todo 订单数量限制：挂单数超过 max_open_orders 时拒绝（查 user_open_orders_key）
    -- todo pending 限额检查：user_pending_limit / global_pending_limit（查 user_pending_key / global_pending_key）
    -- 防重放：nonce_key 已存在视为重复提交返回 duplicate；下单失败不占用 nonce，可重试

    local bal_key = keys[1]
    local order_freeze_key = keys[2]
    local nonce_key = keys[3]
    local outbox_key = keys[4]
    local outbox_pending_key = keys[5]
    local user_pending_key = keys[6]
    local global_pending_key = keys[7]
    local user_open_orders_key = keys[8]

    local wallet = args[1]
    local token = args[2]
    local amount = tonumber(args[3]) or 0
    local order_id = args[4]
    local from_settled = args[5] == '1'
    local order_json = args[6]
    local shard_id = args[7]
    local nonce_ttl = tonumber(args[8]) or 0
    local now = args[9]
    local user_pending_limit = tonumber(args[10]) or 0
    local global_pending_limit = tonumber(args[11]) or 0
    local max_open_orders = tonumber(args[12]) or 0

    if redis.call('EXISTS', nonce_key) == 1 then
        return {ok = 'duplicate'}
    end
    init_balance_if_not_exist(bal_key, now)
    local settled_available = hget_and_to_number(bal_key, FLD_SETTLED_AVAILABLE)
	local pending_available = hget_and_to_number(bal_key, FLD_PENDING_AVAILABLE)
	-- local pending_frozen = hget_and_to_number(bal_key, 'pending_frozen')
    if pending_available + settled_available < amount then
        return {err = 'insufficient balance'}
    end
    -- 冻结余额（先扣 settled_available 不够的话再扣 pending_available）
    local settled_amount = 0
    local pending_amount = 0
    if settled_available >= amount then
        settled_amount = amount
    else
        pending_amount = amount - settled_available
    end
    if settled_amount > 0 then
        transfer_fields(bal_key, {{FLD_SETTLED_AVAILABLE, FLD_SETTLED_FROZEN, settled_amount}}, now)
    end
    if pending_amount > 0 then
        transfer_fields(bal_key, {{FLD_PENDING_AVAILABLE, FLD_PENDING_FROZEN, pending_amount}}, now)
    end
    update_balance_version_and_time(bal_key, now)

    -- 创建冻结余额记录，记录order_id token settled_frozen  pending_frozen
    redis.call('HSET', order_freeze_key,
			'order_id', order_id,
			'token', token,
			'settled_amount', tostring(settled_amount),
			'pending_amount', tostring(pending_amount)
		)
    -- 订单记录
    redis.call('HSET', outbox_key,
			'status', 'PENDING',
			'order_json', order_json,
			'shard', shard_id,
			'retry_count', '0',
			'created_at', now,
			'updated_at', now
		)
    -- 放入 outbox pending list（RPUSH 队尾进，relay LRANGE 窥探队首 + LPOP 确认出队），
    -- 标记 nonce 防重放
    -- 带 wallet，relay 消费时需用它拼订单记录 key（ex:order:{wallet}:{order_id}）
    redis.call('RPUSH', outbox_pending_key, cjson.encode({id = order_id, wallet = wallet}))
    redis.call('SET', nonce_key, '1', 'PX', nonce_ttl)
    return {ok = 'success'}
end

-- 直接取消的公共尾部：解冻冻结记录余量（frozen → available，先 settled 后 pending
-- 对称回退）、订单置 CANCELED、删冻结记录；由 cancel_order（PENDING 直接取消）与
-- mark_sent_or_cancel（CANCEL_REQUESTED 跳过投递）复用
local function do_cancel(order_key, freeze_key, bal_key, now)
    local settled_amount = hget_and_to_number(freeze_key, 'settled_amount')
    local pending_amount = hget_and_to_number(freeze_key, 'pending_amount')
    local transfers = {}
    if settled_amount > 0 then
        transfers[#transfers + 1] = {FLD_SETTLED_FROZEN, FLD_SETTLED_AVAILABLE, settled_amount}
    end
    if pending_amount > 0 then
        transfers[#transfers + 1] = {FLD_PENDING_FROZEN, FLD_PENDING_AVAILABLE, pending_amount}
    end
    local err = transfer_fields(bal_key, transfers, now)
    if err then
        return {err = err}
    end
    update_balance_version_and_time(bal_key, now)
    redis.call('HSET', order_key, 'status', 'CANCELED', 'updated_at', now)
    redis.call('DEL', freeze_key)
end

-- 取消订单（取消入口，CancelOrder 接口 / 强制提现批量撤单共用）：
-- keys = [订单记录key, 冻结记录key, 余额key, cancel outbox pending list key]
-- args = [order_id, wallet, now]
-- 按订单状态分流（单 Lua 原子，无竞态窗口）：
--   CANCELED → {ok='duplicate'}（重复请求幂等）
--   PENDING（未 relay 处理）→ 直接取消：解冻冻结余量、置 CANCELED、删冻结记录；
--     不进撮合（relay claim 到 CANCELED 会跳过落库与投递）→ {ok='canceled'}
--   RELAYING / SENT（relay 处理中或已投递撮合）→ 异步取消：订单标记 cancel_requested
--     并压 cancel outbox pending list，由 cancel relay 发撮合引擎，撮合确认后解冻
--     → {ok='requested'}（已标记过不重复压队，cancel 重试幂等）
local function cancel_order(keys, args)
    local order_key = keys[1]
    local freeze_key = keys[2]
    local bal_key = keys[3]
    local cancel_pending_key = keys[4]
    local order_id = args[1]
    local wallet = args[2]
    local now = args[3]

    local status = redis.call('HGET', order_key, 'status') or 'PENDING'
    if status == 'CANCELED' then
        return {ok = 'duplicate'}
    end
    if status == 'FILLED' then
        -- 完全成交终态不可取消（冻结余量已为 0，无资金动作），由调用方返回真实状态
        return {ok = 'filled'}
    end
    if status == 'PENDING' then
        do_cancel(order_key, freeze_key, bal_key, now)
        return {ok = 'canceled'}
    end
    if redis.call('HGET', order_key, 'cancel_requested') == '1' then
        return {ok = 'requested'}
    end
    -- status 真实流转到 CANCEL_REQUESTED（mark_sent_or_cancel 依赖该状态拦截
    -- relay 重投窗口的投递），cancel_requested 字段保留为请求标记
    redis.call('HSET', order_key, 'status', 'CANCEL_REQUESTED', 'cancel_requested', '1', 'updated_at', now)
    redis.call('RPUSH', cancel_pending_key, cjson.encode({id = order_id, wallet = wallet}))
    return {ok = 'requested'}
end

-- relay 领取订单（outbox relay 处理前原子领取）：
-- keys = [订单记录key]，args = [now]
--   PENDING → 置 RELAYING 返回 {ok='claimed'}（继续落库+投递）
--   CANCELED → {ok='canceled'}（跳过落库与投递，解冻已由 cancel_order 完成）
--   RELAYING → 置 RELAYING（重投重入幂等）返回 {ok='claimed'}
--   SENT → {ok='sent'}（置 SENT 后未出队的重投，跳过避免重复投递撮合）
local function claim_relay_order(keys, args)
    local order_key = keys[1]
    local now = args[1]
    local status = redis.call('HGET', order_key, 'status') or 'PENDING'
    if status == 'CANCELED' then
        return {ok = 'canceled'}
    end
    if status == 'SENT' or status == 'FILLED' or status == 'PARTIAL_FILLED' then
        -- SENT（置 SENT 后未出队的重投）/ 成交终态（重投晚于成交回写）：跳过
        return {ok = 'sent'}
    end
    redis.call('HSET', order_key, 'status', 'RELAYING', 'updated_at', now)
    return {ok = 'claimed'}
end

-- relay 投递前原子检查（防「取消插入 relay 处理中窗口」）：
-- keys = [订单记录key, 冻结记录key, 余额key]，args = [now]
--   CANCEL_REQUESTED → 不投递：订单未进撮合，冻结全额原地解冻置 CANCELED
--     （复用 do_cancel）→ {ok='canceled'}
--   CANCELED → {ok='canceled'}（幂等）
--   其他（RELAYING）→ 置 SENT → {ok='sent'}（调用方发撮合 MQ）
local function mark_sent_or_cancel(keys, args)
    local order_key = keys[1]
    local freeze_key = keys[2]
    local bal_key = keys[3]
    local now = args[1]
    local status = redis.call('HGET', order_key, 'status') or 'PENDING'
    if status == 'CANCEL_REQUESTED' then
        do_cancel(order_key, freeze_key, bal_key, now)
        return {ok = 'canceled'}
    end
    if status == 'CANCELED' then
        return {ok = 'canceled'}
    end
    if status == 'FILLED' or status == 'PARTIAL_FILLED' then
        -- 重投晚于成交回写：成交终态不被改回 SENT
        return {ok = 'sent'}
    end
    redis.call('HSET', order_key, 'status', 'SENT', 'updated_at', now)
    return {ok = 'sent'}
end

-- 撮合取消确认（撮合引擎成功删除订单后 trade-svr 结果消费调用）：
-- keys = [余额key, 冻结记录key, 订单记录key]，args = [now]
-- 解冻冻结记录余量、订单置 CANCELED；已取消过（重复结果消息）返回 duplicate
local function finalize_cancel(keys, args)
    local bal_key = keys[1]
    local freeze_key = keys[2]
    local order_key = keys[3]
    local now = args[1]
    local status = redis.call('HGET', order_key, 'status') or 'PENDING'
    if status == 'CANCELED' then
        return {ok = 'duplicate'}
    end
    if redis.call('EXISTS', freeze_key) ~= 1 then
        return {ok = 'duplicate'}
    end
    do_cancel(order_key, freeze_key, bal_key, now)
    return {ok = 'canceled'}
end


-- 清算一笔成交中单个用户的余额（买卖双方各自调用一次）：
-- keys = [卖出token余额key, 买入token余额key, 订单冻结记录key]
-- args = 卖出数量, 买入净额(已扣手续费), now, trade_key, idempotency_ttl(ms)
-- 卖出token从冻结扣减（先settled_frozen再pending_frozen，不一定都扣，看成交量），
-- 并同步扣减订单冻结记录的 settled_amount/pending_amount；
-- 买入token净额入 pending_available；两侧各自更新 version/updated_at
-- 幂等：trade_key 存于 卖出token余额key:idem:{trade_key}，同一成交只清算一次，
-- 冻结不足返回错误且不标记幂等键
local function clear_trade(keys, args)
    local sold_key = keys[1]
    local bought_key = keys[2]
    local freeze_key = keys[3]
    local sold_amount = tonumber(args[1]) or 0
    local bought_net = tonumber(args[2]) or 0
    local now = args[3]
    local idem_redis_key = sold_key .. ':idem:' .. args[4]
    local idem_ttl = tonumber(args[5]) or 0

    if redis.call('EXISTS', idem_redis_key) == 1 then
        return {ok = 'duplicate'}
    end

    -- 卖出token：先扣 settled_frozen，不够再扣 pending_frozen
    local settled_frozen = hget_and_to_number(sold_key, FLD_SETTLED_FROZEN)
    local settled_part = math.min(settled_frozen, sold_amount)
    local pending_part = sold_amount - settled_part
    local transfers = {}
    if settled_part > 0 then
        transfers[#transfers + 1] = {FLD_SETTLED_FROZEN, '', settled_part}
    end
    if pending_part > 0 then
        transfers[#transfers + 1] = {FLD_PENDING_FROZEN, '', pending_part}
    end
    local err = transfer_fields(sold_key, transfers, now)
    if err then
        return {err = err}
    end

    -- 订单冻结记录同步扣减
    if settled_part > 0 then
        redis.call('HINCRBYFLOAT', freeze_key, 'settled_amount', -settled_part)
    end
    if pending_part > 0 then
        redis.call('HINCRBYFLOAT', freeze_key, 'pending_amount', -pending_part)
    end

    -- 买入token：净额入 pending_available
    err = transfer_fields(bought_key, {{'', FLD_PENDING_AVAILABLE, bought_net}}, now)
    if err then
        return {err = err}
    end

    update_balance_version_and_time(sold_key, now)
    update_balance_version_and_time(bought_key, now)
    redis.call('SET', idem_redis_key, '1', 'PX', idem_ttl)
    return {ok = 'success'}
end

-- 成交手续费入账：
-- keys = [手续费账户key]
-- args = 手续费金额, now, trade_key, idempotency_ttl(ms)
-- 手续费账户不需要用户余额的多字段结构，只有单个 balance 字段累计金额（另有 version/updated_at），
-- HINCRBYFLOAT/HINCRBY 对不存在的 key 自动从 0 开始，无需 init
-- 幂等键同规则：key:idem:{trade_key}，同一笔成交手续费只入账一次
local function credit_fee(keys, args)
    local key = keys[1]
    local fee_amount = tonumber(args[1]) or 0
    local now = args[2]
    local idem_redis_key = key .. ':idem:' .. args[3]
    local idem_ttl = tonumber(args[4]) or 0

    if redis.call('EXISTS', idem_redis_key) == 1 then
        return {ok = 'duplicate'}
    end
    redis.call('HINCRBYFLOAT', key, FLD_BALANCE, fee_amount)
    update_balance_version_and_time(key, now)
    redis.call('SET', idem_redis_key, '1', 'PX', idem_ttl)
    return {ok = 'success'}
end

-- 结算：pending_available → settled_available（pending 资金过了结算期后转正式余额）
-- keys = [余额key]
-- args = 结算金额, now, idempotency_key, idempotency_ttl(ms)
-- 幂等键存于 余额key:idem:{idempotency_key}，命中返回 duplicate；
-- 余额不足返回错误且不标记幂等键
local function settle(keys, args)
    local key = keys[1]
    local amount = tonumber(args[1]) or 0
    local now = args[2]
    local idem_redis_key = key .. ':idem:' .. args[3]
    local idem_ttl = tonumber(args[4]) or 0

    if redis.call('EXISTS', idem_redis_key) == 1 then
        return {ok = 'duplicate'}
    end
    local err = transfer_fields(key, {{FLD_PENDING_AVAILABLE, FLD_SETTLED_AVAILABLE, amount}}, now)
    if err then
        return {err = err}
    end
    update_balance_version_and_time(key, now)
    redis.call('SET', idem_redis_key, '1', 'PX', idem_ttl)
    return {ok = 'success'}
end


redis.register_function('get_or_init_balance', function(keys, args)
    return get_or_init_balance(keys[1], args[1])
end)
redis.register_function('transfer_field_balance', transfer_field_balance)
redis.register_function('clear_trade', clear_trade)
redis.register_function('credit_fee', credit_fee)
redis.register_function('settle', settle)
-- 成交回写订单状态（清算 applyOrders 与手续费/余额增减并列的分支操作）：
-- keys = [订单记录key]，args = [status(FILLED/PARTIAL_FILLED), now]
-- CANCELED 是终态：取消竞态窗口下的成交不改写取消状态（撮合在取消前已成交的部分
-- 照常清算，但订单终态保持已取消）；其余状态直接流转
local function mark_order_traded(keys, args)
    local order_key = keys[1]
    local status = redis.call('HGET', order_key, 'status') or 'PENDING'
    if status == 'CANCELED' then
        return {ok = 'canceled_skip'}
    end
    redis.call('HSET', order_key, 'status', args[1], 'updated_at', args[2])
    return {ok = 'success'}
end

redis.register_function('create_order', create_order)
redis.register_function('mark_order_traded', mark_order_traded)
redis.register_function('cancel_order', cancel_order)
redis.register_function('claim_relay_order', claim_relay_order)
redis.register_function('mark_sent_or_cancel', mark_sent_or_cancel)
redis.register_function('finalize_cancel', finalize_cancel)