package mq

import (
	"github.com/shopspring/decimal"
)

// WithdrawDoneMessage 常规提现链上确认消息：chain-svr 扫描 Vault contract 的
// WithdrawByAdminEvent（事件带 withdrawId，事件↔提现单精确关联）后发到
// consts.TopicWithdrawDone（key=wallet，同一钱包落同一分区保证流水顺序），
// trade-svr 消费后 Redis 实扣 + WITHDRAW 流水 + 提现单置 DONE 终态
type WithdrawDoneMessage struct {
	// Wallet 提现收款人（事件 indexed user，统一小写 hex）
	Wallet string `json:"wallet"`
	// Token token符号（合约 token 地址按 chain-svr 配置映射；NATIVE 为零地址）
	Token string `json:"token"`
	// Amount 提现数量（人读单位，事件链上原值按 token 精度换算）
	Amount decimal.Decimal `json:"amount"`
	// WithdrawId 提现单号（事件 indexed withdrawId，规范形态：无 0x 前缀小写 64 hex，
	// 与 withdraw_tab 主键一致）
	WithdrawId string `json:"withdraw_id"`
	// TxHash 提现交易 hash
	TxHash string `json:"tx_hash"`
	// BlockNumber 交易所在区块高度
	BlockNumber int64 `json:"block_number"`
	// BlockTime 处理时刻（毫秒；日志不携带链上时间戳，参考信息）
	BlockTime int64 `json:"block_time"`
}

// WithdrawFailedMessage 常规提现提交失败消息：chain-svr 提交器把提现单标记 FAILED
// （withdrawByAdmin 交易 revert：签名不合法/过期/链上余额不足等）后发到
// consts.TopicWithdrawFailed（key=wallet），trade-svr 消费后自动解冻 +
// WITHDRAW_UNFREEZE 流水，资金退回可用余额
type WithdrawFailedMessage struct {
	// Wallet 提现收款人（小写 hex）
	Wallet string `json:"wallet"`
	// Token token符号
	Token string `json:"token"`
	// Amount 提现数量（人读单位，与提现单一致）
	Amount decimal.Decimal `json:"amount"`
	// WithdrawId 提现单号（规范形态同 WithdrawDoneMessage）
	WithdrawId string `json:"withdraw_id"`
	// TxHash 提交交易 hash（revert 交易也有 hash）
	TxHash string `json:"tx_hash"`
	// Reason 失败原因（提交器侧整理，告警与排查用）
	Reason string `json:"reason"`
	// BlockTime 处理时刻（毫秒）
	BlockTime int64 `json:"block_time"`
}
