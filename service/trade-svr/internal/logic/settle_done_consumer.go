package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/lua"
	"hybrid-ex/common/mq"
	"hybrid-ex/service/trade-svr/internal/svc"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logc"
)

// settleConsumeRetryInterval 消息处理的进程内重试间隔（瞬时错误）
const settleConsumeRetryInterval = 2 * time.Second

// SettleDoneConsumer 链上批量结算完成消费者：Kafka settle_done → 按 batchId 反查
// settle_batch_tab 得到成交列表 → 逐笔执行链下终态处理：
//   - 结算余额：买卖双方买入腿净额（清算时入 pending_available）pending → settled
//     （lua.Settle，幂等键 tradeId:SELLER_SETTLE / tradeId:BUYER_SETTLE）
//   - 成交状态：trade_tab.settle_status 置已结算（MarkSettled 幂等）
//   - 订单状态：成交双方订单若已 FILLED（全部额度消耗完）→ Redis 状态流转 SETTLED
//     （mark_order_settled Lua；PARTIAL_FILLED/CANCELED 不流转）
//   - 流水：SETTLE_SELL / SETTLE_BUY 两条资金转移流水（InsertClaim 幂等）
//
// at-least-once：处理成功才 commit；幂等由 settle_status + Lua 幂等键 + 流水唯一键
// 三层兜底，重复消息逐笔短路跳过
type SettleDoneConsumer struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	tradeDAO dao.TradeDAO
	batchDAO dao.SettleBatchDAO
	orderDAO dao.OrderDAO
	consumer mq.IConsumer
	// makerRate/takerRate 手续费率（结算净额重算口径与清算 clearSide 一致）
	makerRate, takerRate decimal.Decimal
	// idemTTL Lua Settle 幂等键 TTL（复用清算配置）
	idemTTL time.Duration
}

func NewSettleDoneConsumer(ctx context.Context, svcCtx *svc.ServiceContext,
	tradeDAO dao.TradeDAO, batchDAO dao.SettleBatchDAO, orderDAO dao.OrderDAO) (*SettleDoneConsumer, error) {
	consumer, err := mq.NewKafkaGroupConsumer(ctx, svcCtx.Config.Kafka.Brokers,
		svcCtx.Config.Kafka.SettleDoneTopic, svcCtx.Config.Kafka.SettleDoneGroup)
	if err != nil {
		return nil, fmt.Errorf("new kafka consumer: %w", err)
	}
	makerRate, err := decimal.NewFromString(svcCtx.Config.Clear.MakerFeeRate)
	if err != nil {
		return nil, fmt.Errorf("parse maker fee rate %q: %w", svcCtx.Config.Clear.MakerFeeRate, err)
	}
	takerRate, err := decimal.NewFromString(svcCtx.Config.Clear.TakerFeeRate)
	if err != nil {
		return nil, fmt.Errorf("parse taker fee rate %q: %w", svcCtx.Config.Clear.TakerFeeRate, err)
	}
	return &SettleDoneConsumer{
		ctx:       ctx,
		svcCtx:    svcCtx,
		tradeDAO:  tradeDAO,
		batchDAO:  batchDAO,
		orderDAO:  orderDAO,
		consumer:  consumer,
		makerRate: makerRate,
		takerRate: takerRate,
		idemTTL:   svcCtx.Config.Clear.IdemTTL,
	}, nil
}

// Start 启动消费循环（后台协程），ctx 取消后退出
func (s *SettleDoneConsumer) Start(ctx context.Context) {
	s.ctx = ctx
	go s.loop()
}

func (s *SettleDoneConsumer) loop() {
	logc.Infof(s.ctx, "settle done consumer started, topic: %v, group: %v",
		s.svcCtx.Config.Kafka.SettleDoneTopic, s.svcCtx.Config.Kafka.SettleDoneGroup)
	defer s.consumer.Close()
	for {
		select {
		case <-s.ctx.Done():
			logc.Infof(s.ctx, "settle done consumer stopped")
			return
		default:
		}
		msg, err := s.consumer.Fetch(s.ctx)
		if err != nil {
			if s.ctx.Err() == nil {
				logc.Errorf(s.ctx, "settle done consumer fetch err: %v", err)
			}
			continue
		}
		if msg == nil {
			continue
		}
		if err := s.handleWithRetry(s.ctx, msg); err != nil {
			if s.ctx.Err() != nil {
				return
			}
		}
	}
}

