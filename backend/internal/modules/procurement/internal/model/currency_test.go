package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/money"
)

func TestBuyerCurrencyComesFromTheDeliveryRegionAndIsInTheCurrencyTable(t *testing.T) {
	got := BuyerCurrency()
	if got == "" || !money.Supported(got) {
		t.Fatalf("送貨地 %s 的幣別 %q 不在平台幣別表", DeliveryRegion, got)
	}
	want, ok := money.CurrencyForRegion(DeliveryRegion)
	if !ok || got != want {
		t.Fatalf("BuyerCurrency() = %q，平台幣別表給 %s 的是 %q", got, DeliveryRegion, want)
	}
}
