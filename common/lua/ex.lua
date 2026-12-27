#!lua name=exlib

-- 余额记账格式说明（2026-12-18 整数化改造）：
-- 所有金额字段存「scale 10^8 的非负整数字符串」（SCALE = 100000000），
-- 人读单位 1 TOKENA = 字段值 "100000000"。十进制小数（0.001 等）在二进制浮点里
-- 无法精确表示，HINCRBYFLOAT 累积尾差导致对账不齐/边界判断翻转，故全部改用
-- 字符串大整数运算（加/减/比较），乘除在 Go 侧 decimal 精确算好传入。
-- Go 侧换算：amount.Shift(8)（common/lua/functions.go 的 toScaled）；
-- 读回：字段值 decimal.Shift(-8)。

local FLD_SETTLED_AVAILABLE = 'settled_available'
local FLD_SETTLED_FROZEN = 'settled_frozen'
local FLD_PENDING_AVAILABLE = 'pending_available'
local FLD_PENDING_FROZEN = 'pending_frozen'
local FLD_PENDING_TOTAL = 'pending_total'
local FLD_BALANCE = 'balance'
local FLD_VERSION = 'version'
local FLD_UPDATED_AT = 'updated_at'

-- ===== 大整数运算（非负整数字符串，自适应快慢路径） =====
-- 快路径：≤15 位的整数在 double（Lua number）里精确（2^53 ≈ 9.007e15），
-- tonumber 原生运算；慢路径：逐位字符串运算兜底超大金额。
-- 金额恒为正数（方向由 transfer_fields 的 from/to 表达，前置校验保证结果非负），
-- 不需要处理负数与符号。

local function strip_leading_zeros(s)
    local out = s:gsub("^0+", "")
    if out == "" then return "0" end
    return out
end

local function big_cmp(a, b)
    a = strip_leading_zeros(a)
    b = strip_leading_zeros(b)
    if #a ~= #b then return #a < #b and -1 or 1 end
    if a == b then return 0 end
    return a < b and -1 or 1  -- 同长度时字典序 = 数值序
end

