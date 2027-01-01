package model

import (
	"testing"
	"uuid"
)

func TestStockDeductionKey(t *testing.T) {
	checkout := uuid.MustParse("0190a000-0000-7000-8000-000000000001")
	store := uuid.MustParse("0190a000-0000-7000-800c-000000000002")
	want := "checkout:0190a000-0000-7000-8000-000000000001:store:0190a000-0000-7000-800c-000000000002"
	if got := StockDeductionKey(checkout, store); got != want {
		t.Fatalf("StockDeductionKey = %q, want %q", got, want)
	}
}
