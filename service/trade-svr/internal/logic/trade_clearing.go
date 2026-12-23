package logic

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/lua"
	"hybrid-ex/service/trade-svr/internal/svc"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logc"
	"gorm.io/gorm"
)

// TradeClearing 清算执行器：一笔成交拆成三个相互独立的清算操作
//   - 卖方清算（ClearOpSeller）：卖出 token 扣冻结（先 settled_frozen 再 pending_frozen），
//     买入 token 净额入 pending_available
//   - 买方清算（ClearOpBuyer）：quote 扣冻结，base 净额入 pending_available
//   - 手续费（ClearOpFee）：base 费 + quote 费两腿入账到全局手续费账户 ex:fee:{token}
//
// ErrClearBusiness 清算业务性失败（如冻结不足）终止信号：成交已置「清算失败待人工」
// （clear_status=3），消费端不再重试该操作，告警人工处理
var ErrClearBusiness = errors.New("clear business failure")

// 执行模型（DB 优先幂等）：
//   - 三个操作并发执行（goroutine + WaitGroup），互不阻塞
//   - 操作级幂等以 DB 为准，由 trade_clear_tab 复合主键 (trade_id, op) 保证：
//     一个 DB 事务内完成「占位插入 → redis lua → 提交/回滚」；占位插入唯一冲突
//     说明操作行已存在（已成功/他人执行中），不执行 lua，直接结束 —— 行存在即成功
//   - lua 成功后占位行随事务提交生效
//   - 业务性失败（冻结不足）：事务内删除占位行 + 成交置「清算失败待人工」
//     （clear_status=3，含 last_error）一起提交，告警人工处理；补偿扫描只扫清算中，
//     不会再扫到该成交；人工修复后将状态重置为清算中(1)，由补偿扫描续作
//   - 瞬时错误（redis/db/网络）：整事务回滚（占位行不残留），消息不 commit，Kafka 重投
//   - 「lua 已执行成功但事务提交失败」的中断窗口由 Redis 幂等键兜底
//     （不得已的兜底手段），续作命中 duplicate 后照常完成事务
//   - 三个操作全部成功后把 trade_tab.clear_status 置为清算完成
type TradeClearing struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	// tradeDAO/opDAO 成交总状态与操作明细状态
	tradeDAO dao.TradeDAO
	opDAO    dao.ClearOpDAO
	orderDAO dao.OrderDAO
	// makerRate/takerRate 手续费率（对收到的token计费）
	makerRate, takerRate decimal.Decimal
	// idemTTL Redis 清算幂等键 TTL
	idemTTL time.Duration
	// orderNotFoundTimeout 订单回写 not found 的重试超时：超时升级为确定性失败
	orderNotFoundTimeout time.Duration
}

func NewTradeClearing(ctx context.Context, svcCtx *svc.ServiceContext, tradeDAO dao.TradeDAO,
	opDAO dao.ClearOpDAO, orderDAO dao.OrderDAO) (*TradeClearing, error) {
	makerRate, err := decimal.NewFromString(svcCtx.Config.Clear.MakerFeeRate)
	if err != nil {
		return nil, fmt.Errorf("parse maker fee rate %q: %w", svcCtx.Config.Clear.MakerFeeRate, err)
	}
	takerRate, err := decimal.NewFromString(svcCtx.Config.Clear.TakerFeeRate)
	if err != nil {
		return nil, fmt.Errorf("parse taker fee rate %q: %w", svcCtx.Config.Clear.TakerFeeRate, err)
	}
	if makerRate.Sign() < 0 || takerRate.Sign() < 0 {
		return nil, fmt.Errorf("fee rate must be non-negative, maker: %v, taker: %v", makerRate, takerRate)
	}
	return &TradeClearing{
		ctx:                  ctx,
		svcCtx:               svcCtx,
		tradeDAO:             tradeDAO,
		opDAO:                opDAO,
		orderDAO:             orderDAO,
		makerRate:            makerRate,
		takerRate:            takerRate,
		idemTTL:              svcCtx.Config.Clear.IdemTTL,
		orderNotFoundTimeout: svcCtx.Config.Clear.OrderNotFoundTimeout,
	}, nil
}

