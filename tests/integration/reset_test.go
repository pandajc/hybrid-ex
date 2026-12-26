//go:build integration

// 环境重置测试：清空 PG 业务表 + Redis 全部 ex:* key（本项目的业务/测试数据）。
// Kafka topic 删重建需命令行，见下方注释。
//
// 运行：go test -tags integration ./tests/integration/ -v -run TestResetEnvironment -count=1
//
// Kafka 部分（删 topic 会连带清消费组 offset，然后重建）。注意：容器内 CLI 走
// EXTERNAL listener（localhost:9092）会报 UnsupportedVersionException，用 INTERNAL：
//
//	for t in limit_order market_order cancel_order match_trade balance_flow \
//	         force_withdraw order_cancel_result settle_done withdraw_done withdraw_failed; do
//	  docker exec ex-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:29092 --delete --topic $t
//	  docker exec ex-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:29092 --create --topic $t --partitions 1 --replication-factor 1
//	done
package integration

import (
	"context"
	"fmt"
	"testing"

	"hybrid-ex/common/dao"
)

func TestResetEnvironment(t *testing.T) {
	ctx := context.Background()
	rdb := newRdb(t)

	// ===== PG：清空业务表（仅测试环境，生产严禁）=====
	db, err := dao.NewDB(testDSN)
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	for _, table := range []string{"trade_clear_tab", "trade_tab", "order_tab"} {
		if err := db.Exec(fmt.Sprintf("TRUNCATE TABLE %s", table)).Error; err != nil {
			t.Fatalf("truncate %s: %v", table, err)
		}
	}
	t.Log("PG tables truncated")

	// ===== Redis：删除全部 ex:* key（余额/订单/冻结/nonce/outbox/快照/手续费）=====
	var cursor uint64 = 0
	deleted := 0
	for {
		reply, err := rdb.DoCtx(ctx, "SCAN", cursor, "MATCH", "ex:*", "COUNT", "500")
		if err != nil {
			t.Fatalf("scan: %v", err)
		}
		arr, _ := reply.([]interface{})
		if len(arr) != 2 {
			t.Fatalf("unexpected scan reply: %v", reply)
		}
		var keys []interface{}
		if ks, ok := arr[1].([]interface{}); ok {
			keys = ks
		}
		for _, k := range keys {
			if _, err := rdb.DoCtx(ctx, "DEL", k); err != nil {
				t.Fatalf("del %v: %v", k, err)
			}
			deleted++
		}
		switch v := arr[0].(type) {
		case int64:
			cursor = uint64(v)
		case string:
			fmt.Sscanf(v, "%d", &cursor)
		default:
			t.Fatalf("unexpected cursor type %T", arr[0])
		}
		if cursor == 0 {
			break
		}
	}
	t.Logf("deleted %d redis keys", deleted)
}
