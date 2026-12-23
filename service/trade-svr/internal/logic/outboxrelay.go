package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/zeromicro/go-zero/core/logc"
	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"
	"hybrid-ex/common/lua"
	"hybrid-ex/common/mq"
	"hybrid-ex/service/trade-svr/internal/svc"
)

// 订单记录 hash 字段，与 ex.lua create_order 写入的一致（relay 追加 sequence 字段）
const (
	orderFieldStatus     = "status"
	orderFieldOrderJSON  = "order_json"
	orderFieldShard      = "shard"
	orderFieldSequence   = "sequence"
	orderFieldRetryCount = "retry_count"
	orderFieldCreatedAt  = "created_at"
	orderFieldUpdatedAt  = "updated_at"
	orderFieldCancelSent = "cancel_sent"

	// OrderStatusSent 订单记录已投递撮合的标记
	OrderStatusSent = "SENT"
)

// outboxMessage outbox 队列元素，ex.lua create_order RPUSH 写入（cjson encode）
type outboxMessage struct {
	ID     string `json:"id"`
	Wallet string `json:"wallet"`
}

// OutboxRelay 订单/取消订单 outbox pending list 队列消费者（outbox relay）：
// 订单队列：LRANGE 窥探队首一批 → 逐条：claim（Lua 原子领取，CANCELED 短路）→
// 分配 sequence → 落库 → markSentOrCancel（Lua 原子检查，CANCEL_REQUESTED 时
// 跳过投递并解冻）→ 发撮合 MQ → LPOP 出队。
// 取消队列：读订单记录 → 发 cancel_order 消息（撮合引擎取消）→ 标记 cancel_sent → LPOP。
//
// at-least-once：处理成功才 LPOP，处理失败或宕机时消息留在队首，下轮从头重投，
// 重试期间保持投递顺序（sequence 分配顺序与下单顺序一致）。重试安全性：sequence
// 首次分配后写回订单记录（幂等），落库 on conflict do nothing（order_id 主键），
// 置 SENT 后重复消费直接跳过，重复发送的 MQ 消息 JSON 完全一致，由撮合侧按
// sequence/订单号去重。
//
// 注意：窥探+确认的消费模式没有跨消费者的队首原子性，一个队列只允许一个 relay
// 实例消费，多实例会互相 LPOP 掉对方窥探到的消息。
type OutboxRelay struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	// 订单落库 DAO（di 注入）
	orderDAO dao.OrderDAO

	queueKey     string
	batchSize    int
	pollInterval time.Duration
	// cancelQueueKey 取消订单 outbox pending list（RELAYING/SENT 下发起的取消）
	cancelQueueKey string

	// 订单类型 → 撮合 topic 生产者
	producers map[consts.OrderType]mq.IProducer
	// cancelProducer 取消订单 → cancel_order 主题
	cancelProducer mq.IProducer
}

func NewOutboxRelay(svcCtx *svc.ServiceContext, orderDAO dao.OrderDAO) (*OutboxRelay, error) {
	// 订单投递撮合走 Kafka：key=market 按市场分区路由（与撮合侧分区映射一致）
	producers := map[consts.OrderType]mq.IProducer{
		consts.OrderTypeLimit:  mq.NewKafkaProducer(svcCtx.Config.Kafka.Brokers, consts.TopicOrderLimit, &mq.MarketKeyBalancer{}),
		consts.OrderTypeMarket: mq.NewKafkaProducer(svcCtx.Config.Kafka.Brokers, consts.TopicOrderMarket, &mq.MarketKeyBalancer{}),
	}
	r := &OutboxRelay{
		svcCtx:         svcCtx,
		orderDAO:       orderDAO,
		queueKey:       consts.RedisKeyOutboxPending,
		cancelQueueKey: consts.RedisKeyOutboxCancelPending,
		batchSize:      svcCtx.Config.Relay.BatchSize,
		pollInterval:   svcCtx.Config.Relay.PollInterval,
		producers:      producers,
		cancelProducer: mq.NewKafkaProducer(svcCtx.Config.Kafka.Brokers, consts.TopicOrderCancel, &mq.MarketKeyBalancer{}),
	}
	if r.batchSize <= 0 {
		r.batchSize = 16
	}
	if r.pollInterval <= 0 {
		r.pollInterval = 200 * time.Millisecond
	}
	return r, nil
}

// Start 启动消费循环（后台协程），ctx 取消后退出
func (r *OutboxRelay) Start(ctx context.Context) {
	r.ctx = ctx
	go r.loop()
}