// Resume 从 DB 状态续作一笔成交的清算（消费重投与补偿扫描共用）。
// 前置：订单回写在 applyOrders 内完成（幂等绝对值回写，重做无害）。
// 三个清算操作并发执行，等待全部协程结束后：
//   - 存在瞬时错误 → 返回 error，消息不 commit，重投续作；
//   - 业务性失败 → 成交已置「清算失败待人工」，消息照常 commit，补偿扫描不再扫到；
//   - 全部成功 → trade_tab.clear_status 置为清算完成。
func (c *TradeClearing) Resume(ctx context.Context, row *dao.Trade) error {
	// 1. 订单回写（幂等，置为成交消息里的绝对值）。
	// ErrClearBusiness（订单缺失超时升级为确定性失败）：成交已置「清算失败待人工」，
	// 返回 nil 让消费端 commit 跳过，告警人工处理——否则消费端按瞬时错误无限重试，
	// 毒消息堵死分区（订单行永久缺失，重试不可能成功）
	if err := c.applyOrders(ctx, row); err != nil {
		if errors.Is(err, ErrClearBusiness) {
			logc.Errorf(ctx, "TRADE CLEAR MANUAL FIX REQUIRED: applyOrders deterministic failure, tradeId: %v, err: %v",
				row.TradeID, err)
			return nil
		}
		return err
	}
	// 2. 三个清算操作并发执行
	ops := []dao.TradeOp{dao.ClearOpSeller, dao.ClearOpBuyer, dao.ClearOpFee}
	errCh := make(chan error, len(ops))
	var businessFailed atomic.Bool
	var wg sync.WaitGroup
	for _, op := range ops {
		wg.Add(1)
		go func(op dao.TradeOp) {
			defer wg.Done()
			if err := c.runOp(ctx, row, op); err != nil {
				if errors.Is(err, ErrClearBusiness) {
					// 业务性失败：runOp 事务内已置成交「清算失败待人工」，非瞬时错误
					businessFailed.Store(true)
				} else {
					errCh <- err
				}
			}
		}(op)
	}
	wg.Wait()
	close(errCh)
	var errs []error
	for err := range errCh {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	if businessFailed.Load() {
		// 业务性失败：成交已置「清算失败待人工」，告警人工处理；补偿扫描只扫清算中，
		// 不会再扫到；消息照常 commit；人工修复后重置状态为清算中，由补偿扫描续作
		logc.Errorf(ctx, "trade clear business failed, needs manual fix, tradeId: %v", row.TradeID)
		return nil
	}
	// 3. 全部操作成功则推进成交总状态
	return c.tryMarkCleared(ctx, row.TradeID)
}

// runOp 执行单个清算操作（DB 优先幂等）：一个 DB 事务内完成「占位插入 → redis lua →
// 提交/回滚」。返回 error 仅为瞬时错误（调用方不 commit，Kafka 重投）或业务性失败
// 终止信号（ErrClearBusiness，成交已置待人工，调用方不再重试）。
func (c *TradeClearing) runOp(ctx context.Context, row *dao.Trade, op dao.TradeOp) error {
	tErr := c.svcCtx.Db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return c.execOpTx(ctx, tx, row, op)
	})
	if tErr != nil {
		return tErr
	}
	logc.Infof(ctx, "clear op finished, tradeId: %v, op: %v", row.TradeID, op)
	return nil
}

