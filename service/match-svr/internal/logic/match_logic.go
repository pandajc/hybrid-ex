package logic

import (
	"hybrid-ex/common/consts"
	"hybrid-ex/service/match-svr/internal/svc"

	"github.com/shopspring/decimal"
)

type MatchLogic struct {
	svcCtx    *svc.ServiceContext
	orderBook *OrderBook
}

func NewMatchLogic(svcCtx *svc.ServiceContext, orderBook *OrderBook) *MatchLogic {

	return &MatchLogic{
		svcCtx:    svcCtx,
		orderBook: orderBook,
	}
}

func (m *MatchLogic) match(order *Order) {
	oppositeRbTree := m.orderBook.getTreeBySide(order.Side.Opposite())

	for !order.IsFilled() {
		bestPrice, priceLevelOrderList := m.orderBook.GetBestPriceLevelOrderList(oppositeRbTree)
		// 对手啥都没有
		if priceLevelOrderList == nil {
			break
		}
		// 最优价格都不满足
		if !m.canMatch(order, bestPrice) {
			break
		}
		oppositeOrder := priceLevelOrderList.First()
		for !order.IsFilled() && oppositeOrder != nil {
			filledAmount := decimal.Min(order.RemainAmount, oppositeOrder.RemainAmount)

			// todo 成交记录

			// 对手剩余额度减掉
			oppositeOrder.RemainAmount = oppositeOrder.RemainAmount.Sub(filledAmount)
			priceLevelOrderList.SubTotalAmount(filledAmount)
			// 自己订单额度减掉
			order.RemainAmount = order.RemainAmount.Sub(filledAmount)

			// todo 更新最新价格

			// 对手是否成交没了
			if oppositeOrder.IsFilled() {
				// 移除对手订单，移动到下一个订单
				m.orderBook.RemoveOrder(oppositeOrder.OrderID)
				oppositeOrder = priceLevelOrderList.First()
				// todo 成交记录
			} else {
				// todo 成交结果
			}

		}
	}

	if !order.IsFilled() {
		// 没有完全成交，放到orderbook
		if m.orderBook.AddOrder(order) {
			// 操作
		}
	}
}

func (m *MatchLogic) canMatch(order *Order, oppositePrice decimal.Decimal) bool {
	if order.Side == consts.OrderSideBid {
		// 买单，希望卖家越便宜越好
		return oppositePrice.Compare(order.Price) <= 0
	} else {
		return oppositePrice.Compare(order.Price) >= 0
	}
}

func (m *MatchLogic) cancelOrder(orderID string) {
	res := m.orderBook.RemoveOrder(orderID)
	if !res {
		// 幂等操作
	}
	// todo 订单取消
}
