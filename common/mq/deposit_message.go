package mq

import (
	"strconv"

	"hybrid-ex/common/consts"

	"github.com/shopspring/decimal"
)

// DepositMessage 链上充值流水消息：chain-svr 扫描 Vault contract 充值事件后
// 发到 consts.TopicBalanceFlow，trade-svr 消费写余额流水表 + Redis 入账。
// Amount 用 decimal string 序列化（与 TradeMessage 一致），消费侧幂等键为 TxHash:LogIndex。
type DepositMessage struct {
	// Wallet 充值钱包（deposit 事件 indexed user）
	Wallet string `json:"wallet"`
	// Token token符号（合约 token 地址按 chain-svr 配置映射；NATIVE 为零地址）
	Token string `json:"token"`
	// Amount 充值数量（链上原值）
	Amount decimal.Decimal `json:"amount"`
	// TxHash 充值交易 hash（幂等键一部分）
	TxHash string `json:"tx_hash"`
	// BlockNumber 交易所在区块高度
	BlockNumber int64 `json:"block_number"`
	// BlockTime 区块时间戳（毫秒）
	BlockTime int64 `json:"block_time"`
	// TxIndex 交易在区块内的序号
	TxIndex uint `json:"tx_index"`
	// LogIndex 事件日志在区块内的序号（幂等键一部分）
	LogIndex uint `json:"log_index"`
}

// BizNo 幂等号：txHash:logIndex，对应 balance_flow_tab (biz_type=DEPOSIT, biz_no) 唯一键
func (m *DepositMessage) BizNo() string {
	return m.TxHash + ":" + strconv.FormatUint(uint64(m.LogIndex), 10)
}

// FlowType 消息对应的流水类型
func (m *DepositMessage) FlowType() consts.BalanceFlowType {
	return consts.BalanceFlowTypeDeposit
}
