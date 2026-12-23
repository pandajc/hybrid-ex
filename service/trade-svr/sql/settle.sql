-- trade-svr 上链结算批次表 DDL + trade_tab 上链状态列（PostgreSQL）
-- 数据来源：chain-svr SettlementScanner 组批（clear_status=2 的成交）写入 batch_tab，
-- 上链调用成功后链上发出 BatchSettleEvent(batchId)，trade-svr 按 batchId 反查 trade_ids
-- 逐笔执行链上结算的链下终态处理。
-- 表名规范：单数 + _tab 后缀

CREATE TABLE IF NOT EXISTS settle_batch_tab (
    batch_id   VARCHAR(66)  NOT NULL,
    trade_ids  JSONB        NOT NULL,
    count      INT          NOT NULL,
    created_at TIMESTAMP(3) NOT NULL,
    PRIMARY KEY (batch_id)
);

-- 提交状态：SettlementScanner 组批后提交 batchSettle 交易，确认成功置已提交，
-- revert 置失败（终态，告警人工排查）；待提交状态每轮重试（batchId 幂等）
ALTER TABLE settle_batch_tab ADD COLUMN IF NOT EXISTS status SMALLINT NOT NULL DEFAULT 0;
COMMENT ON COLUMN settle_batch_tab.status IS '提交状态：0 已组批待提交 1 已提交上链（tx 确认成功）2 提交失败（tx revert，待人工）';
ALTER TABLE settle_batch_tab ADD COLUMN IF NOT EXISTS tx_hash VARCHAR(66) NOT NULL DEFAULT '';
COMMENT ON COLUMN settle_batch_tab.tx_hash IS 'batchSettle 交易哈希（提交确认后回填，空串=未确认）';

COMMENT ON TABLE settle_batch_tab IS '上链结算批次表：batchId 与成交列表的映射（上链组批时写入，结算事件消费时反查）';
COMMENT ON COLUMN settle_batch_tab.batch_id IS '批次 ID（bytes32 hex，组批时由成交列表内容确定性生成）';
COMMENT ON COLUMN settle_batch_tab.trade_ids IS '批次内成交 ID 列表（JSONB 数组）';
COMMENT ON COLUMN settle_batch_tab.count IS '批次内成交数量';
COMMENT ON COLUMN settle_batch_tab.created_at IS '组批时间';

ALTER TABLE trade_tab ADD COLUMN IF NOT EXISTS settle_status SMALLINT NOT NULL DEFAULT 0;
COMMENT ON COLUMN trade_tab.settle_status IS '链上结算状态：0 未结算（清算完成待上链）1 链上已结算（终态）';

-- 待结算扫描索引：SettlementScanner 按 clear_status=2 AND settle_status=0 组批
CREATE INDEX IF NOT EXISTS idx_trade_tab_settle_pending ON trade_tab (updated_at) WHERE clear_status = 2 AND settle_status = 0;

-- 结算展示与批次关联（GetRecentSettlements 接真实数据）：
-- 成交行回填归属批次（settle_done 消费），批次回填链上确认时间（事件 timestamp）
ALTER TABLE trade_tab ADD COLUMN IF NOT EXISTS batch_id VARCHAR(66) NOT NULL DEFAULT '';
COMMENT ON COLUMN trade_tab.batch_id IS '所属结算批次 ID（settle_done 消费回填，空串=未结算）';
-- 最近结算展示查询：settle_status=1 按 updated_at 降序（部分索引）
CREATE INDEX IF NOT EXISTS idx_trade_tab_settled_recent ON trade_tab (updated_at) WHERE settle_status = 1;

ALTER TABLE settle_batch_tab ADD COLUMN IF NOT EXISTS settled_at BIGINT NOT NULL DEFAULT 0;
COMMENT ON COLUMN settle_batch_tab.settled_at IS '链上结算确认时间（BatchSettleEvent timestamp，毫秒，0=未确认）';
