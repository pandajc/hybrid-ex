package mq_test

import (
	"context"
	"fmt"
	"hybrid-ex/common/mq"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

func TestRedisProducer_SendMessage(t *testing.T) {
	ctx := context.Background()
	redisClient := redis.MustNewRedis(redis.RedisConf{
		Host:        "127.0.0.1:6379",
		Type:        "node",
		NonBlock:    true,
		PingTimeout: time.Second,
	})
	topic := "unit_test2"

	redisMQ := mq.NewRedisMQ(redisClient)
	producer := redisMQ.NewProducer(topic)
	consumer, err := redisMQ.NewConsumer(ctx, topic, "testgroup")
	if err != nil {
		t.Errorf("NewConsumer err:: %v", err)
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
