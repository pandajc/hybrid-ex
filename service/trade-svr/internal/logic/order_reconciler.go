package logic

import (
	"context"
	"fmt"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/lua"
	"hybrid-ex/service/trade-svr/internal/config"
	"hybrid-ex/service/trade-svr/internal/svc"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logc"
)

// 本轮告警条数上限之外同一差异的重复告警间隔：告警只打日志（本项目无外发
// 告警通道），窗口内持续存在的差异按该间隔重复提醒，恢复时打 resolved 日志
const reconcileReAlertInterval = 10 * time.Minute

// 冻结深校验容差（scale 10^8 整数单位）：DB remain 与 Redis 冻结扣减各自独立
// 截断到 scale 整数（toScaled），理论上允许 ±1 的截断误差，取 2 留余量
const reconcileFreezeTolerance = 2

// reconcileFinding 单条对账差异（纯数据，由 checkOrder 产出，track 统一做
// grace 持久化判定与告警）
type reconcileFinding struct {
	Type   string // 差异类型（mismatch* 常量）
	Detail string // 人类可读差异说明，进告警日志
}

// 对账差异类型常量
const (
	mismatchRecordMissing = "RECORD_MISSING"  // DB 有订单但 Redis 订单记录 key 丢失
	mismatchStatus        = "STATUS_MISMATCH" // DB 与 Redis 订单状态不在兼容集内且已超 grace
	mismatchFreezeMissing = "FREEZE_MISSING"  // 未终态订单的冻结记录丢失（Redis 重启丢数据典型后果）
	mismatchFreezeDiff    = "FREEZE_DIVERGED" // 冻结余量与 DB remain 不一致（冻结扣减丢失/多扣）
	mismatchFreezeStuck   = "FREEZE_STUCK"    // DB 已终态但冻结记录仍有余量（资金卡死）
	mismatchFreezeExceed  = "FREEZE_EXCEED"   // 市价买单冻结超过下单冻结上限（异常放大）
	mismatchOutboxDepth   = "OUTBOX_DEPTH"    // outbox pending list 深度持续超阈值（投递链路积压）
)

// reconcileWatch 可疑单复查表条目：差异首次发现时间与上次告警时间。
// key = Type + "/" + orderId（outbox 类 orderId 为空）
type reconcileWatch struct {
	orderID   string
	wallet    string
	detail    string
	firstSeen time.Time
	lastAlert time.Time
}

// OrderReconciler 订单对账器：周期比对 DB order_tab 与 Redis 订单记录/冻结记录的
// 一致性，差异持续超过 grace 打告警日志（只打日志，人工跟进）。
//
// 扫描模型（每轮工作量 ∝ 最近一个间隔内的变化量，与窗口大小无关）：
//   - 增量游标：每轮只扫 updated_at > 上轮游标的订单，游标单调前进，跑不完也不漏
//   - 可疑单复查：上轮发现差异的订单进 watch 表，每轮逐条重新拉取比对（grace 判定）
//   - 兜底回扫：启动首扫与每 FullScanInterval 重置游标回看整个 Window，
//     覆盖 Redis 重启丢数据场景与游标边界缝隙（如 updated_at 回拨）
//
// 比对口径见 checkOrder（纯函数）；DB 是订单事实来源，Redis 侧只读不修。
type OrderReconciler struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	orderDAO dao.OrderDAO

	// cursor 增量扫描游标（updated_at, order_id），零值时从窗口起点起扫
	cursor   time.Time
	cursorID string
	// lastFullScan 上次兜底全窗口回扫时间
	lastFullScan time.Time
	// watch 可疑单复查表
	watch map[string]*reconcileWatch
	// alertCount 当前轮已告警条数（MaxAlertPerRound 限流）
	alertCount int
}

