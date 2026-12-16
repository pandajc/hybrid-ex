package logic

import (
	"context"
	"fmt"

	"hybrid-ex/common/dao"
	"hybrid-ex/service/trade-svr/internal/svc"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetRecentSettlementsLogic struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	tradeDAO dao.TradeDAO
	logx.Logger
}

func NewGetRecentSettlementsLogic(ctx context.Context, svcCtx *svc.ServiceContext,
	tradeDAO dao.TradeDAO) *GetRecentSettlementsLogic {
	return &GetRecentSettlementsLogic{
		ctx:      ctx,
		svcCtx:   svcCtx,
		tradeDAO: tradeDAO,
		Logger:   logx.WithContext(ctx),
	}
}

// GetRecentSettlements 最近链上结算（上链未实现，当前由 trade-svr 生成 mock）
// mockSettleDelayMs mock 结算延迟：成交后固定毫秒数视为上链确认
const mockSettleDelayMs = 3000

// GetRecentSettlements 最近链上结算。链上链路（chain-svr 批量上链回填 tx hash）
// 未实现，当前用最近成交派生 mock 数据：每笔成交一笔结算，settled 时间 =
// trade_time + 固定延迟，tx hash 由 trade_id 派生的伪 hex（仅供 UI 展示）
func (l *GetRecentSettlementsLogic) GetRecentSettlements(in *trade_svr.RecentSettlementsReq) (*trade_svr.RecentSettlementsResp, error) {
	limit := int(in.Limit)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	trades, err := l.tradeDAO.FindRecentTrades(l.ctx, in.Market, limit)
	if err != nil {
		return nil, err
	}
	list := make([]*trade_svr.RecentSettlement, 0, len(trades))
	for _, t := range trades {
		list = append(list, &trade_svr.RecentSettlement{
			TradeId:       t.TradeID,
			SettledTimeMs: t.TradeTime + mockSettleDelayMs,
			TxHash:        fmt.Sprintf("0x%064x", uint64(t.TradeID)),
		})
	}
	return &trade_svr.RecentSettlementsResp{Settlements: list}, nil
}
