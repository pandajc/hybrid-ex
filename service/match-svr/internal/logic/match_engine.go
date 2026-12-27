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
	// recentTrades 最近成交环形缓冲（展示用），只在撮合协程读写
	recentTrades [tradeRingSize]mq.TradeMessage
	tradeCount   int
	tradeWrite   int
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
			// 订单额度单位：限价单与市价卖单为 base 数量；市价买单为 quote 预算
			// （下单冻结 price*amount 或 market 的 amount），filledBase 受双约束
			filledBase := decimal.Min(order.RemainAmount, oppositeOrder.RemainAmount)
			takerCost := filledBase // taker 侧扣减量
			if order.Type == consts.OrderTypeMarket && order.Side == consts.OrderSideBid {
				// 市价买单：base 成交量 ≤ maker 余量 且 quote 成交额 ≤ 剩余预算
				filledBase = decimal.Min(oppositeOrder.RemainAmount, order.RemainAmount.Div(bestPrice))
				takerCost = filledBase.Mul(bestPrice)
				// 除法残渣收口：Div 按 16 位小数截断，乘回 bestPrice 恒略小于预算
				// （0.2/50025×50025 = 0.1999999999999875，残渣 1.25e-14），残渣再除
				// 会被截成 0，订单永远差一点打不满 → 无限发 amount=0 成交，撮合
				// 卡死、快照/offset 冻结。残差低于最小记账单位（scale 1e8）时把
				// 成交额收紧到全部预算，让订单正常打满
				residue := order.RemainAmount.Sub(takerCost)
				if residue.Sign() > 0 && residue.LessThan(decimal.NewFromFloat(1e-8)) {
					takerCost = order.RemainAmount
				}
			}
			// 预算残渣连最小 base 单位都买不起（Div 截为 0）：按预算耗尽处理并
			// 结束撮合，绝不能对 filledBase=0 继续——否则无限发 amount=0 成交
			if filledBase.IsZero() {
				order.RemainAmount = decimal.Zero
				break
			}
			// 先发成交消息（账本未动），失败即中止，重投后确定性重撮合
			if err := m.emitTrade(ctx, order, oppositeOrder, bestPrice, filledBase, takerCost); err != nil {
				return err
			}
			// 对手剩余额度减掉（base）
			oppositeOrder.RemainAmount = oppositeOrder.RemainAmount.Sub(filledBase)
			priceLevelOrderList.SubTotalAmount(filledBase)
			// 自己订单额度减掉（市价买扣 quote 成交额，其余扣 base）
			order.RemainAmount = order.RemainAmount.Sub(takerCost)
			// 对手订单打满：移除，继续与同价位下一个订单撮合
			if oppositeOrder.IsFilled() {
				m.orderBook.RemoveOrder(oppositeOrder.OrderID)
				oppositeOrder = priceLevelOrderList.First()
			}
		}
	}

	if !order.IsFilled() && order.Type == consts.OrderTypeLimit {
		// 限价单没有完全成交，放到 orderbook 挂单；市价单剩余部分不能挂单
		// （价格无意义，会污染盘口），剩余额度由上游按实际成交清算
		m.orderBook.AddOrder(order)
	}
	return nil
}

// emitTrade 构造并发送一笔成交消息。订单对 (taker_order_id, maker_order_id) 是天然去重键：
// 每次成交必然打满一侧订单，同一对订单至多成交一次；撮合侧宕机重放会产生同订单对、
// 新 trade_id 的重复消息，由下游唯一键去重。
func (m *MatchEngine) emitTrade(ctx context.Context, taker, maker *Order, price, filledAmount, takerCost decimal.Decimal) error {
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
		TakerRemain:  taker.RemainAmount.Sub(takerCost),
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
	m.recordTrade(trade)
	logc.Infof(ctx, "trade emitted, tradeId: %v, market: %v, price: %v, amount: %v, taker: %v, maker: %v",
		tid, trade.Market, price.String(), filledAmount.String(), trade.TakerOrderID, trade.MakerOrderID)
	return nil
}

