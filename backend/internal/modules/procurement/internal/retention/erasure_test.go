package retention

import (
	"testing"
	"time"
)

func TestOrderInProgressMeansActiveAndNotShipped(t *testing.T) {
	shipped := time.Date(2026, 11, 23, 3, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		state     string
		shippedAt *time.Time
		want      bool
	}{
		"進行中":    {"ACTIVE", nil, true},
		"已出貨":    {"ACTIVE", &shipped, false},
		"已取消":    {"CANCELLED", nil, false},
		"出貨後又取消": {"CANCELLED", &shipped, false},
	} {
		if got := orderInProgress(c.state, c.shippedAt); got != c.want {
			t.Errorf("%s：%v", name, got)
		}
	}
}
