package logic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/lua"
	"hybrid-ex/service/trade-svr/internal/svc"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logc"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// Order 订单 JSON schema，与 match-svr 的 logic.Order 保持一致（内部包无法直接引用），
// 撮合引擎按此结构反序列化
type Order struct {
	OrderID      string           `json:"order_id"`      // 订单 ID
	Wallet       string           `json:"wallet"`        // 钱包地址
	Market       string           `json:"market"`        // 交易对 (如 TOKENA-TOKENB)
	Side         consts.OrderSide `json:"side"`          // 买/卖
	Type         consts.OrderType `json:"type"`          // 订单类型
	Price        decimal.Decimal  `json:"price"`         // 价格（市价单为 0）
	Amount       decimal.Decimal  `json:"amount"`        // 原始数量
	RemainAmount decimal.Decimal  `json:"remain_amount"` // 剩余数量
	Timestamp    int64            `json:"timestamp"`     // 纳秒
	Sequence     int64            `json:"sequence"`      // 消息序列号（用于幂等性检查，由 outbox relay 分配，todo）
}

type CreateOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCreateOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateOrderLogic {
	return &CreateOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CreateOrderLogic) CreateOrder(in *trade_svr.CreateOrderRequest) (*trade_svr.CreateOrderResponse, error) {
	wallet, err := WalletFromContext(l.ctx)
	if err != nil {
		return nil, err
	}
	if err := validateCreateOrder(in); err != nil {
		return nil, err
	}
	// 用户冻结检查：链上强制提现（forceWithdraw）事件已把用户冻结（ex:frozen:{wallet}），
	// 有标记禁止下单，解冻需人工删除 Redis key
	frozen, err := l.svcCtx.Rdb.ExistsCtx(l.ctx, fmt.Sprintf(consts.RedisKeyUserFrozen, strings.ToLower(wallet)))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "check user frozen: %v", err)
	}
	if frozen {
		return nil, status.Error(codes.FailedPrecondition, "user frozen")
	}

	amount, err := parseDecimal(in.Amount, "amount")
	if err != nil {
		return nil, err
	}
	base, quote, err := splitMarket(in.Market)
	if err != nil {
		return nil, err
	}

	side := sideCode(in.Side)
	orderType := typeCode(in.Type)

	// limit 单必须有正价格（撮合与冻结计算都依赖）
	var price decimal.Decimal
	if orderType == consts.OrderTypeLimit {
		if price, err = parseDecimal(in.Price, "price"); err != nil {
			return nil, err
		}
	}

	// 市价买单额度语义守卫：amount 是 quote 预算（冻结=amount），按深度快照最优
	// 卖价折算出的 base 数量不足最小交易粒度时直接拒绝。小额预算按字面理解
	// （想买 X 个 base）填进来会折算出灰尘级 base（如 0.02 quote @ 50025 →
	// 4e-7 base），成交后全是看不懂的灰尘数字，且灰尘成交正是撮合除法残渣
	// 卡死事故的诱因（引擎已修，但灰尘单本身仍无意义）。取价走 Redis 深度
	// 快照（match-svr 2s 维护，与撮合实盘同源）；快照缺失/无卖盘时跳过校验
	// ——不在此强依赖 match-svr 存活，扫不到对手盘的市价单在撮合层自然不成交
	if orderType == consts.OrderTypeMarket && side == consts.OrderSideBid {
		if bestAsk, ok := bestAskFromSnapshot(l.ctx, l.svcCtx.Rdb, in.Market); ok {
			if implied := amount.Div(bestAsk); implied.LessThan(marketBuyMinBase) {
				return nil, status.Errorf(codes.InvalidArgument,
					"market buy amount too small: %s %s at ask %s buys only %s %s (min %s %s)",
					in.Amount, quote, bestAsk.String(), implied.String(), base, marketBuyMinBase.String(), base)
			}
		}
	}

	// 冻结的 token 与数量：
	// 卖单冻结 base，数量 = amount；
	// 买单冻结 quote：limit 为 price*amount，market 的 amount 视为 quote 支出总额
	var freezeToken string
	var freezeAmount decimal.Decimal
	if side == consts.OrderSideAsk {
		freezeToken = base
		freezeAmount = amount
	} else {
		freezeToken = quote
		if orderType == consts.OrderTypeLimit {
			freezeAmount = price.Mul(amount)
		} else {
			freezeAmount = amount
		}
	}

	// 签名/过期校验由 gRPC 验签拦截器完成（internal/server/sigverify.go），
	// 走到这里说明恢复地址与 wallet 一致且签名未过期
	orderJSON, err := json.Marshal(Order{
		OrderID:      in.OrderId,
		Wallet:       wallet,
		Market:       in.Market,
		Side:         side,
		Type:         orderType,
		Price:        price,
		Amount:       amount,
		RemainAmount: amount,
		Timestamp:    time.Now().UnixNano(),
		Sequence:     0, // 由 outbox relay 分配
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "marshal order: %v", err)
	}

	// 限额配置解析（人读十进制串 → decimal；"0" = 不限制）。配置写错在请求时
	// 报 Internal 暴露问题（go-zero logic 按请求构造，解析成本可忽略）
	userPendingLimit, err := decimal.NewFromString(l.svcCtx.Config.Trade.UserPendingLimit)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "parse user pending limit %q: %v",
			l.svcCtx.Config.Trade.UserPendingLimit, err)
	}
	globalPendingLimit, err := decimal.NewFromString(l.svcCtx.Config.Trade.GlobalPendingLimit)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "parse global pending limit %q: %v",
			l.svcCtx.Config.Trade.GlobalPendingLimit, err)
	}

	// 调用 Redis Function create_order：防重放校验、冻结余额（先 settled 后 pending）、
	// 写订单冻结记录与订单记录、RPUSH outbox pending list 投递撮合
	err = lua.CreateOrder(l.ctx, l.svcCtx.Rdb,
		fmt.Sprintf(consts.RedisKeyBalance, wallet, freezeToken),
		fmt.Sprintf(consts.RedisKeyOrderFreeze, wallet, in.OrderId),
		fmt.Sprintf(consts.RedisKeyNonce, wallet, strconv.FormatUint(in.Nonce, 10)),
		fmt.Sprintf(consts.RedisKeyOrder, wallet, in.OrderId),
		consts.RedisKeyOutboxPending,
		fmt.Sprintf(consts.RedisKeyUserPending, wallet),
		consts.RedisKeyGlobalPending,
		fmt.Sprintf(consts.RedisKeyUserOpenOrders, wallet),
		lua.CreateOrderParams{
			Wallet:             wallet,
			Token:              freezeToken,
			Amount:             freezeAmount,
			OrderID:            in.OrderId,
			FromSettled:        l.svcCtx.Config.Trade.FromSettled,
			OrderJSON:          string(orderJSON),
			ShardID:            l.svcCtx.Config.Trade.ShardID,
			NonceTTL:           l.svcCtx.Config.Trade.NonceTTL,
			UserPendingLimit:   userPendingLimit,
			GlobalPendingLimit: globalPendingLimit,
			MaxOpenOrders:      l.svcCtx.Config.Trade.MaxOpenOrders,
		})
	if err != nil {
		// nonce 重复返回 {ok='duplicate'}，已是成功路径：幂等重试不重复冻结
		if errors.Is(err, lua.ErrInsufficientBalance) {
			return nil, status.Error(codes.FailedPrecondition, "insufficient balance")
		}
		// 限额三检查拒绝（挂单数/user pending/global pending）：客户端可感知的
		// 业务拒绝，映射 FailedPrecondition，错误文案与 Lua 侧一致
		var limitErr *lua.LimitExceededError
		if errors.As(err, &limitErr) {
			return nil, status.Error(codes.FailedPrecondition, limitErr.Error())
		}
		return nil, status.Errorf(codes.Internal, "create order: %v", err)
	}

	logc.Infof(l.ctx, "order created, wallet: %v, orderId: %v, market: %v, freezeToken: %v, freezeAmount: %v",
		wallet, in.OrderId, in.Market, freezeToken, freezeAmount.String())

	// 下单流水：冻结量记负数（available 视角），(ORDER_FREEZE, orderId) 唯一幂等；
	// Lua 重复下单（nonce duplicate）返回成功但冻结不重复 → 流水唯一键兜底不重复记录
	flowDAO := dao.NewBalanceFlowDAO(l.svcCtx.Db)
	if _, err := flowDAO.InsertClaim(l.ctx, &dao.BalanceFlow{
		Wallet:      wallet,
		Token:       freezeToken,
		BizType:     string(consts.BalanceFlowTypeOrderFreeze),
		BizNo:       in.OrderId,
		Amount:      freezeAmount.Neg(),
		TxHash:      "",
		BlockNumber: 0,
	}); err != nil {
		// 流水失败返回错误：冻结已发生，用户重试走 nonce 幂等成功后流水补齐
		return nil, status.Errorf(codes.Internal, "insert order freeze flow: %v", err)
	}

	return &trade_svr.CreateOrderResponse{
		OrderId: in.OrderId,
		Status:  "PENDING",
	}, nil
}

