// Package app trade-svr 应用装配与启动：组合 config/server/relay，
// 由 internal/di 统一装配。
package app

import (
	"context"
	"fmt"

	"hybrid-ex/service/trade-svr/internal/config"
	"hybrid-ex/service/trade-svr/internal/logic"
	"hybrid-ex/service/trade-svr/internal/server"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

// App trade-svr 应用：持有装配完成的组件，Run 启动后台组件与 rpc server
type App struct {
	config *config.Config
	server *server.TradeSvrServer
	relay  *logic.OutboxRelay
	// tradeConsumer 成交消息消费者（match_trade → 落库清算）
	tradeConsumer *logic.TradeConsumer
	// compensator 清算补偿扫描器
	compensator *logic.ClearCompensator
	// flowConsumer 链上充值流水消费者（balance_flow → 流水表 + Redis 入账）
	flowConsumer *logic.BalanceFlowConsumer
	// fwConsumer 强制提现申请消费者（force_withdraw → 冻结用户 + 撤单）
	fwConsumer *logic.ForceWithdrawConsumer
	// cancelResultConsumer 撮合取消结果消费者（order_cancel_result → 解冻 + 状态回写）
	cancelResultConsumer *logic.OrderCancelResultConsumer
	// settleDoneConsumer 链上批量结算完成消费者（settle_done → 终态处理）
	settleDoneConsumer *logic.SettleDoneConsumer
	// withdrawDoneConsumer 常规提现链上确认消费者（withdraw_done → 实扣 + DONE 终态）
	withdrawDoneConsumer *logic.WithdrawDoneConsumer
	// withdrawFailedConsumer 常规提现失败解冻消费者（withdraw_failed → 自动解冻）
	withdrawFailedConsumer *logic.WithdrawFailedConsumer
	// reconciler 订单对账器（DB ↔ Redis 一致性周期扫描，差异打告警日志）
	reconciler *logic.OrderReconciler
	// sigInterceptor 下单/撤单用户签名验签拦截器（internal/server.NewSigVerifyInterceptor）
	sigInterceptor grpc.UnaryServerInterceptor
}

func NewApp(config *config.Config, server *server.TradeSvrServer, relay *logic.OutboxRelay,
	tradeConsumer *logic.TradeConsumer, compensator *logic.ClearCompensator,
	flowConsumer *logic.BalanceFlowConsumer, fwConsumer *logic.ForceWithdrawConsumer,
	cancelResultConsumer *logic.OrderCancelResultConsumer,
	settleDoneConsumer *logic.SettleDoneConsumer,
	withdrawDoneConsumer *logic.WithdrawDoneConsumer,
	withdrawFailedConsumer *logic.WithdrawFailedConsumer,
	reconciler *logic.OrderReconciler,
	sigInterceptor grpc.UnaryServerInterceptor) *App {
	return &App{
		config:                 config,
		server:                 server,
		relay:                  relay,
		tradeConsumer:          tradeConsumer,
		compensator:            compensator,
		flowConsumer:           flowConsumer,
		fwConsumer:             fwConsumer,
		cancelResultConsumer:   cancelResultConsumer,
		settleDoneConsumer:     settleDoneConsumer,
		withdrawDoneConsumer:   withdrawDoneConsumer,
		withdrawFailedConsumer: withdrawFailedConsumer,
		reconciler:             reconciler,
		sigInterceptor:         sigInterceptor,
	}
}

// Run 启动 outbox relay、成交消费与清算补偿等后台循环与 rpc server（阻塞）
func (a *App) Run(ctx context.Context) error {
	// outbox relay：消费订单 pending list → 落库 → 投递撮合 MQ
	a.relay.Start(ctx)
	// 成交消费：消费撮合成交消息 → 落库清算
	a.tradeConsumer.Start(ctx)
	// 清算补偿：周期扫描未完成清算的成交续作
	a.compensator.Start(ctx)
	// 充值流水消费：链上充值 → 流水表 + Redis 入账
	a.flowConsumer.Start(ctx)
	// 强制提现申请消费：冻结用户 + 撤销全部未终态订单
	a.fwConsumer.Start(ctx)
	// 取消结果消费：撮合确认取消 → 解冻冻结余量 + Redis/DB 状态回写
	a.cancelResultConsumer.Start(ctx)
	// 链上结算消费：批量结算事件 → 结算余额/成交状态/订单状态/流水
	a.settleDoneConsumer.Start(ctx)
	// 常规提现确认消费：链上提现事件 → Redis 实扣 + 流水 + 提现单终态
	a.withdrawDoneConsumer.Start(ctx)
	// 常规提现失败消费：提交失败 → 自动解冻 + 解冻流水
	a.withdrawFailedConsumer.Start(ctx)
	// 订单对账：DB ↔ Redis 一致性周期扫描，差异持续超 grace 打告警日志
	a.reconciler.Start(ctx)

	s := zrpc.MustNewServer(a.config.RpcServerConf, func(grpcServer *grpc.Server) {
		trade_svr.RegisterTradeSvrServer(grpcServer, a.server)
		if a.config.Mode == service.DevMode || a.config.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()
	// 下单/撤单入口的用户签名验签（EIP-712 恢复地址比对 metadata wallet）
	s.AddUnaryInterceptors(a.sigInterceptor)
	fmt.Printf("Starting rpc server at %s...\n", a.config.ListenOn)
	s.Start()
	return nil
}