// execOpTx 事务体：占位插入 → lua → 提交/回滚。
//   - 占位插入唯一冲突：操作行已存在（已成功/他人执行中），不执行 lua，直接结束
//   - lua 成功：占位行随事务提交生效 —— 行存在即操作成功
//   - 业务性失败（冻结不足）：删除占位行 + 成交置「清算失败待人工」同一事务提交，
//     告警人工处理；返回 ErrClearBusiness 终止信号
//   - 瞬时错误：返回 error 整体回滚（占位行不残留）
func (c *TradeClearing) execOpTx(ctx context.Context, tx *gorm.DB, row *dao.Trade, op dao.TradeOp) error {
	opTx := dao.NewClearOpDAO(tx)
	inserted, err := opTx.InsertClaim(ctx, row.TradeID, op)
	if err != nil {
		return err
	}
	if !inserted {
		// 占位冲突：操作行已存在（已成功/他人执行中），不执行 lua，直接结束
		logc.Debugf(ctx, "clear op claimed by other, skip, tradeId: %v, op: %v", row.TradeID, op)
		return nil
	}
	luaErr := c.execLua(ctx, row, op)
	if luaErr == nil {
		// 清算流水与占位行同事务写入：行存在即成功，重投/续作不会重复记录
		if err := c.writeFlowTx(ctx, tx, row, op); err != nil {
			return err
		}
		if op == dao.ClearOpFee {
			// 费用固化到成交行（同事务）：结算组批只读取固化值，费率后续变更不影响
			if err := c.persistFeesTx(ctx, tx, row); err != nil {
				return err
			}
		}
		return nil // 占位行+流水同事务提交生效 —— 行存在即操作成功
	}
	if errors.Is(luaErr, lua.ErrInsufficientBalance) {
		// 业务性失败：删除占位行 + 成交置「清算失败待人工」同一事务提交；
		// 补偿扫描只扫清算中，不会再扫到该成交，告警后人工处理
		if delErr := opTx.DeleteClaim(ctx, row.TradeID, op); delErr != nil {
			return delErr
		}
		tradeTx := dao.NewTradeDAO(tx)
		if markErr := tradeTx.MarkClearFailed(ctx, row.TradeID, luaErr); markErr != nil {
			return markErr
		}
		logc.Errorf(ctx, "clear failed business, needs manual fix, tradeId: %v, op: %v, cause: %v", row.TradeID, op, luaErr)
		return fmt.Errorf("%w: op %v: %v", ErrClearBusiness, op, luaErr)
	}
	return luaErr // 瞬时错误：回滚占位，交由调用方重投
}

// execLua 按操作类型执行 redis lua 清算
func (c *TradeClearing) execLua(ctx context.Context, row *dao.Trade, op dao.TradeOp) error {
	switch op {
	case dao.ClearOpSeller, dao.ClearOpBuyer:
		return c.clearSide(ctx, row, op)
	case dao.ClearOpFee:
		return c.clearFee(ctx, row)
	}
	return fmt.Errorf("unknown trade op: %v", op)
}

// tryMarkCleared 全部操作成功时把成交总状态置为清算完成（幂等）
func (c *TradeClearing) tryMarkCleared(ctx context.Context, tradeId int64) error {
	doneCnt, err := c.opDAO.CountByTrade(ctx, tradeId)
	if err != nil {
		return err
	}
	if doneCnt < 3 {
		return nil
	}
	if err := c.tradeDAO.MarkCleared(ctx, tradeId); err != nil {
		return err
	}
	logc.Infof(ctx, "trade cleared, tradeId: %v", tradeId)
	return nil
}

// clearSide 执行卖方/买方清算：卖出侧扣冻结（先 settled_frozen 再 pending_frozen，
// 同步扣减订单冻结记录），买入侧净额（收到额 - 手续费）入 pending_available。
func (c *TradeClearing) clearSide(ctx context.Context, row *dao.Trade, op dao.TradeOp) error {
	var wallet, orderId string
	var received, soldAmount decimal.Decimal
	var isTaker bool
	switch op {
	case dao.ClearOpSeller:
		wallet, orderId = sellerOf(row)
		received = row.QuoteAmount
		soldAmount = row.Amount
		isTaker = consts.OrderSide(row.TakerSide) == consts.OrderSideAsk
	case dao.ClearOpBuyer:
		wallet, orderId = buyerOf(row)
		received = row.Amount
		soldAmount = row.QuoteAmount
		isTaker = consts.OrderSide(row.TakerSide) == consts.OrderSideBid
	default:
		return fmt.Errorf("clearSide: unknown op %v", op)
	}
	base, quote, err := splitMarket(row.Market)
	if err != nil {
		return err
	}
	// 手续费按角色计：taker 用 taker 费率，maker 用 maker 费率，从收到的token中扣除
	rate := c.makerRate
	if isTaker {
		rate = c.takerRate
	}
	fee := received.Mul(rate)
	boughtNet := received.Sub(fee)
	var soldToken, boughtToken string
	if op == dao.ClearOpSeller {
		soldToken = base
		boughtToken = quote
	} else {
		soldToken = quote
		boughtToken = base
	}
	soldKey := fmt.Sprintf(consts.RedisKeyBalance, wallet, soldToken)
	boughtKey := fmt.Sprintf(consts.RedisKeyBalance, wallet, boughtToken)
	freezeKey := fmt.Sprintf(consts.RedisKeyOrderFreeze, wallet, orderId)
	tradeKey := strconv.FormatInt(row.TradeID, 10)
	userPendingKey := fmt.Sprintf(consts.RedisKeyUserPending, wallet)
	globalPendingKey := consts.RedisKeyGlobalPending
	if err := lua.ClearTrade(ctx, c.svcCtx.Rdb, soldKey, boughtKey, freezeKey,
		userPendingKey, globalPendingKey, soldAmount, boughtNet, tradeKey, c.idemTTL); err != nil {
		return err
	}
	logc.Infof(ctx, "trade cleared, tradeId: %v, op: %v, wallet: %v, sold: %v %s, boughtNet: %v %s, fee: %v",
		row.TradeID, op, wallet, soldAmount.String(), soldToken, boughtNet.String(), boughtToken, fee.String())
	return nil
}

