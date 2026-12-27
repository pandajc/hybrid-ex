package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"hybrid-ex/common/consts"
	"hybrid-ex/common/mq"
	"hybrid-ex/service/match-svr/internal/svc"
	"strconv"

	"github.com/zeromicro/go-zero/core/logc"
)

const (
	ConsumerGroup = "match_consumer"
)

type MatchConsumer struct {
	svcCtx            *svc.ServiceContext
	ConsumerMetas     map[string]*ConsumerMeta
	SnapshotProcessor *SnapshotProcessor
	// cancelResultProducer 取消结果生产者：撮合成功删除订单后发 order_cancel_result
	//（trade-svr 消费解冻 + 更新 Redis/DB 订单状态）
	cancelResultProducer mq.IProducer
	// topic -> partion -> offset
	offsets         map[string]map[int]string
	matchEnginePool *MatchEnginePool
}

type ConsumerMeta struct {
	Consumer   mq.IConsumer
	Topic      string
	Group      string
	Chan       chan *mq.MqMessage
	ProcessFuc func(ctx context.Context, matchEngine *MatchEngine, order *Order) error
}

func NewMatchConsumer(ctx context.Context,
	svcCtx *svc.ServiceContext,
	snapshotProcessor *SnapshotProcessor,
	matchEnginePool *MatchEnginePool,
	offsets map[string]map[int]string) *MatchConsumer {

	topics := consts.MatchOrderTopics
	var markets []string
	for _, m := range svcCtx.Config.Markets {
		markets = append(markets, m.Market)
	}
	// 快照恢复：先把消费组位移重置到快照点（快照记录的最后处理消息 offset 会被
	// 重放一次，重复撮合由下游订单对唯一键幂等去重）。只重置快照里记录的
	// topic/partition；必须在创建组内 Reader 之前，且假设本消费组无其他活跃实例
	for topic, partitionOffsets := range offsets {
		kafkaOffsets := make(map[int]int64, len(partitionOffsets))
		for partition, off := range partitionOffsets {
			id, err := strconv.ParseInt(off, 10, 64)
			if err != nil || id < 0 {
				continue
			}
			kafkaOffsets[partition] = id
		}
		if err := mq.CommitGroupOffsets(ctx, svcCtx.Config.Kafka.Brokers, ConsumerGroup, topic, kafkaOffsets); err != nil {
			panic(err)
		}
	}
	offsets = checkAndFillOffsetsMap(topics, markets, offsets)
	cancelResultProducer := mq.NewKafkaProducer(svcCtx.Config.Kafka.Brokers,
		consts.TopicOrderCancelResult, &mq.MarketKeyBalancer{})
	metas := initConsumerMetas(ctx, svcCtx, offsets, cancelResultProducer)
	return &MatchConsumer{
		svcCtx:               svcCtx,
		ConsumerMetas:        metas,
		SnapshotProcessor:    snapshotProcessor,
		offsets:              offsets,
		matchEnginePool:      matchEnginePool,
		cancelResultProducer: cancelResultProducer,
	}
}

func checkAndFillOffsetsMap(topics []string, markets []string, offsets map[string]map[int]string) map[string]map[int]string {
	for _, topic := range topics {
		partitionOffsets := offsets[topic]
		if len(partitionOffsets) == 0 {
			partitionOffsets = make(map[int]string)
		}
		// topic -> partition(market) -> offset
		for _, market := range markets {
			partition, ok := mq.GetPartitionByMarket(market)
			if !ok {
				panic(fmt.Errorf("market %v has no partition", market))
			}
			if _, hasOffset := partitionOffsets[partition]; !hasOffset {
				// 追加键而非整表替换：多市场多分区时替换会丢掉其余分区的初始位点
				partitionOffsets[partition] = "0"
			}
		}
		offsets[topic] = partitionOffsets
	}
	return offsets
}

// matchOrder 订单到达撮合：先检查是否命中待取消登记（取消消息先于订单消息被处理
// 的乱序窗口内已登记）——命中则订单不入簿直接取消并发取消结果；否则正常撮合
func matchOrder(ctx context.Context, matchEngine *MatchEngine, order *Order,
	cancelResultProducer mq.IProducer) error {
	if matchEngine.ConsumePendingCancel(order.OrderID) {
		value, err := json.Marshal(mq.CancelResultMessage{
			OrderId: order.OrderID,
			Wallet:  order.Wallet,
			Market:  order.Market,
		})
		if err != nil {
			return err
		}
		logc.Infof(ctx, "order canceled on arrival, orderId: %v", order.OrderID)
		return cancelResultProducer.SendMessage(ctx, order.Wallet, value)
	}
	return matchEngine.Match(ctx, order)
}

