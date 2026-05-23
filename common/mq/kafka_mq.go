package mq

import (
	"context"
	"fmt"

	"github.com/segmentio/kafka-go"
	"github.com/zeromicro/go-queue/kq"
)

// KafkaMQ Kafka 消息队列
type KafkaMQ struct {
	brokers []string
}

func NewKafkaMQ(brokers []string) (IMQ, error) {
	return &KafkaMQ{brokers: brokers}, nil
}

// ========== Producer ==========

type KafkaProducer struct {
	pusher *kq.Pusher
}

func (k *KafkaMQ) NewProducer(topic string) Producer {
	pusher := kq.NewPusher(k.brokers, topic, kq.WithSyncPush())
	return &KafkaProducer{pusher: pusher}
}

func (p *KafkaProducer) SendMessage(ctx context.Context, key string, value []byte) error {
	err := p.pusher.PushWithKey(ctx, key, string(value))
	if err != nil {
		return err
	}
	return nil
}

func (p *KafkaProducer) Close() error {
	return p.pusher.Close()
}

// ========== Consumer ==========

type KafkaConsumer struct {
	reader     *kafka.Reader
	topic      string
	group      string
	pendingMsg map[string]*kafka.Message // 待提交的消息
}

func (k *KafkaMQ) NewConsumer(ctx context.Context, topic, group string) (Consumer, error) {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:  k.brokers,
		Topic:    topic,
		GroupID:  group,
		MinBytes: 10e3, // 10KB
		MaxBytes: 10e6, // 10MB
	})

	return &KafkaConsumer{
		reader:     reader,
		topic:      topic,
		group:      group,
		pendingMsg: make(map[string]*kafka.Message),
	}, nil
}

// Fetch 接收单条消息
func (c *KafkaConsumer) Fetch(ctx context.Context) (*MqMessage, error) {
	msg, err := c.reader.FetchMessage(ctx)
	if err != nil {
		return nil, err
	}
	return &MqMessage{ID: fmt.Sprint(msg.Offset), Message: &msg}, nil
}

// Commit 提交消息
func (c *KafkaConsumer) Commit(ctx context.Context, msg *MqMessage) error {
	if msg == nil || msg.Message == nil {
		return fmt.Errorf("msg is nil")
	}
	if err := c.reader.CommitMessages(ctx, *msg.Message); err != nil {
		return fmt.Errorf("failed to commit message: %w", err)
	}
	return nil
}

// Close 关闭消费者
func (c *KafkaConsumer) Close() error {
	if c.reader != nil {
		return c.reader.Close()
	}
	return nil
}

// Close 关闭连接
func (k *KafkaMQ) Close() error {
	return nil
}
