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

// forceWithdrawConsumeRetryInterval 消息处理的进程内重试间隔（瞬时错误）
const forceWithdrawConsumeRetryInterval = 2 * time.Second

// ForceWithdrawConsumer 强制提现申请消费者：Kafka force_withdraw →
// 冻结用户（Redis 永久标记 ex:frozen:{wallet}，下单侧 CreateOrder 检查拒绝）→
// 查询其全部未终态订单逐单发 cancel_order 消息（撮合侧消费取消）→ commit。
// 申请即冻结信号（不等链上延迟到期）。at-least-once：处理成功才 commit，
// 瞬时错误进程内退避重试；幂等由 SET 幂等 + 撤单重复无副作用兜底。
type ForceWithdrawConsumer struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	orderDAO dao.OrderDAO
	consumer mq.IConsumer
}

// NewForceWithdrawConsumer 构造强制提现申请消费者（Kafka 消费组模式 + 撤单生产者）
func NewForceWithdrawConsumer(ctx context.Context, svcCtx *svc.ServiceContext,
	orderDAO dao.OrderDAO) (*ForceWithdrawConsumer, error) {
	consumer, err := mq.NewKafkaGroupConsumer(ctx, svcCtx.Config.Kafka.Brokers,
		svcCtx.Config.Kafka.ForceWithdrawTopic, svcCtx.Config.Kafka.ForceWithdrawGroup)
	if err != nil {
		return nil, fmt.Errorf("new kafka consumer: %w", err)
	}
	return &ForceWithdrawConsumer{
		ctx:      ctx,
		svcCtx:   svcCtx,
		orderDAO: orderDAO,
		consumer: consumer,
	}, nil
}

// Start 启动消费循环（后台协程），ctx 取消后退出
func (s *ForceWithdrawConsumer) Start(ctx context.Context) {
	s.ctx = ctx
	go s.loop()
}

func (s *ForceWithdrawConsumer) loop() {
	logc.Infof(s.ctx, "force withdraw consumer started, topic: %v, group: %v",
		s.svcCtx.Config.Kafka.ForceWithdrawTopic, s.svcCtx.Config.Kafka.ForceWithdrawGroup)
	defer s.consumer.Close()
	for {
		select {
		case <-s.ctx.Done():
			logc.Infof(s.ctx, "force withdraw consumer stopped")
			return
		default:
		}
		msg, err := s.consumer.Fetch(s.ctx)
		if err != nil {
			if s.ctx.Err() == nil {
				logc.Errorf(s.ctx, "force withdraw consumer fetch err: %v", err)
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

// handleWithRetry 处理一条强制提现申请消息：瞬时错误进程内退避重试（消息不 commit），
// 消息损坏告警丢弃并 commit，避免堵塞分区
func (s *ForceWithdrawConsumer) handleWithRetry(ctx context.Context, msg *mq.MqMessage) error {
	var fw mq.ForceWithdrawMessage
	if err := json.Unmarshal(msg.Value, &fw); err != nil {
		logc.Errorf(ctx, "force withdraw consumer bad msg, drop, err: %v", err)
		return s.commit(ctx, msg)
	}
	if fw.Wallet == "" {
		logc.Errorf(ctx, "force withdraw consumer msg missing wallet, drop, tx: %v", fw.TxHash)
		return s.commit(ctx, msg)
	}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.handle(ctx, &fw); err != nil {
			logc.Errorf(ctx, "force withdraw consumer handle err: %v, wallet: %v, retry in %v",
				err, fw.Wallet, forceWithdrawConsumeRetryInterval)
			sleepCtx(ctx, forceWithdrawConsumeRetryInterval)
			continue
		}
		return s.commit(ctx, msg)
	}
}

// handle 冻结用户并撤销全部未终态订单
func (s *ForceWithdrawConsumer) handle(ctx context.Context, fw *mq.ForceWithdrawMessage) error {
	wallet := fw.Wallet
	// 1. 冻结：SET 永久标记（重复执行幂等），解冻需人工删除 key；
	//    下单侧 CreateOrder 检查该标记（统一小写对齐）
	if _, err := s.svcCtx.Rdb.DoCtx(ctx, "set", fmt.Sprintf(consts.RedisKeyUserFrozen, wallet), "1"); err != nil {
		return fmt.Errorf("freeze user %s: %w", wallet, err)
	}
	// 2. 查全部未终态订单（初始 + 未完全成交）
	orders, err := s.orderDAO.FindOpenOrdersByWallet(ctx, wallet)
	if err != nil {
		return fmt.Errorf("find open orders %s: %w", wallet, err)
	}
	// 3. 逐单走统一取消入口（cancel_order Lua 状态分流）：
	//    PENDING → Redis 直接解冻置 CANCELED（订单未进 relay/撮合，无需取消消息）；
	//    RELAYING/SENT → 标记 cancel_requested 压 cancel outbox，由 cancel relay 发
	//    撮合引擎，撮合确认后由取消结果消费解冻
	for _, o := range orders {
		freezeToken, err := freezeTokenOf(&Order{Market: o.Market, Side: consts.OrderSide(o.Side)})
		if err != nil {
			return fmt.Errorf("derive freeze token orderId %s: %w", o.OrderID, err)
		}
		result, err := lua.CancelOrder(ctx, s.svcCtx.Rdb,
			fmt.Sprintf(consts.RedisKeyOrder, o.Wallet, o.OrderID),
			fmt.Sprintf(consts.RedisKeyOrderFreeze, o.Wallet, o.OrderID),
			fmt.Sprintf(consts.RedisKeyBalance, o.Wallet, freezeToken),
			consts.RedisKeyOutboxCancelPending,
			fmt.Sprintf(consts.RedisKeyUserPending, o.Wallet),
			consts.RedisKeyGlobalPending,
			fmt.Sprintf(consts.RedisKeyUserOpenOrders, o.Wallet),
			o.OrderID, o.Wallet)
		if err != nil {
			return fmt.Errorf("cancel order %s: %w", o.OrderID, err)
		}
		logc.Infof(ctx, "force withdraw cancel order, orderId: %v, result: %v", o.OrderID, result)
	}
	logc.Infof(ctx, "force withdraw handled, wallet: %v, tx: %v, openOrders: %v",
		wallet, fw.TxHash, len(orders))
	return nil
}

// commit 提交消息位移
func (s *ForceWithdrawConsumer) commit(ctx context.Context, msg *mq.MqMessage) error {
	if err := s.consumer.Commit(ctx, msg); err != nil {
		return fmt.Errorf("commit force withdraw msg offset %d: %w", msg.Offset, err)
	}
	return nil
}
