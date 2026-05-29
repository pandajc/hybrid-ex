package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"hybrid-ex/service/match-svr/internal/svc"
	"time"

	"github.com/zeromicro/go-zero/core/logc"
)

type SnapshotProcessor struct {
	svcCtx                    *svc.ServiceContext
	SnapshotPersistSignalChan chan struct{}
	ticker                    *time.Ticker
}

func NewSnapshotProcessor(svcCtx *svc.ServiceContext) *SnapshotProcessor {
	return &SnapshotProcessor{
		svcCtx: svcCtx,
	}
}

func (sp *SnapshotProcessor) Start() {
	sp.ticker = time.NewTicker(time.Second * 10)
	for range sp.ticker.C {
		// 触发信号，放到chan里，和下单 取消订单 竞争，保持单线程操作订单簿
		sp.SnapshotPersistSignalChan <- struct{}{}
	}
}

func (sp *SnapshotProcessor) Stop() {
	sp.ticker.Stop()
}

func (sp *SnapshotProcessor) persistOrderBook(ctx context.Context, orderBook *OrderBook,
	offsets map[string]map[int]string) error {

	obSnapshot := orderBook.CreateOrderBookSnapshot(offsets)
	rdb := sp.svcCtx.Rdb
	key := sp.buildSnapshotKey(obSnapshot.Market)
	b, err := json.Marshal(obSnapshot)
	if err != nil {
		logc.Errorf(ctx, "Process json.Marshal err: %v", err)
		return err
	}
	_, err = rdb.LpushCtx(ctx, key, b)
	if err != nil {
		logc.Errorf(ctx, "Process rdb.Lpush err: %v", err)
		return err
	}
	// 删除多余的
	err = rdb.LtrimCtx(ctx, key, 0, 100)
	if err != nil {
		logc.Errorf(ctx, "Process rdb.Ltrim err: %v", err)
		return err
	}
	return nil
}

func (sp *SnapshotProcessor) PersistAllOrderBook(ctx context.Context, orderBooks []*OrderBook,
	offsets map[string]map[int]string) error {
	for _, ob := range orderBooks {
		err := sp.persistOrderBook(ctx, ob, offsets)
		if err != nil {
			return err
		}
	}
	return nil
}

func (sp *SnapshotProcessor) buildSnapshotKey(market string) string {
	return fmt.Sprintf("last_snapshot:%s", market)
}

func (sp *SnapshotProcessor) Restore(ctx context.Context, market string) (*OrderBookSnapshot, error) {
	rdb := sp.svcCtx.Rdb
	key := sp.buildSnapshotKey(market)
	len, err := rdb.Llen(key)
	if err != nil {
		logc.Errorf(ctx, "Restore rdb.Llen err: %v", err)
		return nil, err
	}
	if len == 0 {
		logc.Errorf(ctx, "Restore rdb.Llen len == 0, no snapshot found!")
		return nil, nil
	}
	value, err := rdb.LindexCtx(ctx, key, 0)
	if err != nil {
		logc.Errorf(ctx, "Restore rdb.LindexCtx err: %v", err)
		return nil, err
	}
	orderBookSnapshort := &OrderBookSnapshot{}
	err = json.Unmarshal([]byte(value), orderBookSnapshort)
	if err != nil {
		logc.Errorf(ctx, "Restore json.Unmarshal err: %v", err)
		return nil, err
	}
	return orderBookSnapshort, nil
}
