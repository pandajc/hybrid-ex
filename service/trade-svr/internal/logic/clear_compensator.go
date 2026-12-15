package logic

import (
	"context"
	"time"

	"hybrid-ex/common/dao"
	"hybrid-ex/service/trade-svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logc"
)

// ClearCompensator 补偿扫描器：周期扫描 trade_tab 中存在未完成清算操作的行
// （updated_at 早于 StaleThreshold，避开消费者正在处理的行），续作清算。
// 覆盖两类场景：
//   - FAILED 行（确定性失败，如冻结不足）：按 MaxRetry 上限重试
//   - PENDING 卡死行（消息丢失等极端场景）：直接续作
//
// 与消费重投并发处理同一行时，Lua 幂等键（TTL 内）保证清算不重复执行，
// DB 状态条件更新保证状态不回退。
type ClearCompensator struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	tradeDAO dao.TradeDAO
	clearing *TradeClearing
}

func NewClearCompensator(ctx context.Context, svcCtx *svc.ServiceContext, tradeDAO dao.TradeDAO,
	opDAO dao.ClearOpDAO, orderDAO dao.OrderDAO) (*ClearCompensator, error) {
	clearing, err := NewTradeClearing(ctx, svcCtx, tradeDAO, opDAO, orderDAO)
	if err != nil {
		return nil, err
	}
	return &ClearCompensator{
		ctx:      ctx,
		svcCtx:   svcCtx,
		tradeDAO: tradeDAO,
		clearing: clearing,
	}, nil
}

// Start 启动补偿扫描循环（后台协程），ctx 取消后退出
func (c *ClearCompensator) Start(ctx context.Context) {
	c.ctx = ctx
	go c.loop()
}

func (c *ClearCompensator) loop() {
	logc.Infof(c.ctx, "clear compensator started, interval: %v", c.svcCtx.Config.Clear.ScanInterval)
	for {
		select {
		case <-c.ctx.Done():
			logc.Infof(c.ctx, "clear compensator stopped")
			return
		case <-time.After(c.svcCtx.Config.Clear.ScanInterval):
		}
		c.scan()
	}
}

// scan 单轮补偿：按成交总状态捞取清算中且超过 stale 阈值的成交续作；
// 瞬时错误跳过本轮下次再试；单操作重试达到上限时由 runOp 内告警跳过（待人工处理）
func (c *ClearCompensator) scan() {
	ctx := c.ctx
	staleBefore := time.Now().Add(-c.svcCtx.Config.Clear.StaleThreshold)
	rows, err := c.tradeDAO.FindUnclearTrades(ctx, staleBefore, c.svcCtx.Config.Clear.ScanBatch)
	if err != nil {
		logc.Errorf(ctx, "clear compensator find unclear trades err: %v", err)
		return
	}
	if len(rows) == 0 {
		return
	}
	logc.Infof(ctx, "clear compensator found %d unclear trades", len(rows))
	for _, row := range rows {
		if err := c.clearing.Resume(ctx, row); err != nil {
			logc.Errorf(ctx, "clear compensator resume err: %v, tradeId: %v", err, row.TradeID)
			continue
		}
		logc.Infof(ctx, "clear compensated, tradeId: %v", row.TradeID)
	}
}
