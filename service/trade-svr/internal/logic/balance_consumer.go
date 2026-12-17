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
	"gorm.io/gorm"
)

// balanceConsumeRetryInterval 消息处理的进程内重试间隔（瞬时错误）
const balanceConsumeRetryInterval = 2 * time.Second

// BalanceFlowConsumer 链上充值流水消费者：Kafka balance_flow →
// DB 流水占位（(biz_type,biz_no) 唯一键幂等）→ Redis 充值入账（settled_available）→ commit。
// at-least-once：处理成功才 commit，瞬时错误进程内退避重试（消息不前移）。
// 幂等模型与 TradeClearing 一致（DB 优先）：
//   - 占位行随事务提交生效，行存在即入账成功；
//   - 「Redis 已入账但事务提交失败」的中断窗口由 Redis 幂等键（幂等键=bizNo，TTL 内）
//     兜底：续作时占位重新插入成功 → 重复 FCall 命中幂等键不重复入账 → 事务提交。
type BalanceFlowConsumer struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	flowDAO  dao.BalanceFlowDAO
	consumer mq.IConsumer
	// idemTTL Redis 入账幂等键 TTL（复用清算配置的 IdemTTL，需覆盖重试窗口）
	idemTTL time.Duration
}

// NewBalanceFlowConsumer 构造充值流水消费者（Kafka 消费组模式）
func NewBalanceFlowConsumer(ctx context.Context, svcCtx *svc.ServiceContext,
	flowDAO dao.BalanceFlowDAO) (*BalanceFlowConsumer, error) {
	consumer, err := mq.NewKafkaGroupConsumer(ctx, svcCtx.Config.Kafka.Brokers,
		svcCtx.Config.Kafka.FlowTopic, svcCtx.Config.Kafka.FlowGroup)
	if err != nil {
		return nil, fmt.Errorf("new kafka consumer: %w", err)
	}
	return &BalanceFlowConsumer{
		ctx:      ctx,
		svcCtx:   svcCtx,
		flowDAO:  flowDAO,
		consumer: consumer,
		idemTTL:  svcCtx.Config.Clear.IdemTTL,
	}, nil
}

// Start 启动消费循环（后台协程），ctx 取消后退出
func (s *BalanceFlowConsumer) Start(ctx context.Context) {
	s.ctx = ctx
	go s.loop()
}

func (s *BalanceFlowConsumer) loop() {
	logc.Infof(s.ctx, "balance flow consumer started, topic: %v, group: %v",
		s.svcCtx.Config.Kafka.FlowTopic, s.svcCtx.Config.Kafka.FlowGroup)
	defer s.consumer.Close()
	for {
		select {
		case <-s.ctx.Done():
			logc.Infof(s.ctx, "balance flow consumer stopped")
			return
		default:
		}
		msg, err := s.consumer.Fetch(s.ctx)
		if err != nil {
			if s.ctx.Err() == nil {
				logc.Errorf(s.ctx, "balance flow consumer fetch err: %v", err)
			}
			continue
		}
		if msg == nil {
			continue
		}
		if err := s.handleWithRetry(s.ctx, msg); err != nil {
			// 仅 ctx 取消时返回错误；commit 失败打日志后继续（at-least-once 幂等兜底）
			if s.ctx.Err() != nil {
				return
			}
		}
	}
}

// handleWithRetry 处理一条充值流水消息：瞬时错误进程内退避重试（消息不 commit），
// 消息损坏（无法反序列化）告警丢弃并 commit，避免堵塞分区
func (s *BalanceFlowConsumer) handleWithRetry(ctx context.Context, msg *mq.MqMessage) error {
	var flow mq.DepositMessage
	if err := json.Unmarshal(msg.Value, &flow); err != nil {
		logc.Errorf(ctx, "balance flow consumer bad msg, drop, err: %v", err)
		return s.commit(ctx, msg)
	}
	if flow.Wallet == "" || flow.Token == "" {
		logc.Errorf(ctx, "balance flow consumer msg missing wallet/token, drop, bizNo: %v", flow.BizNo())
		return s.commit(ctx, msg)
	}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.handle(ctx, &flow); err != nil {
			logc.Errorf(ctx, "balance flow consumer handle err: %v, bizNo: %v, retry in %v",
				err, flow.BizNo(), balanceConsumeRetryInterval)
			sleepCtx(ctx, balanceConsumeRetryInterval)
			continue
		}
		return s.commit(ctx, msg)
	}
}

// handle 处理一条充值流水：一个 DB 事务内「流水占位插入 → Redis 充值入账 → 提交/回滚」。
//   - 占位冲突（流水已存在）：重复消息，直接结束（不重复入账）
//   - 入账成功：占位行随事务提交生效 —— 行存在即充值完成
//   - 瞬时错误：整事务回滚，消息不 commit，Kafka 重投
func (s *BalanceFlowConsumer) handle(ctx context.Context, flow *mq.DepositMessage) error {
	txErr := s.svcCtx.Db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		flowTx := dao.NewBalanceFlowDAO(tx)
		rec := &dao.BalanceFlow{
			Wallet:      flow.Wallet,
			Token:       flow.Token,
			BizType:     string(consts.BalanceFlowTypeDeposit),
			BizNo:       flow.BizNo(),
			Amount:      flow.Amount,
			TxHash:      flow.TxHash,
			BlockNumber: flow.BlockNumber,
		}
		inserted, err := flowTx.InsertClaim(ctx, rec)
		if err != nil {
			return err
		}
		if !inserted {
			// 流水已存在（重复消息）：行存在即充值完成，直接结束
			logc.Debugf(ctx, "balance flow already credited, skip, bizNo: %v", flow.BizNo())
			return nil
		}
		// Redis 入账：settled_available += amount，幂等键 = bizNo（txHash:logIndex）
		balKey := fmt.Sprintf(consts.RedisKeyBalance, flow.Wallet, flow.Token)
		return lua.Deposit(ctx, s.svcCtx.Rdb, balKey, lua.FieldSettledAvailable,
			flow.Amount, flow.BizNo(), s.idemTTL,
		)
	})
	if txErr != nil {
		return fmt.Errorf("deposit credit, wallet: %v, token: %v, amount: %v, err: %w",
			flow.Wallet, flow.Token, flow.Amount.String(), txErr)
	}
	logc.Infof(ctx, "deposit credited, wallet: %v, token: %v, amount: %v, tx: %v",
		flow.Wallet, flow.Token, flow.Amount.String(), flow.TxHash)
	return nil
}

// commit 提交消息位移
func (s *BalanceFlowConsumer) commit(ctx context.Context, msg *mq.MqMessage) error {
	if err := s.consumer.Commit(ctx, msg); err != nil {
		return fmt.Errorf("commit flow msg offset %d: %w", msg.Offset, err)
	}
	return nil
}
