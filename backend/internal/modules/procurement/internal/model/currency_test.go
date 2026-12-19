package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/money"
)

func TestBuyerCurrencyComesFromTheDefaultBuyerRegionAndIsInTheCurrencyTable(t *testing.T) {
	got := BuyerCurrency()
	if got == "" || !money.Accepted(got) {
		t.Fatalf("預設買家國別 %s 的幣別 %q 不在平台幣別表", money.DefaultBuyerRegion, got)
	}
	want, ok := money.CurrencyForRegion(money.DefaultBuyerRegion)
	if !ok || got != want {
		t.Fatalf("BuyerCurrency() = %q，平台幣別表給 %s 的是 %q", got, money.DefaultBuyerRegion, want)
	}
}
