package depth

import "sync"

// DepthLevel 聚合后的价格档位（展示用）
type DepthLevel struct {
	Price      string `json:"price"`
	Total      string `json:"total"`
	Cumulative string `json:"cumulative"`
	Orders     int    `json:"orders"`
}

// DepthSnapshot 展示用盘口快照，发布后不再修改，HTTP 只读最新一份
type DepthSnapshot struct {
	Market      string       `json:"market"`
	TimestampMs int64        `json:"timestamp_ms"`
	Sequence    int64        `json:"sequence"`
	TotalOrders int          `json:"total_orders"`
	BestBid     string       `json:"best_bid"`
	BestAsk     string       `json:"best_ask"`
	Spread      string       `json:"spread"`
	MidPrice    string       `json:"mid_price"`
	Bids        []DepthLevel `json:"bids"` // 最优价在前
	Asks        []DepthLevel `json:"asks"` // 最优价在前
	Trades      []TradeTick  `json:"trades"`
}

// TradeTick 展示用成交记录（自 mq.TradeMessage 提取展示字段）
type TradeTick struct {
	TradeID     int64  `json:"trade_id"`
	Price       string `json:"price"`
	Amount      string `json:"amount"`
	QuoteAmount string `json:"quote_amount"`
	TakerSide   string `json:"taker_side"`
	TakerOrder  string `json:"taker_order"`
	MakerOrder  string `json:"maker_order"`
	TimeMs      int64  `json:"time_ms"`
}

// DepthHub 内存深度快照中心。撮合协程在定时快照时发布，HTTP 只读；
// 发布的快照不可变，读写用 RWMutex 隔离
type DepthHub struct {
	mu        sync.RWMutex
	snapshots map[string]*DepthSnapshot
}

func NewDepthHub() *DepthHub {
	return &DepthHub{snapshots: make(map[string]*DepthSnapshot)}
}

func (h *DepthHub) Publish(snap *DepthSnapshot) {
	h.mu.Lock()
	h.snapshots[snap.Market] = snap
	h.mu.Unlock()
}

func (h *DepthHub) Get(market string) (*DepthSnapshot, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	snap, ok := h.snapshots[market]
	return snap, ok
}
