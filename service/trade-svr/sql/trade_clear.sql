-- trade-svr 清算操作表 DDL（PostgreSQL）
-- 一笔成交的 3 个清算操作各占一行：1 卖方清算 2 买方清算 3 手续费入账
--
-- 幂等设计（DB 优先）：
--   复合主键 (trade_id, op) 即「成交 id-操作」唯一索引，行存在即代表该操作清算成功；
--   执行时在一个 DB 事务内完成「占位插入 → redis lua → 提交/回滚」：
--     占位插入唯一冲突 → 操作行已存在（已成功/他人执行中），不执行 lua，直接结束；
--     lua 成功 → 占位行随事务提交生效 —— 行存在即操作成功；
--     业务性失败（冻结不足）→ 事务内删除占位行 + trade_tab 置「清算失败待人工」
--     （clear_status=3，含 last_error）一起提交，告警人工处理，补偿扫描不再扫到；
--     瞬时错误 → 整个事务回滚（占位行不残留），消息重投；
--   「lua 已执行成功但事务提交失败」的中断窗口由 Redis 幂等键兜底（不得已的兜底
--   手段），续作命中 duplicate 后照常完成事务。

CREATE TABLE IF NOT EXISTS trade_clear_tab (
    trade_id   BIGINT       NOT NULL,
    op         SMALLINT     NOT NULL,
    created_at TIMESTAMP(3) NOT NULL,
    updated_at TIMESTAMP(3) NOT NULL,
    PRIMARY KEY (trade_id, op)
);

COMMENT ON TABLE trade_clear_tab IS '成交清算操作表，每操作一行，行存在即操作成功';
COMMENT ON COLUMN trade_clear_tab.trade_id IS '成交 ID，关联 trade_tab';
COMMENT ON COLUMN trade_clear_tab.op IS '清算操作：1 卖方清算 2 买方清算 3 手续费入账（dao.TradeOp）';
COMMENT ON COLUMN trade_clear_tab.created_at IS '操作成功时间（占位行随事务提交生效）';
COMMENT ON COLUMN trade_clear_tab.updated_at IS '记录更新时间';