local function big_add(a, b)
    -- 快路径：两边 ≤13 位（<1e13）时结果 <2e13，tostring 输出纯数字字符串。
    -- 阈值不能放宽到 15：tostring 对 ≥1e14 的数值输出科学计数法（如 "1e+14"），
    -- 写回字段后逐位运算会错乱
    if #a <= 13 and #b <= 13 then
        return tostring((tonumber(a) or 0) + (tonumber(b) or 0))
    end
    local carry, res = 0, {}
    local la, lb = #a, #b
    for i = 0, math.max(la, lb) - 1 do
        local da = tonumber(a:sub(la - i, la - i)) or 0
        local db = tonumber(b:sub(lb - i, lb - i)) or 0
        local s = da + db + carry
        carry = math.floor(s / 10)
        res[#res + 1] = tostring(s % 10)
    end
    if carry > 0 then res[#res + 1] = tostring(carry) end
    return strip_leading_zeros(table.concat(res):reverse())
end

-- 大整数减法 a - b（调用方保证 a >= b）
local function big_sub(a, b)
    -- 快路径阈值 13 位同 big_add（结果 <1e13，tostring 保证纯数字）
    if #a <= 13 and #b <= 13 then
        return tostring((tonumber(a) or 0) - (tonumber(b) or 0))
    end
    local borrow, res = 0, {}
    local la, lb = #a, #b
    for i = 0, la - 1 do
        local da = tonumber(a:sub(la - i, la - i)) or 0
        local db = (i < lb) and tonumber(b:sub(lb - i, lb - i)) or 0
        local d = da - db - borrow
        if d < 0 then d = d + 10; borrow = 1 else borrow = 0 end
        res[#res + 1] = tostring(d)
    end
    return strip_leading_zeros(table.concat(res):reverse())
end

-- 初始化余额，now 为初始化时的 updated_at（字段值为 scale 整数，初始 "0"）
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

local function update_balance_version_and_time(key, updated_at)
    redis.call('HINCRBY', key, FLD_VERSION, 1)
    redis.call('HSET', key, FLD_UPDATED_AT, updated_at)
end

-- transfers = {{from, to, amount}, ...}，金额为 scale 整数字符串（恒为正），
-- 先全部校验再全部执行，余额不足返回错误信息，成功返回 nil
local function transfer_fields(key, transfers, now)
    for _, t in ipairs(transfers) do
        local from = t[1]
        if from ~= '' then
            local from_bal = redis.call('HGET', key, from) or '0'
            if big_cmp(from_bal, t[3]) < 0 then
                return 'insufficient balance for ' .. from
            end
        end
    end
    for _, t in ipairs(transfers) do
        local from, to, amount = t[1], t[2], t[3]
        if from ~= '' then
            redis.call('HSET', key, from,
                big_sub(redis.call('HGET', key, from) or '0', amount))
        end
        if to ~= '' then
            init_balance_if_not_exist(key, now)
            redis.call('HSET', key, to,
                big_add(redis.call('HGET', key, to) or '0', amount))
        end
    end
end

-- 客户端入口：args = from1, to1, amount1, ..., fromN, toN, amountN, updated_at, idempotency_key, idempotency_ttl(ms)
-- amount 为 scale 整数字符串（Go 侧 decimal.Shift(8) 换算），不做 tonumber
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
        transfers[i] = {args[i*3-2], args[i*3-1], args[i*3]}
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

-- 下单：校验并冻结余额（先扣 settled_available 不够再扣 pending_available），
-- 写订单冻结记录与订单记录，并向 outbox pending list 投递撮合。
-- amount 为 scale 整数字符串；切分只用比较与减法（big_cmp/big_sub）
-- pending 占用计数扣减（挂单取消/成交消耗时调用）：值为 scale 整数字符串
-- （string 存储，语义 = 当前未成交订单冻结总额）。cur < 扣减额说明上游维护有
-- bug（计数与冻结记录分叉），防御性夹 0 保持计数可用，靠对账/监控发现
local function dec_pending_counter(key, amount)
    local cur = redis.call('GET', key) or '0'
    if big_cmp(cur, amount) >= 0 then
        redis.call('SET', key, big_sub(cur, amount))
    else
        redis.call('SET', key, '0')
    end
end

-- 下单：校验并冻结余额（先扣 settled_available 不够再扣 pending_available），
-- 写订单冻结记录与订单记录，并向 outbox pending list 投递撮合。
-- amount 为 scale 整数字符串；切分只用比较与减法（big_cmp/big_sub）
local function create_order(keys, args)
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
    local amount = args[3]            -- scale 整数字符串
    local order_id = args[4]
    local from_settled = args[5] == '1'
    local order_json = args[6]
    local shard_id = args[7]
    local nonce_ttl = tonumber(args[8]) or 0
    local now = args[9]
    local user_pending_limit = args[10]
    local global_pending_limit = args[11]
    local max_open_orders = args[12]

    -- 限额三检查（先于余额校验，快速失败不占 nonce）：限额值为 scale 整数字符串、
    -- '0' = 不限制；挂单数为数量上限、0 = 不限制。pending 占用计数与挂单集合的
    -- 维护（累加/登记/扣减/移除）不受限额开关影响，恒为开启
    --   挂单数：SCARD(user_open_orders) >= max_open_orders 拒绝
    --   user/global pending：当前占用计数 + 本次冻结额 > 限额 拒绝
    --   占用计数语义 = 当前未成交订单冻结总额：create 按冻结额累加、
    --   cancel 按冻结余量扣回、clear_trade 按成交消耗扣减
    local open_orders_n = redis.call('SCARD', user_open_orders_key)
    if tonumber(max_open_orders) > 0 and open_orders_n >= tonumber(max_open_orders) then
        return {err = 'exceed max open orders'}
    end
    local user_pending_cur = redis.call('GET', user_pending_key) or '0'
    if user_pending_limit ~= '0' and big_cmp(big_add(user_pending_cur, amount), user_pending_limit) > 0 then
        return {err = 'exceed user pending limit'}
    end
    local global_pending_cur = redis.call('GET', global_pending_key) or '0'
    if global_pending_limit ~= '0' and big_cmp(big_add(global_pending_cur, amount), global_pending_limit) > 0 then
        return {err = 'exceed global pending limit'}
    end

    if redis.call('EXISTS', nonce_key) == 1 then
        return {ok = 'duplicate'}
    end
    init_balance_if_not_exist(bal_key, now)
    local settled_available = redis.call('HGET', bal_key, FLD_SETTLED_AVAILABLE) or '0'
    local pending_available = redis.call('HGET', bal_key, FLD_PENDING_AVAILABLE) or '0'
    if big_cmp(big_add(settled_available, pending_available), amount) < 0 then
        return {err = 'insufficient balance'}
    end
    -- 冻结余额切分（先扣 settled_available 不够的话再扣 pending_available）：
    -- settled_amount = min(settled_available, amount)，剩余由 pending 补
    local settled_amount, pending_amount
    if big_cmp(settled_available, amount) >= 0 then
        settled_amount = amount
        pending_amount = '0'
    else
        settled_amount = settled_available
        pending_amount = big_sub(amount, settled_amount)
    end
    if big_cmp(settled_amount, '0') > 0 then
        transfer_fields(bal_key, {{FLD_SETTLED_AVAILABLE, FLD_SETTLED_FROZEN, settled_amount}}, now)
    end
    if big_cmp(pending_amount, '0') > 0 then
        transfer_fields(bal_key, {{FLD_PENDING_AVAILABLE, FLD_PENDING_FROZEN, pending_amount}}, now)
    end
    update_balance_version_and_time(bal_key, now)

    -- 创建冻结余额记录，记录order_id token settled_amount pending_amount（scale 整数字符串）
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
    -- 挂单集合登记 + pending 占用计数累加（与冻结同额度；取消/成交时对称扣回）
    redis.call('SADD', user_open_orders_key, order_id)
    redis.call('SET', user_pending_key, big_add(user_pending_cur, amount))
    redis.call('SET', global_pending_key, big_add(global_pending_cur, amount))
    -- 放入 outbox pending list（RPUSH 队尾进，relay LRANGE 窥探队首 + LPOP 确认出队），
    -- 标记 nonce 防重放
    -- 带 wallet，relay 消费时需用它拼订单记录 key（ex:order:{wallet}:{order_id}）
    redis.call('RPUSH', outbox_pending_key, cjson.encode({id = order_id, wallet = wallet}))
    redis.call('SET', nonce_key, '1', 'PX', nonce_ttl)
    return {ok = 'success'}
end

-- 直接取消的公共尾部：解冻冻结记录余量（frozen → available，先 settled 后 pending
-- 对称回退）、订单置 CANCELED、删冻结记录、移除挂单集合成员、按冻结余量扣回
-- pending 占用计数；由 cancel_order（PENDING 直接取消）与 mark_sent_or_cancel
-- （CANCEL_REQUESTED 跳过投递）复用
local function do_cancel(order_key, freeze_key, bal_key,
                         user_pending_key, global_pending_key, user_open_orders_key,
                         order_id, now)
    local settled_amount = redis.call('HGET', freeze_key, 'settled_amount') or '0'
    local pending_amount = redis.call('HGET', freeze_key, 'pending_amount') or '0'
    local transfers = {}
    if big_cmp(settled_amount, '0') > 0 then
        transfers[#transfers + 1] = {FLD_SETTLED_FROZEN, FLD_SETTLED_AVAILABLE, settled_amount}
    end
    if big_cmp(pending_amount, '0') > 0 then
        transfers[#transfers + 1] = {FLD_PENDING_FROZEN, FLD_PENDING_AVAILABLE, pending_amount}
    end
    local err = transfer_fields(bal_key, transfers, now)
    if err then
        return {err = err}
    end
    update_balance_version_and_time(bal_key, now)
    redis.call('HSET', order_key, 'status', 'CANCELED', 'updated_at', now)
    redis.call('DEL', freeze_key)
    redis.call('SREM', user_open_orders_key, order_id)
    local remain = big_add(settled_amount, pending_amount)
    if big_cmp(remain, '0') > 0 then
        dec_pending_counter(user_pending_key, remain)
        dec_pending_counter(global_pending_key, remain)
    end
end

-- 取消订单（取消入口，CancelOrder 接口 / 强制提现批量撤单共用）：
-- keys = [订单记录key, 冻结记录key, 余额key, cancel outbox pending list key]
-- args = [order_id, wallet, now]
-- 按订单状态分流（单 Lua 原子，无竞态窗口）：
--   CANCELED → {ok='duplicate'}（重复请求幂等）
--   FILLED → {ok='filled'}（完全成交终态不可取消，冻结余量已为 0，无资金动作）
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
    local user_pending_key = keys[5]
    local global_pending_key = keys[6]
    local user_open_orders_key = keys[7]
    local order_id = args[1]
    local wallet = args[2]
    local now = args[3]

    local status = redis.call('HGET', order_key, 'status') or 'PENDING'
    if status == 'CANCELED' then
        return {ok = 'duplicate'}
    end
    if status == 'FILLED' then
        return {ok = 'filled'}
    end
    if status == 'PENDING' then
        do_cancel(order_key, freeze_key, bal_key,
                user_pending_key, global_pending_key, user_open_orders_key,
                order_id, now)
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
    if status == 'SENT' then
        return {ok = 'sent'}
    end
    redis.call('HSET', order_key, 'status', 'RELAYING', 'updated_at', now)
    return {ok = 'claimed'}
end

-- relay 投递前原子检查（防「取消插入 relay 处理中窗口」）：
-- keys = [订单记录key, 冻结记录key, 余额key, user pending计数key, global pending计数key, 挂单集合key]
-- args = [order_id, now]
--   CANCEL_REQUESTED → 不投递：订单未进撮合，冻结全额原地解冻置 CANCELED
--     （复用 do_cancel）→ {ok='canceled'}
--   CANCELED → {ok='canceled'}（幂等）
--   其他（RELAYING）→ 置 SENT → {ok='sent'}（调用方发撮合 MQ）
local function mark_sent_or_cancel(keys, args)
    local order_key = keys[1]
    local freeze_key = keys[2]
    local bal_key = keys[3]
    local user_pending_key = keys[4]
    local global_pending_key = keys[5]
    local user_open_orders_key = keys[6]
    local order_id = args[1]
    local now = args[2]
    local status = redis.call('HGET', order_key, 'status') or 'PENDING'
    if status == 'CANCEL_REQUESTED' then
        do_cancel(order_key, freeze_key, bal_key,
                user_pending_key, global_pending_key, user_open_orders_key,
                order_id, now)
        return {ok = 'canceled'}
    end
    if status == 'CANCELED' then
        return {ok = 'canceled'}
    end
    redis.call('HSET', order_key, 'status', 'SENT', 'updated_at', now)
    return {ok = 'sent'}
end

-- 撮合取消确认（撮合引擎成功删除订单后 trade-svr 结果消费调用）：
-- keys = [余额key, 冻结记录key, 订单记录key, user pending计数key, global pending计数key, 挂单集合key]
-- args = [order_id, now]
-- 解冻冻结记录余量、订单置 CANCELED、移除挂单集合成员并扣回 pending 占用计数；
-- 已取消过（重复结果消息）返回 duplicate
local function finalize_cancel(keys, args)
    local bal_key = keys[1]
    local freeze_key = keys[2]
    local order_key = keys[3]
    local user_pending_key = keys[4]
    local global_pending_key = keys[5]
    local user_open_orders_key = keys[6]
    local order_id = args[1]
    local now = args[2]
    local status = redis.call('HGET', order_key, 'status') or 'PENDING'
    if status == 'CANCELED' then
        return {ok = 'duplicate'}
    end
    -- 已成交终态（取消与成交竞态，撮合侧不在簿的晚到回执）：冻结记录虽还在
    -- （clear_trade 扣到 0 不删），余量必为 0，且终态不可改写成 CANCELED。
    -- 市价单永不挂簿，其取消回执必然走「不在簿」路径，没有这个守卫会把
    -- FILLED 订单误标成 CANCELED
    if status == 'FILLED' or status == 'SETTLED' then
        return {ok = 'filled_skip'}
    end
    if redis.call('EXISTS', freeze_key) ~= 1 then
        return {ok = 'duplicate'}
    end
    do_cancel(order_key, freeze_key, bal_key,
            user_pending_key, global_pending_key, user_open_orders_key,
            order_id, now)
    return {ok = 'canceled'}
end

-- 成交回写订单状态（清算 applyOrders 与手续费/余额增减并列的分支操作）：
-- keys = [订单记录key, 挂单集合key]，args = [status(FILLED/PARTIAL_FILLED), now, order_id]
-- CANCELED 是终态：取消竞态窗口下的成交不改写取消状态（撮合在取消前已成交的部分
-- 照常清算，但订单终态保持已取消）；其余状态直接流转。
-- 流转到 FILLED（全部成交，不再占用挂单名额）时同步移除挂单集合成员；
-- PARTIAL_FILLED 仍有剩余额度在簿，保留成员
local function mark_order_traded(keys, args)
    local order_key = keys[1]
    local user_open_orders_key = keys[2]
    local status = redis.call('HGET', order_key, 'status') or 'PENDING'
    if status == 'CANCELED' then
        return {ok = 'canceled_skip'}
    end
    redis.call('HSET', order_key, 'status', args[1], 'updated_at', args[2])
    if args[1] == 'FILLED' then
        redis.call('SREM', user_open_orders_key, args[3])
    end
    return {ok = 'success'}
end

-- 清算一笔成交中单个用户的余额（买卖双方各自调用一次）：
-- keys = [卖出token余额key, 买入token余额key, 订单冻结记录key,
--         user pending计数key, global pending计数key]
-- args = 卖出数量, 买入净额(已扣手续费，均为 scale 整数字符串), now, trade_key, idempotency_ttl(ms)
-- 卖出token从冻结扣减（先settled_frozen再pending_frozen，不一定都扣，看成交量），
-- 并同步扣减订单冻结记录的 settled_amount/pending_amount 与 pending 占用计数
-- （扣减额 = 成交消耗的冻结额 = sold_amount，create 时按全额累加）；
-- 买入token净额入 pending_available；两侧各自更新 version/updated_at
-- 幂等：trade_key 存于 卖出token余额key:idem:{trade_key}，同一成交只清算一次，
-- 冻结不足返回错误且不标记幂等键（占用计数也不会被扣）
local function clear_trade(keys, args)
    local sold_key = keys[1]
    local bought_key = keys[2]
    local freeze_key = keys[3]
    local user_pending_key = keys[4]
    local global_pending_key = keys[5]
    local sold_amount = args[1]       -- scale 整数字符串
    local bought_net = args[2]
    local now = args[3]
    local idem_redis_key = sold_key .. ':idem:' .. args[4]
    local idem_ttl = tonumber(args[5]) or 0

    if redis.call('EXISTS', idem_redis_key) == 1 then
        return {ok = 'duplicate'}
    end

    -- 卖出token：先扣 settled_frozen，不够再扣 pending_frozen
    local settled_frozen = redis.call('HGET', sold_key, FLD_SETTLED_FROZEN) or '0'
    local settled_part, pending_part
    if big_cmp(settled_frozen, sold_amount) >= 0 then
        settled_part = sold_amount
        pending_part = '0'
    else
        settled_part = settled_frozen
        pending_part = big_sub(sold_amount, settled_part)
    end
    local transfers = {}
    if big_cmp(settled_part, '0') > 0 then
        transfers[#transfers + 1] = {FLD_SETTLED_FROZEN, '', settled_part}
    end
    if big_cmp(pending_part, '0') > 0 then
        transfers[#transfers + 1] = {FLD_PENDING_FROZEN, '', pending_part}
    end
    local err = transfer_fields(sold_key, transfers, now)
    if err then
        return {err = err}
    end

    -- 订单冻结记录同步扣减（scale 整数字符串减法）
    if big_cmp(settled_part, '0') > 0 then
        redis.call('HSET', freeze_key, 'settled_amount',
            big_sub(redis.call('HGET', freeze_key, 'settled_amount') or '0', settled_part))
    end
    if big_cmp(pending_part, '0') > 0 then
        redis.call('HSET', freeze_key, 'pending_amount',
            big_sub(redis.call('HGET', freeze_key, 'pending_amount') or '0', pending_part))
    end

    -- 买入token：净额入 pending_available
    err = transfer_fields(bought_key, {{'', FLD_PENDING_AVAILABLE, bought_net}}, now)
    if err then
        return {err = err}
    end

    update_balance_version_and_time(sold_key, now)
    update_balance_version_and_time(bought_key, now)
    -- pending 占用计数按成交消耗的冻结额扣减（与订单冻结记录扣减同额度 sold_amount；
    -- 幂等重放在上方提前返回，不会重复扣）
    if big_cmp(sold_amount, '0') > 0 then
        dec_pending_counter(user_pending_key, sold_amount)
        dec_pending_counter(global_pending_key, sold_amount)
    end
    redis.call('SET', idem_redis_key, '1', 'PX', idem_ttl)
    return {ok = 'success'}
end

-- 成交手续费入账：
-- keys = [手续费账户key]
-- args = 手续费金额(scale 整数字符串), now, trade_key, idempotency_ttl(ms)
-- 手续费账户不需要用户余额的多字段结构，只有单个 balance 字段累计金额（另有 version/updated_at），
-- HGET/HSET 字符串大数加法；幂等键同规则：key:idem:{trade_key}，同一笔成交手续费只入账一次
local function credit_fee(keys, args)
    local key = keys[1]
    local fee_amount = args[1]        -- scale 整数字符串
    local now = args[2]
    local idem_redis_key = key .. ':idem:' .. args[3]
    local idem_ttl = tonumber(args[4]) or 0

    if redis.call('EXISTS', idem_redis_key) == 1 then
        return {ok = 'duplicate'}
    end
    local cur = redis.call('HGET', key, FLD_BALANCE) or '0'
    redis.call('HSET', key, FLD_BALANCE, big_add(cur, fee_amount))
    update_balance_version_and_time(key, now)
    redis.call('SET', idem_redis_key, '1', 'PX', idem_ttl)
    return {ok = 'success'}
end

-- 结算：pending_available → settled_available（pending 资金过了结算期后转正式余额）
-- keys = [余额key]
-- args = 结算金额(scale 整数字符串), now, idempotency_key, idempotency_ttl(ms)
-- 幂等键存于 余额key:idem:{idempotency_key}，命中返回 duplicate；
-- 余额不足返回错误且不标记幂等键
local function settle(keys, args)
    local key = keys[1]
    local amount = args[1]            -- scale 整数字符串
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
redis.register_function('create_order', create_order)
redis.register_function('cancel_order', cancel_order)
redis.register_function('claim_relay_order', claim_relay_order)
redis.register_function('mark_sent_or_cancel', mark_sent_or_cancel)
redis.register_function('finalize_cancel', finalize_cancel)
-- 链上结算确认的订单终局标记：成交对应的订单全部额度消耗完（FILLED）时，
-- Redis 订单记录状态流转 FILLED → SETTLED（order_tab.status 保持 FILLED 的成交
-- 语义）；PARTIAL_FILLED（仍有剩余额度在簿）与 CANCELED 终态不流转
local function mark_order_settled(keys, args)
    local order_key = keys[1]
    local status = redis.call('HGET', order_key, 'status') or 'PENDING'
    if status == 'SETTLED' then
        return {ok = 'duplicate'}
    end
    if status == 'FILLED' then
        redis.call('HSET', order_key, 'status', 'SETTLED', 'updated_at', args[1])
        return {ok = 'success'}
    end
    return {ok = 'skip'}
end

redis.register_function('mark_order_traded', mark_order_traded)
redis.register_function('mark_order_settled', mark_order_settled)
