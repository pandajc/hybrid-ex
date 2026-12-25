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

type CreateOrderLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCreateOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateOrderLogic {
	return &CreateOrderLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// CreateOrder 转发 trade-svr CreateOrder：wallet 以 gRPC metadata 传递（与
// trade-svr WalletFromContext 对齐），签名验签由 trade-svr 一元拦截器完成，
// 订单字段在 body 原样透传（入签字段不可改动，否则验签失败）
func (l *CreateOrderLogic) CreateOrder(req *types.CreateOrderReq) (*types.OrderResp, error) {
	wallet, ok := WalletFromCtx(l.ctx)
	if !ok {
		return nil, fmt.Errorf("wallet not found in context")
	}
	rpcResp, err := l.svcCtx.TradeSvr.CreateOrder(
		metadata.AppendToOutgoingContext(l.ctx, "wallet", wallet),
		&trade_svr.CreateOrderRequest{
			OrderId:   req.OrderId,
			Market:    req.Market,
			Side:      req.Side,
			Type:      req.Type,
			Price:     req.Price,
			Amount:    req.Amount,
			Nonce:     req.Nonce,
			ExpireAt:  req.ExpireAt,
			Signature: req.Signature,
		})
	if err != nil {
		return nil, fmt.Errorf("tradesvr CreateOrder: %w", err)
	}
	return &types.OrderResp{
		OrderId: rpcResp.OrderId,
		Status:  rpcResp.Status,
	}, nil
}
