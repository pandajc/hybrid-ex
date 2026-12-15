package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"hybrid-ex/common/mq"
	"hybrid-ex/service/match-svr/internal/config"
	"hybrid-ex/service/match-svr/internal/svc"

	"github.com/shopspring/decimal"
	"github.com/sony/sonyflake/v2"
	"github.com/zeromicro/go-zero/core/logc"
	"hybrid-ex/common/consts"
)

type MatchEngine struct {
	svcCtx     *svc.ServiceContext
	marketConf *config.MarketConfig
	orderBook  *OrderBook
	// tradeProducer 成交消息 Kafka 生产者：发送失败 Match 返回错误，订单消息不 commit，
	// 重投后确定性重撮合，下游按订单对唯一键去重
	tradeProducer mq.IProducer
	// idGen 成交 ID 生成器（sonyflake），成交 ID 全局唯一
	idGen *sonyflake.Sonyflake
}

func NewMatchEngine(svcCtx *svc.ServiceContext, marketConf *config.MarketConfig,
	orderBookSnapshot *OrderBookSnapshot, tradeProducer mq.IProducer,
	idGen *sonyflake.Sonyflake) *MatchEngine {
	var orderBook *OrderBook
	if orderBookSnapshot == nil {
		orderBook = NewOrderBook(marketConf.Market)
	} else {
		orderBook = orderBookSnapshot.ToOrderBook()
	}
	return &MatchEngine{
		svcCtx:        svcCtx,
		marketConf:    marketConf,
		orderBook:     orderBook,
		tradeProducer: tradeProducer,
		idGen:         idGen,
	}
}

// Match 撮合一笔订单。成交采用「先发消息后改账本」：每笔成交先发 Kafka（失败直接返回错误，
// 账本未动），发送成功才扣减账本。市价单 price 为 0，成交价取对手挂单价格。
func (m *MatchEngine) Match(ctx context.Context, order *Order) error {
	oppositeRbTree := m.orderBook.getTreeBySide(order.Side.Opposite())

	for !order.IsFilled() {
		bestPrice, priceLevelOrderList := m.orderBook.GetBestPriceLevelOrderList(oppositeRbTree)
		// 对手盘口为空
		if priceLevelOrderList == nil {
			break
		}
		// 最优价格不满足（limit 单的价格约束）
		if !m.canMatch(order, bestPrice) {
			break
		}
		oppositeOrder := priceLevelOrderList.First()
		for !order.IsFilled() && oppositeOrder != nil {
			filledAmount := decimal.Min(order.RemainAmount, oppositeOrder.RemainAmount)
			// 先发成交消息（账本未动），失败即中止，重投后确定性重撮合
			if err := m.emitTrade(ctx, order, oppositeOrder, bestPrice, filledAmount); err != nil {
				return err
			}
			// 对手剩余额度减掉
			oppositeOrder.RemainAmount = oppositeOrder.RemainAmount.Sub(filledAmount)
			priceLevelOrderList.SubTotalAmount(filledAmount)
			// 自己订单额度减掉
			order.RemainAmount = order.RemainAmount.Sub(filledAmount)
			// 对手订单打满：移除，继续与同价位下一个订单撮合
			if oppositeOrder.IsFilled() {
				m.orderBook.RemoveOrder(oppositeOrder.OrderID)
				oppositeOrder = priceLevelOrderList.First()
			}
		}
	}

	if !order.IsFilled() {
		// 没有完全成交，放到 orderbook 挂单
		m.orderBook.AddOrder(order)
	}
	return nil
}

// emitTrade 构造并发送一笔成交消息。订单对 (taker_order_id, maker_order_id) 是天然去重键：
// 每次成交必然打满一侧订单，同一对订单至多成交一次；撮合侧宕机重放会产生同订单对、
// 新 trade_id 的重复消息，由下游唯一键去重。
func (m *MatchEngine) emitTrade(ctx context.Context, taker, maker *Order, price, filledAmount decimal.Decimal) error {
	tid, err := m.idGen.NextID()
	if err != nil {
		return fmt.Errorf("gen trade id: %w", err)
	}
	trade := mq.TradeMessage{
		TradeID:      tid,
		Market:       m.marketConf.Market,
		Price:        price,
		Amount:       filledAmount,
		QuoteAmount:  price.Mul(filledAmount),
		TakerOrderID: taker.OrderID,
		TakerWallet:  taker.Wallet,
		TakerSide:    taker.Side,
		TakerRemain:  taker.RemainAmount.Sub(filledAmount),
		MakerOrderID: maker.OrderID,
		MakerWallet:  maker.Wallet,
		MakerSide:    maker.Side,
		MakerRemain:  maker.RemainAmount.Sub(filledAmount),
		TradeTime:    time.Now().UnixMilli(),
	}
	value, err := json.Marshal(&trade)
	if err != nil {
		return fmt.Errorf("marshal trade %d: %w", tid, err)
	}
	if err := m.tradeProducer.SendMessage(ctx, m.marketConf.Market, value); err != nil {
		return fmt.Errorf("send trade %d: %w", tid, err)
	}
	logc.Infof(ctx, "trade emitted, tradeId: %v, market: %v, price: %v, amount: %v, taker: %v, maker: %v",
		tid, trade.Market, price.String(), filledAmount.String(), trade.TakerOrderID, trade.MakerOrderID)
	return nil
}

// canMatch 价格是否可成交：买单要卖价更低，卖单要买价更高
func (m *MatchEngine) canMatch(order *Order, oppositePrice decimal.Decimal) bool {
	if order.Side == consts.OrderSideBid {
		// 买单，希望卖家越便宜越好
		return oppositePrice.Compare(order.Price) <= 0
	}
	return oppositePrice.Compare(order.Price) >= 0
}

// CancelOrder 撤销订单：幂等，重复取消无害（todo 订单取消的下游通知）
func (m *MatchEngine) CancelOrder(orderID string) {
	res := m.orderBook.RemoveOrder(orderID)
	if !res {
		// 幂等操作
	}
}
