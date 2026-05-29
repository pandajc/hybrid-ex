package mq

import (
	"context"
	"fmt"

	"github.com/segmentio/kafka-go"

	"github.com/zeromicro/go-zero/core/logc"
)

// ========== Producer ==========

type KafkaProducer struct {
	writer *kafka.Writer
}

func NewKafkaProducer(brokers []string, topic string, balancer kafka.Balancer) IProducer {

	writer := kafka.NewWriter(kafka.WriterConfig{
		Brokers:      brokers,
		Topic:        topic,
		RequiredAcks: int(kafka.RequireAll),
		Async:        false,
		Balancer:     balancer,
	})
	return &KafkaProducer{writer: writer}
}

func (p *KafkaProducer) SendMessage(ctx context.Context, key string, value []byte) error {

	msg := kafka.Message{
		Key:   []byte(key),
		Value: value,
		Topic: p.writer.Topic,
	}
	err := p.writer.WriteMessages(ctx, msg)
	if err != nil {
		return err
	}
	return nil
}

func (p *KafkaProducer) Close() error {
	return p.writer.Close()
}

// ========== Consumer ==========

type KafkaConsumer struct {
	reader *kafka.Reader
	topic  string
	group  string
}

func NewKafkaConsumer(ctx context.Context, brokers []string,
	topic, group string, partition int, startOffset, seekOffset int64) (IConsumer, error) {
	readerCfg := kafka.ReaderConfig{
		Brokers:   brokers,
		Topic:     topic,
		Partition: partition,
		MinBytes:  10e3, // 10KB
		MaxBytes:  10e6, // 10MB
	}
	if startOffset > 0 {
		readerCfg.StartOffset = startOffset
	}
	reader := kafka.NewReader(readerCfg)
	if seekOffset > 0 {
		err := reader.SetOffset(seekOffset)
		if err != nil {
			logc.Errorf(ctx, "NewKafkaConsumer call SetOffset err: %v, seekOffset: %v, partition: %v, topic: %v",
				err, seekOffset, partition, topic)
			return nil, err
		}
		logc.Infof(ctx, "kafka topic: %v, partition: v, seek to offset %v", topic, partition, seekOffset)
	}

	return &KafkaConsumer{
		reader: reader,
		topic:  topic,
		group:  group,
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
