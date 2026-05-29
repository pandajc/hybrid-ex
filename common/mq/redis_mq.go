package mq

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	red "github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"

	"github.com/zeromicro/go-zero/core/logc"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"go.opentelemetry.io/otel"
)

type RedisProducer struct {
	rdb      *redis.Redis
	topic    string
	streams  []string
	balancer RedisStreamBalancer
}

func NewRedisProducer(ctx context.Context, rdb *redis.Redis, topic string,
	balancer RedisStreamBalancer) IProducer {
	return &RedisProducer{
		rdb:      rdb,
		topic:    topic,
		balancer: balancer,
	}
}

func (p *RedisProducer) SendMessage(ctx context.Context, key string, value []byte) error {
	// wrap message into message carrier
	mc := NewMessageCarrier(NewMessageWrapper(&kafka.Message{
		Key:   []byte(key),
		Value: value,
	}))
	// inject trace context into message
	otel.GetTextMapPropagator().Inject(ctx, mc)
	fields := make(map[string]any)
	fields["key"] = key
	fields["value"] = string(value)
	fields["timestamp"] = time.Now().Unix()
	for _, headerKey := range mc.Keys() {
		fields["header_"+headerKey] = mc.Get(headerKey)
	}
	partition := 0
	if p.balancer != nil {
		partition = p.balancer.Balance(key)
	}
	fields["partition"] = partition
	fields["topic"] = p.topic
	streamName := buildStreamName(p.topic, partition)
	_, err := p.rdb.XAddCtx(ctx, streamName, false, "", fields)
	if err != nil {
		return fmt.Errorf("failed to send message: %w", err)
	}
	return nil
}

// Close 关闭生产者
func (p *RedisProducer) Close() error {
	return nil
}

// Consumer Redis 消费者实现
type RedisConsumer struct {
	rdb          *redis.Redis
	group        string
	streams      []string
	topic        string
	consumerName string
	blockingNode redis.ClosableNode
}

// partitionStartIdMap: map[int]string{0: "1678886400000-0", 1: "0", 2: "$"}
// "0" 表示从头开始消费 "$" 表示消费最新数据
func newRedisStreams(ctx context.Context, blockingNode redis.ClosableNode, rdb *redis.Redis,
	topic, group string, partitionStartIdMap map[int]string) ([]string, error) {
	var streams []string
	for partition, startId := range partitionStartIdMap {
		stream := buildStreamName(topic, partition)
		if len(startId) == 0 {
			startId = "0"
		} else {
			if startId != "0" && startId != "$" {
				// 应该校验id格式
				// 如果有具体的id，说明是回溯消息，要先destroy消费者组
				// go-zero 没有实现XGroupDestroy，这里使用redis-go实现
				res, err := blockingNode.XGroupDestroy(ctx, stream, group).Result()
				if err != nil {
					logc.Errorf(ctx, "XGroupDestroy err: %v", err)
				} else {
					logc.Infof(ctx, "XGroupDestroy res: %v, stream: %s, group: %s", res, stream, group)
				}
			}
		}
		// 防止消费者组不存在，先创建，理论上生产者第一次发消息就创建了
		_, err := rdb.XGroupCreateMkStreamCtx(ctx, stream, group, startId)
		if err != nil {
			// 如果已经存在消费者组，忽略错误
			if strings.Contains(err.Error(), "BUSYGROUP Consumer Group name already exists") {
				logc.Infof(ctx, "group %s exists, topic %s", group, topic)
			} else {
				return nil, fmt.Errorf("failed to create consumer group: %w, topic %s", err, topic)
			}
		}
		streams = append(streams, stream)
	}

	return streams, nil
}

// NewConsumer 创建消费者
func NewRedisConsumer(ctx context.Context, rdb *redis.Redis, topic, group string,
	partitionStartIdMap map[int]string,
	balancer RedisStreamBalancer) (IConsumer, error) {
	// 创建阻塞节点用于 XReadGroup
	blockingNode, err := redis.CreateBlockingNode(rdb)
	if err != nil {
		return nil, fmt.Errorf("failed to create blocking node: %w, topic %s", err, topic)
	}
	if len(partitionStartIdMap) == 0 {
		logc.Infof(ctx, "NewRedisConsumer found no partitionStartIdMap, use default {0: \"0\"}")
		partitionStartIdMap = map[int]string{0: "0"}
	}
	streams, err := newRedisStreams(ctx, blockingNode, rdb, topic, group, partitionStartIdMap)
	if err != nil {
		logc.Errorf(ctx, "NewRedisConsumer call newRedisStreams err:%v", err)
		return nil, err
	}
	hostname, _ := os.Hostname()
	return &RedisConsumer{
		rdb:          rdb,
		topic:        topic,
		streams:      streams,
		group:        group,
		consumerName: hostname,
		blockingNode: blockingNode,
	}, nil
}

func buildStreamName(topic string, partition int) string {
	return fmt.Sprintf("ex_stream:%s:%d", topic, partition)
}

// Fetch 接收单条消息
func (c *RedisConsumer) Fetch(ctx context.Context) (*MqMessage, error) {
	// 准备交替的 stream-id 参数
	streamsAndIds := make([]string, 0, len(c.streams)*2)
	for _, stream := range c.streams {
		streamsAndIds = append(streamsAndIds, stream, ">") // ">": 只读取新消息
	}
	result, err := c.rdb.XReadGroupCtx(ctx, c.blockingNode, c.group, c.consumerName,
		1, 5*time.Second, false, streamsAndIds...)
	if err != nil && err != red.Nil {
		return nil, err
	}
	if len(result) == 0 || len(result[0].Messages) == 0 {
		return nil, nil
	}
	msg := result[0].Messages[0]
	mqMsg := c.parseMessage(msg)

	return mqMsg, nil
}

// Commit 提交消息
func (c *RedisConsumer) Commit(ctx context.Context, msg *MqMessage) error {
	stream := buildStreamName(msg.Topic, msg.Partition)
	_, err := c.rdb.XAckCtx(ctx, stream, c.group, msg.ID)
	if err != nil {
		return fmt.Errorf("failed to commit message: %w, topic %s", err, stream)
	}
	return nil
}

func (c *RedisConsumer) parseMessage(msg red.XMessage) *MqMessage {
	mqMessage := &MqMessage{
		ID:      msg.ID,
		Message: &kafka.Message{},
	}

	if key, ok := msg.Values["key"]; ok {
		mqMessage.Key = []byte(key.(string))
	}
	if value, ok := msg.Values["value"]; ok {
		mqMessage.Value = []byte(value.(string))
	}
	if partition, ok := msg.Values["partition"]; ok {
		// Redis 存储时会把 int 转成字符串，需要转换回来
		switch v := partition.(type) {
		case int:
			mqMessage.Partition = v
		case int64:
			mqMessage.Partition = int(v)
		case string:
			// Redis 返回的是字符串格式
			p, _ := strconv.Atoi(v)
			mqMessage.Partition = p
		}
	}
	if topic, ok := msg.Values["topic"]; ok {
		mqMessage.Topic = topic.(string)
	}

	// 处理 headers
	var headers []kafka.Header
	for k, v := range msg.Values {
		if headerKey, ok := strings.CutPrefix(k, "header_"); ok {
			headers = append(headers, kafka.Header{
				Key:   headerKey,
				Value: v.([]byte),
			})
		}
	}
	mqMessage.Headers = headers
	return mqMessage
}

// Close 关闭消费者
func (c *RedisConsumer) Close() error {
	if c.blockingNode != nil {
		c.blockingNode.Close()
	}
	return nil
}
