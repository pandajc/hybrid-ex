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

// withdrawDoneConsumeRetryInterval 消息处理的进程内重试间隔（瞬时错误）
const withdrawDoneConsumeRetryInterval = 2 * time.Second

// errWithdrawDoneDuplicate 流水占位冲突/提现单已终态：重复消息，事务回滚后直接跳过
var errWithdrawDoneDuplicate = errors.New("withdraw already done")

// WithdrawDoneConsumer 常规提现链上确认消费者：Kafka withdraw_done（key=wallet，
// 同钱包保序）→ 提现单置 DONE → Redis 实扣（settled_frozen 消耗）→ WITHDRAW 流水。
// at-least-once：处理成功才 commit，瞬时错误进程内退避重试。
// 幂等（DB 优先，与 BalanceFlowConsumer 同构）：一个 DB 事务内「WITHDRAW 流水占位
// → Redis 实扣 → 提现单条件置 DONE → 提交/回滚」；占位冲突或单已 DONE 直接跳过；
// 「实扣已执行但事务提交失败」窗口由 Redis 幂等键（withdrawId:DONE，TTL 内）兜底
type WithdrawDoneConsumer struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	consumer mq.IConsumer
	// idemTTL Redis 实扣幂等键 TTL（复用清算配置的 IdemTTL）
	idemTTL time.Duration
}

// NewWithdrawDoneConsumer 构造提现确认消费者（Kafka 消费组模式）
func NewWithdrawDoneConsumer(ctx context.Context, svcCtx *svc.ServiceContext) (*WithdrawDoneConsumer, error) {
	consumer, err := mq.NewKafkaGroupConsumer(ctx, svcCtx.Config.Kafka.Brokers,
		svcCtx.Config.Kafka.WithdrawDoneTopic, svcCtx.Config.Kafka.WithdrawDoneGroup)
	if err != nil {
		return nil, fmt.Errorf("new kafka consumer: %w", err)
	}
	return &WithdrawDoneConsumer{
		ctx:      ctx,
		svcCtx:   svcCtx,
		consumer: consumer,
		idemTTL:  svcCtx.Config.Clear.IdemTTL,
	}, nil
}

// Start 启动消费循环（后台协程），ctx 取消后退出
func (s *WithdrawDoneConsumer) Start(ctx context.Context) {
	s.ctx = ctx
	go s.loop()
}

