package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"hybrid-ex/common/consts"
	"hybrid-ex/service/match-svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logc"
)

// snapshotKeepCount 快照保留条数：恢复只读最新一条（LINDEX 0），
// 多留两条防最新一条写坏时无回退
const snapshotKeepCount = 3

type SnapshotProcessor struct {
	svcCtx                    *svc.ServiceContext
	SnapshotPersistSignalChan chan struct{}
	ticker                    *time.Ticker
}

func NewSnapshotProcessor(svcCtx *svc.ServiceContext) *SnapshotProcessor {
	// SnapshotPersistSignalChan 必须初始化：nil channel 发送/接收都会永久阻塞，
	// 会导致定时快照从未触发（无缓冲：与消费循环同步会合，保持订单簿单线程操作）
	return &SnapshotProcessor{
		svcCtx:                    svcCtx,
		SnapshotPersistSignalChan: make(chan struct{}),
	}
}

func (sp *SnapshotProcessor) Start() {
	sp.ticker = time.NewTicker(time.Duration(sp.svcCtx.Config.SnapshotIntervalSecs) * time.Second)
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
	// 删除多余的，只保留最近 snapshotKeepCount 条
	err = rdb.LtrimCtx(ctx, key, 0, snapshotKeepCount-1)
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
	return fmt.Sprintf(consts.RedisKeyOrderBookSnapshot, market)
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
