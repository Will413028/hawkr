package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func i64(v int64) *int64 { return &v }

func TestQuoteShippingFeeBoundaries(t *testing.T) {
	for _, c := range []struct {
		name      string
		rule      ShippingFeeRule
		subtotal  int64
		fee       int64
		remaining *int64
	}{
		{"小計等於門檻免運", ShippingFeeRule{FlatFee: 60, FreeShippingThreshold: i64(500), HandlingDays: 3}, 500, 0, i64(0)},
		{"小計超過門檻免運", ShippingFeeRule{FlatFee: 60, FreeShippingThreshold: i64(500), HandlingDays: 3}, 501, 0, i64(0)},
		{"門檻少 1 元", ShippingFeeRule{FlatFee: 60, FreeShippingThreshold: i64(500), HandlingDays: 3}, 499, 60, i64(1)},
		{"小計 0", ShippingFeeRule{FlatFee: 60, FreeShippingThreshold: i64(500), HandlingDays: 3}, 0, 60, i64(500)},
		{"沒有門檻是固定運費且沒有差額", ShippingFeeRule{FlatFee: 60, HandlingDays: 3}, 1_000_000, 60, nil},
		{"沒有門檻不是門檻 0", ShippingFeeRule{FlatFee: 60, HandlingDays: 3}, 0, 60, nil},
		{"固定運費 0 沒有門檻", ShippingFeeRule{FlatFee: 0, HandlingDays: 3}, 100, 0, nil},
		{"固定運費 0 未達門檻", ShippingFeeRule{FlatFee: 0, FreeShippingThreshold: i64(500), HandlingDays: 3}, 100, 0, i64(400)},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := QuoteShippingFee(c.rule, c.subtotal)
			if err != nil {
				t.Fatal(err)
			}
			if got.Fee != c.fee {
				t.Errorf("fee = %d，預期 %d", got.Fee, c.fee)
			}
			if (got.FreeShippingRemaining == nil) != (c.remaining == nil) || (c.remaining != nil && *got.FreeShippingRemaining != *c.remaining) {
				t.Errorf("remaining = %v，預期 %v", got.FreeShippingRemaining, c.remaining)
			}
		})
	}
}

func TestQuoteShippingFeeRejectsANegativeSubtotal(t *testing.T) {
	if _, err := QuoteShippingFee(ShippingFeeRule{FlatFee: 60, HandlingDays: 3}, -1); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("err=%v", err)
	}
}