func (s *WithdrawDoneConsumer) loop() {
	logc.Infof(s.ctx, "withdraw done consumer started, topic: %v, group: %v",
		s.svcCtx.Config.Kafka.WithdrawDoneTopic, s.svcCtx.Config.Kafka.WithdrawDoneGroup)
	defer s.consumer.Close()
	for {
		select {
		case <-s.ctx.Done():
			logc.Infof(s.ctx, "withdraw done consumer stopped")
			return
		default:
		}
		msg, err := s.consumer.Fetch(s.ctx)
		if err != nil {
			if s.ctx.Err() == nil {
				logc.Errorf(s.ctx, "withdraw done consumer fetch err: %v", err)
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

// handleWithRetry 处理一条提现确认消息：瞬时错误进程内退避重试（不 commit），
// 消息损坏告警丢弃并 commit，避免堵塞分区
func (s *WithdrawDoneConsumer) handleWithRetry(ctx context.Context, msg *mq.MqMessage) error {
	var done mq.WithdrawDoneMessage
	if err := json.Unmarshal(msg.Value, &done); err != nil {
		logc.Errorf(ctx, "withdraw done consumer bad msg, drop, err: %v", err)
		return s.commit(ctx, msg)
	}
	if done.Wallet == "" || done.WithdrawId == "" {
		logc.Errorf(ctx, "withdraw done consumer msg missing wallet/withdrawId, drop")
		return s.commit(ctx, msg)
	}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.handle(ctx, &done); err != nil {
			logc.Errorf(ctx, "withdraw done consumer handle err: %v, withdrawId: %v, retry in %v",
				err, done.WithdrawId, withdrawDoneConsumeRetryInterval)
			sleepCtx(ctx, withdrawDoneConsumeRetryInterval)
			continue
		}
		return s.commit(ctx, msg)
	}
}

// handle 处理一笔链上提现确认
func (s *WithdrawDoneConsumer) handle(ctx context.Context, done *mq.WithdrawDoneMessage) error {
	row, err := dao.NewWithdrawDAO(s.svcCtx.Db).FindById(ctx, done.WithdrawId)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// 事件先于提现单（数据链路异常：未走下单冻结直接上链）或 DB 丢行，告警人工
			logc.Errorf(ctx, "WITHDRAW MANUAL FIX REQUIRED: withdraw row not found, withdrawId: %v, tx: %v",
				done.WithdrawId, done.TxHash)
			return nil
		}
		return fmt.Errorf("find withdraw %s: %w", done.WithdrawId, err)
	}
	if consts.WithdrawStatus(row.Status) == consts.WithdrawStatusDone {
		return nil // 重复事件：已终态，短路跳过
	}
	// 事件与提现单归一性防御：单号精确关联下不该出现，出现说明数据链路被绕过
	if row.Wallet != done.Wallet || row.Token != done.Token {
		logc.Errorf(ctx, "WITHDRAW MANUAL FIX REQUIRED: event/row mismatch, withdrawId: %v, row: %v/%v, event: %v/%v",
			done.WithdrawId, row.Wallet, row.Token, done.Wallet, done.Token)
		return nil
	}
	if row.Amount.String() != done.Amount.String() {
		// 金额不一致：以提现单为实扣依据（冻结额），事件金额差异告警人工核对
		logc.Errorf(ctx, "WITHDRAW MANUAL FIX REQUIRED: amount mismatch, withdrawId: %v, row: %v, event: %v",
			done.WithdrawId, row.Amount.String(), done.Amount.String())
		return nil
	}

	txErr := s.svcCtx.Db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// WITHDRAW 流水占位：实扣 frozen 消耗，口径同 CLEAR_SELL 记负数
		flow := &dao.BalanceFlow{
			Wallet:      row.Wallet,
			Token:       row.Token,
			BizType:     string(consts.BalanceFlowTypeWithdraw),
			BizNo:       row.WithdrawID,
			Amount:      row.Amount.Neg(),
			TxHash:      done.TxHash,
			BlockNumber: done.BlockNumber,
			CreatedAt:   time.Now(),
		}
		inserted, err := dao.NewBalanceFlowDAO(tx).InsertClaim(ctx, flow)
		if err != nil {
			return err
		}
		if !inserted {
			return errWithdrawDoneDuplicate
		}
		// Redis 实扣：settled_frozen 消耗（幂等键 = withdrawId:DONE）
		balKey := fmt.Sprintf(consts.RedisKeyBalance, row.Wallet, row.Token)
		if err := lua.Debit(ctx, s.svcCtx.Rdb, balKey, lua.FieldSettledFrozen,
			row.Amount, row.WithdrawID+":DONE", s.idemTTL); err != nil {
			return fmt.Errorf("debit frozen for withdraw %s: %w", row.WithdrawID, err)
		}
		// 提现单条件置 DONE（SUBMITTING/SUBMITTED → DONE）；false = 并发已终态或状态异常
		marked, err := dao.NewWithdrawDAO(tx).MarkDone(ctx, row.WithdrawID)
		if err != nil {
			return err
		}
		if !marked {
			return errWithdrawDoneDuplicate
		}
		return nil
	})
	if errors.Is(txErr, errWithdrawDoneDuplicate) {
		logc.Debugf(ctx, "withdraw already done, skip, withdrawId: %v", row.WithdrawID)
		return nil
	}
	if txErr != nil {
		return fmt.Errorf("withdraw done, wallet: %v, token: %v, amount: %v, withdrawId: %v, err: %w",
			row.Wallet, row.Token, row.Amount.String(), row.WithdrawID, txErr)
	}
	logc.Infof(ctx, "withdraw done, wallet: %v, token: %v, amount: %v, withdrawId: %v, tx: %v",
		row.Wallet, row.Token, row.Amount.String(), row.WithdrawID, done.TxHash)
	return nil
}

// commit 提交消息位移
func (s *WithdrawDoneConsumer) commit(ctx context.Context, msg *mq.MqMessage) error {
	if err := s.consumer.Commit(ctx, msg); err != nil {
		return fmt.Errorf("commit withdraw done msg offset %d: %w", msg.Offset, err)
	}
	return nil
}
