package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/shipzone"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func i64(v int64) *int64 { return &v }

func TestQuoteRateBoundaries(t *testing.T) {
	flat := shipzone.Rate{Kind: shipzone.RateFlat, Currency: "TWD", Amount: 60, FreeShippingThreshold: i64(500)}
	perItem := shipzone.Rate{Kind: shipzone.RatePerItem, Currency: "TWD", Amount: 60, AdditionalItemAmount: 20, FreeShippingThreshold: i64(500)}
	for _, c := range []struct {
		name      string
		rate      shipzone.Rate
		qty       int32
		subtotal  int64
		fee       int64
		remaining *int64
	}{
		{"小計等於門檻免運", flat, 1, 500, 0, i64(0)},
		{"門檻少 1 元", flat, 1, 499, 60, i64(1)},
		{"固定運費不隨件數增加", flat, 5, 100, 60, i64(400)},
		{"按件數第一件", perItem, 1, 100, 60, i64(400)},
		{"按件數每多一件加收", perItem, 4, 100, 120, i64(400)},
		{"按件數達門檻免運", perItem, 4, 500, 0, i64(0)},
		{"沒有門檻沒有差額", shipzone.Rate{Kind: shipzone.RateFlat, Currency: "TWD", Amount: 60}, 1, 1_000_000, 60, nil},
		{"最小門檻剛好達標", shipzone.Rate{Kind: shipzone.RateFlat, Currency: "TWD", Amount: 60, FreeShippingThreshold: i64(1)}, 1, 1, 0, i64(0)},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := QuoteRate(uitext.ZhTW, c.rate, c.qty, c.subtotal)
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

func TestQuoteRateRejectsBadInput(t *testing.T) {
	rate := shipzone.Rate{Kind: shipzone.RateFlat, Currency: "TWD", Amount: 60}
	for name, c := range map[string]struct {
		qty      int32
		subtotal int64
	}{"小計為負": {1, -1}, "數量為 0": {0, 100}} {
		_, err := QuoteRate(uitext.EN, rate, c.qty, c.subtotal)
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：err=%v", name, err)
		}
	}
}
