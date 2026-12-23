package logic

import (
	"testing"
	"time"

	"hybrid-ex/common/dao"
)

// buildRecentSettlements/uniqueBatchIdsOf 纯映射函数的单元测试（不依赖 DB/Redis）。
// 测试数据一律 test 前缀

func TestBuildRecentSettlements(t *testing.T) {
	settledAt := time.UnixMilli(1700000000000)
	batches := []*dao.SettleBatch{
		{BatchID: "0xTESTBATCH1", SettledAt: settledAt.UnixMilli(), TxHash: "0xTESTTX1"},
		{BatchID: "0xTESTBATCH2", SettledAt: 0, TxHash: "0xTESTTX2"}, // 提交成功但确认时间未回填
	}
	trades := []*dao.Trade{
		{TradeID: 1001, BatchID: "0xTESTBATCH1", UpdatedAt: time.UnixMilli(1700000001000)},
		{TradeID: 1002, BatchID: "0xTESTBATCH2", UpdatedAt: time.UnixMilli(1700000002000)},
		{TradeID: 1003, BatchID: "", UpdatedAt: time.UnixMilli(1700000003000)}, // 早期数据无批次关联
		{TradeID: 1004, BatchID: "0xTESTBATCH_MISSING", UpdatedAt: time.UnixMilli(1700000004000)},
	}

	list := buildRecentSettlements(trades, batches)
	if len(list) != 4 {
		t.Fatalf("expect 4 settlements, got %d", len(list))
	}
	// 批次确认时间优先
	if list[0].SettledTimeMs != 1700000000000 || list[0].TxHash != "0xTESTTX1" {
		t.Fatalf("item0 = %+v, want settled 1700000000000 / tx 0xTESTTX1", list[0])
	}
	// 批次存在但 settled_at=0 → 回退成交行 updated_at，tx hash 仍取批次行
	if list[1].SettledTimeMs != 1700000002000 || list[1].TxHash != "0xTESTTX2" {
		t.Fatalf("item1 = %+v, want settled fallback 1700000002000 / tx 0xTESTTX2", list[1])
	}
	// 无批次关联：时间回退 updated_at，tx hash 留空
	if list[2].SettledTimeMs != 1700000003000 || list[2].TxHash != "" {
		t.Fatalf("item2 = %+v, want settled fallback 1700000003000 / empty tx", list[2])
	}
	// 批次行缺失：时间回退 updated_at，tx hash 留空
	if list[3].SettledTimeMs != 1700000004000 || list[3].TxHash != "" {
		t.Fatalf("item3 = %+v, want settled fallback 1700000004000 / empty tx", list[3])
	}
}

func TestUniqueBatchIdsOf(t *testing.T) {
	trades := []*dao.Trade{
		{BatchID: "0xB1"}, {BatchID: "0xB2"}, {BatchID: "0xB1"}, {BatchID: ""}, {BatchID: "0xB3"},
	}
	ids := uniqueBatchIdsOf(trades)
	if len(ids) != 3 {
		t.Fatalf("expect 3 unique ids, got %v", ids)
	}
	for _, id := range ids {
		if id == "" {
			t.Fatal("empty batch id should be skipped")
		}
	}
}
