package logic

import (
	"context"
	"encoding/json"
	"errors"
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

// withdrawFailedConsumeRetryInterval 消息处理的进程内重试间隔（瞬时错误）
const withdrawFailedConsumeRetryInterval = 2 * time.Second

// errWithdrawFailedDuplicate 解冻流水占位冲突：重复消息，事务回滚后直接跳过
var errWithdrawFailedDuplicate = errors.New("withdraw unfreeze already done")

// WithdrawFailedConsumer 常规提现失败解冻消费者：Kafka withdraw_failed（chain-svr
// 提交器标记 FAILED 后发，key=wallet）→ 自动解冻（settled_frozen → settled_available
// 回补）+ WITHDRAW_UNFREEZE 流水，资金退回可用余额。
// at-least-once + DB 优先幂等（与 WithdrawDoneConsumer 同构）：一个 DB 事务内
// 「解冻流水占位 → Redis 解冻 → 提交/回滚」；提现单状态由提交器先行置 FAILED，
// 消费侧只做资金回补，不再改单状态
type WithdrawFailedConsumer struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	consumer mq.IConsumer
	// idemTTL Redis 解冻幂等键 TTL（复用清算配置的 IdemTTL）
	idemTTL time.Duration
}

// NewWithdrawFailedConsumer 构造提现失败解冻消费者（Kafka 消费组模式）
func NewWithdrawFailedConsumer(ctx context.Context, svcCtx *svc.ServiceContext) (*WithdrawFailedConsumer, error) {
	consumer, err := mq.NewKafkaGroupConsumer(ctx, svcCtx.Config.Kafka.Brokers,
		svcCtx.Config.Kafka.WithdrawFailedTopic, svcCtx.Config.Kafka.WithdrawFailedGroup)
	if err != nil {
		return nil, fmt.Errorf("new kafka consumer: %w", err)
	}
	return &WithdrawFailedConsumer{
		ctx:      ctx,
		svcCtx:   svcCtx,
		consumer: consumer,
		idemTTL:  svcCtx.Config.Clear.IdemTTL,
	}, nil
}

// Start 启动消费循环（后台协程），ctx 取消后退出
func (s *WithdrawFailedConsumer) Start(ctx context.Context) {
	s.ctx = ctx
	go s.loop()
}

func (s *WithdrawFailedConsumer) loop() {
	logc.Infof(s.ctx, "withdraw failed consumer started, topic: %v, group: %v",
		s.svcCtx.Config.Kafka.WithdrawFailedTopic, s.svcCtx.Config.Kafka.WithdrawFailedGroup)
	defer s.consumer.Close()
	for {
		select {
		case <-s.ctx.Done():
			logc.Infof(s.ctx, "withdraw failed consumer stopped")
			return
		default:
		}
		msg, err := s.consumer.Fetch(s.ctx)
		if err != nil {
			if s.ctx.Err() == nil {
				logc.Errorf(s.ctx, "withdraw failed consumer fetch err: %v", err)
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

// handleWithRetry 处理一条提现失败消息：瞬时错误进程内退避重试（不 commit），
// 消息损坏告警丢弃并 commit，避免堵塞分区
func (s *WithdrawFailedConsumer) handleWithRetry(ctx context.Context, msg *mq.MqMessage) error {
	var failed mq.WithdrawFailedMessage
	if err := json.Unmarshal(msg.Value, &failed); err != nil {
		logc.Errorf(ctx, "withdraw failed consumer bad msg, drop, err: %v", err)
		return s.commit(ctx, msg)
	}
	if failed.Wallet == "" || failed.WithdrawId == "" {
		logc.Errorf(ctx, "withdraw failed consumer msg missing wallet/withdrawId, drop")
		return s.commit(ctx, msg)
	}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.handle(ctx, &failed); err != nil {
			logc.Errorf(ctx, "withdraw failed consumer handle err: %v, withdrawId: %v, retry in %v",
				err, failed.WithdrawId, withdrawFailedConsumeRetryInterval)
			sleepCtx(ctx, withdrawFailedConsumeRetryInterval)
			continue
		}
		return s.commit(ctx, msg)
	}
}

// handle 处理一笔提现失败解冻
func (s *WithdrawFailedConsumer) handle(ctx context.Context, failed *mq.WithdrawFailedMessage) error {
	row, err := dao.NewWithdrawDAO(s.svcCtx.Db).FindById(ctx, failed.WithdrawId)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			logc.Errorf(ctx, "WITHDRAW MANUAL FIX REQUIRED: withdraw row not found, withdrawId: %v, tx: %v",
				failed.WithdrawId, failed.TxHash)
			return nil
		}
		return fmt.Errorf("find withdraw %s: %w", failed.WithdrawId, err)
	}
	// 状态防御：只有 FAILED（提交器已终态标记）才解冻；重复消息单已解冻由
	// 流水唯一键短路。卡在 SUBMITTING 的单不产生失败消息（提交器卡单告警人工）
	if consts.WithdrawStatus(row.Status) != consts.WithdrawStatusFailed {
		logc.Errorf(ctx, "withdraw failed msg for non-FAILED row, skip, withdrawId: %v, status: %v",
			row.WithdrawID, consts.WithdrawStatus(row.Status).String())
		return nil
	}

	txErr := s.svcCtx.Db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// WITHDRAW_UNFREEZE 流水占位：解冻回补 available，记正数
		flow := &dao.BalanceFlow{
			Wallet:      row.Wallet,
			Token:       row.Token,
			BizType:     string(consts.BalanceFlowTypeWithdrawUnfreeze),
			BizNo:       row.WithdrawID,
			Amount:      row.Amount,
			TxHash:      failed.TxHash,
			BlockNumber: 0,
			CreatedAt:   time.Now(),
		}
		inserted, err := dao.NewBalanceFlowDAO(tx).InsertClaim(ctx, flow)
		if err != nil {
			return err
		}
		if !inserted {
			return errWithdrawFailedDuplicate
		}
		// Redis 解冻：settled_frozen → settled_available（幂等键 = withdrawId:FAIL）
		balKey := fmt.Sprintf(consts.RedisKeyBalance, row.Wallet, row.Token)
		if err := lua.Unfreeze(ctx, s.svcCtx.Rdb, balKey, lua.FieldSettledFrozen,
			row.Amount, row.WithdrawID+":FAIL", s.idemTTL); err != nil {
			return fmt.Errorf("unfreeze for withdraw %s: %w", row.WithdrawID, err)
		}
		return nil
	})
	if errors.Is(txErr, errWithdrawFailedDuplicate) {
		logc.Debugf(ctx, "withdraw unfreeze already done, skip, withdrawId: %v", row.WithdrawID)
		return nil
	}
	if txErr != nil {
		return fmt.Errorf("withdraw unfreeze, wallet: %v, token: %v, amount: %v, withdrawId: %v, err: %w",
			row.Wallet, row.Token, row.Amount.String(), row.WithdrawID, txErr)
	}
	logc.Infof(ctx, "withdraw failed unfrozen, wallet: %v, token: %v, amount: %v, withdrawId: %v, reason: %v, tx: %v",
		row.Wallet, row.Token, row.Amount.String(), row.WithdrawID, failed.Reason, failed.TxHash)
	return nil
}

// commit 提交消息位移
func (s *WithdrawFailedConsumer) commit(ctx context.Context, msg *mq.MqMessage) error {
	if err := s.consumer.Commit(ctx, msg); err != nil {
		return fmt.Errorf("commit withdraw failed msg offset %d: %w", msg.Offset, err)
	}
	return nil
}
