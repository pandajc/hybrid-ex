// sigverify.go trade-svr gRPC 一元拦截器：下单/撤单请求的用户签名验签。
//
// 身份判定以 EIP-712 签名恢复地址为准（与 metadata wallet 比对），metadata
// 中的 wallet 只是声明值。防重放两道：expireAt 过期在此拦截，nonce 防重放
// 在 lua.CreateOrder（链下防重放主防线）。fail-closed：验签器未装配直接拒绝。
// 内部消费路径（force withdraw 等）不经 gRPC，不受影响。
package server

import (
	"context"
	"errors"
	"time"

	"hybrid-ex/common/tradesig"
	"hybrid-ex/service/trade-svr/internal/logic"
	"hybrid-ex/service/trade-svr/internal/svc"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/zeromicro/go-zero/core/logc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// 验签目标方法（proto service trade_svr.Trade_svr 的全路径）
const (
	createOrderMethod = "/trade_svr.Trade_svr/CreateOrder"
	cancelOrderMethod = "/trade_svr.Trade_svr/CancelOrder"
)

// NewSigVerifyInterceptor 用户签名验签拦截器（仅作用于下单/撤单两个入口）
func NewSigVerifyInterceptor(svcCtx *svc.ServiceContext) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if svcCtx == nil || svcCtx.SigSigner == nil {
			return nil, status.Error(codes.Internal, "signature verifier not configured")
		}
		switch info.FullMethod {
		case createOrderMethod:
			if in, ok := req.(*trade_svr.CreateOrderRequest); ok {
				if err := verifyCreateOrderSig(ctx, svcCtx.SigSigner, in); err != nil {
					return nil, err
				}
			}
		case cancelOrderMethod:
			if in, ok := req.(*trade_svr.CancelOrderRequest); ok {
				if err := verifyCancelOrderSig(ctx, svcCtx.SigSigner, in); err != nil {
					return nil, err
				}
			}
		}
		return handler(ctx, req)
	}
}

// verifyCreateOrderSig 验证下单签名：恢复地址 == metadata wallet 且未过期。
// 入参非法（价格/数量解析失败等，tradesig.ParamError）返回 InvalidArgument，
// 与签名本身不符（Unauthenticated）区分——网关侧据此映射参数错误码
func verifyCreateOrderSig(ctx context.Context, signer *tradesig.Signer, in *trade_svr.CreateOrderRequest) error {
	wallet, err := logic.WalletFromContext(ctx)
	if err != nil {
		return err
	}
	err = signer.VerifyOrder(tradesig.OrderParams{
		OrderID:   in.OrderId,
		Wallet:    wallet,
		Market:    in.Market,
		Side:      in.Side,
		OrderType: in.Type,
		Price:     in.Price,
		Amount:    in.Amount,
		Nonce:     in.Nonce,
		ExpireAt:  in.ExpireAt,
	}, in.Signature, time.Now())
	if err != nil {
		var perr *tradesig.ParamError
		if errors.As(err, &perr) {
			logc.Infof(ctx, "create order params invalid, wallet: %v, orderId: %v, err: %v",
				wallet, in.OrderId, err)
			return status.Error(codes.InvalidArgument, perr.Msg)
		}
		logc.Errorf(ctx, "create order signature verify failed, wallet: %v, orderId: %v, err: %v",
			wallet, in.OrderId, err)
		return status.Error(codes.Unauthenticated, "invalid signature: "+err.Error())
	}
	return nil
}

// verifyCancelOrderSig 验证撤单签名：恢复地址 == metadata wallet
func verifyCancelOrderSig(ctx context.Context, signer *tradesig.Signer, in *trade_svr.CancelOrderRequest) error {
	wallet, err := logic.WalletFromContext(ctx)
	if err != nil {
		return err
	}
	err = signer.VerifyCancel(tradesig.CancelParams{
		Wallet:  wallet,
		OrderID: in.OrderId,
	}, in.Signature)
	if err != nil {
		var perr *tradesig.ParamError
		if errors.As(err, &perr) {
			logc.Infof(ctx, "cancel order params invalid, wallet: %v, orderId: %v, err: %v",
				wallet, in.OrderId, err)
			return status.Error(codes.InvalidArgument, perr.Msg)
		}
		logc.Errorf(ctx, "cancel order signature verify failed, wallet: %v, orderId: %v, err: %v",
			wallet, in.OrderId, err)
		return status.Error(codes.Unauthenticated, "invalid signature: "+err.Error())
	}
	return nil
}
