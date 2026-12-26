// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package main

import (
	"flag"
	"fmt"
	"net/http"

	"hybrid-ex/service/api-svr/internal/config"
	"hybrid-ex/service/api-svr/internal/handler"
	"hybrid-ex/service/api-svr/internal/svc"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/rest"
)

var configFile = flag.String("f", "etc/apisvr.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)

	server := rest.MustNewServer(c.RestConf)
	defer server.Stop()

	// 全局响应信封 {code, msg, data} 与错误归类（业务/系统分级，不外泄内部细节）
	handler.SetupErrorHandlers()

	ctx := svc.NewServiceContext(c)
	handler.RegisterHandlers(server, ctx)
	// 手工路由：登录态（EIP-191 → JWT）与 dashboard 个人数据接口
	handler.RegisterExtraRoutes(server, ctx)
	// 原内嵌可视化页面已迁出为独立前端服务（web/dashboard），根路径重定向
	server.AddRoute(rest.Route{
		Method: http.MethodGet,
		Path:   "/",
		Handler: func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, c.DashboardURL, http.StatusTemporaryRedirect)
		},
	})

	fmt.Printf("Starting server at %s:%d...\n", c.Host, c.Port)
	server.Start()
}
