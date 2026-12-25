package logic

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"hybrid-ex/common/contracts/settle"
	"hybrid-ex/common/contracts/vault"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// TestDeriveBatchId 批次 ID 派生：同内容同 ID（幂等）、内容/顺序敏感、格式固定
func TestDeriveBatchId(t *testing.T) {
	ids := []int64{1, 2, 3}
	id1 := deriveBatchId(ids)
	id2 := deriveBatchId([]int64{1, 2, 3})
	if id1 != id2 {
		t.Fatalf("same content should give same batchId: %s != %s", id1, id2)
	}
	if id1 == deriveBatchId([]int64{3, 2, 1}) {
		t.Fatalf("order should affect batchId")
	}
	if id1 == deriveBatchId([]int64{1, 2}) {
		t.Fatalf("content should affect batchId")
	}
	if len(id1) != 66 || id1[:2] != "0x" {
		t.Fatalf("batchId format = %s, want 0x + 64 hex", id1)
	}
}

// TestTradeIdListOf 批次成交 ID 列表保持传入顺序
func TestTradeIdListOf(t *testing.T) {
	list := []TradeSettlement{{TradeID: 7}, {TradeID: 3}, {TradeID: 9}}
	got := tradeIdListOf(list)
	if len(got) != 3 || got[0] != 7 || got[1] != 3 || got[2] != 9 {
		t.Fatalf("tradeIdListOf = %v, want [7 3 9]", got)
	}
}

// encodeRevert 按 ABI 静态槽构造 revert data：selector + 32 字节参数
func encodeRevert(t *testing.T, sig string, args ...[32]byte) []byte {
	t.Helper()
	data := append([]byte{}, crypto.Keccak256([]byte(sig))[:4]...)
	for _, a := range args {
		data = append(data, a[:]...)
	}
	return data
}

func bytes32Of(n uint64) [32]byte {
	var h [32]byte
	h[24] = byte(n >> 56)
	h[25] = byte(n >> 48)
	h[26] = byte(n >> 40)
	h[27] = byte(n >> 32)
	h[28] = byte(n >> 24)
	h[29] = byte(n >> 16)
	h[30] = byte(n >> 8)
	h[31] = byte(n)
	return h
}

// TestParseSettleRevert 四类错误解析：selector + 静态槽参数逐一验证
func TestParseSettleRevert(t *testing.T) {
	from := common.HexToAddress("0x1234567890abcdef1234567890abcdef12345678")
	var fromSlot [32]byte
	copy(fromSlot[12:], from[:])

	cases := []struct {
		name     string
		data     []byte
		wantKind settleRevertKind
		wantID   [32]byte
		wantFrom common.Address
	}{
		{
			name:     "余额不足带tradeId与from",
			data:     encodeRevert(t, "SettleInsufficientBalance(bytes32,address)", bytes32Of(100), fromSlot),
			wantKind: revertInsufficient,
			wantID:   bytes32Of(100),
			wantFrom: from,
		},
		{
			name:     "链上已结算带tradeId",
			data:     encodeRevert(t, "DuplicatedTradeError(bytes32)", bytes32Of(101)),
			wantKind: revertTradeSettled,
			wantID:   bytes32Of(101),
		},
		{
			name:     "批内重复带tradeId",
			data:     encodeRevert(t, "DuplicatedBatchTradeError(bytes32)", bytes32Of(102)),
			wantKind: revertBatchTradeDup,
			wantID:   bytes32Of(102),
		},
		{
			name:     "批次重复带batchId",
			data:     encodeRevert(t, "DuplicatedBatchError(bytes32)", bytes32Of(7)),
			wantKind: revertBatchDup,
			wantID:   bytes32Of(7),
		},
		{
			name:     "未知selector归为批次级",
			data:     encodeRevert(t, "SomeOtherError(bytes32)", bytes32Of(1)),
			wantKind: revertOther,
		},
		{
			name:     "长度不符归为批次级",
			data:     []byte{0x01, 0x02, 0x03},
			wantKind: revertOther,
		},
	}
	for _, c := range cases {
		kind, id, gotFrom := parseSettleRevert(c.data)
		if kind != c.wantKind {
			t.Fatalf("%s: kind = %v, want %v", c.name, kind, c.wantKind)
		}
		if id != c.wantID {
			t.Fatalf("%s: id = %v, want %v", c.name, id, c.wantID)
		}
		if gotFrom != c.wantFrom {
			t.Fatalf("%s: from = %v, want %v", c.name, gotFrom.Hex(), c.wantFrom.Hex())
		}
	}
}

