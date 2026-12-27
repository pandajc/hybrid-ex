package logic

import (
	"hybrid-ex/common/consts"
	"time"

	"github.com/liyue201/gostl/ds/list/bidlist"
	"github.com/liyue201/gostl/ds/rbtree"
	"github.com/shopspring/decimal"
)

type Order struct {
	OrderID      string           `json:"order_id"`      // 订单 ID
	Wallet       string           `json:"wallet"`        // 钱包地址
	Market       string           `json:"market"`        // 交易对 (如 TOKENA-TOKENB)
	Side         consts.OrderSide `json:"side"`          // 买/卖
	Type         consts.OrderType `json:"type"`          // 订单类型
	Price        decimal.Decimal  `json:"price"`         // 价格
	Amount       decimal.Decimal  `json:"amount"`        // 原始数量
	RemainAmount decimal.Decimal  `json:"remain_amount"` // 剩余数量
	Timestamp    int64            `json:"timestamp"`     // 纳秒
	Sequence     int64            `json:"sequence"`      // 消息序列号 (用于幂等性检查)
}

func (o *Order) Clone() *Order {
	return &Order{
		OrderID:      o.OrderID,
		Wallet:       o.Wallet,
		Market:       o.Market,
		Side:         o.Side,
		Type:         o.Type,
		Price:        o.Price,
		Amount:       o.Amount,
		RemainAmount: o.RemainAmount,
		Timestamp:    o.Timestamp,
		Sequence:     o.Sequence,
	}
}

func (o *Order) IsFilled() bool {
	return o.RemainAmount.Compare(decimal.Zero) <= 0
}

type OrderRbTree = rbtree.RbTree[decimal.Decimal, *PriceLevelOrderList]

type OrderBook struct {
	market string
	bids   *OrderRbTree // 买盘 (降序：高价优先)
	asks   *OrderRbTree // 卖盘 (升序：低价优先)

	orderNodeMap map[string]*bidlist.Node[*Order] // orderID -> 节点指针
	totalCount   uint64
	Sequence     int64 `json:"sequence"`

	// pendingCancels 待取消订单登记（orderId → 登记时刻，毫秒）：取消消息先于在途
	// 订单消息被处理的乱序窗口内，订单到达撮合时拦截直接取消。
	// 已成交/不存在的订单永远不会被消费，靠 TTL 过期清理防泄漏（见 pendingCancelTTL）。
	// 持久化进订单簿快照，重启恢复；订单簿单线程操作，无需加锁
	pendingCancels map[string]int64
}

// 待取消登记的保留时长与容量上限：
//   - TTL 5 分钟远大于任何正常的 Kafka 消费延迟：在途订单必然在 TTL 内到达并被
//     消费拦截；已成交/不存在订单的登记到期丢弃，防内存泄漏
//   - 命中判定不做 TTL 检查（登记存在即取消——取消请求在先，订单晚到晚取消仍然
//     是用户意图）；TTL 只用于清理「永远不会再来」的登记
//   - 容量触发清理：到达上限时先清过期，仍满则放弃本次登记（放弃保护回退为
//     no-op，资金安全不受影响——解冻只发生在撮合确认取消之后，用户重试取消闭环）
const (
	pendingCancelTTL = 5 * time.Minute
	pendingCancelMax = 10000
)

func NewOrderBook(market string) *OrderBook {
	return &OrderBook{
		market:         market,
		bids:           newOrderTree(true),
		asks:           newOrderTree(false),
		orderNodeMap:   make(map[string]*bidlist.Node[*Order]),
		pendingCancels: make(map[string]int64),
	}
}

// PriceLevelOrderList 价格档位的订单列表
type PriceLevelOrderList struct {
	list        *bidlist.List[*Order]
	totalAmount decimal.Decimal
}

func newOrderListType() *PriceLevelOrderList {
	return &PriceLevelOrderList{
		list:        bidlist.New[*Order](),
		totalAmount: decimal.Zero,
	}
}

