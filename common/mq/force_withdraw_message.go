package mq

// ForceWithdrawMessage 强制提现申请消息：chain-svr 扫描 Vault contract 的
// ApplyForceWithdrawEvent 后发到 consts.TopicForceWithdraw，trade-svr 消费后
// 冻结用户（禁止下单）并撤销其全部未终态订单。申请即冻结信号（不等链上延迟到期）。
type ForceWithdrawMessage struct {
	// Wallet 申请钱包（事件 indexed user，统一小写 hex）
	Wallet string `json:"wallet"`
	// TxHash 申请交易 hash
	TxHash string `json:"tx_hash"`
	// BlockNumber 交易所在区块高度
	BlockNumber int64 `json:"block_number"`
	// BlockTime 处理时刻（毫秒；日志不携带链上时间戳，参考信息）
	BlockTime int64 `json:"block_time"`
}