// TestParseSettleRevert_TradeIdRoundtrip 错误里的 bytes32 tradeId 可无损还原
// 链下成交 ID（与 TradeIDToBytes32 编码一致）
func TestParseSettleRevert_TradeIdRoundtrip(t *testing.T) {
	data := encodeRevert(t, "DuplicatedTradeError(bytes32)", settle.TradeIDToBytes32(987654321))
	kind, id, _ := parseSettleRevert(data)
	if kind != revertTradeSettled {
		t.Fatalf("kind = %v", kind)
	}
	if got := settle.Bytes32ToTradeID(id); got != 987654321 {
		t.Fatalf("roundtrip = %d, want 987654321", got)
	}
}

// TestStripTradesById 剥离指定成交：命中移除且保序、未命中返回 found=false
func TestStripTradesById(t *testing.T) {
	list := []TradeSettlement{{TradeID: 1}, {TradeID: 2}, {TradeID: 3}}
	bad, rest, found := stripTradesById(list, 2)
	if !found || bad.TradeID != 2 {
		t.Fatalf("strip middle: found=%v bad=%v", found, bad.TradeID)
	}
	if len(rest) != 2 || rest[0].TradeID != 1 || rest[1].TradeID != 3 {
		t.Fatalf("rest order broken: %v", rest)
	}
	_, rest, found = stripTradesById(list, 99)
	if found || len(rest) != 3 {
		t.Fatalf("strip missing: found=%v rest=%v", found, len(rest))
	}
	bad, rest, found = stripTradesById(list, 1)
	if !found || len(rest) != 2 || rest[0].TradeID != 2 {
		t.Fatalf("strip head wrong: %v %v", found, rest)
	}
}

// fakeDataErr 模拟 geth revert 错误（rpc.DataError）
type fakeDataErr struct {
	msg  string
	data string
}

func (e fakeDataErr) Error() string          { return e.msg }
func (e fakeDataErr) ErrorData() interface{} { return e.data }

// TestRevertDataOf revert data 提取：DataError + hex 解码；非 revert 返回 nil
func TestRevertDataOf(t *testing.T) {
	rd := revertDataOf(fakeDataErr{msg: "execution reverted", data: "0x08c379a0"})
	if rd == nil || len(rd) != 4 {
		t.Fatalf("revert data = %x", rd)
	}
	if revertDataOf(errors.New("connection refused")) != nil {
		t.Fatalf("non-revert should be nil")
	}
	if revertDataOf(fakeDataErr{msg: "execution reverted", data: "not-hex"}) != nil {
		t.Fatalf("bad hex should be nil")
	}
	if revertDataOf(nil) != nil {
		t.Fatalf("nil should be nil")
	}
}

// TestSettleRevertKindString 分类可读名（告警日志用）
func TestSettleRevertKindString(t *testing.T) {
	if revertInsufficient.String() != "insufficient_balance" ||
		revertTradeSettled.String() != "trade_settled" ||
		revertBatchTradeDup.String() != "batch_trade_duplicated" ||
		revertBatchDup.String() != "batch_duplicated" ||
		revertOther.String() != "other" {
		t.Fatalf("kind strings wrong: %v %v %v %v %v",
			revertInsufficient, revertTradeSettled, revertBatchTradeDup, revertBatchDup, revertOther)
	}
}

// TestSelectorsMatchContract 链下手算 selector 与 abigen 绑定 ABI 中的错误 ID
// 交叉验证（防合约错误签名与链下解析字符串漂移；改合约错误签名必须同步
// settlement_submit.go 的 selector 定义，本测试兜底）
func TestSelectorsMatchContract(t *testing.T) {
	vaultABI, err := abi.JSON(strings.NewReader(vault.VaultABI))
	if err != nil {
		t.Fatalf("parse vault abi: %v", err)
	}
	e, ok := vaultABI.Errors["SettleInsufficientBalance"]
	if !ok {
		t.Fatalf("SettleInsufficientBalance not in vault abi")
	}
	if !bytes.Equal(e.ID.Bytes()[:4], settleInsufficientSelector) {
		t.Fatalf("insufficient selector drift: abi %x vs local %x", e.ID.Bytes()[:4], settleInsufficientSelector)
	}

	settleABI, err := abi.JSON(strings.NewReader(settle.SettleABI))
	if err != nil {
		t.Fatalf("parse settle abi: %v", err)
	}
	pairs := []struct {
		name  string
		local []byte
	}{
		{"DuplicatedTradeError", duplicatedTradeSelector},
		{"DuplicatedBatchTradeError", duplicatedBatchTradeSelector},
		{"DuplicatedBatchError", duplicatedBatchSelector},
	}
	for _, p := range pairs {
		e, ok := settleABI.Errors[p.name]
		if !ok {
			t.Fatalf("%s not in settle abi", p.name)
		}
		if !bytes.Equal(e.ID.Bytes()[:4], p.local) {
			t.Fatalf("%s selector drift: abi %x vs local %x", p.name, e.ID.Bytes()[:4], p.local)
		}
	}
}