// AddOrder 添加订单到列表，自动更新总数量。
// totalAmount 的不变量是 Σ RemainAmount（该价位当前真实可成交量）：
// 新挂单 Remain==Amount 两种写法等价；快照恢复的订单 Remain<Amount，
// 必须按 Remain 累加，否则档位总量虚增成原始挂单量（深度图失真）
func (olt *PriceLevelOrderList) AddOrder(order *Order) *bidlist.Node[*Order] {
	var node *bidlist.Node[*Order]
	if olt.list.Size() == 0 {
		olt.list.PushFront(order)
		node = olt.list.FrontNode()
	} else {
		node = olt.list.InsertAfter(order, olt.list.BackNode())
	}
	olt.totalAmount = olt.totalAmount.Add(order.RemainAmount)
	return node
}

// RemoveOrder 从列表中移除订单，自动更新总数量。
// 该订单此前每次成交已由 SubTotalAmount 扣过额度，剩余贡献就是 RemainAmount：
// 撤单（部分成交后）按 Remain 扣刚好平衡；完全成交移除时 Remain=0 不再重复扣
// （按 Amount 扣会多减 Σfills，档位总量漂移成负数）
func (olt *PriceLevelOrderList) RemoveOrder(node *bidlist.Node[*Order]) *Order {
	if node == nil {
		return nil
	}
	order := olt.list.Remove(node)
	if order != nil {
		olt.totalAmount = olt.totalAmount.Sub(order.RemainAmount)
	}
	return order
}

// Size 返回订单数量
func (olt *PriceLevelOrderList) Size() int {
	return olt.list.Size()
}

func (olt *PriceLevelOrderList) First() *Order {
	if olt.list.Size() == 0 {
		return nil
	}
	return olt.list.Front()
}

// TotalAmount 返回该价格档位的总数量
func (olt *PriceLevelOrderList) TotalAmount() decimal.Decimal {
	return olt.totalAmount
}

func (olt *PriceLevelOrderList) SubTotalAmount(amount decimal.Decimal) {
	olt.totalAmount = olt.totalAmount.Sub(amount)
}

func newOrderTree(reverse bool) *OrderRbTree {
	cmp := func(a, b decimal.Decimal) int { return a.Compare(b) }
	if reverse {
		cmp = func(a, b decimal.Decimal) int { return -a.Compare(b) }
	}
	return rbtree.New[decimal.Decimal, *PriceLevelOrderList](cmp)
}

func (ob *OrderBook) AddOrder(order *Order) bool {
	_, ok := ob.orderNodeMap[order.OrderID]
	if ok {
		return false
	}

	rbTree := ob.getTreeBySide(order.Side)

	priceLevel, _ := rbTree.Find(order.Price)
	if priceLevel == nil {
		priceLevel = newOrderListType()
		rbTree.Insert(order.Price, priceLevel)
	}

	// 使用封装方法添加订单
	orderNode := priceLevel.AddOrder(order)

	ob.orderNodeMap[order.OrderID] = orderNode
	ob.totalCount++
	return true
}

func (ob *OrderBook) GetOrder(orderID string) *Order {
	node := ob.orderNodeMap[orderID]
	if node == nil {
		return nil
	}
	return node.Value
}

func (ob *OrderBook) getTreeBySide(side consts.OrderSide) *OrderRbTree {
	if side == consts.OrderSideBid {
		return ob.bids
	}
	return ob.asks
}

func (ob *OrderBook) RemoveOrder(orderID string) bool {
	node, ok := ob.orderNodeMap[orderID]
	if !ok {
		return false
	}

	order := node.Value
	rbTree := ob.getTreeBySide(order.Side)
	priceLevelNode := rbTree.FindNode(order.Price)
	if priceLevelNode != nil {
		if priceLevel := priceLevelNode.Value(); priceLevel != nil {
			priceLevel.RemoveOrder(node)
			// 如果链表为空，删除这个价格档位
			if priceLevel.Size() == 0 {
				rbTree.Delete(priceLevelNode)
			}
		}
	}
	delete(ob.orderNodeMap, orderID)
	ob.totalCount--
	return true
}

