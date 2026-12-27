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

	"github.com/zeromicro/go-zero/core/logc"
)

// cancelResultConsumeRetryInterval 消息处理的进程内重试间隔（瞬时错误）
const cancelResultConsumeRetryInterval = 2 * time.Second

// OrderCancelResultConsumer 撮合取消结果消费者：Kafka order_cancel_result →
// FinalizeCancel Lua 解冻冻结记录余量（frozen → available，订单置 CANCELED，删冻结
// 记录）→ DB 订单状态回写 CANCELED → commit。at-least-once：处理成功才 commit；
// 幂等由 FinalizeCancel 的状态/冻结记录判断 + UpdateStatus 幂等兜底。
type OrderCancelResultConsumer struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	orderDAO dao.OrderDAO
	consumer mq.IConsumer
}

func NewOrderCancelResultConsumer(ctx context.Context, svcCtx *svc.ServiceContext,
	orderDAO dao.OrderDAO) (*OrderCancelResultConsumer, error) {
	consumer, err := mq.NewKafkaGroupConsumer(ctx, svcCtx.Config.Kafka.Brokers,
		svcCtx.Config.Kafka.CancelResultTopic, svcCtx.Config.Kafka.CancelResultGroup)
	if err != nil {
		return nil, fmt.Errorf("new kafka consumer: %w", err)
	}
	return &OrderCancelResultConsumer{
		ctx:      ctx,
		svcCtx:   svcCtx,
		orderDAO: orderDAO,
		consumer: consumer,
	}, nil
}

// Start 启动消费循环（后台协程），ctx 取消后退出
func (s *OrderCancelResultConsumer) Start(ctx context.Context) {
	s.ctx = ctx
	go s.loop()
}

func (s *OrderCancelResultConsumer) loop() {
	logc.Infof(s.ctx, "order cancel result consumer started, topic: %v, group: %v",
		s.svcCtx.Config.Kafka.CancelResultTopic, s.svcCtx.Config.Kafka.CancelResultGroup)
	defer s.consumer.Close()
	for {
		select {
		case <-s.ctx.Done():
			logc.Infof(s.ctx, "order cancel result consumer stopped")
			return
		default:
		}
		msg, err := s.consumer.Fetch(s.ctx)
		if err != nil {
			if s.ctx.Err() == nil {
				logc.Errorf(s.ctx, "order cancel result consumer fetch err: %v", err)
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

// handleWithRetry 处理一条取消结果消息：瞬时错误进程内退避重试（消息不 commit），
// 消息损坏告警丢弃并 commit
func (s *OrderCancelResultConsumer) handleWithRetry(ctx context.Context, msg *mq.MqMessage) error {
	var result mq.CancelResultMessage
	if err := json.Unmarshal(msg.Value, &result); err != nil {
		logc.Errorf(ctx, "order cancel result consumer bad msg, drop, err: %v", err)
		return s.commit(ctx, msg)
	}
	if result.OrderId == "" || result.Wallet == "" {
		logc.Errorf(ctx, "order cancel result consumer msg missing order/wallet, drop")
		return s.commit(ctx, msg)
	}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.handle(ctx, &result); err != nil {
			logc.Errorf(ctx, "order cancel result consumer handle err: %v, orderId: %v, retry in %v",
				err, result.OrderId, cancelResultConsumeRetryInterval)
			sleepCtx(ctx, cancelResultConsumeRetryInterval)
			continue
		}
		return s.commit(ctx, msg)
	}
}

// handle 解冻 + 回写订单状态：
//  1. 读冻结记录取 token 拼余额 key（记录不存在说明已解冻过，重复结果消息直接跳过）
//  2. FinalizeCancel Lua：解冻冻结余量（frozen → available）、订单置 CANCELED、删冻结记录
//  3. DB 订单状态回写 CANCELED（撮合确认取消的订单必已 relay 落库；未落库的取消
//     走不到这里——PENDING 直接取消在 cancel_order Lua 内闭环）
func (s *OrderCancelResultConsumer) handle(ctx context.Context, result *mq.CancelResultMessage) error {
	wallet, orderId := result.Wallet, result.OrderId
	freezeKey := fmt.Sprintf(consts.RedisKeyOrderFreeze, wallet, orderId)
	orderKey := fmt.Sprintf(consts.RedisKeyOrder, wallet, orderId)
	token, err := s.svcCtx.Rdb.HgetCtx(ctx, freezeKey, "token")
	if err != nil {
		return fmt.Errorf("hget freeze token %s: %w", freezeKey, err)
	}
	if token == "" {
		// 冻结记录不存在：已解冻过（重复结果消息）或订单从未冻结（异常），告警跳过
		logc.Errorf(ctx, "cancel result freeze record missing, skip, orderId: %v, wallet: %v", orderId, wallet)
		return nil
	}
	balanceKey := fmt.Sprintf(consts.RedisKeyBalance, wallet, token)
	finalizeResult, err := lua.FinalizeCancel(ctx, s.svcCtx.Rdb, balanceKey, freezeKey, orderKey,
		fmt.Sprintf(consts.RedisKeyUserPending, wallet),
		consts.RedisKeyGlobalPending,
		fmt.Sprintf(consts.RedisKeyUserOpenOrders, wallet),
		orderId)
	if err != nil {
		return fmt.Errorf("finalize cancel, orderId: %s: %w", orderId, err)
	}
	if finalizeResult == "filled_skip" {
		// 取消与成交竞态：订单已成交终态（撮合侧不在簿的晚到回执），终态不可
		// 改写成 CANCELED——同 mark_order_traded 对 CANCELED 的保护语义
		logc.Infof(ctx, "cancel result skipped, order already filled, orderId: %v, wallet: %v",
			orderId, wallet)
		return nil
	}
	if err := s.orderDAO.UpdateStatus(ctx, orderId, consts.OrderStatusCanceled); err != nil {
		return fmt.Errorf("update order status, orderId: %s: %w", orderId, err)
	}
	logc.Infof(ctx, "order cancel finalized, wallet: %v, orderId: %v, result: %v", wallet, orderId, finalizeResult)
	return nil
}

// commit 提交消息位移
func (s *OrderCancelResultConsumer) commit(ctx context.Context, msg *mq.MqMessage) error {
	if err := s.consumer.Commit(ctx, msg); err != nil {
		return fmt.Errorf("commit cancel result msg offset %d: %w", msg.Offset, err)
	}
	return nil
}
