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
	// OrderStatusSettled 链上已结算（成交全部清算并上链结算确认后的终局标记，
	// 仅 Redis 订单记录流转，order_tab.status 保持 FILLED 的成交语义）
	OrderStatusSettled = "SETTLED"
)

// TradeSettleStatus 链上结算状态（trade_tab.settle_status）
type TradeSettleStatus int16

const (
	// TradeSettleStatusPending 未结算：清算完成（clear_status=2）待上链
	TradeSettleStatusPending TradeSettleStatus = 0
	// TradeSettleStatusSettled 链上已结算：Settle contract 结算事件确认（终态）
	TradeSettleStatusSettled TradeSettleStatus = 1
	// TradeSettleStatusFailed 结算失败待人工：eth_call 模拟确认单笔必然 revert
	// （冻结不足/金额超限等），告警人工修复后将状态重置为 0 由扫描续作
	TradeSettleStatusFailed TradeSettleStatus = 2
)

// SettleBatchStatus 上链提交状态（settle_batch_tab.status）
type SettleBatchStatus int16

const (
	// SettleBatchStatusPrepared 已组批待提交（含提交未确认，每轮重试；batchId 幂等）
	SettleBatchStatusPrepared SettleBatchStatus = 0
	// SettleBatchStatusSubmitted 已提交上链：batchSettle 交易确认成功
	// （批次终态以 BatchSettleEvent 消费侧的 trade_tab.settle_status 为准）
	SettleBatchStatusSubmitted SettleBatchStatus = 1
	// SettleBatchStatusFailed 提交失败：交易 revert（多为链上重复结算/域配置不一致）
	// 终态不重试告警人工；或提交前模拟 revert 二分剔除时「被子批次取代」的父批次
	// （残余成交由下一轮扫描重新组批，批次行本身不再复用）
	SettleBatchStatusFailed SettleBatchStatus = 2
)

func (s SettleBatchStatus) String() string {
	switch s {
	case SettleBatchStatusPrepared:
		return "PREPARED"
	case SettleBatchStatusSubmitted:
		return "SUBMITTED"
	case SettleBatchStatusFailed:
		return "FAILED"
	}
	return "UNKNOWN"
}

// WithdrawStatus 常规提现单状态机（withdraw_tab.status）。
// 链上终局以 WithdrawByAdminEvent 消费侧（withdraw_tab DONE + Redis 实扣）为准，
// SUBMITTED 只是提交器的本地确认（WaitMined 成功）
type WithdrawStatus int16

const (
	// WithdrawStatusPending 待提交：Redis 冻结 + 提现单/冻结流水已落库，等待链上提交
	WithdrawStatusPending WithdrawStatus = 0
	// WithdrawStatusSubmitting 提交中：提交器已占单（发交易前置位，防崩溃重发双提），
	// 交易可能已广播未确认；重启后该状态不自动重提，卡单告警人工
	WithdrawStatusSubmitting WithdrawStatus = 1
	// WithdrawStatusSubmitted 已上链确认：batchSettle 同款 WaitMined 成功，
	// 等待 BlockScanner 扫到 WithdrawByAdminEvent 后消费终态
	WithdrawStatusSubmitted WithdrawStatus = 2
	// WithdrawStatusDone 事件消费完成终态：Redis 实扣 + WITHDRAW 流水落库
	WithdrawStatusDone WithdrawStatus = 3
	// WithdrawStatusFailed 提交失败终态：交易 revert（签名/过期/链上余额不足等），
	// 触发 withdraw_failed 消息走自动解冻，不重试
	WithdrawStatusFailed WithdrawStatus = 4
)

func (s WithdrawStatus) String() string {
	switch s {
	case WithdrawStatusPending:
		return "PENDING"
	case WithdrawStatusSubmitting:
		return "SUBMITTING"
	case WithdrawStatusSubmitted:
		return "SUBMITTED"
	case WithdrawStatusDone:
		return "DONE"
	case WithdrawStatusFailed:
		return "FAILED"
	}
	return "UNKNOWN"
}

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
	// BalanceFlowTypeSettleSell 链上结算：卖方买入腿净额 pending → settled（总额不变的资金转移，
	// amount 记转移量，biz_no=tradeId:SELLER_SETTLE）
	BalanceFlowTypeSettleSell BalanceFlowType = "SETTLE_SELL"
	// BalanceFlowTypeSettleBuy 链上结算：买方买入腿净额 pending → settled（biz_no=tradeId:BUYER_SETTLE）
	BalanceFlowTypeSettleBuy BalanceFlowType = "SETTLE_BUY"
	// BalanceFlowTypeWithdrawFreeze 提现冻结（settled_available → settled_frozen，
	// available 减少，biz_no=withdrawId，amount 为负）
	BalanceFlowTypeWithdrawFreeze BalanceFlowType = "WITHDRAW_FREEZE"
	// BalanceFlowTypeWithdraw 提现实扣（WithdrawByAdminEvent 确认后 settled_frozen
	// 消耗，amount 为负，biz_no=withdrawId）
	BalanceFlowTypeWithdraw BalanceFlowType = "WITHDRAW"
	// BalanceFlowTypeWithdrawUnfreeze 提现失败解冻（settled_frozen → settled_available
	// 回补，biz_no=withdrawId，amount 为正）
	BalanceFlowTypeWithdrawUnfreeze BalanceFlowType = "WITHDRAW_UNFREEZE"
)