func (ob *OrderBook) GetBestPriceLevelOrderList(rbTree *OrderRbTree) (decimal.Decimal, *PriceLevelOrderList) {
	if rbTree == nil {
		return decimal.Zero, nil
	}
	node := rbTree.First()
	if node == nil {
		return decimal.Zero, nil
	}
	return node.Key(), node.Value()
}

// BestBids 获取最优买价
func (ob *OrderBook) BestBids() (decimal.Decimal, *PriceLevelOrderList) {
	return ob.GetBestPriceLevelOrderList(ob.bids)
}

// BestAsks 获取最优卖价
func (ob *OrderBook) BestAsks() (decimal.Decimal, *PriceLevelOrderList) {
	return ob.GetBestPriceLevelOrderList(ob.asks)
}

// RemoveOrderIfFilled 如果订单已完全成交则移除
func (ob *OrderBook) RemoveOrderIfFilled(order *Order) bool {
	if order.IsFilled() {
		ob.RemoveOrder(order.OrderID)
		return true
	}
	return false
}

// Spread 买卖价差
func (ob *OrderBook) Spread() decimal.Decimal {
	bestBid, _ := ob.BestBids()
	bestAsk, _ := ob.BestAsks()
	if bestBid.IsZero() || bestAsk.IsZero() {
		return decimal.Zero
	}
	return bestAsk.Sub(bestBid)
}

func (ob *OrderBook) rbTree2Slice(rbTree *OrderRbTree) []PriceLevelOrderListSnapshot {
	var snapshots []PriceLevelOrderListSnapshot
	rbTree.Traversal(func(price decimal.Decimal, value *PriceLevelOrderList) bool {
		if value == nil {
			return false
		}
		var orders []*Order
		value.list.Traversal(func(o *Order) bool {
			if o == nil {
				return false
			}
			newOrder := o.Clone()
			orders = append(orders, newOrder)
			return true
		})
		pl := PriceLevelOrderListSnapshot{
			Price:  price,
			Orders: orders,
		}
		snapshots = append(snapshots, pl)
		return true
	})
	return snapshots
}

type OrderBookSnapshot struct {
	Market         string                        `json:"market"`
	Timestamp      int64                         `json:"timestamp"`
	Offsets        []OffsetSnapshot              `json:"offsets"`
	Bids           []PriceLevelOrderListSnapshot `json:"bids"`
	Asks           []PriceLevelOrderListSnapshot `json:"asks"`
	Sequence       int64                         `json:"sequence"`
	Checksum       string                        `json:"checksum"`
	PendingCancels []PendingCancelSnapshot       `json:"pending_cancels"`
}

// PendingCancelSnapshot 待取消登记快照（登记时刻随快照保留，恢复后 TTL 从原时刻续算）
type PendingCancelSnapshot struct {
	OrderId string `json:"order_id"`
	At      int64  `json:"at"`
}

type OffsetSnapshot struct {
	Topic   string            `json:"topic"`
	Offsets []PartitionOffset `json:"offsets"`
}

type PartitionOffset struct {
	Partition int    `json:"partition"`
	Offset    string `json:"offset"`
}

type PriceLevelOrderListSnapshot struct {
	Price  decimal.Decimal `json:"price"`
	Orders []*Order        `json:"orders"`
}

func (ob *OrderBook) CreateOrderBookSnapshot(offsets map[string]map[int]string) *OrderBookSnapshot {
	ss := &OrderBookSnapshot{
		Market:    ob.market,
		Timestamp: time.Now().UnixNano(),
		Bids:      ob.rbTree2Slice(ob.bids),
		Asks:      ob.rbTree2Slice(ob.asks),
		Sequence:  ob.Sequence,
	}
	ss.Offsets = ss.setOffsetSnapshot(offsets)
	ss.PendingCancels = ob.pendingCancels2Slice()
	return ss
}

