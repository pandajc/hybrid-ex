// Package di trade-svr 依赖装配：config → ServiceContext（redis/db 全局资源）→
// DAO（接口绑定）→ logic/server → App。
// kessoku 编译期生成注入器，修改本文件后运行：go generate ./internal/di/
package di

//go:generate go tool github.com/mazrean/kessoku/cmd/kessoku $GOFILE

import (
	"flag"

	"hybrid-ex/common/dao"
	"hybrid-ex/service/trade-svr/internal/app"
	"hybrid-ex/service/trade-svr/internal/config"
	"hybrid-ex/service/trade-svr/internal/logic"
	"hybrid-ex/service/trade-svr/internal/server"
	"hybrid-ex/service/trade-svr/internal/svc"

	"github.com/mazrean/kessoku"
	"github.com/zeromicro/go-zero/core/conf"
)

// NewConfig 解析 -f 指定的配置文件
func NewConfig() (*config.Config, error) {
	configFile := flag.String("f", "etc/tradesvr.yaml", "the config file")
	flag.Parse()
	var c config.Config
	if err := conf.Load(*configFile, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

var _ = kessoku.Inject[*app.App](
	"InitializeApp",
	kessoku.Provide(NewConfig),
	kessoku.Provide(svc.NewServiceContext),
	// 展开 ServiceContext 字段（Config/Rdb/Db）作为独立依赖，供 dao.NewOrderDAO 取 *gorm.DB
	kessoku.Struct[*svc.ServiceContext](),
	// DAO 绑定为接口，logic 构造函数只依赖接口
	kessoku.Bind[dao.OrderDAO](kessoku.Provide(dao.NewOrderDAO)),
	kessoku.Bind[dao.TradeDAO](kessoku.Provide(dao.NewTradeDAO)),
	kessoku.Bind[dao.ClearOpDAO](kessoku.Provide(dao.NewClearOpDAO)),
	kessoku.Bind[dao.BalanceFlowDAO](kessoku.Provide(dao.NewBalanceFlowDAO)),
	kessoku.Bind[dao.SettleBatchDAO](kessoku.Provide(dao.NewSettleBatchDAO)),
	kessoku.Bind[dao.TokenDAO](kessoku.Provide(dao.NewTokenDAO)),
	kessoku.Provide(logic.NewOutboxRelay),
	kessoku.Provide(logic.NewTradeConsumer),
	kessoku.Provide(logic.NewClearCompensator),
	kessoku.Provide(logic.NewBalanceFlowConsumer),
	kessoku.Provide(logic.NewForceWithdrawConsumer),
	kessoku.Provide(logic.NewOrderCancelResultConsumer),
	kessoku.Provide(logic.NewSettleDoneConsumer),
	kessoku.Provide(logic.NewWithdrawDoneConsumer),
	kessoku.Provide(logic.NewWithdrawFailedConsumer),
	kessoku.Provide(logic.NewOrderReconciler),
	kessoku.Provide(server.NewTradeSvrServer),
	kessoku.Provide(server.NewSigVerifyInterceptor),
	kessoku.Provide(app.NewApp),
)
