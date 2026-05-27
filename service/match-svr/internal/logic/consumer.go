package logic

import (
	"context"
	"hybrid-ex/common/mq"
	"hybrid-ex/service/match-svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logc"
)

type MatchConsumer struct {
	ConsumerMetas     map[string]*ConsumerMeta
	SnapshotProcessor *SnapshotProcessor
}

type ConsumerMeta struct {
	Consumer   mq.IConsumer
	Topic      string
	Group      string
	Chan       chan *mq.MqMessage
	ProcessFuc func(*mq.MqMessage) error
}

const (
	ConsumerGroup       = "match_consumer"
	ConsumerTopicCancel = "cancel_order"
	ConsumerTopicLimit  = "limit_order"
	ConsumerTopicMarket = "market_order"
)

func NewMatchConsumer(ctx context.Context, svcCtx *svc.ServiceContext,
	snapshotProcessor *SnapshotProcessor) MatchConsumer {
	return MatchConsumer{
		ConsumerMetas:     InitConsumerMetas(ctx, svcCtx),
		SnapshotProcessor: snapshotProcessor,
	}
}

func InitConsumerMetas(ctx context.Context, svcCtx *svc.ServiceContext) map[string]*ConsumerMeta {
	groupName := ConsumerGroup
	consumerMetas := make(map[string]*ConsumerMeta)
	cacelOrderConsumer, err := mq.NewRedisConsumer(ctx, svcCtx.Rdb, ConsumerTopicCancel, groupName)
	if err != nil {
		panic(err)
	}
	marketOrderConsumer, err := mq.NewRedisConsumer(ctx, svcCtx.Rdb, ConsumerTopicMarket, groupName)
	if err != nil {
		panic(err)
	}
	limitOrderConsumer, err := mq.NewRedisConsumer(ctx, svcCtx.Rdb, ConsumerTopicLimit, groupName)
	if err != nil {
		panic(err)
	}
	consumerMetas[ConsumerTopicCancel] = &ConsumerMeta{
		Consumer: cacelOrderConsumer,
		Topic:    ConsumerTopicCancel,
		Group:    groupName,
		Chan:     make(chan *mq.MqMessage, 100),
		ProcessFuc: func(msg *mq.MqMessage) error {
			return nil
		},
	}
	consumerMetas[ConsumerTopicMarket] = &ConsumerMeta{
		Consumer: marketOrderConsumer,
		Topic:    ConsumerTopicMarket,
		Group:    groupName,
		Chan:     make(chan *mq.MqMessage, 100),
		ProcessFuc: func(msg *mq.MqMessage) error {
			return nil
		},
	}
	consumerMetas[ConsumerTopicLimit] = &ConsumerMeta{
		Consumer: limitOrderConsumer,
		Topic:    ConsumerTopicLimit,
		Group:    groupName,
		Chan:     make(chan *mq.MqMessage, 100),
		ProcessFuc: func(msg *mq.MqMessage) error {
			return nil
		},
	}
	return consumerMetas
}

func (c *MatchConsumer) Start(ctx context.Context) {
	logc.Infof(ctx, "MatchConsumer Start...")
	for _, cm := range c.ConsumerMetas {
		go func() {
			logc.Infof(ctx, "Starting consumer topic %s", cm.Topic)
			for {
				msg, err := cm.Consumer.Fetch(ctx)
				if err != nil {
					logc.Errorf(ctx, "Consumer %s Fetch err: %v", cm.Topic, err)
					continue
				}
				logc.Debugf(ctx, "Consumer %s Fetch msg %v adding to chan", cm.Topic, msg)
				cm.Chan <- msg
			}
		}()
	}

	go func() {
		c.process(ctx)
	}()

}

func (c *MatchConsumer) process(ctx context.Context) {
	logc.Infof(ctx, "Starting process...")
	cancelConsumerMeta := c.ConsumerMetas[ConsumerTopicCancel]
	marketConsumerMeta := c.ConsumerMetas[ConsumerTopicMarket]
	limitConsumerMeta := c.ConsumerMetas[ConsumerTopicLimit]
	cancelCh := cancelConsumerMeta.Chan
	marketCh := marketConsumerMeta.Chan
	limitCh := limitConsumerMeta.Chan
	snapshotPersistSignalChan := c.SnapshotProcessor.SnapshotPersistSignalChan
	cancelProcessFuc := cancelConsumerMeta.ProcessFuc
	marketProcessFuc := marketConsumerMeta.ProcessFuc
	limitProcessFuc := limitConsumerMeta.ProcessFuc
	for {
		select {
		case cancelOrder := <-cancelCh:
			logc.Debugf(ctx, "cancel order in case a ==== %v", cancelOrder)
			cancelProcessFuc(cancelOrder)
		case <-snapshotPersistSignalChan:
			logc.Debugf(ctx, "snapshot signal in case a ==== ")
			// todo
			c.SnapshotProcessor.PersistOrderBook(ctx, nil, nil)
		case marketOrder := <-marketCh:
		priorityCancel1:
			for {
				select {
				case cancelOrder := <-cancelCh:
					logc.Debugf(ctx, "cancel order in case b ==== %v", cancelOrder)
					cancelProcessFuc(cancelOrder)
				case <-snapshotPersistSignalChan:
					logc.Debugf(ctx, "snapshot signal in case b ==== ")
					// todo
					c.SnapshotProcessor.PersistOrderBook(ctx, nil, nil)
				default:
					break priorityCancel1
				}
			}
			logc.Debugf(ctx, "market order in case b ==== %v", marketOrder)
			marketProcessFuc(marketOrder)
		case limitOrder := <-limitCh:
		priorityMarket2:
			for {
			priorityCancel2:
				for {
					select {
					case cancelOrder := <-cancelCh:
						logc.Debugf(ctx, "cancel order in case c ==== %v", cancelOrder)
						cancelProcessFuc(cancelOrder)
					case <-snapshotPersistSignalChan:
						logc.Debugf(ctx, "snapshot signal in case b ==== ")
						// todo
						c.SnapshotProcessor.PersistOrderBook(ctx, nil, nil)
					default:
						break priorityCancel2
					}
				}
				select {
				case marketOrder := <-marketCh:
					logc.Debugf(ctx, "market order in case c ==== %v", marketOrder)
					marketProcessFuc(marketOrder)
				default:
					break priorityMarket2
				}
			}
			logc.Debugf(ctx, "limit order in case c ==== %v", limitOrder)
			limitProcessFuc(limitOrder)
		}
	}
}
