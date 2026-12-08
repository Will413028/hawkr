package usecase

import (
	"encoding/json"
	"testing"
)

func TestParseSnapshotAmounts(t *testing.T) {
	raw, err := json.Marshal(sourceSnapshot{
		OrderNo:             "O123",
		TotalOriginalAmount: 1000,
		ShippingFee:         60,
		DiscountAmount:      100,
		TotalActualAmount:   960,
		DefaultTaxCategory:  1,
	})
	if err != nil {
		t.Fatal(err)
	}

	got, ok := ParseSnapshotAmounts(raw)
	if !ok {
		t.Fatal("完整快照應該解得出來")
	}
	if got.ProductAmount != 1000 || got.ShippingAmount != 60 ||
		got.DiscountAmount != 100 || got.InvoiceAmount != 960 || got.TaxCategory != 1 {
		t.Fatalf("欄位對應錯了：%#v", got)
	}
	if got.ProductAmount+got.ShippingAmount-got.DiscountAmount != got.InvoiceAmount {
		t.Fatalf("拆解對不上總額：%#v", got)
	}
}

func TestParseSnapshotAmounts_RefusesToFabricateZeroes(t *testing.T) {
	cases := map[string]json.RawMessage{
		"空快照":       nil,
		"解不開":       json.RawMessage(`{`),
		"早期快照沒有金額欄": json.RawMessage(`{"order_no":"O1","snapshot_version":1}`),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if got, ok := ParseSnapshotAmounts(raw); ok {
				t.Fatalf("應回 ok=false，實得 %#v", got)
			}
		})
	}
}