func (r *OutboxRelay) loop() {
	logc.Infof(r.ctx, "outbox relay started, queue: %s", r.queueKey)
	for {
		select {
		case <-r.ctx.Done():
			logc.Infof(r.ctx, "outbox relay stopped")
			return
		default:
		}
		orderOK := r.consumeBatch()
		cancelOK := r.consumeCancelBatch()
		if !orderOK && !cancelOK {
			sleepCtx(r.ctx, r.pollInterval)
		}
	}
}

// consumeBatch 窥探队首一批并逐条处理，成功一条 LPOP 一条；
// 任一条处理失败则停止本轮不 pop，消息留在队首，下轮从头重试保持投递顺序
func (r *OutboxRelay) consumeBatch() bool {
	raws, err := r.svcCtx.Rdb.LrangeCtx(r.ctx, r.queueKey, 0, r.batchSize-1)
	if err != nil {
		if r.ctx.Err() == nil {
			logc.Errorf(r.ctx, "outbox relay lrange err: %v", err)
		}
		return false
	}
	if len(raws) == 0 {
		return false
	}
	for _, raw := range raws {
		var msg outboxMessage
		if err := json.Unmarshal([]byte(raw), &msg); err != nil {
			// 队列元素损坏（cjson 正常不会产生），丢弃防止队首永久堵塞
			logc.Errorf(r.ctx, "outbox relay bad msg, drop, err: %v", err)
			if !r.popOne() {
				return false
			}
			continue
		}
		if err := r.handle(msg); err != nil {
			r.bumpRetry(msg.ID, msg.Wallet)
			return false
		}
		// 出队失败即中止本轮：消息已置 SENT，下轮短路补 pop，处理与出队保持对齐
		if !r.popOne() {
			return false
		}
	}
	return true
}

// popOne 处理成功后弹出队首；失败返回 false，调用方须中止本轮批次，
// 消息仍在队首下轮重投，由订单记录 SENT 标记短路保证幂等。
// 保持「处理一条、出队一条」严格对齐，避免弹出与处理错位
func (r *OutboxRelay) popOne() bool {
	if _, err := r.svcCtx.Rdb.LpopCtx(r.ctx, r.queueKey); err != nil {
		if r.ctx.Err() == nil {
			logc.Errorf(r.ctx, "outbox relay lpop err: %v", err)
		}
		return false
	}
	return true
}

// bumpRetry 处理失败时累加订单记录的 retry_count（仅观测用）
func (r *OutboxRelay) bumpRetry(orderId, wallet string) {
	if orderId == "" || wallet == "" {
		return
	}
	key := fmt.Sprintf(consts.RedisKeyOrder, wallet, orderId)
	if _, err := r.svcCtx.Rdb.HincrbyCtx(r.ctx, key, orderFieldRetryCount, 1); err != nil {
		logc.Errorf(r.ctx, "outbox relay bump retry err: %v", err)
	}
}

