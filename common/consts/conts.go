package consts

type OrderSide int8

const (
	OrderSideBid OrderSide = 1 // 买入
	OrderSideAsk OrderSide = 2 // 卖出
)

func (s OrderSide) String() string {
	if s == OrderSideBid {
		return "BUY"
	}
	return "SELL"
}

// Opposite 返回相反方向
func (s OrderSide) Opposite() OrderSide {
	if s == OrderSideBid {
		return OrderSideAsk
	}
	return OrderSideBid
}

type OrderType int8

const (
	OrderTypeLimit  OrderType = 1 // 限价单
	OrderTypeMarket OrderType = 2 // 市价单
)

func (t OrderType) String() string {
	if t == OrderTypeLimit {
		return "LIMIT"
	}
	return "MARKET"
}
