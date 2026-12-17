-- trade-svr 支持token表 DDL（PostgreSQL）
-- 数据来源：chain-svr 扫描 Vault contract 的 AddTokenEvent 事件，事件只含合约地址，
-- 元数据（name/symbol/decimals）由 scanner 用标准 IERC20Metadata 绑定调用读取后入库
-- 表名规范：单数 + _tab 后缀

CREATE TABLE IF NOT EXISTS token_tab (
    token_id     BIGSERIAL     NOT NULL,
    address      VARCHAR(64)   NOT NULL,
    symbol       VARCHAR(32)   NOT NULL,
    name         VARCHAR(128)  NOT NULL,
    decimals     SMALLINT      NOT NULL,
    tx_hash      VARCHAR(80)   NOT NULL,
    block_number BIGINT        NOT NULL,
    created_at   TIMESTAMP(3)  NOT NULL,
    PRIMARY KEY (token_id),
    UNIQUE (address)
);

COMMENT ON TABLE token_tab IS '支持token表：Vault 合约 addToken 加入的 token 及其链上元数据';
COMMENT ON COLUMN token_tab.token_id IS '自增主键';
COMMENT ON COLUMN token_tab.address IS 'token 合约地址（小写 hex；原生 token 为零地址）';
COMMENT ON COLUMN token_tab.symbol IS '符号（链上 symbol()，如 TOKENA/TOKENB/NATIVE）';
COMMENT ON COLUMN token_tab.name IS '全名（链上 name()）';
COMMENT ON COLUMN token_tab.decimals IS '精度（链上 decimals()），充值金额按 10^-decimals 换算人读单位';
COMMENT ON COLUMN token_tab.tx_hash IS 'AddTokenEvent 所在交易 hash';
COMMENT ON COLUMN token_tab.block_number IS 'AddTokenEvent 所在区块高度';
COMMENT ON COLUMN token_tab.created_at IS '入库时间';