// NewOrderReconciler 构造对账器（internal/di 装配，app.go Start 启动）
func NewOrderReconciler(ctx context.Context, svcCtx *svc.ServiceContext,
	orderDAO dao.OrderDAO) *OrderReconciler {
	return &OrderReconciler{
		ctx:      ctx,
		svcCtx:   svcCtx,
		orderDAO: orderDAO,
		watch:    make(map[string]*reconcileWatch),
	}
}

// Start 启动对账循环（后台协程），ctx 取消后退出；Enabled=false 直接跳过
func (r *OrderReconciler) Start(ctx context.Context) {
	r.ctx = ctx
	if !r.svcCtx.Config.Reconcile.Enabled {
		logc.Infof(r.ctx, "order reconciler disabled")
		return
	}
	go r.loop()
}

func (r *OrderReconciler) loop() {
	cfg := r.svcCtx.Config.Reconcile
	logc.Infof(r.ctx, "order reconciler started, interval: %v, window: %v, grace: %v",
		cfg.Interval, cfg.Window, cfg.Grace)
	for {
		select {
		case <-r.ctx.Done():
			logc.Infof(r.ctx, "order reconciler stopped")
			return
		case <-time.After(cfg.Interval):
		}
		r.runRound()
	}
}

// runRound 单轮对账：outbox 深度检查 → 增量扫描 → 可疑单复查 → 清理已恢复条目
func (r *OrderReconciler) runRound() {
	now := time.Now()
	cfg := r.svcCtx.Config.Reconcile
	r.alertCount = 0

	// 本轮发现差异的 watch key 集合，收尾时不在其中的条目视为已恢复
	seen := make(map[string]struct{})

	r.checkOutboxDepth(now, cfg, seen)
	r.scanDelta(now, cfg, seen)
	r.recheckWatch(now, cfg, seen)

	// 已恢复差异清理：上轮在表、本轮各检查点都没再命中
	for key, w := range r.watch {
		if _, ok := seen[key]; ok {
			continue
		}
		logc.Infof(r.ctx, "order reconcile resolved, key: %v, lasted: %v",
			key, now.Sub(w.firstSeen))
		delete(r.watch, key)
	}
}

// checkOutboxDepth outbox pending list 深度检查：深度持续超阈值说明 outbox
// 投递链路积压（relay 卡死/下游阻塞），这也是「订单只存在 Redis、永远到不了
// DB」盲区唯一的间接信号。告警注释：持续超阈值即打告警日志
func (r *OrderReconciler) checkOutboxDepth(now time.Time, cfg config.ReconcileConfig, seen map[string]struct{}) {
	for _, item := range []struct{ key, list string }{
		{"OUTBOX/order", consts.RedisKeyOutboxPending},
		{"OUTBOX/cancel", consts.RedisKeyOutboxCancelPending},
	} {
		depth, err := r.svcCtx.Rdb.LlenCtx(r.ctx, item.list)
		if err != nil {
			logc.Errorf(r.ctx, "order reconcile llen err: %v, list: %v", err, item.list)
			continue
		}
		if depth > cfg.OutboxDepthAlert {
			seen[item.key] = struct{}{}
			r.track(now, cfg, item.key, "", "", fmt.Sprintf(
				"outbox depth %d > %d, list: %v", depth, cfg.OutboxDepthAlert, item.list))
		}
	}
}

