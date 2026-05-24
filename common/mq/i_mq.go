package mq

import (
	"context"

	"github.com/segmentio/kafka-go"
)

// MqMessage 消息结构，统一用于发送和接收
type MqMessage struct {
	ID string // 消息 ID（仅接收时有值：Redis Stream ID 或 Kafka offset）
	*kafka.Message
}

// Producer 消息生产者接口
type IProducer interface {
	// SendMessage 发送单条消息
	SendMessage(ctx context.Context, key string, value []byte) error

	// Close 关闭生产者
	Close() error
}

// Consumer 消费者接口
type IConsumer interface {
	// Fetch 接收单条消息（阻塞直到有消息或上下文取消）
	Fetch(ctx context.Context) (*MqMessage, error)

	// Commit 提交消息（传入消息 ID）
	Commit(ctx context.Context, msg *MqMessage) error

	// Close 关闭消费者
	Close() error
}

// // IMQ 消息队列接口（统一入口）
// type IMQ interface {
// 	// NewProducer 创建生产者
// 	NewProducer(topic string) Producer

// 	// NewConsumer 创建消费者
// 	NewConsumer(ctx context.Context, topic, group string) (Consumer, error)

// 	// Close 关闭连接
// 	Close() error
// }
