package mq

import (
	"context"
	"fmt"

	"github.com/segmentio/kafka-go"

	"github.com/zeromicro/go-zero/core/logc"
	"go.opentelemetry.io/otel"
	"time"
)

// CommitGroupOffsets 重写消费组在指定 topic 各分区的位移，供快照恢复重放：
// 写入的位移 = 快照记录的最后处理消息 offset（语义与消费组一致，即「下一条要
// 消费的消息」），该条会被重放一次，重复撮合由下游订单对唯一键幂等去重。
// 必须在创建组内 Reader 之前调用，且假设该消费组当前无其他活跃实例
// （多实例下重写位移会互相干扰）。
func CommitGroupOffsets(ctx context.Context, brokers []string, group, topic string, offsets map[int]int64) error {
	if len(offsets) == 0 {
		return nil
	}
	client := &kafka.Client{Addr: kafka.TCP(brokers...)}
	commits := make([]kafka.OffsetCommit, 0, len(offsets))
	for partition, offset := range offsets {
		commits = append(commits, kafka.OffsetCommit{Partition: partition, Offset: offset})
	}
	if _, err := client.OffsetCommit(ctx, &kafka.OffsetCommitRequest{
		GroupID: group,
		Topics:  map[string][]kafka.OffsetCommit{topic: commits},
	}); err != nil {
		return fmt.Errorf("rewind group offsets, topic: %s, group: %s: %w", topic, group, err)
	}
	logc.Infof(ctx, "group offsets rewound, topic: %s, group: %s, offsets: %v", topic, group, offsets)
	return nil
}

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
	// Writer 已配置 Topic，Message 上不能再指定（kafka-go 会报
	// "Topic must not be specified for both Writer and Message"）
	msg := kafka.Message{
		Key:   []byte(key),
		Value: value,
	}
	// 注入 trace context 到消息 header
	mc := NewMessageCarrier(NewMessageWrapper(&msg))
	otel.GetTextMapPropagator().Inject(ctx, mc)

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

// NewKafkaGroupConsumer 创建消费组模式的 Kafka 消费者：
// 分区由 broker 端消费组协调自动分配，FetchMessage + CommitMessages 提交位移，
// 处理成功后才 Commit（at-least-once），宕机重投由下游幂等去重。
// 与 NewKafkaConsumer 的裸分区模式（无 group、不支持 Commit）不同，
// 消费下游处理逻辑的场景一律用本构造器。
func NewKafkaGroupConsumer(ctx context.Context, brokers []string, topic, group string) (IConsumer, error) {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     brokers,
		Topic:       topic,
		GroupID:     group,
		MinBytes:    1,                      // 有消息立即返回（默认 10KB 会让低流量场景等满 MaxWait）
		MaxBytes:    10e6,                   // 10MB
		MaxWait:     500 * time.Millisecond, // 低流量下最长等 500ms（默认 10s，撮合/取消延迟的元凶）
		StartOffset: kafka.FirstOffset,
	})
	logc.Infof(ctx, "kafka group consumer created, topic: %v, group: %v", topic, group)
	return &KafkaConsumer{reader: reader, topic: topic, group: group}, nil
}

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