// recordTrade 成功发出 Kafka 后记入环形缓冲，供深度快照携带最近成交
func (m *MatchEngine) recordTrade(trade mq.TradeMessage) {
	m.recentTrades[m.tradeWrite] = trade
	m.tradeWrite = (m.tradeWrite + 1) % len(m.recentTrades)
	if m.tradeCount < len(m.recentTrades) {
		m.tradeCount++
	}
}

// RecentTrades 返回最近 n 笔成交，最新在前（只读，须在撮合协程调用）
func (m *MatchEngine) RecentTrades(n int) []TradeTick {
	if n > m.tradeCount {
		n = m.tradeCount
	}
	ticks := make([]TradeTick, 0, n)
	// 环形缓冲：从写入位置往前回退即最新 → 最旧
	for i := 1; i <= n; i++ {
		idx := (m.tradeWrite - i + len(m.recentTrades)) % len(m.recentTrades)
		t := m.recentTrades[idx]
		ticks = append(ticks, TradeTick{
			TradeID:     t.TradeID,
			Price:       t.Price.String(),
			Amount:      t.Amount.String(),
			QuoteAmount: t.QuoteAmount.String(),
			TakerSide:   t.TakerSide.String(),
			TakerOrder:  t.TakerOrderID,
			MakerOrder:  t.MakerOrderID,
			TimeMs:      t.TradeTime,
		})
	}
	return ticks
}

// canMatch 价格是否可成交：市价单不限价；限价买单要卖价更低，限价卖单要买价更高
func (m *MatchEngine) canMatch(order *Order, oppositePrice decimal.Decimal) bool {
	if order.Type == consts.OrderTypeMarket {
		return true
	}
	if order.Side == consts.OrderSideBid {
		// 买单，希望卖家越便宜越好
		return oppositePrice.Compare(order.Price) <= 0
	}
	return oppositePrice.Compare(order.Price) >= 0
}

// 待取消登记的保留时长与容量上限：
//   - TTL 5 分钟远大于任何正常的 Kafka 消费延迟：在途订单必然在 TTL 内到达并被
//     消费拦截；已成交/不存在订单的登记到期丢弃，防内存泄漏
//   - 命中判定不做 TTL 检查（登记存在即取消——取消请求在先，订单晚到晚取消仍然
//     是用户意图）；TTL 只用于清理「永远不会再来」的登记
//   - 容量触发清理：到达上限时先清过期，仍满则放弃本次登记（放弃保护回退为
//     no-op，资金安全不受影响——解冻只发生在撮合确认取消之后，用户重试取消闭环）
//
// CancelOrder 撤销订单：从订单簿删除并同步价格档位挂单量。
// 订单不在簿时登记待取消（pendingCancels）：取消消息可能先于在途订单消息被处理
// （跨 topic 无顺序保证），订单到达撮合时由 ConsumePendingCancel 拦截直接取消。
// 已完全成交的订单也会被登记（RemoveOrder false）：其取消请求不产生资金动作，
// trade-svr 侧 cancel 对 FILLED 单幂等返回真实状态（无状态残留），登记由
// TTL/容量上限自然清理（2026-12-25 复核确认，无需额外清理机制）。
// 返回 true 表示订单簿中实际删除（需发送取消结果）。
func (m *MatchEngine) CancelOrder(orderID string) bool {
	if m.orderBook.RemoveOrder(orderID) {
		return true
	}
	m.orderBook.AddPendingCancel(orderID)
	return false
}

// ConsumePendingCancel 订单到达撮合时检查是否已被请求取消（转发订单簿，
// 登记随快照持久化跨重启保持）：命中则订单不入簿直接取消
func (m *MatchEngine) ConsumePendingCancel(orderID string) bool {
	return m.orderBook.ConsumePendingCancel(orderID)
}