// scanDelta 增量扫描：游标之后有变化的订单逐条拉 Redis 比对；批次循环直到
// 不满批（游标单调推进，本轮跑不完下轮继续，不会漏单）
func (r *OrderReconciler) scanDelta(now time.Time, cfg config.ReconcileConfig, seen map[string]struct{}) {
	// 兜底全窗口回扫：启动首扫（cursor 零值）或到达 FullScanInterval 时，
	// 扫描起点重置为窗口起点
	from := r.cursor
	resetFull := r.cursor.IsZero() || now.Sub(r.lastFullScan) >= cfg.FullScanInterval
	if resetFull {
		from = now.Add(-cfg.Window)
		r.lastFullScan = now
		if !r.cursor.IsZero() {
			logc.Infof(r.ctx, "order reconcile full rescan, window: %v", cfg.Window)
		}
	}

	scanCursor, scanCursorID := from, ""
	if !resetFull {
		scanCursor, scanCursorID = r.cursor, r.cursorID
	}
	for {
		rows, err := r.orderDAO.FindUpdatedSince(r.ctx, from, scanCursor, scanCursorID, cfg.ScanBatch)
		if err != nil {
			logc.Errorf(r.ctx, "order reconcile find orders err: %v", err)
			return
		}
		for _, o := range rows {
			for _, f := range r.checkOne(o) {
				key := f.Type + "/" + o.OrderID
				seen[key] = struct{}{}
				r.track(now, cfg, key, o.OrderID, o.Wallet, f.Detail)
			}
		}
		if len(rows) == 0 {
			return
		}
		last := rows[len(rows)-1]
		scanCursor, scanCursorID = last.UpdatedAt, last.OrderID
		if len(rows) < cfg.ScanBatch {
			return
		}
	}
}

// recheckWatch 可疑单复查：watch 表逐条重拉 DB 行 + Redis 比对。差异恢复的
// 判定只来自复查（增量扫描只覆盖有变化的订单，不在其中不代表恢复）；
// outbox 类条目（orderID 为空）由 checkOutboxDepth 维护，这里跳过
func (r *OrderReconciler) recheckWatch(now time.Time, cfg config.ReconcileConfig, seen map[string]struct{}) {
	for key, w := range r.watch {
		if w.orderID == "" {
			seen[key] = struct{}{}
			continue
		}
		o, err := r.orderDAO.FindByOrderId(r.ctx, w.orderID)
		if err != nil {
			// 订单行已不存在（人工清理等）：无法比对，视为恢复并记录
			logc.Infof(r.ctx, "order reconcile watch row missing, resolve, key: %v, err: %v",
				key, err)
			delete(r.watch, key)
			continue
		}
		findings := r.checkOne(o)
		if len(findings) == 0 {
			continue
		}
		for _, f := range findings {
			fkey := f.Type + "/" + o.OrderID
			seen[fkey] = struct{}{}
			r.track(now, cfg, fkey, o.OrderID, o.Wallet, f.Detail)
		}
	}
}

// checkOne 单订单对账：拉 Redis 订单记录 + 冻结记录，纯函数比对。
// Redis 出错时本轮跳过该单（不误报），下轮增量或兜底回扫会再覆盖
func (r *OrderReconciler) checkOne(o *dao.Order) []reconcileFinding {
	record, err := r.svcCtx.Rdb.HgetallCtx(r.ctx,
		fmt.Sprintf(consts.RedisKeyOrder, o.Wallet, o.OrderID))
	if err != nil {
		logc.Errorf(r.ctx, "order reconcile hgetall err: %v, orderId: %v", err, o.OrderID)
		return nil
	}
	freeze, err := r.svcCtx.Rdb.HgetallCtx(r.ctx,
		fmt.Sprintf(consts.RedisKeyOrderFreeze, o.Wallet, o.OrderID))
	if err != nil {
		logc.Errorf(r.ctx, "order reconcile hgetall err: %v, orderId: %v", err, o.OrderID)
		return nil
	}
	return checkOrder(o, record, freeze)
}