// WalletFromContext 从 gRPC metadata 中获取钱包地址（声明值，身份真伪由
// internal/server 的签名验签拦截器确认），对应 API 层从 context 中获取
func WalletFromContext(ctx context.Context) (string, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return "", status.Error(codes.Unauthenticated, "missing metadata")
	}
	vals := md.Get("wallet")
	if len(vals) == 0 || vals[0] == "" {
		return "", status.Error(codes.Unauthenticated, "wallet not found in context")
	}
	return vals[0], nil
}

// validateCreateOrder 对应 CreateOrderRequest 的 binding 校验规则
func validateCreateOrder(in *trade_svr.CreateOrderRequest) error {
	if in.OrderId == "" {
		return status.Error(codes.InvalidArgument, "order_id is required")
	}
	if in.Market == "" {
		return status.Error(codes.InvalidArgument, "market is required")
	}
	if in.Side != "buy" && in.Side != "sell" {
		return status.Errorf(codes.InvalidArgument, "side must be one of [buy sell], got %q", in.Side)
	}
	if in.Type != "limit" && in.Type != "market" {
		return status.Errorf(codes.InvalidArgument, "type must be one of [limit market], got %q", in.Type)
	}
	if in.Amount == "" {
		return status.Error(codes.InvalidArgument, "amount is required")
	}
	if in.Nonce == 0 {
		return status.Error(codes.InvalidArgument, "nonce is required")
	}
	if in.Signature == "" {
		return status.Error(codes.InvalidArgument, "signature is required")
	}
	return nil
}