// clearFee 手续费入账：买方费入 ex:fee:{base}，卖方费入 ex:fee:{quote}，
// 同一 tradeKey 每条腿只入账一次（Redis 幂等键按余额 key 隔离，互不冲突）。
// 费用金额统一由 tradeFeesOf 计算（单一事实来源），同一结果同时固化到成交行
// （persistFeesTx，见 execOpTx），上链结算按固化值划转
func (c *TradeClearing) clearFee(ctx context.Context, row *dao.Trade) error {
	base, quote, err := splitMarket(row.Market)
	if err != nil {
		return err
	}
	makerFee, takerFee, buyerFee, sellerFee := tradeFeesOf(row, c.makerRate, c.takerRate)
	tradeKey := strconv.FormatInt(row.TradeID, 10)
	if buyerFee.Sign() > 0 {
		feeKey := fmt.Sprintf(consts.RedisKeyFee, base)
		if err := lua.CreditFee(ctx, c.svcCtx.Rdb, feeKey, buyerFee, tradeKey, c.idemTTL); err != nil {
			return err
		}
	}
	if sellerFee.Sign() > 0 {
		feeKey := fmt.Sprintf(consts.RedisKeyFee, quote)
		if err := lua.CreditFee(ctx, c.svcCtx.Rdb, feeKey, sellerFee, tradeKey, c.idemTTL); err != nil {
			return err
		}
	}
	logc.Infof(ctx, "trade fee credited, tradeId: %v, buyerFee: %v %s, sellerFee: %v %s, makerFee: %v, takerFee: %v",
		row.TradeID, buyerFee.String(), base, sellerFee.String(), quote, makerFee.String(), takerFee.String())
	return nil
}

// tradeFeesOf 按清算口径计算双边费用（纯函数，费率定价点）：
// 买方费 = 买方收到额(base) * 买方角色费率，卖方费 = 卖方收到额(quote) * 卖方角色费率。
// 返回值同时给出合约字段视角的 maker/taker 侧费用（maker 买则 makerFee=buyerFee，
// 否则 makerFee=sellerFee；takerFee 取另一侧），上链划转与链下入账共用此结果
func tradeFeesOf(row *dao.Trade, makerRate, takerRate decimal.Decimal) (
	makerFee, takerFee, buyerFee, sellerFee decimal.Decimal) {
	takerIsBuyer := consts.OrderSide(row.TakerSide) == consts.OrderSideBid
	buyerRate := makerRate
	if takerIsBuyer {
		buyerRate = takerRate // 买方是 taker
	}
	buyerFee = row.Amount.Mul(buyerRate)
	sellerRate := makerRate
	if !takerIsBuyer {
		sellerRate = takerRate // 卖方是 taker
	}
	sellerFee = row.QuoteAmount.Mul(sellerRate)
	if takerIsBuyer {
		return sellerFee, buyerFee, buyerFee, sellerFee // maker 是卖方
	}
	return buyerFee, sellerFee, buyerFee, sellerFee // maker 是买方
}

