// errors.go 全局响应信封与错误归类。
//
// 响应体统一 {code, msg, data}：
//   - 成功：httpx.SetOkHandler 包装，code=0，msg=ok；
//   - 失败：httpx.SetErrorHandlerCtx 包装，code 为 common/err 错误码，
//     msg 为对外友好文案，data=null；
//
// 错误分级：业务/参数/登录态错误（4xxxx，正常拒绝，info 日志）与系统错误
// （5xxxx，error 日志带 cause）。对外永远只透出 code + msg——cause/内部细节/
// 堆栈只进日志，前端不展示。gRPC 状态错误（trade-svr/match-svr 返回，经
// logic 层 %w 包装）在此统一翻译为业务错误码，logic 层无需逐一改写。
package handler

import (
	"context"
	"errors"
	"strings"

	xerr "hybrid-ex/common/err"

	"github.com/zeromicro/go-zero/core/logc"
	"github.com/zeromicro/go-zero/rest/httpx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// envelope 统一响应信封
type envelope struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data any    `json:"data"`
}

// SetupErrorHandlers 注册全局成功/错误响应包装（apisvr.go 启动时调用一次）
func SetupErrorHandlers() {
	httpx.SetOkHandler(func(_ context.Context, v any) any {
		return envelope{Code: int(xerr.CodeOK), Msg: xerr.MsgOf(xerr.CodeOK), Data: v}
	})
	httpx.SetErrorHandlerCtx(classifyAndEnvelope)
}

// classifyAndEnvelope 任意 error → (HTTP 状态码, 信封体)
func classifyAndEnvelope(ctx context.Context, e error) (int, any) {
	biz := classify(e)
	if biz.Code >= 50000 {
		// 系统错误：日志带完整原因链（含 gRPC 细节），对外只给兜底文案
		logc.Errorf(ctx, "request failed, code: %d, err: %v", biz.Code, biz)
	} else {
		// 业务/参数/登录态拒绝：正常路径，info 短记即可
		logc.Infof(ctx, "request rejected, code: %d, msg: %v, detail: %v", biz.Code, biz.Msg, biz)
	}
	return biz.Code.HTTPStatus(), envelope{Code: int(biz.Code), Msg: biz.Msg, Data: nil}
}

// classify 任意错误 → 业务错误归类：gRPC 状态错误翻译为业务码；已归类的
// *xerr.Error 原样透传；其余按系统错误兜底
func classify(e error) *xerr.Error {
	if biz := mapGrpcError(e); biz != nil {
		return biz
	}
	return xerr.From(e)
}

// grpcStatus 提取错误链中的 gRPC 状态（logic 层 %w 包装过，errors.As 支持）
func grpcStatus(e error) (codes.Code, string, bool) {
	var h interface{ GRPCStatus() *status.Status }
	if !errors.As(e, &h) {
		return codes.OK, "", false
	}
	st := h.GRPCStatus()
	return st.Code(), st.Message(), true
}

// mapGrpcError gRPC 状态错误 → 业务错误码。按 code 段 + 已知 message 归类；
// 未识别的一律按系统错误兜底（不外泄上游细节）。返回 nil 表示非 gRPC 错误
func mapGrpcError(e error) *xerr.Error {
	code, msg, ok := grpcStatus(e)
	if !ok {
		return nil
	}
	switch code {
	case codes.FailedPrecondition:
		switch {
		case strings.Contains(msg, "insufficient balance"):
			return xerr.NewCause(xerr.CodeInsufficientBal, "", e)
		case strings.Contains(msg, "user frozen"):
			return xerr.NewCause(xerr.CodeAccountFrozen, "", e)
		default:
			return xerr.NewCause(xerr.CodeBizRejected, "", e)
		}
	case codes.Unauthenticated:
		if strings.Contains(msg, "signature") {
			return xerr.NewCause(xerr.CodeBadOrderSignature, "", e)
		}
		// metadata 缺 wallet（登录态丢失）等
		return xerr.NewCause(xerr.CodeUnauthorized, "", e)
	case codes.InvalidArgument:
		switch {
		case strings.Contains(msg, "signature expired"):
			return xerr.NewCause(xerr.CodeSignatureExpired, "", e)
		case strings.Contains(msg, "not onboarded"):
			return xerr.NewCause(xerr.CodeTokenNotOnboarded, "", e)
		default:
			// 校验类拒绝的 gRPC message 是服务端编写的用户文案（如市价买最小
			// 粒度守卫带换算说明、字段校验指出可修正点），透传比通用
			// "invalid parameter" 更友好；长度受前端 120 字符上限约束
			return xerr.NewCause(xerr.CodeInvalidParam, msg, e)
		}
	case codes.NotFound:
		return xerr.NewCause(xerr.CodeOrderNotFound, "", e)
	case codes.AlreadyExists:
		return xerr.NewCause(xerr.CodeDuplicateRequest, "", e)
	case codes.ResourceExhausted:
		return xerr.NewCause(xerr.CodeLimitExceeded, "", e)
	case codes.PermissionDenied:
		return xerr.NewCause(xerr.CodeAccountFrozen, "", e)
	case codes.Canceled, codes.DeadlineExceeded, codes.Unavailable:
		return xerr.NewCause(xerr.CodeUpstream, "", e)
	default:
		return xerr.NewCause(xerr.CodeInternal, "", e)
	}
}
