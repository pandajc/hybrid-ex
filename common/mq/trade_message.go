package mq

import (
	"hybrid-ex/common/consts"

	"github.com/shopspring/decimal"
)

// TradeMessage 撮合成交消息（match-svr 撮合引擎产生 → Kafka match_trade →
// trade-svr 消费清算）。两个服务共用此结构，保证 JSON 序列化契约一致，
// 字段变更必须两边同步（同仓同源，勿在服务内另拷一份）。
type TradeMessage struct {
	// TradeID 成交 ID，撮合侧 sonyflake 生成，全局唯一
	TradeID int64 `json:"trade_id"`
	// Market 交易对，如 TOKENA-TOKENB
	Market string `json:"market"`
	// Price 成交价（quote/base）
	Price decimal.Decimal `json:"price"`
	// Amount 成交数量（base）
	Amount decimal.Decimal `json:"amount"`
	// QuoteAmount 成交额 = Price * Amount（quote）
	QuoteAmount decimal.Decimal `json:"quote_amount"`
	// TakerOrderID 主动撮合方订单号
	TakerOrderID string `json:"taker_order_id"`
	TakerWallet  string `json:"taker_wallet"`
	// TakerSide taker 方向：1 买 2 卖
	TakerSide consts.OrderSide `json:"taker_side"`
	// TakerRemain 本次成交后 taker 订单剩余数量
	TakerRemain decimal.Decimal `json:"taker_remain"`
	// MakerOrderID 挂单方订单号
	MakerOrderID string `json:"maker_order_id"`
	MakerWallet  string `json:"maker_wallet"`
	// MakerSide maker 方向：1 买 2 卖
	MakerSide consts.OrderSide `json:"maker_side"`
	// MakerRemain 本次成交后 maker 订单剩余数量
	MakerRemain decimal.Decimal `json:"maker_remain"`
	// TradeTime 撮合成交时间（毫秒）
	TradeTime int64 `json:"trade_time"`
}

// SellerOf 返回卖方（ask 侧）的钱包与订单号、方向
func (t *TradeMessage) SellerOf() (wallet, orderId string, side consts.OrderSide) {
	if t.TakerSide == consts.OrderSideAsk {
		return t.TakerWallet, t.TakerOrderID, t.TakerSide
	}
	return t.MakerWallet, t.MakerOrderID, t.MakerSide
}

// BuyerOf 返回买方（bid 侧）的钱包与订单号、方向
func (t *TradeMessage) BuyerOf() (wallet, orderId string, side consts.OrderSide) {
	if t.TakerSide == consts.OrderSideBid {
		return t.TakerWallet, t.TakerOrderID, t.TakerSide
	}
	return t.MakerWallet, t.MakerOrderID, t.MakerSide
}
