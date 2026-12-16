// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package handler

import (
	"embed"
	"net/http"

	"hybrid-ex/service/api-svr/internal/svc"
)

//go:embed static/index.html
var indexFS embed.FS

var pageBytes, _ = indexFS.ReadFile("static/index.html")

// IndexHandler 直接渲染内置的单页（页面 JS 轮询本服务的 /api/depth）
func IndexHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(pageBytes)
	}
}
