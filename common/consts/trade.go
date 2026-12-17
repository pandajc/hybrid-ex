package consts

const (
	// RedisKeyFee 手续费账户 key（单 token 一个账户）：fmt.Sprintf(RedisKeyFee, token)
	// hash 结构与用户余额不同，只有 balance/version/updated_at 字段，见 ex.lua credit_fee
	RedisKeyFee = "ex:fee:%s"
)

// TradeClearStatus 成交清算总状态（trade_tab.clear_status 状态机）。
// 补偿扫描只按这一个字段筛选待续作的成交（只扫清算中）。
type TradeClearStatus int16

const (
	// TradeClearStatusClearing 清算中：存在未完成的清算操作，消费重投/补偿扫描按此筛选续作
	TradeClearStatusClearing TradeClearStatus = 1
	// TradeClearStatusCleared 清算完成：全部操作完成（Redis 已清算，暂未上链），
	// 后续上链状态可在此基础上扩展
	TradeClearStatusCleared TradeClearStatus = 2
	// TradeClearStatusFailed 清算失败待人工：业务性失败（如冻结不足），补偿扫描不再扫到，
	// 告警人工处理；人工修复后将状态重置为清算中(1)，由补偿扫描续作
	TradeClearStatusFailed TradeClearStatus = 3
)

func (s TradeClearStatus) String() string {
	switch s {
	case TradeClearStatusClearing:
		return "CLEARING"
	case TradeClearStatusCleared:
		return "CLEARED"
	case TradeClearStatusFailed:
		return "FAILED"
	}
	return "UNKNOWN"
}

// 订单状态（Redis 订单记录 hash 的 status 字段流转 + order_tab.status 回写值）
const (
	// OrderStatusPending 初始状态（create_order Lua 写入，relay 未处理）
	OrderStatusPending = "PENDING"
	// OrderStatusRelaying relay 已领取（落库/投递处理中）
	OrderStatusRelaying = "RELAYING"
	// OrderStatusSent 已投递撮合
	OrderStatusSent = "SENT"
	// OrderStatusCancelRequested 取消已请求（RELAYING/SENT 下发起取消，待撮合确认）
	OrderStatusCancelRequested = "CANCEL_REQUESTED"
	// OrderStatusPartialFilled 部分成交
	OrderStatusPartialFilled = "PARTIAL_FILLED"
	// OrderStatusFilled 完全成交
	OrderStatusFilled = "FILLED"
	// OrderStatusCanceled 已撤销（终态：冻结余量已解冻）
	OrderStatusCanceled = "CANCELED"
)

// BalanceFlowType 余额流水类型（balance_flow_tab.biz_type）
type BalanceFlowType string

const (
	// BalanceFlowTypeDeposit 链上充值（Vault deposit 事件，biz_no=txHash:logIndex）
	BalanceFlowTypeDeposit BalanceFlowType = "DEPOSIT"
	// BalanceFlowTypeOrderFreeze 下单冻结（available 减少，biz_no=orderId，amount 为负）
	BalanceFlowTypeOrderFreeze BalanceFlowType = "ORDER_FREEZE"
	// BalanceFlowTypeClearSell 清算卖出腿：卖出 token 冻结扣减（amount 为负，biz_no=tradeId）
	BalanceFlowTypeClearSell BalanceFlowType = "CLEAR_SELL"
	// BalanceFlowTypeClearBuy 清算买入腿：买入 token 净额（已扣手续费）入账（amount 为正，biz_no=tradeId）
	BalanceFlowTypeClearBuy BalanceFlowType = "CLEAR_BUY"
)
