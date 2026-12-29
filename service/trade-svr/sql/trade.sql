-- trade-svr 成交表 DDL（PostgreSQL）
-- DSN 示例（tradesvr.yaml DB.DataSource）：
--   host=127.0.0.1 port=5432 user=postgres dbname=hybrid_ex sslmode=disable TimeZone=Asia/Shanghai
-- 表名规范：单数 + _tab 后缀
--
-- 幂等设计：
--   主键 trade_id（撮合侧 sonyflake 生成）；at-least-once 重投同一消息主键冲突忽略
--   UNIQUE(taker_order_id, maker_order_id)：撮合引擎保证每对订单至多成交一次，
--   撮合侧宕机重放会生成新 trade_id 但订单对相同，靠该唯一键去重
--
-- 清算总状态（clear_status 状态机）：单笔成交的清算推进只看这一个字段，
-- 各操作明细（成功标记行）在 trade_clear_tab（见 trade_clear.sql）：
--   1 清算中（CLEARING）：存在未完成操作，消费重投/补偿扫描按此筛选续作
--   2 清算完成（CLEARED）：全部操作完成（Redis 已清算，暂未上链）
--   3 清算失败待人工（FAILED）：业务性失败（如冻结不足），告警人工处理，
--     补偿扫描不再扫到；人工修复后重置为 1（清算中），由补偿扫描续作

CREATE TABLE IF NOT EXISTS trade_tab (
    trade_id       BIGINT         NOT NULL,
    market         VARCHAR(32)    NOT NULL,
    price          NUMERIC(38,18) NOT NULL,
    amount         NUMERIC(38,18) NOT NULL,
    quote_amount   NUMERIC(38,18) NOT NULL,
    taker_order_id VARCHAR(64)    NOT NULL,
    taker_wallet   VARCHAR(64)    NOT NULL,
    taker_side     SMALLINT       NOT NULL,
    taker_remain   NUMERIC(38,18) NOT NULL,
    maker_order_id VARCHAR(64)    NOT NULL,
    maker_wallet   VARCHAR(64)    NOT NULL,
    maker_side     SMALLINT       NOT NULL,
    maker_remain   NUMERIC(38,18) NOT NULL,
    trade_time     BIGINT         NOT NULL,
    clear_status   SMALLINT       NOT NULL DEFAULT 1,
    last_error     TEXT           NOT NULL DEFAULT '',
    created_at     TIMESTAMP(3)   NOT NULL,
    updated_at     TIMESTAMP(3)   NOT NULL,
    PRIMARY KEY (trade_id)
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_trade_tab_pair ON trade_tab (taker_order_id, maker_order_id);
CREATE INDEX IF NOT EXISTS idx_trade_tab_market_time ON trade_tab (market, trade_time);
-- 补偿扫描：只扫清算中的行（部分索引）
CREATE INDEX IF NOT EXISTS idx_trade_tab_unclear ON trade_tab (updated_at) WHERE clear_status = 1;

COMMENT ON TABLE trade_tab IS '成交表：match engine 产出的成交记录，行内推进清算状态与链上结算状态';
COMMENT ON COLUMN trade_tab.trade_id IS '成交 ID，撮合侧 sonyflake 生成';
COMMENT ON COLUMN trade_tab.market IS '交易对，如 TOKENA-TOKENB';
COMMENT ON COLUMN trade_tab.price IS '成交价（quote/base）';
COMMENT ON COLUMN trade_tab.amount IS '成交数量（base）';
COMMENT ON COLUMN trade_tab.quote_amount IS '成交额 = price * amount（quote）';
COMMENT ON COLUMN trade_tab.taker_order_id IS 'taker 订单号（主动撮合方）';
COMMENT ON COLUMN trade_tab.taker_wallet IS 'taker 钱包地址';
COMMENT ON COLUMN trade_tab.taker_side IS 'taker 方向：1 买 2 卖（consts.OrderSide）';
COMMENT ON COLUMN trade_tab.taker_remain IS '成交后 taker 订单剩余数量';
COMMENT ON COLUMN trade_tab.maker_order_id IS 'maker 订单号（挂单方）';
COMMENT ON COLUMN trade_tab.maker_wallet IS 'maker 钱包地址';
COMMENT ON COLUMN trade_tab.maker_side IS 'maker 方向：1 买 2 卖（consts.OrderSide）';
COMMENT ON COLUMN trade_tab.maker_remain IS '成交后 maker 订单剩余数量';
COMMENT ON COLUMN trade_tab.trade_time IS '撮合成交时间（毫秒）';
COMMENT ON COLUMN trade_tab.clear_status IS '清算总状态：1 清算中 2 清算完成（Redis 已清算，暂未上链）3 清算失败待人工';
COMMENT ON COLUMN trade_tab.last_error IS '最近一次业务性清算失败原因（置失败待人工时记录）';
COMMENT ON COLUMN trade_tab.created_at IS '成交记录创建时间';
COMMENT ON COLUMN trade_tab.updated_at IS '清算状态更新时间';

-- 手续费上链（FEE_DESIGN.md）：清算时把双边费用固化到成交行，结算组批读取上链。
-- 费用 token 口径与清算一致（各边收到的 token）：makerFee = maker 收到额 * maker/taker 费率，
-- takerFee 同理；列存金额，token 由 isBuy 推导不入库
ALTER TABLE trade_tab ADD COLUMN IF NOT EXISTS maker_fee NUMERIC(38,18) NOT NULL DEFAULT 0;
ALTER TABLE trade_tab ADD COLUMN IF NOT EXISTS taker_fee NUMERIC(38,18) NOT NULL DEFAULT 0;
COMMENT ON COLUMN trade_tab.maker_fee IS 'maker 侧手续费（maker 收到 token 计价，清算时固化，上链划转 feeWallet）';
COMMENT ON COLUMN trade_tab.taker_fee IS 'taker 侧手续费（taker 收到 token 计价，清算时固化，上链划转 feeWallet）';

-- 2026-12-26 dashboard「我的成交」：FindRecentByWallet 按 taker/maker 钱包维度
-- 查最近成交（trade_time 降序），补两个钱包索引（已有 (taker_order_id, maker_order_id)
-- 唯一键与 (market, trade_time) 索引均无 wallet 前缀，用不上）
CREATE INDEX IF NOT EXISTS idx_trade_tab_taker_wallet ON trade_tab (taker_wallet, trade_time);
CREATE INDEX IF NOT EXISTS idx_trade_tab_maker_wallet ON trade_tab (maker_wallet, trade_time);
COMMENT ON INDEX idx_trade_tab_taker_wallet IS 'taker 钱包维度最近成交查询（dashboard 我的成交）';
COMMENT ON INDEX idx_trade_tab_maker_wallet IS 'maker 钱包维度最近成交查询（dashboard 我的成交）';
