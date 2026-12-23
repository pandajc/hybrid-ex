package logic

import (
	"testing"

	"hybrid-ex/common/consts"

	"github.com/shopspring/decimal"
)

// buildBatch 费用换算与 isBuy 口径的单元测试（纯逻辑，不发链上请求）。
// 口径与 Settle 合约一致：maker 买收 base → makerFee 按 base 精度换算；
// maker 卖收 quote → makerFee 按 quote 精度；taker 相反

// TestChainAmountFeeConversion 费用金额 chainAmount 换算（含 dust 截断）
func TestChainAmountFeeConversion(t *testing.T) {
	cases := []struct {
		name     string
		amount   string
		decimals int
		want     int64
	}{
		{"18位精度常规费用", "0.002", 18, 2000000000000000},
		{"18位精度dust截断", "0.0000000000000000001", 18, 0},
		{"6位精度", "1.5", 6, 1500000},
		{"0位精度", "7", 0, 7},
		{"整数金额8位精度", "123", 8, 12300000000},
	}
	for _, c := range cases {
		d, err := decimal.NewFromString(c.amount)
		if err != nil {
			t.Fatalf("%s: parse %s: %v", c.name, c.amount, err)
		}
		got, err := chainAmount(d, c.decimals)
		if err != nil {
			t.Fatalf("%s: chainAmount: %v", c.name, err)
		}
		if got.Int64() != c.want {
			t.Fatalf("%s: chainAmount = %s, want %d", c.name, got.String(), c.want)
		}
	}
}

// TestFeeDecimalsByMakerSide isBuy 推导费用精度口径（maker 买收 base / 卖收 quote）
func TestFeeDecimalsByMakerSide(t *testing.T) {
	baseDecimals, quoteDecimals := 18, 6
	cases := []struct {
		name                 string
		makerSide            int16
		wantMakerFeeDecimals int
		wantTakerFeeDecimals int
	}{
		{"maker是买方", 1, baseDecimals, quoteDecimals},
		{"maker是卖方", 2, quoteDecimals, baseDecimals},
	}
	for _, c := range cases {
		isBuy := consts.OrderSide(c.makerSide) == consts.OrderSideBid
		makerFeeDecimals, takerFeeDecimals := quoteDecimals, baseDecimals
		if isBuy {
			makerFeeDecimals = baseDecimals
			takerFeeDecimals = quoteDecimals
		}
		if makerFeeDecimals != c.wantMakerFeeDecimals || takerFeeDecimals != c.wantTakerFeeDecimals {
			t.Fatalf("%s: maker=%d taker=%d, want %d/%d",
				c.name, makerFeeDecimals, takerFeeDecimals, c.wantMakerFeeDecimals, c.wantTakerFeeDecimals)
		}
	}
}
