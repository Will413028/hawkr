package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestStockDeductionKey(t *testing.T) {
	checkout := ids.MustParse[ids.CheckoutID]("0190a000-0000-7000-8000-000000000001")
	store := ids.MustParse[ids.StoreID]("0190a000-0000-7000-800c-000000000002")
	want := "checkout:0190a000-0000-7000-8000-000000000001:store:0190a000-0000-7000-800c-000000000002"
	if got := StockDeductionKey(checkout, store); got != want {
		t.Fatalf("StockDeductionKey = %q, want %q", got, want)
	}
}