func (s *SettleDoneConsumer) handleWithRetry(ctx context.Context, msg *mq.MqMessage) error {
	var done mq.SettleDoneMessage
	if err := json.Unmarshal(msg.Value, &done); err != nil {
		logc.Errorf(ctx, "settle done consumer bad msg, drop, err: %v", err)
		return s.commit(ctx, msg)
	}
	if done.BatchId == "" {
		logc.Errorf(ctx, "settle done consumer msg missing batchId, drop")
		return s.commit(ctx, msg)
	}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.handle(ctx, &done); err != nil {
			logc.Errorf(ctx, "settle done consumer handle err: %v, batchId: %v, retry in %v",
				err, done.BatchId, settleConsumeRetryInterval)
			sleepCtx(ctx, settleConsumeRetryInterval)
			continue
		}
		return s.commit(ctx, msg)
	}
}

// handle 处理一个结算批次：反查成交列表后逐笔终态处理
func (s *SettleDoneConsumer) handle(ctx context.Context, done *mq.SettleDoneMessage) error {
	batch, err := s.batchDAO.FindByBatchId(ctx, done.BatchId)
	if err != nil {
		// 组批未落库却收到结算事件：数据链路异常（上链侧未走组批落库），告警人工
		logc.Errorf(ctx, "TRADE SETTLE MANUAL FIX REQUIRED: batch not found, batchId: %v, tx: %v",
			done.BatchId, done.TxHash)
		return nil
	}
	tradeIds, err := dao.ParseSettleBatchTradeIds(batch.TradeIds)
	if err != nil {
		return fmt.Errorf("parse batch trade ids, batchId %s: %w", done.BatchId, err)
	}
	if int64(len(tradeIds)) != done.Count {
		logc.Errorf(ctx, "WARN: batch count mismatch, batchId: %v, db: %v, chain: %v",
			done.BatchId, len(tradeIds), done.Count)
	}
	for _, tradeId := range tradeIds {
		if err := s.settleOneTrade(ctx, tradeId, done); err != nil {
			return err
		}
	}
	// 批次回填链上确认时间（事件块时间，展示层取真实结算时间；旧消息无此字段回退本地时间）
	settledAtMs := done.TimestampMs
	if settledAtMs == 0 {
		settledAtMs = time.Now().UnixMilli()
	}
	if err := s.batchDAO.MarkConfirmed(ctx, done.BatchId, settledAtMs); err != nil {
		return fmt.Errorf("mark batch confirmed, batchId %s: %w", done.BatchId, err)
	}
	logc.Infof(ctx, "batch settled, batchId: %v, trades: %v, tx: %v",
		done.BatchId, len(tradeIds), done.TxHash)
	return nil
}

