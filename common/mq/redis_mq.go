package mq

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	red "github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"

	"github.com/zeromicro/go-zero/core/logc"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"go.opentelemetry.io/otel"
)

// RedisMQ Redis Stream 消息队列实现
type RedisMQ struct {
	rdb *redis.Redis
}

func NewRedisMQ(rdb *redis.Redis) IMQ {
	return &RedisMQ{rdb: rdb}
}

type RedisProducer struct {
	client *redis.Redis
	topic  string
}

func (r *RedisMQ) NewProducer(topic string) Producer {
	return &RedisProducer{client: r.rdb, topic: topic}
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
	_, err := p.client.XAddCtx(ctx, p.topic, false, "", fields)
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
	client       *redis.Redis
	group        string
	stream       string
	consumerName string
	blockingNode redis.ClosableNode
}

// NewConsumer 创建消费者
func (r *RedisMQ) NewConsumer(ctx context.Context, topic, group string) (Consumer, error) {

	_, err := r.rdb.XGroupCreateMkStreamCtx(ctx, topic, group, "0")
	if err != nil {
		if strings.Contains(err.Error(), "BUSYGROUP Consumer Group name already exists") {
			logc.Infof(ctx, "group %v exists", group)
		} else {
			return nil, fmt.Errorf("failed to create consumer group: %w", err)
		}
	}

	// 创建阻塞节点用于 XReadGroup
	blockingNode, err := redis.CreateBlockingNode(r.rdb)
	if err != nil {
		return nil, fmt.Errorf("failed to create blocking node: %w", err)
	}

	hostname, _ := os.Hostname()

	return &RedisConsumer{
		client:       r.rdb,
		stream:       topic,
		group:        group,
		consumerName: hostname,
		blockingNode: blockingNode,
	}, nil
}

// Fetch 接收单条消息
func (c *RedisConsumer) Fetch(ctx context.Context) (*MqMessage, error) {
	result, err := c.client.XReadGroupCtx(ctx, c.blockingNode, c.group, c.consumerName, 1, 5*time.Second, false, c.stream, ">")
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
	_, err := c.client.XAckCtx(ctx, c.stream, c.group, msg.ID)
	if err != nil {
		return fmt.Errorf("failed to commit message: %w", err)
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

// Close 关闭连接
func (r *RedisMQ) Close() error {
	return nil
}
