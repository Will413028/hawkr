package charge

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestOrderEarningsRejectsAnEmptyOrderNoBeforeReadingAnything(t *testing.T) {
	s := &Service{}
	if _, err := s.OrderEarnings(context.Background(), 1, "  "); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Errorf("空的訂單編號：err=%v", err)
	}
}
