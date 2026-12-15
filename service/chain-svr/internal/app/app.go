// Package app chain-svr 应用装配与启动：组合 config/scanner，由 internal/di 统一装配。
package app

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"hybrid-ex/service/chain-svr/internal/config"
	"hybrid-ex/service/chain-svr/internal/logic"

	"github.com/zeromicro/go-zero/core/logc"
)

// App chain-svr 应用：链上交互后台任务服务（当前只有已清算成交扫描组批）
type App struct {
	config  *config.Config
	scanner *logic.SettlementScanner
}

func NewApp(config *config.Config, scanner *logic.SettlementScanner) *App {
	return &App{
		config:  config,
		scanner: scanner,
	}
}

// Run 启动扫描循环并阻塞等待退出信号（无 rpc server，纯后台任务服务）
func (a *App) Run(ctx context.Context) error {
	a.scanner.Start(ctx)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	logc.Infof(ctx, "chain-svr shutting down")
	return nil
}
