package logic

import (
	"context"
	"fmt"

	"hybrid-ex/common/mq"
	"hybrid-ex/common/snowflake"
	"hybrid-ex/service/match-svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logc"
)

type MatchEnginePool struct {
	svcCtx  *svc.ServiceContext
	engines map[string]*MatchEngine // market -> MatchEngine

}

func NewMatchEnginePool(ctx context.Context, svcCtx *svc.ServiceContext,
	snapshotProcessor *SnapshotProcessor) (*MatchEnginePool, error) {

	pool := &MatchEnginePool{
		svcCtx:  svcCtx,
		engines: make(map[string]*MatchEngine),
	}

	// 成交消息 Kafka 生产者与成交 ID 生成器，全部市场共用
	tradeProducer := mq.NewKafkaProducer(svcCtx.Config.Kafka.Brokers, svcCtx.Config.Kafka.TradeTopic, &mq.MarketKeyBalancer{})
	idGen, err := snowflake.GetDefaultSonyflakeIdGenerator()
	if err != nil {
		return nil, fmt.Errorf("new sonyflake: %w", err)
	}

	// 为每个市场创建 MatchEngine
	for _, marketConf := range svcCtx.Config.Markets {
		// 尝试从快照恢复
		orderBookSnapshot, err := snapshotProcessor.Restore(ctx, marketConf.Market)
		if err != nil {
			logc.Errorf(ctx, "Failed to restore snapshot for market %s: %v", marketConf.Market, err)
			return nil, err
		}
		engine := NewMatchEngine(svcCtx, &marketConf, orderBookSnapshot, tradeProducer, idGen)
		pool.engines[marketConf.Market] = engine
		logc.Infof(ctx, "Initialized MatchEngine for market: %s", marketConf.Market)
	}

	return pool, nil
}

func (p *MatchEnginePool) GetEngine(market string) (*MatchEngine, error) {
	engine, ok := p.engines[market]
	if !ok {
		return nil, fmt.Errorf("no MatchEngine found for market: %s", market)
	}
	return engine, nil
}

func (p *MatchEnginePool) MustGetEngine(market string) *MatchEngine {
	engine, err := p.GetEngine(market)
	if err != nil {
		panic(err)
	}
	return engine
}

func (p *MatchEnginePool) GetAllEngines() []*MatchEngine {
	var engines []*MatchEngine
	for _, e := range p.engines {
		engines = append(engines, e)
	}
	return engines
}

func (p *MatchEnginePool) GetAllOrderBooks() []*OrderBook {
	var orderBooks []*OrderBook
	for _, e := range p.engines {
		orderBooks = append(orderBooks, e.orderBook)
	}
	return orderBooks
}

func (p *MatchEnginePool) GetOrderBook(market string) (*OrderBook, error) {
	engine, err := p.GetEngine(market)
	if err != nil {
		return nil, err
	}
	return engine.orderBook, nil
}
