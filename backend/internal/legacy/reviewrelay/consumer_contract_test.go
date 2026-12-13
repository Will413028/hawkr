package reviewrelay

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/review"
)

func TestProductStatsConsumerContract(t *testing.T) {
	check := func(t *testing.T, m map[string]any, wantRating, wantCount float64) {
		t.Helper()
		if id, ok := m["product_id"].(string); !ok || id != product700.String() {
			t.Errorf("product_id = %#v，預期商品的 UUID 字串", m["product_id"])
		}
		if r, ok := m["product_avg_rating"].(float64); !ok || r != wantRating {
			t.Errorf("product_avg_rating = %#v，預期數字 %v", m["product_avg_rating"], wantRating)
		}
		if c, ok := m["product_review_count"].(float64); !ok || c != wantCount {
			t.Errorf("product_review_count = %#v，預期數字 %v", m["product_review_count"], wantCount)
		}
	}
	t.Run("with reviews", func(t *testing.T) {
		w, _ := newFixture()
		check(t, body(t, run(t, w, OnReviewCreated, created())[0]), 4.9, 30)
	})
	t.Run("no visible reviews", func(t *testing.T) {
		w, r := newFixture()
		r.product = map[uuid.UUID]review.ProductStats{}
		check(t, body(t, run(t, w, OnReviewCreated, created())[0]), 0, 0)
	})
}