func (ob *OrderBookSnapshot) setOffsetSnapshot(m map[string]map[int]string) []OffsetSnapshot {
	var offsetSnaps []OffsetSnapshot
	for topic, offsets := range m {
		offsetSnap := OffsetSnapshot{
			Topic:   topic,
			Offsets: make([]PartitionOffset, 0, len(offsets)),
		}
		for partition, offset := range offsets {
			offsetSnap.Offsets = append(offsetSnap.Offsets, PartitionOffset{
				Partition: partition,
				Offset:    offset,
			})
		}
		offsetSnaps = append(offsetSnaps, offsetSnap)
	}
	return offsetSnaps
}

func (ob *OrderBookSnapshot) GetOffsetSnapshotMap() map[string]map[int]string {
	m := make(map[string]map[int]string)
	for _, pos := range ob.Offsets {
		poMap := make(map[int]string)
		for _, po := range pos.Offsets {
			poMap[po.Partition] = po.Offset
		}
		m[pos.Topic] = poMap
	}
	return m
}

func (os *OrderBookSnapshot) ToOrderBook() *OrderBook {
	orderBook := NewOrderBook(os.Market)

	for _, level := range os.Bids {
		for _, o := range level.Orders {
			newOrder := o.Clone()
			orderBook.AddOrder(newOrder)
		}
	}
	for _, level := range os.Asks {
		for _, o := range level.Orders {
			newOrder := o.Clone()
			orderBook.AddOrder(newOrder)
		}
	}

	orderBook.market = os.Market
	orderBook.Sequence = os.Sequence
	// 恢复待取消登记：重启后到达的订单仍会被取消请求拦截（乱序闭环跨重启保持）
	for _, pc := range os.PendingCancels {
		orderBook.pendingCancels[pc.OrderId] = pc.At
	}

	return orderBook
}

// pendingCancels2Slice 待取消登记转快照切片
func (ob *OrderBook) pendingCancels2Slice() []PendingCancelSnapshot {
	list := make([]PendingCancelSnapshot, 0, len(ob.pendingCancels))
	for id, at := range ob.pendingCancels {
		list = append(list, PendingCancelSnapshot{OrderId: id, At: at})
	}
	return list
}

// AddPendingCancel 登记待取消订单；容量到上限时先清理过期登记，仍满则放弃本次登记
// （极端洪峰下的回退：不登记 = 该订单到达时正常撮合，资金安全无损）
func (ob *OrderBook) AddPendingCancel(orderID string) {
	ob.pendingCancels[orderID] = time.Now().UnixMilli()
	if len(ob.pendingCancels) < pendingCancelMax {
		return
	}
	ob.cleanExpiredPendingCancels()
	if len(ob.pendingCancels) >= pendingCancelMax {
		delete(ob.pendingCancels, orderID) // 仍满：放弃本次登记
	}
}

// cleanExpiredPendingCancels 清理超过 TTL 的登记（「永远不会再来」的订单：
// 已完全成交 / 不存在的订单 ID）
func (ob *OrderBook) cleanExpiredPendingCancels() {
	now := time.Now().UnixMilli()
	for id, at := range ob.pendingCancels {
		if now-at > pendingCancelTTL.Milliseconds() {
			delete(ob.pendingCancels, id)
		}
	}
}

// ConsumePendingCancel 订单到达撮合时检查是否已被请求取消：命中则订单不入簿直接
// 取消（返回 true，调用方发送取消结果消息）。命中不做 TTL 检查——取消请求在先，
// 订单无论多久后到达都应取消；TTL 只用于 AddPendingCancel 的泄漏清理。
// 登记随订单簿快照持久化，跨重启保持拦截
func (ob *OrderBook) ConsumePendingCancel(orderID string) bool {
	if _, ok := ob.pendingCancels[orderID]; !ok {
		return false
	}
	delete(ob.pendingCancels, orderID)
	return true
}