// persistFeesTx 清算时点把双边费用固化到成交行（与占位行同一事务提交）。
// 费率配置后续变更不影响已清算成交的上链费用——结算组批只读取固化值
func (c *TradeClearing) persistFeesTx(ctx context.Context, tx *gorm.DB, row *dao.Trade) error {
	makerFee, takerFee, _, _ := tradeFeesOf(row, c.makerRate, c.takerRate)
	tradeTx := dao.NewTradeDAO(tx)
	if err := tradeTx.UpdateFees(ctx, row.TradeID, makerFee, takerFee); err != nil {
		return fmt.Errorf("update trade fees, tradeId %d: %w", row.TradeID, err)
	}
	return nil
}

// applyOrders 订单回写：taker/maker 订单剩余数量与状态置为成交消息里的绝对值（幂等）。
// 订单尚未落库（relay 落库与成交消费的竞态）返回 gorm.ErrRecordNotFound，按瞬时错误重试。
func (c *TradeClearing) applyOrders(ctx context.Context, row *dao.Trade) error {
	takerStatus := consts.OrderStatusPartialFilled
	if row.TakerRemain.Sign() == 0 {
		takerStatus = consts.OrderStatusFilled
	}
	if err := c.orderDAO.UpdateRemainAndStatus(ctx, row.TakerOrderID, row.TakerRemain, takerStatus); err != nil {
		if err := c.classifyOrderNotFound(ctx, row, row.TakerOrderID, err); err != nil {
			return err
		}
		return fmt.Errorf("update taker order %s: %w", row.TakerOrderID, err)
	}
	if err := c.markOrderTradedRedis(ctx, row.TakerWallet, row.TakerOrderID, takerStatus); err != nil {
		return err
	}
	makerStatus := consts.OrderStatusPartialFilled
	if row.MakerRemain.Sign() == 0 {
		makerStatus = consts.OrderStatusFilled
	}
	if err := c.orderDAO.UpdateRemainAndStatus(ctx, row.MakerOrderID, row.MakerRemain, makerStatus); err != nil {
		if err := c.classifyOrderNotFound(ctx, row, row.MakerOrderID, err); err != nil {
			return err
		}
		return fmt.Errorf("update maker order %s: %w", row.MakerOrderID, err)
	}
	if err := c.markOrderTradedRedis(ctx, row.MakerWallet, row.MakerOrderID, makerStatus); err != nil {
		return err
	}
	return nil
}

// markOrderTradedRedis 成交状态同步到 Redis 订单记录（与手续费入账、余额增减并列
// 的清算分支操作）：mark_order_traded Lua 原子执行，CANCELED 终态不被成交改写
func (c *TradeClearing) markOrderTradedRedis(ctx context.Context, wallet, orderId, status string) error {
	orderKey := fmt.Sprintf(consts.RedisKeyOrder, wallet, orderId)
	userOpenOrdersKey := fmt.Sprintf(consts.RedisKeyUserOpenOrders, wallet)
	if err := lua.MarkOrderTraded(ctx, c.svcCtx.Rdb, orderKey, userOpenOrdersKey, orderId, status); err != nil {
		return fmt.Errorf("mark order traded redis, orderId: %s: %w", orderId, err)
	}
	return nil
}

// classifyOrderNotFound 订单回写 not found 的分类处理：
// 窗口内视为 relay 落库竞态，返回 nil 交由调用方按瞬时错误重试；
// 超过 OrderNotFoundTimeout 说明订单数据缺失（丢失/误删），无限重试会堵死分区，
// 升级为确定性失败：成交置「清算失败待人工」并返回 ErrClearBusiness（消费端
// 照常 commit、告警人工处理；人工补齐订单后把 clear_status 重置回清算中，
// 由补偿扫描续作）。
func (c *TradeClearing) classifyOrderNotFound(ctx context.Context, row *dao.Trade, orderId string, cause error) error {
	if !errors.Is(cause, gorm.ErrRecordNotFound) {
		return nil
	}
	if time.Since(row.CreatedAt) < c.orderNotFoundTimeout {
		// 竞态窗口内，订单尚未被 relay 落库，继续重试
		return nil
	}
	cause = fmt.Errorf("order %s not found after %v since trade inserted: %w", orderId, c.orderNotFoundTimeout, cause)
	if err := c.tradeDAO.MarkClearFailed(ctx, row.TradeID, cause); err != nil {
		return fmt.Errorf("mark clear failed trade %d: %w", row.TradeID, err)
	}
	logc.Errorf(ctx, "TRADE CLEAR MANUAL FIX REQUIRED: order not found timeout, tradeId: %v, orderId: %s, insertAt: %v, cause: %v",
		row.TradeID, orderId, row.CreatedAt, cause)
	return ErrClearBusiness
}

