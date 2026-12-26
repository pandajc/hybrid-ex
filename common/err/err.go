// Package err 统一业务错误定义与归类。错误码分段：
//
//	0      成功
//	400xx  参数错误（入参非法，用户可修正）
//	401xx  登录态错误（未登录/挑战失效/登录签名不符）
//	410xx  交易业务错误（余额不足/签名验签失败/订单不存在等，属正常业务拒绝）
//	500xx  系统错误（内部/上游，细节只进日志，对外固定兜底文案）
//
// 对外（HTTP 响应）永远只透出 Code + Msg（友好短文案），cause（内部原因链）
// 仅通过 Error() 进日志——任何错误都不允许把程序细节/堆栈暴露给前端。
// 用法：调用方 import 别名 xerr（包名 err 与惯用局部变量同名，避免遮蔽）。
package err

import (
	"errors"
	"fmt"
	"net/http"
)

// Code 业务错误码
type Code int

const (
	CodeOK Code = 0

	// 400xx 参数错误
	CodeInvalidParam Code = 40000

	// 401xx 登录态错误
	CodeUnauthorized       Code = 40100 // 未登录 / JWT 失效
	CodeInvalidChallenge   Code = 40101 // 登录挑战失效（过期/已用/地址不匹配）
	CodeBadLoginSignature  Code = 40102 // 登录签名验签失败
	CodeBadOrderSignature  Code = 41003 // 下单/撤单签名验签失败
	CodeSignatureExpired   Code = 41004 // 签名过期
	CodeBizRejected        Code = 41000 // 未细分的业务拒绝
	CodeInsufficientBal    Code = 41001 // 余额不足以冻结
	CodeDuplicateRequest   Code = 41002 // 重复请求（nonce/幂等冲突）
	CodeOrderNotFound      Code = 41005 // 订单不存在
	CodeMarketNotSupported Code = 41006 // 市场未开放
	CodeLimitExceeded      Code = 41008 // 限额/挂单数超限
	CodeAccountFrozen      Code = 41009 // 账户被冻结
	CodeTokenNotOnboarded  Code = 41010 // token 未上线

	// 500xx 系统错误
	CodeInternal Code = 50000 // 内部错误（兜底）
	CodeUpstream Code = 50100 // 下游服务不可用/超时
)

// defaultMsg 各错误码的对外兜底文案（英文，dashboard 面向用户；业务错误
// 可用 New 覆盖为更具体的文案，但不得携带内部细节）
var defaultMsg = map[Code]string{
	CodeOK:                 "ok",
	CodeInvalidParam:       "Invalid request parameters",
	CodeUnauthorized:       "Sign in required",
	CodeInvalidChallenge:   "Login challenge expired, please retry sign-in",
	CodeBadLoginSignature:  "Signature verification failed",
	CodeBadOrderSignature:  "Order signature verification failed",
	CodeBizRejected:        "Request rejected by business rules",
	CodeInsufficientBal:    "Insufficient balance for this order",
	CodeDuplicateRequest:   "Duplicate request",
	CodeSignatureExpired:   "Signature expired, please try again",
	CodeOrderNotFound:      "Order not found",
	CodeMarketNotSupported: "Market is not supported",
	CodeLimitExceeded:      "Request exceeds the allowed limit",
	CodeAccountFrozen:      "Account is frozen, please contact support",
	CodeTokenNotOnboarded:  "Token is not supported",
	CodeInternal:           "System is busy, please try again later",
	CodeUpstream:           "Service temporarily unavailable, please try again later",
}

// MsgOf 错误码对外文案（未知码按系统错误兜底）
func MsgOf(c Code) string {
	if m, ok := defaultMsg[c]; ok {
		return m
	}
	return defaultMsg[CodeInternal]
}

// HTTPStatus 错误码段 → HTTP 状态码（语义化；前端以 body.code 为准）
func (c Code) HTTPStatus() int {
	switch {
	case c == CodeOK:
		return http.StatusOK
	case c >= 40000 && c < 40100:
		return http.StatusBadRequest
	case c >= 40100 && c < 40200:
		return http.StatusUnauthorized
	case c >= 41000 && c < 50000:
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}

// Error 统一错误类型：Msg 对外，cause 只进日志
type Error struct {
	Code  Code
	Msg   string // 对外友好文案（可覆盖 defaultMsg，禁止携带内部细节）
	cause error  // 内部原因链，仅日志
}

func (e *Error) Error() string {
	if e.cause == nil {
		return fmt.Sprintf("code=%d msg=%s", e.Code, e.Msg)
	}
	return fmt.Sprintf("code=%d msg=%s cause=%v", e.Code, e.Msg, e.cause)
}

func (e *Error) Unwrap() error { return e.cause }

// New 显式构造（code 的默认文案 + 自定义对外文案）
func New(code Code, msg string) *Error {
	if msg == "" {
		msg = MsgOf(code)
	}
	return &Error{Code: code, Msg: msg}
}

// NewCause 构造带内部原因的错误（cause 仅日志）
func NewCause(code Code, msg string, cause error) *Error {
	e := New(code, msg)
	e.cause = cause
	return e
}

// Param 参数错误快捷构造（msg 对外，应描述用户可修正的点）
func Param(format string, a ...any) *Error {
	return New(CodeInvalidParam, fmt.Sprintf(format, a...))
}

// Internal 系统错误快捷构造：对外固定兜底文案，cause 只进日志。
// 一切未知错误最终都归到这里——不外泄内部细节
func Internal(cause error) *Error {
	return NewCause(CodeInternal, "", cause)
}

// From 归一任意 error 为 *Error：已是 *Error 原样返回；其余视为系统错误
// （内部细节不外泄）。gRPC 状态错误的归类在网关侧的 mapper 完成
func From(e error) *Error {
	if e == nil {
		return nil
	}
	var biz *Error
	if errors.As(e, &biz) {
		return biz
	}
	return Internal(e)
}
