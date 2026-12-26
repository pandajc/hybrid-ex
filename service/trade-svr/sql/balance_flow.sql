-- trade-svr 余额流水与区块扫描游标表 DDL（PostgreSQL）
-- DSN 示例（tradesvr.yaml / chainsvr.yaml DB.DataSource）：
--   host=127.0.0.1 port=5432 user=postgres dbname=hybrid_ex sslmode=disable TimeZone=Asia/Shanghai
-- 表名规范：单数 + _tab 后缀

CREATE TABLE IF NOT EXISTS balance_flow_tab (
    flow_id      BIGSERIAL      NOT NULL,
    wallet       VARCHAR(64)    NOT NULL,
    token        VARCHAR(32)    NOT NULL,
    biz_type     VARCHAR(24)    NOT NULL,
    biz_no       VARCHAR(80)    NOT NULL,
    amount       NUMERIC(38,18) NOT NULL,
    tx_hash      VARCHAR(80)    NOT NULL DEFAULT '',
    block_number BIGINT         NOT NULL DEFAULT 0,
    created_at   TIMESTAMP(3)   NOT NULL,
    PRIMARY KEY (flow_id),
    UNIQUE (biz_type, biz_no)
);

CREATE INDEX IF NOT EXISTS idx_balance_flow_tab_wallet ON balance_flow_tab (wallet, created_at);
CREATE INDEX IF NOT EXISTS idx_balance_flow_tab_token ON balance_flow_tab (token, created_at);

COMMENT ON TABLE balance_flow_tab IS '余额变动流水表：链上充值、下单冻结、清算进出等全部入账';
COMMENT ON COLUMN balance_flow_tab.flow_id IS '自增流水号';
COMMENT ON COLUMN balance_flow_tab.wallet IS '钱包地址（手续费全局账户不记录）';
COMMENT ON COLUMN balance_flow_tab.token IS 'token符号，如 TOKENA/TOKENB/NATIVE';
-- 2026-12-26 ALTER：biz_type VARCHAR(16)→VARCHAR(24)，WITHDRAW_UNFREEZE（17 字符）超出 16
-- 导致提现失败解冻流水插入失败、资金冻结无法自动解退（集成测试发现）
COMMENT ON COLUMN balance_flow_tab.biz_type IS '流水类型：DEPOSIT 充值 / ORDER_FREEZE 下单冻结 / CLEAR_SELL 清算卖出 / CLEAR_BUY 清算买入 / WITHDRAW_FREEZE 提现冻结 / WITHDRAW 提现实扣 / WITHDRAW_UNFREEZE 提现失败解冻（consts.BalanceFlowType）';
COMMENT ON COLUMN balance_flow_tab.biz_no IS '幂等号：DEPOSIT=txHash:logIndex，ORDER_FREEZE=orderId，CLEAR=tradeId，WITHDRAW*=withdrawId；(biz_type,biz_no) 唯一';
COMMENT ON COLUMN balance_flow_tab.amount IS '带符号变动量：入账为正（充值/清算买入净额），available 减少为负（冻结/清算卖出冻结扣减）';
COMMENT ON COLUMN balance_flow_tab.tx_hash IS '链上交易 hash（链上来源流水记录，内部来源为空串）';
COMMENT ON COLUMN balance_flow_tab.block_number IS '链上区块高度（链上来源流水记录，内部来源为 0）';
COMMENT ON COLUMN balance_flow_tab.created_at IS '流水创建时间';

CREATE TABLE IF NOT EXISTS block_scan_tab (
    name         VARCHAR(32)  NOT NULL,
    block_number BIGINT       NOT NULL DEFAULT 0,
    updated_at   TIMESTAMP(3) NOT NULL,
    PRIMARY KEY (name)
);

COMMENT ON TABLE block_scan_tab IS '区块扫描游标表：记录各扫描任务已处理到的最后一个区块高度';
COMMENT ON COLUMN block_scan_tab.name IS '扫描游标名，如 vault_events（chain-svr Vault 事件扫描）';
COMMENT ON COLUMN block_scan_tab.block_number IS '已处理完成（含事件解析与落库投递）的最后一个区块高度';
COMMENT ON COLUMN block_scan_tab.updated_at IS '游标更新时间';
