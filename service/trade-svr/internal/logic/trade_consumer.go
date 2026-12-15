package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/mq"
	"hybrid-ex/service/trade-svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logc"
)

// tradeConsumeRetryInterval 消息处理的进程内重试间隔（瞬时错误）
const tradeConsumeRetryInterval = 2 * time.Second

// TradeConsumer 成交消息消费者：Kafka match_trade → 幂等落库 trade_tab →
// 订单回写 → 清算续作 → commit。at-least-once：处理成功才 commit，
// 瞬时错误进程内退避重试（消息不前移），确定性失败记录 FAILED 后 commit，
// 由补偿扫描（ClearCompensator）重试。
type TradeConsumer struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	tradeDAO dao.TradeDAO
	orderDAO dao.OrderDAO
	clearing *TradeClearing
	consumer mq.IConsumer
}

func NewTradeConsumer(ctx context.Context, svcCtx *svc.ServiceContext, tradeDAO dao.TradeDAO,
	opDAO dao.ClearOpDAO, orderDAO dao.OrderDAO) (*TradeConsumer, error) {
	consumer, err := mq.NewKafkaGroupConsumer(ctx, svcCtx.Config.Kafka.Brokers,
		svcCtx.Config.Kafka.TradeTopic, svcCtx.Config.Kafka.TradeGroup)
	if err != nil {
		return nil, fmt.Errorf("new kafka consumer: %w", err)
	}
	clearing, err := NewTradeClearing(ctx, svcCtx, tradeDAO, opDAO, orderDAO)
	if err != nil {
		return nil, err
	}
	return &TradeConsumer{
		ctx:      ctx,
		svcCtx:   svcCtx,
		tradeDAO: tradeDAO,
		orderDAO: orderDAO,
		clearing: clearing,
		consumer: consumer,
	}, nil
}

// Start 启动消费循环（后台协程），ctx 取消后退出
func (s *TradeConsumer) Start(ctx context.Context) {
	s.ctx = ctx
	go s.loop()
}


func (s *TradeConsumer) loop() {
	logc.Infof(s.ctx, "trade consumer started, topic: %s, group: %s",
		s.svcCtx.Config.Kafka.TradeTopic, s.svcCtx.Config.Kafka.TradeGroup)
	defer s.consumer.Close()
	for {
		select {
		case <-s.ctx.Done():
			logc.Infof(s.ctx, "trade consumer stopped")
			return
		default:
		}
		msg, err := s.consumer.Fetch(s.ctx)
		if err != nil {
			if s.ctx.Err() == nil {
				logc.Errorf(s.ctx, "trade consumer fetch err: %v", err)
			}
			continue
		}
		if msg == nil {
			continue
		}
		if err := s.handleWithRetry(s.ctx, msg); err != nil {
			// 仅 ctx 取消时返回错误；commit 失败打日志后继续（at-least-once，重投幂等兜底）
			if s.ctx.Err() != nil {
				return
			}
		}
	}
}

// handleWithRetry 处理一条成交消息：瞬时错误进程内退避重试（消息不 commit 不前移），
// 确定性失败已在 clearing.Resume 内记录 FAILED，handle 成功后 commit；
// 消息损坏或缺订单对无法去重的直接告警丢弃（commit 跳过），避免堵塞分区。
func (s *TradeConsumer) handleWithRetry(ctx context.Context, msg *mq.MqMessage) error {
	var trade mq.TradeMessage
	if err := json.Unmarshal(msg.Value, &trade); err != nil {
		logc.Errorf(ctx, "trade consumer bad msg, drop, err: %v", err)
		return s.commit(ctx, msg)
	}
	if trade.TakerOrderID == "" || trade.MakerOrderID == "" {
		logc.Errorf(ctx, "trade consumer msg missing order pair, drop, tradeId: %v", trade.TradeID)
		return s.commit(ctx, msg)
	}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.handle(ctx, &trade); err != nil {
			logc.Errorf(ctx, "trade consumer handle err: %v, tradeId: %v, retry in %v",
				err, trade.TradeID, tradeConsumeRetryInterval)
			sleepCtx(ctx, tradeConsumeRetryInterval)
			continue
		}
		return s.commit(ctx, msg)
	}
}

// handle 处理一笔成交：幂等落库（主键/订单对唯一键冲突即回查已有行）→
// 总状态已是清算完成则为重复消息短路跳过 → 否则续作清算。
func (s *TradeConsumer) handle(ctx context.Context, trade *mq.TradeMessage) error {
	now := time.Now()
	rec := &dao.Trade{
		// clear_status 初始为清算中，清算推进由 TradeClearing 维护
		TradeID:      trade.TradeID,
		Market:       trade.Market,
		Price:        trade.Price,
		Amount:       trade.Amount,
		QuoteAmount:  trade.QuoteAmount,
		TakerOrderID: trade.TakerOrderID,
		TakerWallet:  trade.TakerWallet,
		TakerSide:    int16(trade.TakerSide),
		TakerRemain:  trade.TakerRemain,
		MakerOrderID: trade.MakerOrderID,
		MakerWallet:  trade.MakerWallet,
		MakerSide:    int16(trade.MakerSide),
		MakerRemain:  trade.MakerRemain,
		TradeTime:    trade.TradeTime,
		ClearStatus:  int16(consts.TradeClearStatusClearing),
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.tradeDAO.Insert(ctx, rec); err != nil {
		return fmt.Errorf("insert trade %d: %w", trade.TradeID, err)
	}
	row, err := s.tradeDAO.FindByTakerMaker(ctx, trade.TakerOrderID, trade.MakerOrderID)
	if err != nil {
		return fmt.Errorf("find trade by order pair %s/%s: %w", trade.TakerOrderID, trade.MakerOrderID, err)
	}
	switch consts.TradeClearStatus(row.ClearStatus) {
	case consts.TradeClearStatusCleared:
		// 重复消息：本笔成交已清算完毕，短路跳过
		logc.Debugf(ctx, "trade already cleared, skip, tradeId: %v", row.TradeID)
		return nil
	case consts.TradeClearStatusFailed:
		// 业务性失败待人工：清算执行器已告警，消费端不再重试，短路跳过（照常 commit）
		logc.Debugf(ctx, "trade clear failed needs manual fix, skip, tradeId: %v", row.TradeID)
		return nil
	}
	return s.clearing.Resume(ctx, row)
}

// commit 提交消息位移
func (s *TradeConsumer) commit(ctx context.Context, msg *mq.MqMessage) error {
	if err := s.consumer.Commit(ctx, msg); err != nil {
		return fmt.Errorf("commit trade msg offset %d: %w", msg.Offset, err)
	}
	return nil
}