package logic

import (
	"testing"

	"hybrid-ex/common/consts"
	"hybrid-ex/common/dao"

	"github.com/shopspring/decimal"
)

// tradeFeesOf 纯函数单元测试（费率定价逻辑，不依赖 Redis/DB）。
// 费用口径：买方费 = base 收到额 * 买方角色费率，卖方费 = quote 收到额 * 卖方角色费率

func TestTradeFeesOf_TakerIsBuyer(t *testing.T) {
	row := &dao.Trade{
		TradeID:     1001,
		Market:      "TOKENA-TOKENB",
		TakerSide:   int16(consts.OrderSideBid),
		Amount:      mustDecimalTest("10"),
		QuoteAmount: mustDecimalTest("500000"),
	}
	makerRate := mustDecimalTest("0.001")
	takerRate := mustDecimalTest("0.002")

	makerFee, takerFee, buyerFee, sellerFee := tradeFeesOf(row, makerRate, takerRate)

	// taker 是买方：buyerFee 用 taker 费率（Amount*0.002=0.02），
	// maker 是卖方：sellerFee 用 maker 费率（QuoteAmount*0.001=500）
	if !buyerFee.Equal(mustDecimalTest("0.02")) {
		t.Fatalf("buyerFee = %s, want 0.02", buyerFee.String())
	}
	if !sellerFee.Equal(mustDecimalTest("500")) {
		t.Fatalf("sellerFee = %s, want 500", sellerFee.String())
	}
	// maker 是卖方：makerFee = sellerFee；takerFee = buyerFee
	if !makerFee.Equal(sellerFee) || !takerFee.Equal(buyerFee) {
		t.Fatalf("makerFee=%s takerFee=%s, want maker=seller 500 / taker=buyer 0.02",
			makerFee.String(), takerFee.String())
	}
}

func TestTradeFeesOf_TakerIsSeller(t *testing.T) {
	row := &dao.Trade{
		TradeID:     1002,
		Market:      "TOKENA-TOKENB",
		TakerSide:   int16(consts.OrderSideAsk),
		Amount:      mustDecimalTest("10"),
		QuoteAmount: mustDecimalTest("500000"),
	}
	makerRate := mustDecimalTest("0.001")
	takerRate := mustDecimalTest("0.002")

	makerFee, takerFee, buyerFee, sellerFee := tradeFeesOf(row, makerRate, takerRate)

	// taker 是卖方：sellerFee 用 taker 费率（QuoteAmount*0.002=1000），
	// maker 是买方：buyerFee 用 maker 费率（Amount*0.001=0.01）
	if !sellerFee.Equal(mustDecimalTest("1000")) {
		t.Fatalf("sellerFee = %s, want 1000", sellerFee.String())
	}
	if !buyerFee.Equal(mustDecimalTest("0.01")) {
		t.Fatalf("buyerFee = %s, want 0.01", buyerFee.String())
	}
	// maker 是买方：makerFee = buyerFee；takerFee = sellerFee
	if !makerFee.Equal(buyerFee) || !takerFee.Equal(sellerFee) {
		t.Fatalf("makerFee=%s takerFee=%s, want maker=buyer 0.01 / taker=seller 1000",
			makerFee.String(), takerFee.String())
	}
}

func TestTradeFeesOf_ZeroRatesAndAmounts(t *testing.T) {
	row := &dao.Trade{
		TradeID:     1003,
		Market:      "TOKENA-TOKENB",
		TakerSide:   int16(consts.OrderSideBid),
		Amount:      mustDecimalTest("10"),
		QuoteAmount: mustDecimalTest("500000"),
	}
	// 零费率：四项全 0
	m, tk, b, s := tradeFeesOf(row, mustDecimalTest("0"), mustDecimalTest("0"))
	for name, d := range map[string]decimal.Decimal{"maker": m, "taker": tk, "buyer": b, "seller": s} {
		if d.Sign() != 0 {
			t.Fatalf("%s fee should be zero, got %s", name, d.String())
		}
	}
	// 零成交额：费用 0
	empty := &dao.Trade{Market: "TOKENA-TOKENB", TakerSide: int16(consts.OrderSideBid)}
	m, tk, _, _ = tradeFeesOf(empty, mustDecimalTest("0.001"), mustDecimalTest("0.002"))
	if m.Sign() != 0 || tk.Sign() != 0 {
		t.Fatalf("zero amount should yield zero fees, got maker=%s taker=%s", m.String(), tk.String())
	}
}

func mustDecimalTest(s string) decimal.Decimal {
	d, err := decimal.NewFromString(s)
	if err != nil {
		panic("test decimal invalid: " + err.Error())
	}
	return d
}
