package logic

import (
	"context"

	"hybrid-ex/common/dao"
	"hybrid-ex/service/trade-svr/internal/svc"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetMyOrdersLogic struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	orderDAO dao.OrderDAO
	logx.Logger
}

func NewGetMyOrdersLogic(ctx context.Context, svcCtx *svc.ServiceContext,
	orderDAO dao.OrderDAO) *GetMyOrdersLogic {
	return &GetMyOrdersLogic{
		ctx:      ctx,
		svcCtx:   svcCtx,
		orderDAO: orderDAO,
		Logger:   logx.WithContext(ctx),
	}
}

// GetMyOrders 用户订单列表（order_tab 按 created_at 降序）。wallet 从 gRPC
// metadata 透传（api-svr 由 JWT 登录态写入）
func (l *GetMyOrdersLogic) GetMyOrders(in *trade_svr.MyOrdersReq) (*trade_svr.MyOrdersResp, error) {
	wallet, err := WalletFromContext(l.ctx)
	if err != nil {
		return nil, err
	}
	limit := int(in.Limit)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	orders, err := l.orderDAO.FindRecentByWallet(l.ctx, wallet, in.Market, limit)
	if err != nil {
		return nil, err
	}
	list := make([]*trade_svr.MyOrder, 0, len(orders))
	for _, o := range orders {
		list = append(list, &trade_svr.MyOrder{
			OrderId:      o.OrderID,
			Market:       o.Market,
			Side:         int32(o.Side),
			Type:         int32(o.Type),
			Price:        o.Price.String(),
			Amount:       o.Amount.String(),
			RemainAmount: o.RemainAmount.String(),
			Status:       o.Status,
			CreatedAtMs:  o.CreatedAt.UnixMilli(),
		})
	}
	return &trade_svr.MyOrdersResp{Orders: list}, nil
}