// checkOrder 订单对账纯函数（可单测）：比对 DB 订单与 Redis 订单记录/冻结记录。
// 订单记录 key 无任何删除路径（终态也保留），缺失即数据丢失；冻结口径见
// expectedFrozenScale；市价买单冻结与执行价相关无法精确校验，只查上限
func checkOrder(o *dao.Order, record map[string]string, freeze map[string]string) []reconcileFinding {
	var findings []reconcileFinding

	// 订单记录比对
	redisStatus, ok := record["status"]
	if !ok {
		// DB 有单而 Redis 记录缺失 = 数据丢失：未终态单高危（状态/冻结全丢），
		// 终态单中危。告警：打错误日志
		findings = append(findings, reconcileFinding{Type: mismatchRecordMissing,
			Detail: fmt.Sprintf("redis order record missing, db status: %v", o.Status)})
		return findings
	}
	if !statusCompatible(o.Status, redisStatus) {
		// 状态不在兼容集：一侧的状态回写丢失或消费链路断。告警：打错误日志
		findings = append(findings, reconcileFinding{Type: mismatchStatus, Detail: fmt.Sprintf(
			"status mismatch, db: %v, redis: %v", o.Status, redisStatus)})
	}

	// 冻结记录比对（资金级，最高优先级）
	total := freezeTotal(freeze)
	if o.Status == consts.OrderStatusPending || o.Status == consts.OrderStatusPartialFilled {
		if len(freeze) == 0 {
			// 未终态单冻结记录丢失：后续成交/取消都无法正确扣解冻，资金卡死。
			// 告警：打错误日志
			findings = append(findings, reconcileFinding{Type: mismatchFreezeMissing,
				Detail: fmt.Sprintf("freeze record missing, db status: %v", o.Status)})
			return findings
		}
		expected, exact := expectedFrozenScale(o)
		if exact {
			// 精确口径：冻结余量应等于 DB remain 折算（±容差）
			low := expected.Sub(decimal.NewFromInt(reconcileFreezeTolerance))
			high := expected.Add(decimal.NewFromInt(reconcileFreezeTolerance))
			if total.Cmp(low) < 0 || total.Cmp(high) > 0 {
				// 冻结与 remain 分叉：冻结扣减丢失（偏大，资金卡死）或多扣
				// （偏小，用户资产虚增）。告警：打错误日志
				findings = append(findings, reconcileFinding{Type: mismatchFreezeDiff,
					Detail: fmt.Sprintf("freeze diverged, total: %v, expected: %v, orderId: %v",
						total.String(), expected.String(), o.OrderID)})
			}
		} else if total.Cmp(expected) > 0 {
			// 市价买单只能校验上限：冻结超过下单冻结总额说明扣减路径异常。告警：打错误日志
			findings = append(findings, reconcileFinding{Type: mismatchFreezeExceed,
				Detail: fmt.Sprintf("freeze exceed original, total: %v, cap: %v, orderId: %v",
					total.String(), expected.String(), o.OrderID)})
		}
	} else if len(freeze) > 0 && total.Sign() > 0 {
		// DB 终态（FILLED/CANCELED/SETTLED）但冻结仍有余量：解冻丢失，资金卡死。
		// （CANCELED 的冻结 key 应已删除，残留全 0 的 key 无害不告警）。告警：打错误日志
		findings = append(findings, reconcileFinding{Type: mismatchFreezeStuck,
			Detail: fmt.Sprintf("terminal order still frozen, total: %v, db status: %v, orderId: %v",
				total.String(), o.Status, o.OrderID)})
	}
	return findings
}

// statusCompatible Redis/DB 订单状态兼容矩阵（纯函数，可单测）。
// Redis 有 DB 没有的中间态（RELAYING/SENT/CANCEL_REQUESTED），不能等值比对：
//   - PENDING/RELAYING/SENT 期间 DB 停留在 PENDING（relay 落库后状态未变）
//   - CANCEL_REQUESTED 与任意 DB 状态兼容：取消与成交并发，任一方先到都正常，
//     卡死场景由取消确认消费与 outbox 深度监控兜底
//   - 终态一一对应；DB 落后于 Redis 终态 = DB 回写丢失（重启丢数据典型症状）
var statusCompatibleMap = map[string]map[string]bool{
	consts.OrderStatusPending:         {consts.OrderStatusPending: true},
	consts.OrderStatusRelaying:        {consts.OrderStatusPending: true},
	consts.OrderStatusSent:            {consts.OrderStatusPending: true},
	consts.OrderStatusCancelRequested: {consts.OrderStatusPending: true, consts.OrderStatusPartialFilled: true, consts.OrderStatusFilled: true, consts.OrderStatusCanceled: true, consts.OrderStatusSettled: true},
	consts.OrderStatusCanceled:        {consts.OrderStatusCanceled: true},
	consts.OrderStatusPartialFilled:   {consts.OrderStatusPartialFilled: true},
	consts.OrderStatusFilled:          {consts.OrderStatusFilled: true},
	consts.OrderStatusSettled:         {consts.OrderStatusSettled: true},
}

