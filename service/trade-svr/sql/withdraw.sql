-- trade-svr 常规提现单表 DDL（PostgreSQL）
-- DSN 示例：host=127.0.0.1 port=5432 user=postgres dbname=hybrid_ex sslmode=disable TimeZone=Asia/Shanghai
-- 表名规范：单数 + _tab 后缀

CREATE TABLE IF NOT EXISTS withdraw_tab (
    withdraw_id  VARCHAR(64)    NOT NULL,
    wallet       VARCHAR(64)    NOT NULL,
    token        VARCHAR(32)    NOT NULL,
    amount       NUMERIC(38,18) NOT NULL,
    expire_at    BIGINT         NOT NULL DEFAULT 0,
    signature    VARCHAR(200)   NOT NULL,
    status       SMALLINT       NOT NULL DEFAULT 0,
    tx_hash      VARCHAR(80)    NOT NULL DEFAULT '',
    fail_reason  VARCHAR(255)   NOT NULL DEFAULT '',
    created_at   TIMESTAMP(3)   NOT NULL,
    updated_at   TIMESTAMP(3)   NOT NULL,
    PRIMARY KEY (withdraw_id)
);

CREATE INDEX IF NOT EXISTS idx_withdraw_tab_wallet ON withdraw_tab (wallet, created_at);
CREATE INDEX IF NOT EXISTS idx_withdraw_tab_status ON withdraw_tab (status, created_at);

COMMENT ON TABLE withdraw_tab IS '常规提现单表：用户 EIP-712 签名授权的后端代提申请与链上提交状态机';
COMMENT ON COLUMN withdraw_tab.withdraw_id IS '提现单号：32 字节 hex（无 0x 前缀小写），用户签名覆盖，链上事件回带，主键幂等';
COMMENT ON COLUMN withdraw_tab.wallet IS '提现收款人钱包地址（小写 hex）';
COMMENT ON COLUMN withdraw_tab.token IS 'token符号，如 TOKENA/TOKENB/NATIVE';
COMMENT ON COLUMN withdraw_tab.amount IS '提现金额（人读单位，实际冻结值；入签为链上最小单位，由 token 精度换算）';
COMMENT ON COLUMN withdraw_tab.expire_at IS '签名过期时间（unix 秒），0 = 永不过期；链上强制校验';
COMMENT ON COLUMN withdraw_tab.signature IS '用户 EIP-712 Withdraw 签名（0x hex，65 字节），链上 withdrawByAdmin 验签用';
COMMENT ON COLUMN withdraw_tab.status IS '状态：0 待提交 / 1 提交中 / 2 已上链确认 / 3 事件消费完成终态 / 4 提交失败终态（consts.WithdrawStatus）';
COMMENT ON COLUMN withdraw_tab.tx_hash IS '链上提交交易 hash（提交成功后回填）';
COMMENT ON COLUMN withdraw_tab.fail_reason IS '提交失败原因（FAILED 终态回填）';
COMMENT ON COLUMN withdraw_tab.created_at IS '申请创建时间';
COMMENT ON COLUMN withdraw_tab.updated_at IS '状态最后更新时间';