// settleOneTrade 单笔成交的链下终态处理（幂等）：
// 结算余额（两侧买入腿净额 pending→settled）→ 成交状态 → 订单状态 → 流水
func (s *SettleDoneConsumer) settleOneTrade(ctx context.Context, tradeId int64,
	done *mq.SettleDoneMessage) error {
	row, err := s.tradeDAO.FindByTradeID(ctx, tradeId)
	if err != nil {
		// 成交行缺失（batch_tab 有映射但 trade_tab 无行）：数据链路异常，告警人工
		logc.Errorf(ctx, "TRADE SETTLE MANUAL FIX REQUIRED: trade row missing, tradeId: %v, batchId: %v",
			tradeId, done.BatchId)
		return nil
	}
	if consts.TradeSettleStatus(row.SettleStatus) == consts.TradeSettleStatusSettled {
		return nil // 重复结算事件：已终态，短路跳过
	}
	if consts.TradeClearStatus(row.ClearStatus) != consts.TradeClearStatusCleared {
		// 链上已结算但链下清算未完成：数据链路异常（上链前提是清算完成），告警人工
		logc.Errorf(ctx, "TRADE SETTLE MANUAL FIX REQUIRED: trade not cleared, tradeId: %v, batchId: %v",
			tradeId, done.BatchId)
		return nil
	}
	base, quote, err := splitMarket(row.Market)
	if err != nil {
		logc.Errorf(ctx, "TRADE SETTLE MANUAL FIX REQUIRED: bad market, tradeId: %v, market: %v",
			tradeId, row.Market)
		return nil
	}
	// 两侧买入腿净额重算（口径与清算 clearSide 一致：按 taker/maker 角色费率）
	sellerWallet, sellerNet, sellerToken := s.settleLegOf(row, dao.ClearOpSeller, base, quote)
	buyerWallet, buyerNet, buyerToken := s.settleLegOf(row, dao.ClearOpBuyer, base, quote)

	// 结算余额（pending → settled），幂等键 tradeId:SELLER_SETTLE / BUYER_SETTLE
	sellerIdem := fmt.Sprintf("%d:SELLER_SETTLE", tradeId)
	buyerIdem := fmt.Sprintf("%d:BUYER_SETTLE", tradeId)
	if err := lua.Settle(ctx, s.svcCtx.Rdb,
		fmt.Sprintf(consts.RedisKeyBalance, sellerWallet, sellerToken),
		sellerNet, sellerIdem, s.idemTTL); err != nil {
		return fmt.Errorf("settle seller balance, tradeId %d: %w", tradeId, err)
	}
	if err := lua.Settle(ctx, s.svcCtx.Rdb,
		fmt.Sprintf(consts.RedisKeyBalance, buyerWallet, buyerToken),
		buyerNet, buyerIdem, s.idemTTL); err != nil {
		return fmt.Errorf("settle buyer balance, tradeId %d: %w", tradeId, err)
	}

	// 流水：资金转移（pending → settled 总量不变），InsertClaim 幂等
	flowDAO := dao.NewBalanceFlowDAO(s.svcCtx.Db)
	now := time.Now()
	flows := []*dao.BalanceFlow{
		{Wallet: sellerWallet, Token: sellerToken,
			BizType: string(consts.BalanceFlowTypeSettleSell), BizNo: sellerIdem,
			Amount: sellerNet, CreatedAt: now},
		{Wallet: buyerWallet, Token: buyerToken,
			BizType: string(consts.BalanceFlowTypeSettleBuy), BizNo: buyerIdem,
			Amount: buyerNet, CreatedAt: now},
	}
	for _, f := range flows {
		if _, err := flowDAO.InsertClaim(ctx, f); err != nil {
			return fmt.Errorf("insert settle flow, tradeId %d bizType %s: %w", tradeId, f.BizType, err)
		}
	}

	// 订单状态：全部额度消耗完（FILLED）→ Redis 流转 SETTLED（链上终局标记）
	if row.TakerRemain.Sign() == 0 {
		if _, err := lua.MarkOrderSettled(ctx, s.svcCtx.Rdb,
			fmt.Sprintf(consts.RedisKeyOrder, row.TakerWallet, row.TakerOrderID)); err != nil {
			return fmt.Errorf("mark taker order settled, tradeId %d: %w", tradeId, err)
		}
	}
	if row.MakerRemain.Sign() == 0 {
		if _, err := lua.MarkOrderSettled(ctx, s.svcCtx.Rdb,
			fmt.Sprintf(consts.RedisKeyOrder, row.MakerWallet, row.MakerOrderID)); err != nil {
			return fmt.Errorf("mark maker order settled, tradeId %d: %w", tradeId, err)
		}
	}

	// 成交状态置链上已结算并回填归属批次（幂等，重复结算事件 settle_status 条件更新短路）
	if err := s.tradeDAO.MarkSettled(ctx, tradeId, done.BatchId); err != nil {
		return fmt.Errorf("mark trade settled, tradeId %d: %w", tradeId, err)
	}
	logc.Infof(ctx, "trade settled, tradeId: %v, seller: %v %v, buyer: %v %v",
		tradeId, sellerWallet, sellerNet.String(), buyerWallet, buyerNet.String())
	return nil
}

// settleLegOf 重算一侧清算的买入腿净额（口径与清算 clearSide 一致：收到额按
// taker/maker 角色费率扣手续费），返回 钱包/净额/买入 token
func (s *SettleDoneConsumer) settleLegOf(row *dao.Trade, op dao.TradeOp,
	base, quote string) (string, decimal.Decimal, string) {
	var wallet string
	var received decimal.Decimal
	var receivedToken string
	switch op {
	case dao.ClearOpSeller:
		wallet, _ = sellerOf(row)
		received, receivedToken = row.QuoteAmount, quote
	case dao.ClearOpBuyer:
		wallet, _ = buyerOf(row)
		received, receivedToken = row.Amount, base
	}
	rate := s.makerRate
	if isTakerOf(row, op) {
		rate = s.takerRate
	}
	return wallet, received.Sub(received.Mul(rate)), receivedToken
}

// commit 提交消息位移
func (s *SettleDoneConsumer) commit(ctx context.Context, msg *mq.MqMessage) error {
	if err := s.consumer.Commit(ctx, msg); err != nil {
		return fmt.Errorf("commit settle done msg offset %d: %w", msg.Offset, err)
	}
	return nil
}
