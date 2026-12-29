-- trade-svr 订单表 DDL（PostgreSQL）
-- DSN 示例（tradesvr.yaml DB.DataSource）：
--   host=127.0.0.1 port=5432 user=postgres dbname=hybrid_ex sslmode=disable TimeZone=Asia/Shanghai
-- 本地库为 trust 认证（pg_hba.conf 127.0.0.1 trust），无需密码
-- 表名规范：单数 + _tab 后缀

CREATE TABLE IF NOT EXISTS order_tab (
    order_id      VARCHAR(64)    NOT NULL,
    wallet        VARCHAR(64)    NOT NULL,
    market        VARCHAR(32)    NOT NULL,
    side          SMALLINT       NOT NULL,
    type          SMALLINT       NOT NULL,
    price         NUMERIC(38,18) NOT NULL DEFAULT 0,
    amount        NUMERIC(38,18) NOT NULL,
    remain_amount NUMERIC(38,18) NOT NULL,
    "timestamp"   BIGINT         NOT NULL,
    sequence      BIGINT         NOT NULL DEFAULT 0,
    status        VARCHAR(16)    NOT NULL DEFAULT 'PENDING',
    shard         VARCHAR(16)    NOT NULL DEFAULT '0',
    created_at    TIMESTAMP(3)   NOT NULL,
    updated_at    TIMESTAMP(3)   NOT NULL,
    PRIMARY KEY (order_id)
);

CREATE INDEX IF NOT EXISTS idx_order_tab_wallet ON order_tab (wallet, order_id);
CREATE INDEX IF NOT EXISTS idx_order_tab_market_created ON order_tab (market, created_at);
-- 对账任务增量扫描按 updated_at 取近窗口订单（2026-12-23，order_reconciler）
CREATE INDEX IF NOT EXISTS idx_order_tab_updated ON order_tab (updated_at, order_id);

COMMENT ON TABLE order_tab IS '订单表：下单时随 outbox 落库写入，剩余数量与状态由成交清算、撤单结果回写';
COMMENT ON COLUMN order_tab.order_id IS '订单号';
COMMENT ON COLUMN order_tab.wallet IS '钱包地址';
COMMENT ON COLUMN order_tab.market IS '交易对，如 TOKENA-TOKENB';
COMMENT ON COLUMN order_tab.side IS '方向：1 买 2 卖（consts.OrderSide）';
COMMENT ON COLUMN order_tab.type IS '类型：1 限价 2 市价（consts.OrderType）';
COMMENT ON COLUMN order_tab.price IS '价格，市价单为 0';
COMMENT ON COLUMN order_tab.amount IS '原始数量';
COMMENT ON COLUMN order_tab.remain_amount IS '剩余数量';
COMMENT ON COLUMN order_tab."timestamp" IS '下单时间（纳秒）';
COMMENT ON COLUMN order_tab.sequence IS 'outbox relay 分配的投递序列号';
COMMENT ON COLUMN order_tab.status IS '下单时状态，后续变更由撮合结果回写';
COMMENT ON COLUMN order_tab.shard IS '撮合分片';
COMMENT ON COLUMN order_tab.created_at IS 'Redis 订单记录创建时间（毫秒）';
COMMENT ON COLUMN order_tab.updated_at IS 'Redis 订单记录更新时间（毫秒）';
