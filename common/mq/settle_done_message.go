package mq

// SettleDoneMessage 链上批量结算完成消息：chain-svr 扫描 Settle contract 的
// BatchSettleEvent 后发到 consts.TopicSettleDone，trade-svr 消费按 batchId 反查
// settle_batch_tab 得到成交列表，逐笔执行链下终态处理（结算余额/成交状态/订单
// 状态/流水）。事件本身只含 batchId，明细靠组批时落库的 settle_batch_tab 反查。
type SettleDoneMessage struct {
	// BatchId 批次 ID（bytes32 hex，与 settle_batch_tab.batch_id 对应）
	BatchId string `json:"batch_id"`
	// Count 链上事件声明的批次内成交数量（与 settle_batch_tab.count 交叉校验）
	Count int64 `json:"count"`
	// TxHash 结算交易 hash
	TxHash string `json:"tx_hash"`
	// BlockNumber 结算交易所在区块高度
	BlockNumber int64 `json:"block_number"`
	// TimestampMs 链上结算确认时间（BatchSettleEvent 的 timestamp，块时间，毫秒；
	// 0 = 消息产生于旧版本无此字段，消费侧回退本地时间）
	TimestampMs int64 `json:"timestamp_ms"`
}
