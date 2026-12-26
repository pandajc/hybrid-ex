// Package di chain-svr 依赖装配：config → ServiceContext（db 全局资源）→
// DAO（接口绑定）→ logic/app。
// kessoku 编译期生成注入器，修改本文件后运行：go generate ./internal/di/
package di

//go:generate go tool github.com/mazrean/kessoku/cmd/kessoku $GOFILE

import (
	"flag"
	"os"

	"hybrid-ex/common/dao"
	"hybrid-ex/common/envcfg"
	"hybrid-ex/service/chain-svr/internal/app"
	"hybrid-ex/service/chain-svr/internal/config"
	"hybrid-ex/service/chain-svr/internal/logic"
	"hybrid-ex/service/chain-svr/internal/svc"

	"github.com/mazrean/kessoku"
	"github.com/zeromicro/go-zero/core/conf"
)

// NewConfig 解析 -f 指定的配置文件。私钥不在 yaml 中：先加载 .env（向上查找
// 仓库根，见 .env.example），yaml 留空时回退环境变量 OPERATOR_PRIVATE_KEY
// （真实环境变量优先于 .env，部署系统注入覆盖）
func NewConfig() (*config.Config, error) {
	configFile := flag.String("f", "etc/chainsvr.yaml", "the config file")
	flag.Parse()
	if err := envcfg.Load(); err != nil {
		return nil, err
	}
	var c config.Config
	if err := conf.Load(*configFile, &c); err != nil {
		return nil, err
	}
	if c.Chain.OperatorPrivateKey == "" {
		c.Chain.OperatorPrivateKey = os.Getenv("OPERATOR_PRIVATE_KEY")
	}
	return &c, nil
}

var _ = kessoku.Inject[*app.App](
	"InitializeApp",
	kessoku.Provide(NewConfig),
	kessoku.Provide(svc.NewServiceContext),
	// 展开 ServiceContext 字段（Config/Db）作为独立依赖，供 dao.NewTradeDAO 取 *gorm.DB
	kessoku.Struct[*svc.ServiceContext](),
	kessoku.Bind[dao.TradeDAO](kessoku.Provide(dao.NewTradeDAO)),
	kessoku.Bind[dao.BlockScanDAO](kessoku.Provide(dao.NewBlockScanDAO)),
	kessoku.Bind[dao.TokenDAO](kessoku.Provide(dao.NewTokenDAO)),
	kessoku.Bind[dao.SettleBatchDAO](kessoku.Provide(dao.NewSettleBatchDAO)),
	kessoku.Bind[dao.WithdrawDAO](kessoku.Provide(dao.NewWithdrawDAO)),
	kessoku.Provide(logic.NewSettlementScanner),
	kessoku.Provide(logic.NewBlockScanner),
	kessoku.Provide(logic.NewWithdrawSubmitter),
	kessoku.Provide(app.NewApp),
)
