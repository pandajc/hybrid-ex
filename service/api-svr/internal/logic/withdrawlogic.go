// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package logic

import (
	"context"
	"fmt"

	"hybrid-ex/service/api-svr/internal/svc"
	"hybrid-ex/service/api-svr/internal/types"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/metadata"
)

// CtxKeyWallet 登录钱包地址的 context key（handler 从 JWT 登录态注入，
// logic 读取后以 gRPC metadata 透传 trade-svr）
type CtxKeyWallet struct{}

// WalletFromCtx handler 注入的登录钱包地址（JWT claims.address）
func WalletFromCtx(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(CtxKeyWallet{}).(string)
	return v, ok && v != ""
}

type WithdrawLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewWithdrawLogic(ctx context.Context, svcCtx *svc.ServiceContext) *WithdrawLogic {
	return &WithdrawLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// Withdraw 转发 trade-svr Withdraw：wallet 以 gRPC metadata 传递（与 trade-svr 的
// WalletFromContext 对齐），签名/单号/金额在 body 原样透传
func (l *WithdrawLogic) Withdraw(req *types.WithdrawReq) (*types.WithdrawResp, error) {
	wallet, ok := WalletFromCtx(l.ctx)
	if !ok {
		return nil, fmt.Errorf("wallet not found in context")
	}
	rpcResp, err := l.svcCtx.TradeSvr.Withdraw(
		metadata.AppendToOutgoingContext(l.ctx, "wallet", wallet),
		&trade_svr.WithdrawRequest{
			Token:      req.Token,
			Amount:     req.Amount,
			WithdrawId: req.WithdrawId,
			ExpireAt:   req.ExpireAt,
			Signature:  req.Signature,
		})
	if err != nil {
		return nil, fmt.Errorf("tradesvr Withdraw: %w", err)
	}
	return &types.WithdrawResp{
		WithdrawId: rpcResp.WithdrawId,
		Status:     rpcResp.Status,
	}, nil
}
