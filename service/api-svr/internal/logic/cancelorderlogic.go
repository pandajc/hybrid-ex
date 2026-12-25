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

type CancelOrderLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCancelOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CancelOrderLogic {
	return &CancelOrderLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// CancelOrder 转发 trade-svr CancelOrder：wallet 以 gRPC metadata 传递，签名
// 验签由 trade-svr 一元拦截器完成；Status 除 CANCELED/CANCEL_REQUESTED 外
// 还可能是 FILLED（下单时已完全成交，终态不可取消，幂等返回真实状态）
func (l *CancelOrderLogic) CancelOrder(req *types.CancelOrderReq) (*types.OrderResp, error) {
	wallet, ok := WalletFromCtx(l.ctx)
	if !ok {
		return nil, fmt.Errorf("wallet not found in context")
	}
	rpcResp, err := l.svcCtx.TradeSvr.CancelOrder(
		metadata.AppendToOutgoingContext(l.ctx, "wallet", wallet),
		&trade_svr.CancelOrderRequest{
			OrderId:   req.OrderId,
			Signature: req.Signature,
		})
	if err != nil {
		return nil, fmt.Errorf("tradesvr CancelOrder: %w", err)
	}
	return &types.OrderResp{
		OrderId: rpcResp.OrderId,
		Status:  rpcResp.Status,
	}, nil
}