func initConsumerMetas(ctx context.Context, svcCtx *svc.ServiceContext,
	offsets map[string]map[int]string, cancelResultProducer mq.IProducer) map[string]*ConsumerMeta {
	groupName := ConsumerGroup
	consumerMetas := make(map[string]*ConsumerMeta)

	topicConfigs := []struct {
		topic       string
		processFunc func(ctx context.Context, matchEngine *MatchEngine, order *Order) error
	}{
		{consts.TopicOrderCancel, func(ctx context.Context, matchEngine *MatchEngine, order *Order) error {
			ok := matchEngine.CancelOrder(order.OrderID)
			if !ok {
				// 订单不在簿（市价单永不挂簿 / 已完全成交 / 消息乱序）：簿内无可删，
				// 但回执仍必须发——CANCEL_REQUESTED 收不到回执就永远无法解冻收尾
				// （部分成交的市价单冻结记录还留有余量）。晚到回执误触已成交单的
				// 风险由消费侧 finalize_cancel 的 FILLED/SETTLED 终态守卫兜住
				logc.Infof(ctx, "cancel order not in book, emit finalize result, orderId: %v", order.OrderID)
			}
			value, err := json.Marshal(mq.CancelResultMessage{
				OrderId: order.OrderID,
				Wallet:  order.Wallet,
				Market:  order.Market,
			})
			if err != nil {
				return err
			}
			return cancelResultProducer.SendMessage(ctx, order.Wallet, value)
		}},
		{consts.TopicOrderMarket, func(ctx context.Context, matchEngine *MatchEngine, order *Order) error {
			return matchOrder(ctx, matchEngine, order, cancelResultProducer)
		}},
		{consts.TopicOrderLimit, func(ctx context.Context, matchEngine *MatchEngine, order *Order) error {
			return matchOrder(ctx, matchEngine, order, cancelResultProducer)
		}},
	}

	for _, config := range topicConfigs {
		consumer, err := mq.NewKafkaGroupConsumer(ctx, svcCtx.Config.Kafka.Brokers, config.topic, groupName)
		if err != nil {
			panic(err)
		}
		consumerMetas[config.topic] = &ConsumerMeta{
			Consumer:   consumer,
			Topic:      config.topic,
			Group:      groupName,
			Chan:       make(chan *mq.MqMessage, 100),
			ProcessFuc: config.processFunc,
		}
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
				if msg == nil {
					logc.Debugf(ctx, "Consumer %s Fetch msg is nil, continue loop")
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
	cancelConsumerMeta := c.ConsumerMetas[consts.TopicOrderCancel]
	marketConsumerMeta := c.ConsumerMetas[consts.TopicOrderMarket]
	limitConsumerMeta := c.ConsumerMetas[consts.TopicOrderLimit]
	cancelCh := cancelConsumerMeta.Chan
	marketCh := marketConsumerMeta.Chan
	limitCh := limitConsumerMeta.Chan
	snapshotPersistSignalChan := c.SnapshotProcessor.SnapshotPersistSignalChan

	for {
		select {
		case cancelOrderMsg := <-cancelCh:
			logc.Debugf(ctx, "cancel order in case a ==== %v", cancelOrderMsg)
			c.processMsg(ctx, cancelOrderMsg)
		case <-snapshotPersistSignalChan:
			logc.Debugf(ctx, "snapshot signal in case a ==== ")
			c.doPersistOrderBooks(ctx)
		case marketOrderMsg := <-marketCh:
		priorityCancel1:
			for {
				select {
				case cancelOrderMsg := <-cancelCh:
					logc.Debugf(ctx, "cancel order in case b ==== %v", cancelOrderMsg)
					c.processMsg(ctx, cancelOrderMsg)
				case <-snapshotPersistSignalChan:
					logc.Debugf(ctx, "snapshot signal in case b ==== ")
					c.doPersistOrderBooks(ctx)
				default:
					break priorityCancel1
				}
			}
			logc.Debugf(ctx, "market order in case b ==== %v", marketOrderMsg)
			c.processMsg(ctx, marketOrderMsg)
		case limitOrderMsg := <-limitCh:
		priorityMarket2:
			for {
			priorityCancel2:
				for {
					select {
					case cancelOrderMsg := <-cancelCh:
						logc.Debugf(ctx, "cancel order in case c ==== %v", cancelOrderMsg)
						c.processMsg(ctx, cancelOrderMsg)
					case <-snapshotPersistSignalChan:
						logc.Debugf(ctx, "snapshot signal in case b ==== ")
						c.doPersistOrderBooks(ctx)
					default:
						break priorityCancel2
					}
				}
				select {
				case marketOrderMsg := <-marketCh:
					logc.Debugf(ctx, "market order in case c ==== %v", marketOrderMsg)
					c.processMsg(ctx, marketOrderMsg)
				default:
					break priorityMarket2
				}
			}
			logc.Debugf(ctx, "limit order in case c ==== %v", limitOrderMsg)
			c.processMsg(ctx, limitOrderMsg)
		}
	}
}

// doPersistOrderBooks 定时快照信号触发（撮合协程内）：持久化订单簿快照，
// 同时聚合展示用深度快照发布到 DepthHub 供可视化轮询
func (c *MatchConsumer) doPersistOrderBooks(ctx context.Context) {
	engines := c.matchEnginePool.GetAllEngines()
	c.SnapshotProcessor.PersistAllOrderBook(ctx, orderBooksOf(engines), c.offsets)
	c.publishDepths(engines)
}

// publishDepths 聚合每市场展示快照并发布，DepthHub 侧只读
func (c *MatchConsumer) publishDepths(engines []*MatchEngine) {
	for _, e := range engines {
		snap := buildDepthSnapshot(e.orderBook, e.RecentTrades(depthMaxTrades))
		c.svcCtx.DepthHub.Publish(snap)
	}
}

// orderBooksOf 取引擎的订单簿引用，供快照持久化
func orderBooksOf(engines []*MatchEngine) []*OrderBook {
	books := make([]*OrderBook, 0, len(engines))
	for _, e := range engines {
		books = append(books, e.orderBook)
	}
	return books
}

func (c *MatchConsumer) processMsg(ctx context.Context, msg *mq.MqMessage) error {
	meta, ok := c.ConsumerMetas[msg.Topic]
	if !ok {
		logc.Errorf(ctx, "topic %s has no ConsumerMeta", msg.Topic)
		return nil
	}
	consumer := meta.Consumer
	order, err := c.parseMqMsg(ctx, msg)
	if err != nil {
		return err
	}
	logc.Infof(ctx, "parse msg get order: %v", order)
	engine, err := c.matchEnginePool.GetEngine(order.Market)
	if err != nil {
		logc.Errorf(ctx, "GetEngine err %v", err)
		return err
	}
	err = meta.ProcessFuc(ctx, engine, order)
	if err != nil {
		logc.Errorf(ctx, "ProcessFuc err: %v, order: %v", err, order)
		return err
	}
	err = c.commitMsg(ctx, consumer, msg)
	if err != nil {
		return err
	}
	c.updateOffset(msg)
	return nil
}

func (c *MatchConsumer) parseMqMsg(ctx context.Context, msg *mq.MqMessage) (*Order, error) {
	order := &Order{}
	err := json.Unmarshal(msg.Value, order)
	if err != nil {
		logc.Errorf(ctx, "parseMqMsg err: %v, msg: %v", err, msg)
		return nil, err
	}
	return order, nil
}

func (c *MatchConsumer) updateOffset(msg *mq.MqMessage) {
	_, ok := c.offsets[msg.Topic]
	if !ok {
		c.offsets[msg.Topic] = make(map[int]string)
	}
	offset := ""
	if len(msg.ID) > 0 {
		offset = msg.ID
	} else {
		offset = strconv.FormatInt(msg.Offset, 10)
	}
	c.offsets[msg.Topic][msg.Partition] = offset
}

func (c *MatchConsumer) commitMsg(ctx context.Context, consumer mq.IConsumer, msg *mq.MqMessage) error {
	err := consumer.Commit(ctx, msg)
	if err != nil {
		logc.Errorf(ctx, "commitMsg err: %v, topic: %s, partition: %d, offset: %d",
			err, msg.Topic, msg.Partition, msg.Offset)
	}
	return err
}
