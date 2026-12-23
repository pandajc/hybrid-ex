package logic

import (
	"context"
	"encoding/json"
	"fmt"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/lua"
	"hybrid-ex/service/trade-svr/internal/svc"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/zeromicro/go-zero/core/logc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// CancelOrderLogic 取消订单：调用 cancel_order Lua 按订单记录状态原子分流——
//
//	PENDING（relay 未处理）→ Redis 直接解冻冻结余量、置 CANCELED（不进撮合）；
//	RELAYING / SENT → 标记 cancel_requested 并压 cancel outbox pending list，
//	  由 cancel relay 发撮合引擎，撮合确认后由取消结果消费解冻；
//
// 强制提现批量撤单（ForceWithdrawConsumer）复用同一入口
type CancelOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCancelOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CancelOrderLogic {
	return &CancelOrderLogic{ctx: ctx, svcCtx: svcCtx}
}

func (l *CancelOrderLogic) CancelOrder(in *trade_svr.CancelOrderRequest) (*trade_svr.CancelOrderResponse, error) {
	wallet, err := WalletFromContext(l.ctx)
	if err != nil {
		return nil, err
	}
	if in.OrderId == "" {
		return nil, status.Error(codes.InvalidArgument, "order_id is required")
	}
	// 签名校验由 gRPC 验签拦截器完成（internal/server/sigverify.go），
	// 走到这里说明恢复地址与 metadata wallet 一致
	orderKey := fmt.Sprintf(consts.RedisKeyOrder, wallet, in.OrderId)
	record, err := l.svcCtx.Rdb.HgetallCtx(l.ctx, orderKey)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "get order record: %v", err)
	}
	if len(record) == 0 {
		return nil, status.Errorf(codes.NotFound, "order %s not found", in.OrderId)
	}
	var order Order
	if err := json.Unmarshal([]byte(record[orderFieldOrderJSON]), &order); err != nil {
		return nil, status.Errorf(codes.Internal, "unmarshal order_json: %v", err)
	}
	freezeToken, err := freezeTokenOf(&order)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "derive freeze token: %v", err)
	}
	result, err := lua.CancelOrder(l.ctx, l.svcCtx.Rdb,
		orderKey,
		fmt.Sprintf(consts.RedisKeyOrderFreeze, wallet, in.OrderId),
		fmt.Sprintf(consts.RedisKeyBalance, wallet, freezeToken),
		consts.RedisKeyOutboxCancelPending,
		fmt.Sprintf(consts.RedisKeyUserPending, wallet),
		consts.RedisKeyGlobalPending,
		fmt.Sprintf(consts.RedisKeyUserOpenOrders, wallet),
		in.OrderId, wallet)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "cancel order: %v", err)
	}
	logc.Infof(l.ctx, "order canceled, wallet: %v, orderId: %v, result: %v", wallet, in.OrderId, result)
	switch result {
	case "canceled", "duplicate":
		return &trade_svr.CancelOrderResponse{OrderId: in.OrderId, Status: consts.OrderStatusCanceled}, nil
	case "requested":
		return &trade_svr.CancelOrderResponse{OrderId: in.OrderId, Status: consts.OrderStatusCancelRequested}, nil
	case "filled":
		// 完全成交终态不可取消：返回真实状态（幂等，多次请求一致）
		return &trade_svr.CancelOrderResponse{OrderId: in.OrderId, Status: consts.OrderStatusFilled}, nil
	}
	return nil, status.Errorf(codes.Internal, "unexpected cancel result %q", result)
}

// freezeTokenOf 推导订单冻结的 token（与 CreateOrder 冻结口径一致）：
// 卖单冻结 base，买单冻结 quote
func freezeTokenOf(o *Order) (string, error) {
	base, quote, err := splitMarket(o.Market)
	if err != nil {
		return "", err
	}
	if o.Side == consts.OrderSideAsk {
		return base, nil
	}
	return quote, nil
}
