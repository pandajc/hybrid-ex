package logic

import (
	"hybrid-ex/service/match-svr/internal/depth"
	"time"

	"github.com/shopspring/decimal"
)

const (
	// depthMaxLevels 每侧最多聚合的价格档位数，防止极端挂单量撑爆快照
	depthMaxLevels = 200
	// depthMaxTrades 深度快照携带的最近成交条数
	depthMaxTrades = 50
	// tradeRingSize 成交环形缓冲容量
	tradeRingSize = 100
)

// TradeTick 别名：logic 内部使用不带包前缀
// (详见 internal/depth 包)
type TradeTick = depth.TradeTick

// buildDepthSnapshot 在撮合协程内把 OrderBook 聚合成展示快照。
// 买盘树用反向比较器（高价在前）、卖盘升序（低价在前），Traversal 天然按
// 「最优价在前」输出，累计量按同一顺序累加即可直接画图。
func buildDepthSnapshot(ob *OrderBook, trades []depth.TradeTick) *depth.DepthSnapshot {
	snap := &depth.DepthSnapshot{
		Market:      ob.market,
		TimestampMs: time.Now().UnixMilli(),
		Sequence:    ob.Sequence,
		TotalOrders: int(ob.totalCount),
		Bids:        buildDepthLevels(ob.bids),
		Asks:        buildDepthLevels(ob.asks),
		Trades:      trades,
	}
	bid, ask, spread, mid := bestAndSpread(ob)
	snap.BestBid, snap.BestAsk, snap.Spread, snap.MidPrice = bid.String(), ask.String(), spread.String(), mid.String()
	if snap.Trades == nil {
		snap.Trades = []depth.TradeTick{}
	}
	return snap
}

// bestAndSpread 计算最优价与价差。单边盘口时参考价取存在的一侧
func bestAndSpread(ob *OrderBook) (bid, ask, spread, mid decimal.Decimal) {
	bid, bidList := ob.BestBids()
	ask, _ = ob.BestAsks()
	if bidList == nil {
		bid = decimal.Zero
	}
	if bid.IsPositive() && ask.IsPositive() {
		spread = ask.Sub(bid)
		mid = bid.Add(ask).Div(decimal.NewFromInt(2))
	} else if bid.IsPositive() {
		mid = bid
	} else {
		mid = ask
	}
	return
}

// buildDepthLevels 聚合档位并累加累计量。Traversal 返回 false 中止遍历，
// 用于档位数截断
func buildDepthLevels(tree *OrderRbTree) []depth.DepthLevel {
	levels := make([]depth.DepthLevel, 0, 16)
	cumulative := decimal.Zero
	tree.Traversal(func(price decimal.Decimal, value *PriceLevelOrderList) bool {
		if value == nil {
			return false
		}
		cumulative = cumulative.Add(value.TotalAmount())
		levels = append(levels, depth.DepthLevel{
			Price:      price.String(),
			Total:      value.TotalAmount().String(),
			Cumulative: cumulative.String(),
			Orders:     value.Size(),
		})
		return len(levels) < depthMaxLevels
	})
	return levels
}