// statusCompatible 判断 (DB 状态, Redis 状态) 是否为瞬时兼容组合
func statusCompatible(dbStatus, redisStatus string) bool {
	allowed, ok := statusCompatibleMap[redisStatus]
	if !ok {
		// Redis 侧未知状态（含空串），一律视为异常
		return false
	}
	return allowed[dbStatus]
}

// expectedFrozenScale 冻结余量期望值（纯函数，可单测）：按下单冻结口径从 DB
// 字段折算成 scale 10^8 整数（与 lua.toScaled 同规则，lua.BalanceScale）。
// 返回 exact=false 表示只能校验上限（返回值即上限）：
//   - 卖单：冻结 base = remain_amount
//   - 限价买单：冻结 quote = remain_amount * price（成交按 quote 扣冻结，
//     与 remain 折算同比例减少，恒等式成立）
//   - 市价买单：amount 即 quote 冻结总额，但扣减按成交执行价、remain 按 base
//     数量，两者无恒等关系，只能校验「冻结 ≤ 下单冻结总额」
func expectedFrozenScale(o *dao.Order) (decimal.Decimal, bool) {
	if o.Side == int16(consts.OrderSideAsk) {
		return toScaledReconcile(o.RemainAmount), true
	}
	if o.Type == int16(consts.OrderTypeMarket) {
		return toScaledReconcile(o.Amount), false
	}
	return toScaledReconcile(o.RemainAmount.Mul(o.Price)), true
}

// toScaledReconcile decimal → scale 10^8 整数（与 common/lua 的 toScaled 同规则：
// Shift 后向零截断），仅对账使用，避免导出 lua 包内部辅助函数
func toScaledReconcile(d decimal.Decimal) decimal.Decimal {
	return d.Shift(lua.BalanceScale).Truncate(0)
}

// freezeTotal 冻结记录余量合计（settled_amount + pending_amount，scale 整数
// 字符串；字段缺失按 0 处理，与 Lua 侧 HGET 缺省语义一致）
func freezeTotal(freeze map[string]string) decimal.Decimal {
	total := decimal.Zero
	for _, f := range []string{"settled_amount", "pending_amount"} {
		v, err := decimal.NewFromString(freeze[f])
		if err != nil {
			continue
		}
		total = total.Add(v)
	}
	return total
}

// track 差异登记与告警判定：新差异记 firstSeen；持续超过 grace 且达到重复
// 告警间隔才打告警日志（MaxAlertPerRound 限流，超出部分只累积下一轮再报）
func (r *OrderReconciler) track(now time.Time, cfg config.ReconcileConfig,
	key, orderID, wallet, detail string) {
	w, ok := r.watch[key]
	if !ok {
		r.watch[key] = &reconcileWatch{
			orderID:   orderID,
			wallet:    wallet,
			detail:    detail,
			firstSeen: now,
		}
		return
	}
	w.detail = detail
	if now.Sub(w.firstSeen) < cfg.Grace {
		return
	}
	if now.Sub(w.lastAlert) < reconcileReAlertInterval {
		return
	}
	if r.alertCount >= cfg.MaxAlertPerRound {
		return
	}
	// 告警：对账差异持续超 grace，只打日志（本项目告警即日志），人工跟进
	r.alertCount++
	w.lastAlert = now
	logc.Errorf(r.ctx, "ORDER RECONCILE ALERT, key: %v, orderId: %v, wallet: %v, detail: %v, firstSeen: %v",
		key, orderID, wallet, detail, w.firstSeen.Format(time.RFC3339))
}
