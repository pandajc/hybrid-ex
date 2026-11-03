#!lua name=exlib

local FLD_SETTLED_AVAILABLE = 'settled_available'
local FLD_SETTLED_FROZEN = 'settled_frozen'
local FLD_PENDING_AVAILABLE = 'pending_available'
local FLD_PENDING_FROZEN = 'pending_frozen'
local FLD_PENDING_TOTAL = 'pending_total'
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

-- 客户端入口：args = from1, to1, amount1, ..., fromN, toN, amountN, updated_at
local function transfer_field_balance(keys, args)
    local key = keys[1]
    local len = (#args - 1) / 3
    local transfers = {}
    for i = 1, len do
        transfers[i] = {args[i*3-2], args[i*3-1], tonumber(args[i*3]) or 0}
    end
    local err = transfer_fields(key, transfers, args[#args])
    if err then
        return {err = err}
    end
    update_balance_version_and_time(key, args[#args])
    return {ok = 'success'}
end

-- todo 下单冻结余额
local function create_order(keys, args)
    -- 防重放，先忽略
    -- 订单数量限制，先忽略
    -- 限额检查 pending_available + settled_available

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
    -- 放入 redis stream
    redis.call('XADD', outbox_pending_key, '*', 'id', order_id)
end

-- todo 取消订单解冻余额


-- 结算 pending->settled


-- todo 清算 卖家 买家 同时更新余额


redis.register_function('get_or_init_balance', function(keys, args)
    return get_or_init_balance(keys[1], args[1])
end)
redis.register_function('transfer_field_balance', transfer_field_balance)