// sleepCtx 睡眠 d，ctx 取消时提前返回
func sleepCtx(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// handle 处理一条 outbox 消息：读订单记录 → 分配 sequence → 落库 →
// 发撮合 MQ → 订单记录置 SENT。订单记录缺失（Lua 原子写入后不应发生）
// 时告警并跳过（照常出队），避免堵塞后续消息。
func (r *OutboxRelay) handle(msg outboxMessage) error {
	orderId := msg.ID
	wallet := msg.Wallet
	if orderId == "" || wallet == "" {
		return fmt.Errorf("outbox message missing id/wallet")
	}
	recordKey := fmt.Sprintf(consts.RedisKeyOrder, wallet, orderId)
	record, err := r.svcCtx.Rdb.HgetallCtx(r.ctx, recordKey)
	if err != nil {
		return fmt.Errorf("hgetall %s: %w", recordKey, err)
	}
	if len(record) == 0 {
		logc.Errorf(r.ctx, "outbox order record missing, skip, key: %s", recordKey)
		return nil
	}
	// Lua 原子领取：PENDING/RELAYING → RELAYING 继续投递；CANCELED → 跳过
	//（不落库不投递，解冻已由 cancel_order 直接完成）
	claimResult, err := lua.ClaimRelayOrder(r.ctx, r.svcCtx.Rdb, recordKey)
	if err != nil {
		return fmt.Errorf("claim relay order, key: %s: %w", recordKey, err)
	}
	if claimResult == "canceled" {
		logc.Infof(r.ctx, "outbox order canceled before relay, skip, key: %s", recordKey)
		return nil
	}
	if claimResult == "sent" {
		// 置 SENT 后未出队的重投：已投递过，跳过（幂等）
		return nil
	}
	return r.relay(&outboxTask{
		id:        orderId,
		wallet:    wallet,
		recordKey: recordKey,
		record:    record,
	})
}

// outboxTask 单条消息的投递任务
type outboxTask struct {
	id        string
	wallet    string
	recordKey string
	record    map[string]string
}

// relay 分配 sequence → 落库 → 发撮合 MQ → 订单记录置 SENT
func (r *OutboxRelay) relay(t *outboxTask) error {
	var order Order
	if err := json.Unmarshal([]byte(t.record[orderFieldOrderJSON]), &order); err != nil {
		return fmt.Errorf("unmarshal order_json: %w", err)
	}
	// 分配 sequence：优先复用记录中已分配的（重投幂等），否则全局 INCR 写回记录
	seq := order.Sequence
	if seq == 0 {
		seq, _ = strconv.ParseInt(t.record[orderFieldSequence], 10, 64)
	}
	if seq <= 0 {
		a, err := r.svcCtx.Rdb.IncrCtx(r.ctx, consts.RedisKeyOutboxSequence)
		if err != nil {
			return fmt.Errorf("incr seq: %w", err)
		}
		seq = a
		_, err = r.svcCtx.Rdb.DoCtx(r.ctx, "hset", t.recordKey, orderFieldSequence, seq)
		if err != nil {
			return fmt.Errorf("hset seq: %w", err)
		}
	}
	order.Sequence = seq
	if err := r.insertOrder(&order, t.record); err != nil {
		return err
	}
	// 投递前原子检查（防「取消插入 relay 处理中窗口」）：
	//   canceled → 订单未进撮合，冻结已原地解冻，跳过发送；DB 状态回写 CANCELED
	//   sent → 置 SENT 成功，投递撮合
	freezeToken, err := freezeTokenOf(&order)
	if err != nil {
		return err
	}
	markResult, err := lua.MarkSentOrCancel(r.ctx, r.svcCtx.Rdb, t.recordKey,
		fmt.Sprintf(consts.RedisKeyOrderFreeze, t.wallet, order.OrderID),
		fmt.Sprintf(consts.RedisKeyBalance, t.wallet, freezeToken),
		fmt.Sprintf(consts.RedisKeyUserPending, t.wallet),
		consts.RedisKeyGlobalPending,
		fmt.Sprintf(consts.RedisKeyUserOpenOrders, t.wallet),
		order.OrderID)
	if err != nil {
		return fmt.Errorf("mark sent or cancel, key: %s: %w", t.recordKey, err)
	}
	if markResult == "canceled" {
		logc.Infof(r.ctx, "order canceled before send, skip relay, id: %v", order.OrderID)
		return r.orderDAO.UpdateStatus(r.ctx, order.OrderID, consts.OrderStatusCanceled)
	}
	if err := r.sendToMatch(&order); err != nil {
		return err
	}
	logc.Infof(r.ctx, "order relayed, id: %v, seq: %v", order.OrderID, order.Sequence)
	return nil
}

// insertOrder 订单落库，on conflict do nothing 按 order_id 主键幂等
func (r *OutboxRelay) insertOrder(order *Order, record map[string]string) error {
	now := time.Now()
	createdAt := parseRecordMs(record[orderFieldCreatedAt], now)
	updatedAt := parseRecordMs(record[orderFieldUpdatedAt], now)
	rec := &dao.Order{
		OrderID:      order.OrderID,
		Wallet:       order.Wallet,
		Market:       order.Market,
		Side:         int16(order.Side),
		Type:         int16(order.Type),
		Price:        order.Price,
		Amount:       order.Amount,
		RemainAmount: order.RemainAmount,
		Timestamp:    order.Timestamp,
		Sequence:     order.Sequence,
		Status:       record[orderFieldStatus],
		Shard:        record[orderFieldShard],
		CreatedAt:    createdAt,
		UpdatedAt:    updatedAt,
	}
	if err := r.orderDAO.Insert(r.ctx, rec); err != nil {
		return fmt.Errorf("insert order %s: %w", order.OrderID, err)
	}
	return nil
}

// sendToMatch 发送撮合 MQ：按订单类型选 limit/market topic，key 用 market 分区路由
func (r *OutboxRelay) sendToMatch(order *Order) error {
	producer, ok := r.producers[order.Type]
	if !ok {
		return fmt.Errorf("no producer for order type %v, orderId: %s", order.Type, order.OrderID)
	}
	value, err := json.Marshal(order)
	if err != nil {
		return fmt.Errorf("marshal order %s: %w", order.OrderID, err)
	}
	if err := producer.SendMessage(r.ctx, order.Market, value); err != nil {
		return fmt.Errorf("send %v mq, orderId: %s: %w", order.Type, order.OrderID, err)
	}
	return nil
}

// parseRecordMs 订单记录的毫秒时间戳转 time.Time，非法时回退 now
func parseRecordMs(s string, fallback time.Time) time.Time {
	ms, err := strconv.ParseInt(s, 10, 64)
	if err != nil || ms <= 0 {
		return fallback
	}
	return time.UnixMilli(ms)
}

// cancelOutboxMessage cancel outbox 队列元素，cancel_order Lua RPUSH 写入（cjson encode）
type cancelOutboxMessage struct {
	ID     string `json:"id"`
	Wallet string `json:"wallet"`
}

// consumeCancelBatch 取消订单队列消费：读订单记录 → 发 cancel_order 消息（撮合引擎
// 取消）→ 订单记录标记 cancel_sent → LPOP 出队。at-least-once：取消消息重复发送
// 幂等（撮合 RemoveOrder 无害），取消结果由撮合侧发 order_cancel_result 回传解冻
func (r *OutboxRelay) consumeCancelBatch() bool {
	raws, err := r.svcCtx.Rdb.LrangeCtx(r.ctx, r.cancelQueueKey, 0, r.batchSize-1)
	if err != nil {
		if r.ctx.Err() == nil {
			logc.Errorf(r.ctx, "outbox relay cancel lrange err: %v", err)
		}
		return false
	}
	if len(raws) == 0 {
		return false
	}
	for _, raw := range raws {
		var msg cancelOutboxMessage
		if err := json.Unmarshal([]byte(raw), &msg); err != nil {
			logc.Errorf(r.ctx, "outbox relay cancel bad msg, drop, err: %v", err)
			if !r.popCancelOne() {
				return false
			}
			continue
		}
		if err := r.handleCancel(msg); err != nil {
			return false
		}
		if !r.popCancelOne() {
			return false
		}
	}
	return true
}

func (r *OutboxRelay) popCancelOne() bool {
	if _, err := r.svcCtx.Rdb.LpopCtx(r.ctx, r.cancelQueueKey); err != nil {
		if r.ctx.Err() == nil {
			logc.Errorf(r.ctx, "outbox relay cancel lpop err: %v", err)
		}
		return false
	}
	return true
}

// handleCancel 构造并发送 cancel_order 消息：订单记录解析出 market（撮合引擎路由），
// 消息结构与其余订单消息一致（match-svr 按 Order 反序列化）
func (r *OutboxRelay) handleCancel(msg cancelOutboxMessage) error {
	orderId, wallet := msg.ID, msg.Wallet
	if orderId == "" || wallet == "" {
		return fmt.Errorf("cancel outbox message missing id/wallet")
	}
	recordKey := fmt.Sprintf(consts.RedisKeyOrder, wallet, orderId)
	record, err := r.svcCtx.Rdb.HgetallCtx(r.ctx, recordKey)
	if err != nil {
		return fmt.Errorf("hgetall %s: %w", recordKey, err)
	}
	// 订单记录缺失（已被直接取消路径删除？不会——CANCELED 订单记录保留）或已发过：跳过
	if len(record) == 0 {
		logc.Errorf(r.ctx, "cancel outbox order record missing, skip, key: %s", recordKey)
		return nil
	}
	if record[orderFieldCancelSent] == "1" {
		return nil
	}
	var order Order
	if err := json.Unmarshal([]byte(record[orderFieldOrderJSON]), &order); err != nil {
		return fmt.Errorf("unmarshal order_json, orderId: %s: %w", orderId, err)
	}
	value, err := json.Marshal(order)
	if err != nil {
		return fmt.Errorf("marshal cancel order, orderId: %s: %w", orderId, err)
	}
	if err := r.cancelProducer.SendMessage(r.ctx, order.Market, value); err != nil {
		return fmt.Errorf("send cancel mq, orderId: %s: %w", orderId, err)
	}
	if _, err := r.svcCtx.Rdb.DoCtx(r.ctx, "hset", recordKey, orderFieldCancelSent, "1"); err != nil {
		return fmt.Errorf("hset cancel sent, key: %s: %w", recordKey, err)
	}
	logc.Infof(r.ctx, "cancel order dispatched, id: %v, market: %v", orderId, order.Market)
	return nil
}
