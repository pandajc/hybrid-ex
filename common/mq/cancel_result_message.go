package mq

// CancelResultMessage 撮合取消结果消息：撮合引擎成功从订单簿删除订单后发到
// consts.TopicOrderCancelResult，trade-svr 消费后解冻冻结余量（FinalizeCancel）
// 并把 Redis/DB 订单状态置 CANCELED。取消失败（订单不存在/已成交）不发送本消息
type CancelResultMessage struct {
	// OrderId 被取消的订单号
	OrderId string `json:"order_id"`
	// Wallet 订单钱包（解冻需拼冻结记录/余额 key）
	Wallet string `json:"wallet"`
	// Market 交易对（订单所在撮合引擎）
	Market string `json:"market"`
}
