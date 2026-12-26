package dao

import (
	"context"
	"strings"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao/model"
	"hybrid-ex/common/dao/query"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Trade 成交表记录（trade_tab），字段说明见 service/trade-svr/sql/trade.sql
type Trade = model.TradeTab

// TradeOp 清算操作类型，对应 trade_clear_tab.op（每操作一行）。
// 三个操作相互独立，消费时并发执行；操作明细状态在 trade_clear_tab，
// 成交级推进状态在 trade_tab.clear_status。
type TradeOp int8

const (
	// ClearOpSeller 卖方清算：卖出 token 扣冻结，买入 token 净额入 pending_available
	ClearOpSeller TradeOp = iota + 1
	// ClearOpBuyer 买方清算：quote 扣冻结，base 净额入 pending_available
	ClearOpBuyer
	// ClearOpFee 手续费入账（base 费 + quote 费两腿，Redis 幂等键各自防重）
	ClearOpFee
)

func (o TradeOp) String() string {
	switch o {
	case ClearOpSeller:
		return "seller_clear"
	case ClearOpBuyer:
		return "buyer_clear"
	case ClearOpFee:
		return "fee"
	}
	return "unknown"
}

// TradeDAO trade_tab 表访问接口
type TradeDAO interface {
	// Insert 幂等插入成交：主键 trade_id 或唯一键 (taker_order_id, maker_order_id)
	// 冲突时忽略，调用方回查已有行续作清算
	Insert(ctx context.Context, data *Trade) error
	// FindByTakerMaker 按订单对查询成交（去重命中后取已有行续作）
	FindByTakerMaker(ctx context.Context, takerOrderId, makerOrderId string) (*Trade, error)
	// FindByTradeID 按成交 ID 查询（seed 等按 taker 维度断言的场景配合 raw 查询取 ID 用）
	FindByTradeID(ctx context.Context, tradeId int64) (*Trade, error)
	// FindFirstByTaker 按 taker 订单查询最早一笔成交（市价单吃多档产生多笔成交，
	// maker 不确定时按 taker 维度断言）
	FindFirstByTaker(ctx context.Context, takerOrderId string) (*Trade, error)
	// MarkCleared 成交清算总状态置为清算完成（条件更新，幂等）
	MarkCleared(ctx context.Context, tradeId int64) error
	// MarkClearFailed 成交清算总状态置为「清算失败待人工」（仅从清算中流转），
	// 记录失败原因；补偿扫描只扫清算中，置失败后不再扫到
	MarkClearFailed(ctx context.Context, tradeId int64, cause error) error
	// MarkSettled 成交链上结算状态置为已结算并回填归属批次（幂等：仅 settle_status=0
	// 时更新，settle_done 消费侧在链上结算事件确认后调用）
	MarkSettled(ctx context.Context, tradeId int64, batchId string) error
	// UpdateFees 固化清算计算的双边费用到成交行（清算时点定价，上链按固化值划转
	// feeWallet；无条件覆盖更新，重做清算写入相同值，幂等）
	UpdateFees(ctx context.Context, tradeId int64, makerFee, takerFee decimal.Decimal) error
	// FindUnclearTrades 查询清算中的行（clear_status=清算中 且 updated_at 早于 staleBefore），
	// 按更新时间升序，供补偿扫描捞出续作；limit 限制批量大小
	FindUnclearTrades(ctx context.Context, staleBefore time.Time, limit int) ([]*Trade, error)
	// MarkSettleFailed 成交置「结算失败待人工」：仅 settle_status=0 时流转（幂等），
	// 回填 revert 原因到 last_error；结算扫描不再扫到，人工修复后将状态重置为 0
	// 由扫描续作
	MarkSettleFailed(ctx context.Context, tradeId int64, cause error) error
	// FindClearedTrades 查询清算完成且未上链结算（clear_status=清算完成 且
	// settle_status=未结算）的成交，按 trade_id 升序，limit 限制单批数量；
	// 供 chain-svr 提取待上链结算数据（走 idx_trade_tab_settle_pending 部分索引）
	FindClearedTrades(ctx context.Context, limit int) ([]*Trade, error)
	// FindRecentTrades 按市场查询最近成交（trade_time 降序），供 api-svr 展示成交流水；
	// market 为空则不过滤
	FindRecentTrades(ctx context.Context, market string, limit int) ([]*Trade, error)
	// FindRecentSettledTrades 查询最近链上已结算的成交（settle_status=已结算，
	// 按 updated_at 降序，走 idx_trade_tab_settled_recent 部分索引），
	// 供 GetRecentSettlements 展示；market 为空则不过滤
	FindRecentSettledTrades(ctx context.Context, market string, limit int) ([]*Trade, error)
	// FindRecentByWallet 查询钱包相关的最近成交（taker 或 maker 维度，trade_time
	// 降序），供 dashboard「我的成交」展示；market 为空则不过滤
	FindRecentByWallet(ctx context.Context, wallet, market string, limit int) ([]*Trade, error)
}

type tradeDAO struct {
	q *query.Query
}

var _ TradeDAO = (*tradeDAO)(nil)

// NewTradeDAO 基于已建立的 gorm 连接构造 trade_tab 表 DAO
func NewTradeDAO(db *gorm.DB) TradeDAO {
	return &tradeDAO{q: query.Use(db)}
}

func (d *tradeDAO) Insert(ctx context.Context, data *Trade) error {
	// on conflict do nothing：主键或订单对唯一键任一冲突都忽略（幂等去重）
	return d.q.TradeTab.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(data)
}

func (d *tradeDAO) FindByTakerMaker(ctx context.Context, takerOrderId, makerOrderId string) (*Trade, error) {
	return d.q.TradeTab.WithContext(ctx).
		Where(
			d.q.TradeTab.TakerOrderID.Eq(takerOrderId),
			d.q.TradeTab.MakerOrderID.Eq(makerOrderId),
		).
		First()
}

// FindFirstByTaker 按 taker 订单查询最早一笔成交
func (d *tradeDAO) FindFirstByTaker(ctx context.Context, takerOrderId string) (*Trade, error) {
	return d.q.TradeTab.WithContext(ctx).
		Where(d.q.TradeTab.TakerOrderID.Eq(takerOrderId)).
		Order(d.q.TradeTab.CreatedAt).
		First()
}

func (d *tradeDAO) FindByTradeID(ctx context.Context, tradeId int64) (*Trade, error) {
	return d.q.TradeTab.WithContext(ctx).
		Where(d.q.TradeTab.TradeID.Eq(tradeId)).
		First()
}

func (d *tradeDAO) MarkCleared(ctx context.Context, tradeId int64) error {
	// updated_at 由 gorm 按字段名约定自动填充，勿显式赋值（会重复分配同列）
	_, err := d.q.TradeTab.WithContext(ctx).
		Where(
			d.q.TradeTab.TradeID.Eq(tradeId),
			d.q.TradeTab.ClearStatus.Eq(int16(consts.TradeClearStatusClearing)),
		).
		UpdateSimple(d.q.TradeTab.ClearStatus.Value(int16(consts.TradeClearStatusCleared)))
	return err
}

// MarkClearFailed 成交置「清算失败待人工」：仅从清算中流转（幂等），
// 记录失败原因；补偿扫描只扫清算中，置失败后不再扫到
func (d *tradeDAO) MarkClearFailed(ctx context.Context, tradeId int64, cause error) error {
	// updated_at 由 gorm 按字段名约定自动填充，勿显式赋值
	_, err := d.q.TradeTab.WithContext(ctx).
		Where(
			d.q.TradeTab.TradeID.Eq(tradeId),
			d.q.TradeTab.ClearStatus.Eq(int16(consts.TradeClearStatusClearing)),
		).
		UpdateSimple(
			d.q.TradeTab.ClearStatus.Value(int16(consts.TradeClearStatusFailed)),
			d.q.TradeTab.LastError.Value(cause.Error()),
		)
	return err
}

// MarkSettled 成交链上结算状态置为已结算并回填归属批次（幂等：仅 settle_status=0 时更新）
func (d *tradeDAO) MarkSettled(ctx context.Context, tradeId int64, batchId string) error {
	// updated_at 由 gorm 按字段名约定自动填充，勿显式赋值
	_, err := d.q.TradeTab.WithContext(ctx).
		Where(
			d.q.TradeTab.TradeID.Eq(tradeId),
			d.q.TradeTab.SettleStatus.Eq(int16(0)),
		).
		UpdateSimple(
			d.q.TradeTab.SettleStatus.Value(int16(1)),
			d.q.TradeTab.BatchID.Value(batchId),
		)
	return err
}

func (d *tradeDAO) FindUnclearTrades(ctx context.Context, staleBefore time.Time, limit int) ([]*Trade, error) {
	t := d.q.TradeTab
	// 部分索引 idx_trade_tab_unclear：(updated_at) WHERE clear_status = 1（清算中）
	return t.WithContext(ctx).
		Where(
			t.ClearStatus.Eq(int16(consts.TradeClearStatusClearing)),
			t.UpdatedAt.Lt(staleBefore),
		).
		Order(t.UpdatedAt).
		Limit(limit).
		Find()
}

// FindRecentTrades 查询指定交易对的最近成交（按 trade_time 降序）
func (d *tradeDAO) FindRecentTrades(ctx context.Context, market string, limit int) ([]*Trade, error) {
	t := d.q.TradeTab
	stmt := t.WithContext(ctx)
	if market != "" {
		stmt = stmt.Where(t.Market.Eq(market))
	}
	return stmt.Order(t.TradeTime.Desc()).Limit(limit).Find()
}

// FindRecentSettledTrades 查询最近链上已结算的成交（settle_status=已结算，
// 按 updated_at 降序，走 idx_trade_tab_settled_recent 部分索引）
func (d *tradeDAO) FindRecentSettledTrades(ctx context.Context, market string, limit int) ([]*Trade, error) {
	t := d.q.TradeTab
	stmt := t.WithContext(ctx).
		Where(t.SettleStatus.Eq(int16(consts.TradeSettleStatusSettled)))
	if market != "" {
		stmt = stmt.Where(t.Market.Eq(market))
	}
	return stmt.Order(t.UpdatedAt.Desc()).Limit(limit).Find()
}

// FindRecentByWallet 查询钱包相关的最近成交（taker 或 maker 任一维度命中，
// trade_time 降序）。wallet 入库统一小写（metadata 原样入库），OR 双维命中
// 走原生 SQL（gen 无 Or 组合条件的表达式 API）
func (d *tradeDAO) FindRecentByWallet(ctx context.Context, wallet, market string, limit int) ([]*Trade, error) {
	var rows []*Trade
	stmt := d.q.TradeTab.WithContext(ctx).UnderlyingDB()
	if market != "" {
		stmt = stmt.Where("market = ?", market)
	}
	err := stmt.Where("(lower(taker_wallet) = ? OR lower(maker_wallet) = ?)",
		strings.ToLower(wallet), strings.ToLower(wallet)).
		Order("trade_time desc").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// UpdateFees 固化清算计算的双边费用到成交行（无条件覆盖，重做清算写入同值，幂等）
func (d *tradeDAO) UpdateFees(ctx context.Context, tradeId int64, makerFee, takerFee decimal.Decimal) error {
	_, err := d.q.TradeTab.WithContext(ctx).
		Where(d.q.TradeTab.TradeID.Eq(tradeId)).
		UpdateSimple(
			d.q.TradeTab.MakerFee.Value(makerFee),
			d.q.TradeTab.TakerFee.Value(takerFee),
		)
	return err
}

// FindClearedTrades 查询清算完成且未上链结算（clear_status=清算完成 且
// settle_status=未结算）的成交，按 trade_id 升序，limit 限制单批数量
// （走 idx_trade_tab_settle_pending 部分索引）
func (d *tradeDAO) FindClearedTrades(ctx context.Context, limit int) ([]*Trade, error) {
	t := d.q.TradeTab
	return t.WithContext(ctx).
		Where(
			t.ClearStatus.Eq(int16(consts.TradeClearStatusCleared)),
			t.SettleStatus.Eq(int16(consts.TradeSettleStatusPending)),
		).
		Order(t.TradeID).
		Limit(limit).
		Find()
}

// MarkSettleFailed 成交置「结算失败待人工」：仅 settle_status=0 时流转（幂等），
// 回填 revert 原因到 last_error；与 MarkClearFailed 同构（状态机：0 -> 2，
// 人工修复后将状态重置回 0 由扫描续作）
func (d *tradeDAO) MarkSettleFailed(ctx context.Context, tradeId int64, cause error) error {
	_, err := d.q.TradeTab.WithContext(ctx).
		Where(
			d.q.TradeTab.TradeID.Eq(tradeId),
			d.q.TradeTab.SettleStatus.Eq(int16(consts.TradeSettleStatusPending)),
		).
		UpdateSimple(
			d.q.TradeTab.SettleStatus.Value(int16(consts.TradeSettleStatusFailed)),
			d.q.TradeTab.LastError.Value(cause.Error()),
		)
	return err
}