// sellerOf 返回卖方（ask 侧）的钱包与订单号
func sellerOf(row *dao.Trade) (string, string) {
	if consts.OrderSide(row.TakerSide) == consts.OrderSideAsk {
		return row.TakerWallet, row.TakerOrderID
	}
	return row.MakerWallet, row.MakerOrderID
}

// buyerOf 返回买方（bid 侧）的钱包与订单号
func buyerOf(row *dao.Trade) (string, string) {
	if consts.OrderSide(row.TakerSide) == consts.OrderSideBid {
		return row.TakerWallet, row.TakerOrderID
	}
	return row.MakerWallet, row.MakerOrderID
}

// writeFlowTx 清算流水：与占位行同一 DB 事务写入，行存在即成功。
// ClearOpFee 不写用户流水（手续费入全局手续费账户 ex:fee:{token}，非用户侧变动）。
// 金额口径与 clearSide 一致：买入净额 = 收到额 - 手续费（费率按 taker/maker 角色）。
func (c *TradeClearing) writeFlowTx(ctx context.Context, tx *gorm.DB, row *dao.Trade, op dao.TradeOp) error {
	if op == dao.ClearOpFee {
		return nil
	}
	rows, err := c.flowRowsForOp(row, op)
	if err != nil {
		return err
	}
	flowTx := dao.NewBalanceFlowDAO(tx)
	for _, r := range rows {
		if _, err := flowTx.InsertClaim(ctx, r); err != nil {
			return fmt.Errorf("insert clear flow, tradeId %d bizType %s: %w", row.TradeID, r.BizType, err)
		}
	}
	return nil
}

// flowRowsForOp 组装单个清算操作的流水行（卖出腿负、买入腿净额正），金额口径与
// clearSide 一致：买入净额 = 收到额 - 手续费（费率按 taker/maker 角色）
func (c *TradeClearing) flowRowsForOp(row *dao.Trade, op dao.TradeOp) ([]*dao.BalanceFlow, error) {
	base, quote, err := splitMarket(row.Market)
	if err != nil {
		return nil, err
	}
	var wallet, soldToken, boughtToken string
	var soldAmount, received decimal.Decimal
	switch op {
	case dao.ClearOpSeller:
		wallet, _ = sellerOf(row)
		soldToken, boughtToken = base, quote
		soldAmount, received = row.Amount, row.QuoteAmount
	case dao.ClearOpBuyer:
		wallet, _ = buyerOf(row)
		soldToken, boughtToken = quote, base
		soldAmount, received = row.QuoteAmount, row.Amount
	case dao.ClearOpFee:
		return nil, nil
	}
	// 手续费按角色计：taker 用 taker 费率，maker 用 maker 费率，从收到的token中扣除
	rate := c.makerRate
	if isTakerOf(row, op) {
		rate = c.takerRate
	}
	boughtNet := received.Sub(received.Mul(rate))
	now := time.Now()
	// biz_no 带 op 区分：seller/buyer 两个清算操作各自写一卖一买两条流水，
	// 同 (biz_type, biz_no) 唯一键下必须互不冲突
	bizNo := fmt.Sprintf("%d:%d", row.TradeID, op)
	return []*dao.BalanceFlow{
		{
			Wallet: wallet, Token: soldToken,
			BizType: string(consts.BalanceFlowTypeClearSell), BizNo: bizNo,
			Amount:    soldAmount.Neg(),
			CreatedAt: now,
		},
		{
			Wallet: wallet, Token: boughtToken,
			BizType: string(consts.BalanceFlowTypeClearBuy), BizNo: bizNo,
			Amount:    boughtNet,
			CreatedAt: now,
		},
	}, nil
}

// isTakerOf 该清算操作对应的订单是否 taker（费率角色判断，与 clearSide 口径一致）
func isTakerOf(row *dao.Trade, op dao.TradeOp) bool {
	switch op {
	case dao.ClearOpSeller:
		return consts.OrderSide(row.TakerSide) == consts.OrderSideAsk
	case dao.ClearOpBuyer:
		return consts.OrderSide(row.TakerSide) == consts.OrderSideBid
	}
	return false
}
