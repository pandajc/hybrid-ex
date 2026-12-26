package logic

import (
	"context"
	"fmt"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/lua"
	"hybrid-ex/service/trade-svr/internal/svc"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
)

type GetBalancesLogic struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	tokenDAO dao.TokenDAO
	logx.Logger
}

func NewGetBalancesLogic(ctx context.Context, svcCtx *svc.ServiceContext,
	tokenDAO dao.TokenDAO) *GetBalancesLogic {
	return &GetBalancesLogic{
		ctx:      ctx,
		svcCtx:   svcCtx,
		tokenDAO: tokenDAO,
		Logger:   logx.WithContext(ctx),
	}
}

// GetBalances 用户各 token 余额：逐 token 读 ex:bal:{wallet}:{token} hash 的
// 四字段。wallet 从 gRPC metadata 透传（api-svr 侧由 JWT 登录态写入，与下单
// 同一身份链路）。Redis 字段为 scale 10^8 整数字符串（见 lua.BalanceScale），
// 出参换算为人读十进制串（与订单/成交表 NUMERIC(38,18) 口径一致）
func (l *GetBalancesLogic) GetBalances(in *trade_svr.GetBalancesReq) (*trade_svr.GetBalancesResp, error) {
	wallet, err := WalletFromContext(l.ctx)
	if err != nil {
		return nil, err
	}
	tokens, err := allTokens(l.ctx, l.tokenDAO)
	if err != nil {
		return nil, err
	}
	list := make([]*trade_svr.BalanceInfo, 0, len(tokens))
	for _, t := range tokens {
		key := fmt.Sprintf(consts.RedisKeyBalance, wallet, t.Symbol)
		fields, err := l.svcCtx.Rdb.HgetallCtx(l.ctx, key)
		if err != nil {
			l.Errorf("get balance failed, wallet: %v, token: %v, err: %v", wallet, t.Symbol, err)
			return nil, err
		}
		list = append(list, &trade_svr.BalanceInfo{
			Token:            t.Symbol,
			SettledAvailable: scaledToHuman(fields["settled_available"]),
			SettledFrozen:    scaledToHuman(fields["settled_frozen"]),
			PendingAvailable: scaledToHuman(fields["pending_available"]),
			PendingFrozen:    scaledToHuman(fields["pending_frozen"]),
		})
	}
	return &trade_svr.GetBalancesResp{Balances: list}, nil
}

// scaledToHuman scale 10^8 整数字符串 → 人读十进制串；空值/脏值归一 "0"
//（无 Redis 记录的 token 视为零余额）
func scaledToHuman(scaled string) string {
	if scaled == "" || scaled == "0" {
		return "0"
	}
	d, err := decimal.NewFromString(scaled)
	if err != nil {
		return "0"
	}
	return d.Shift(-lua.BalanceScale).String()
}
