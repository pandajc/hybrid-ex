package logic

import (
	"context"

	"hybrid-ex/common/dao"
	"hybrid-ex/service/trade-svr/internal/svc"
	"hybrid-ex/service/trade-svr/trade_svr"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetRecentSettlementsLogic struct {
	ctx      context.Context
	svcCtx   *svc.ServiceContext
	tradeDAO dao.TradeDAO
	batchDAO dao.SettleBatchDAO
	logx.Logger
}

func NewGetRecentSettlementsLogic(ctx context.Context, svcCtx *svc.ServiceContext,
	tradeDAO dao.TradeDAO, batchDAO dao.SettleBatchDAO) *GetRecentSettlementsLogic {
	return &GetRecentSettlementsLogic{
		ctx:      ctx,
		svcCtx:   svcCtx,
		tradeDAO: tradeDAO,
		batchDAO: batchDAO,
		Logger:   logx.WithContext(ctx),
	}
}

// GetRecentSettlements 最近链上结算（真实数据）：查最近已结算成交（settle_status=1，
// 按 updated_at 降序），按回填的 batch_id 关联批次行取 tx hash 与链上确认时间。
// 旧数据兜底：批次缺失（早期结算无 batch_id）时 settled 时间回退 trade 行 updated_at，
// tx hash 留空
func (l *GetRecentSettlementsLogic) GetRecentSettlements(in *trade_svr.RecentSettlementsReq) (*trade_svr.RecentSettlementsResp, error) {
	limit := int(in.Limit)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	trades, err := l.tradeDAO.FindRecentSettledTrades(l.ctx, in.Market, limit)
	if err != nil {
		return nil, err
	}
	batches, err := l.batchDAO.FindByBatchIds(l.ctx, uniqueBatchIdsOf(trades))
	if err != nil {
		return nil, err
	}
	return &trade_svr.RecentSettlementsResp{
		Settlements: buildRecentSettlements(trades, batches),
	}, nil
}

// uniqueBatchIdsOf 收集成交行的去重 batch_id（跳过空串）
func uniqueBatchIdsOf(trades []*dao.Trade) []string {
	seen := make(map[string]struct{}, len(trades))
	ids := make([]string, 0, len(trades))
	for _, t := range trades {
		if t.BatchID == "" {
			continue
		}
		if _, ok := seen[t.BatchID]; ok {
			continue
		}
		seen[t.BatchID] = struct{}{}
		ids = append(ids, t.BatchID)
	}
	return ids
}

// buildRecentSettlements 纯映射函数：成交行 + 批次行 → 展示条目。
// settled 时间取批次链上确认时间，缺失回退成交行 updated_at；tx hash 取批次行，
// 缺失留空（早期数据无批次关联）
func buildRecentSettlements(trades []*dao.Trade, batches []*dao.SettleBatch) []*trade_svr.RecentSettlement {
	batchById := make(map[string]*dao.SettleBatch, len(batches))
	for _, b := range batches {
		batchById[b.BatchID] = b
	}
	list := make([]*trade_svr.RecentSettlement, 0, len(trades))
	for _, t := range trades {
		var settledMs int64
		txHash := ""
		if b, ok := batchById[t.BatchID]; ok {
			settledMs = b.SettledAt
			txHash = b.TxHash
		}
		if settledMs == 0 {
			settledMs = t.UpdatedAt.UnixMilli()
		}
		list = append(list, &trade_svr.RecentSettlement{
			TradeId:       t.TradeID,
			SettledTimeMs: settledMs,
			TxHash:        txHash,
		})
	}
	return list
}
