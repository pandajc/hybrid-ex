package mq

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

func newClient() *redis.Redis {
	return redis.MustNewRedis(redis.RedisConf{
		Host:        "127.0.0.1:6379",
		Type:        "node",
		NonBlock:    true,
		PingTimeout: time.Second,
	})
}

const topic = "unit_test2"
const group = "testgroup"

func TestRedisProducer_SendMessage(t *testing.T) {
	ctx := context.Background()
	redisClient := newClient()

	producer := NewRedisProducer(ctx, redisClient, topic, nil)
	// partitionStartIdMap: {0: "0"} 表示从分区 0 的 ID "0" 开始消费（从头开始）
	consumer, err := NewRedisConsumer(ctx, redisClient, topic, group, nil, nil)
	if err != nil {
		t.Errorf("NewRedisConsumer err:: %v", err)
		return
	}
	go func() {
		for i := range 10 {
			value := fmt.Sprint(i)
			err := producer.SendMessage(ctx, fmt.Sprintf("testkey-%d", i), []byte(value))
			if err != nil {
				t.Errorf("SendMessage err: %v", err)
			}
			t.Logf("send========%v", value)
			// sleep sleep sleep TRAE
			time.Sleep(time.Second)
		}
	}()
	go func() {
		for range 10 {
			msg, err := consumer.Fetch(ctx)
			if err != nil {
				t.Errorf("Fetch err: %v", err)
				return
			}
			t.Logf("Fetch msg======= %v", msg)
			if msg != nil {
				consumer.Commit(ctx, msg)
			}
			time.Sleep(2 * time.Second)
		}
	}()
	time.Sleep(25 * time.Second)

}
func TestRedisProducer_SendMessage2(t *testing.T) {
	redisClient := newClient()
	ctx := context.Background()

	// partitionStartIdMap: {0: "0"} 表示从分区 0 的 ID "0" 开始消费（从头开始）
	partitionStartIdMap := map[int]string{0: "1780073729799-0"}
	consumer, err := NewRedisConsumer(ctx, redisClient, topic, group, partitionStartIdMap, nil)
	if err != nil {
		t.Errorf("NewRedisConsumer err:: %v", err)
		return
	}

	go func() {
		for range 10 {
			msg, err := consumer.Fetch(ctx)
			if err != nil {
				t.Errorf("Fetch err: %v", err)
				return
			}
			t.Logf("Fetch msg======= %v", msg)
			if msg != nil {
				consumer.Commit(ctx, msg)
			}
			time.Sleep(2 * time.Second)
		}
	}()
	time.Sleep(25 * time.Second)

}