// parseDecimal 解析十进制数量，必须为正数
func parseDecimal(s, name string) (decimal.Decimal, error) {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Decimal{}, status.Errorf(codes.InvalidArgument, "invalid %s %q: %v", name, s, err)
	}
	if d.Sign() <= 0 {
		return decimal.Decimal{}, status.Errorf(codes.InvalidArgument, "%s must be positive, got %s", name, s)
	}
	return d, nil
}

// splitMarket 拆分交易对为 base/quote token，格式 BASE-QUOTE（如 TOKENA-TOKENB）
func splitMarket(market string) (base, quote string, err error) {
	parts := strings.Split(market, "-")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", status.Errorf(codes.InvalidArgument,
			"invalid market %q, expect BASE-QUOTE e.g. TOKENA-TOKENB", market)
	}
	return parts[0], parts[1], nil
}

// sideCode 映射到 match 引擎的订单方向
func sideCode(s string) consts.OrderSide {
	if s == "buy" {
		return consts.OrderSideBid
	}
	return consts.OrderSideAsk
}

// typeCode 映射到 match 引擎的订单类型
func typeCode(t string) consts.OrderType {
	if t == "limit" {
		return consts.OrderTypeLimit
	}
	return consts.OrderTypeMarket
}

// marketBuyMinBase 市价买单折算 base 的最小交易粒度：quote 预算 ÷ best_ask
// 低于 0.001 base 的市价买单视为灰尘单拒收（门槛随盘口价格自适应：
// best_ask 50025 时约合 50 TOKENB 起充）
var marketBuyMinBase = decimal.NewFromFloat(0.001)

// depthSnapshotMin 深度快照校验所需的最小解析结构（asks 首档即最优卖价）
type depthSnapshotMin struct {
	Asks []struct {
		Price string `json:"price"`
	} `json:"asks"`
}

// bestAskFromSnapshot 从 Redis 深度快照读最优卖价；快照缺失/解析失败/无卖盘
// 一律返回 ok=false（调用方跳过校验，不阻断下单主链路）
func bestAskFromSnapshot(ctx context.Context, rdb *redis.Redis, market string) (decimal.Decimal, bool) {
	raw, err := rdb.LindexCtx(ctx, fmt.Sprintf(consts.RedisKeyOrderBookSnapshot, market), 0)
	if err != nil || raw == "" {
		return decimal.Decimal{}, false
	}
	var snap depthSnapshotMin
	if json.Unmarshal([]byte(raw), &snap) != nil || len(snap.Asks) == 0 {
		return decimal.Decimal{}, false
	}
	best, err := decimal.NewFromString(snap.Asks[0].Price)
	if err != nil || best.Sign() <= 0 {
		return decimal.Decimal{}, false
	}
	return best, true
}
