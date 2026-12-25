package consts

const (
	TopicOrderCancel = "cancel_order"
	TopicOrderLimit  = "limit_order"
	TopicOrderMarket = "market_order"
	// TopicBalanceFlow 链上充值流水主题：chain-svr 扫描 Vault 充值事件产生，
	// trade-svr 消费后写余额流水表 + Redis 入账
	TopicBalanceFlow = "balance_flow"
	// TopicForceWithdraw 强制提现申请主题：chain-svr 扫描 ApplyForceWithdrawEvent
	// 产生，trade-svr 消费后冻结用户并撤销其全部未终态订单
	TopicForceWithdraw = "force_withdraw"
	// TopicOrderCancelResult 撮合取消结果主题：撮合引擎成功删除订单后发，
	// trade-svr 消费后解冻冻结余量并更新 Redis/DB 订单状态
	TopicOrderCancelResult = "order_cancel_result"
	// TopicSettleDone 链上批量结算完成主题：chain-svr 扫描 Settle contract 的
	// BatchSettleEvent 产生，trade-svr 消费后执行链下终态处理（结算余额/成交状态/
	// 订单状态/流水）
	TopicSettleDone = "settle_done"
	// TopicWithdrawDone 常规提现链上确认主题：chain-svr 扫描 Vault contract 的
	// WithdrawByAdminEvent（事件带 withdrawId）产生，trade-svr 消费后 Redis 实扣 +
	// WITHDRAW 流水 + 提现单置 DONE 终态
	TopicWithdrawDone = "withdraw_done"
	// TopicWithdrawFailed 常规提现提交失败主题：chain-svr 提交器标记提现单 FAILED
	// （交易 revert）后产生，trade-svr 消费后自动解冻 + WITHDRAW_UNFREEZE 流水
	TopicWithdrawFailed = "withdraw_failed"
)

var MatchOrderTopics = []string{TopicOrderCancel, TopicOrderLimit, TopicOrderMarket}
