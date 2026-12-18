package charge

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestListEarningsRejectsBadInputBeforeReadingAnything(t *testing.T) {
	s := &Service{}
	now := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	earlier := now.Add(-time.Hour)
	long := make([]byte, 65)
	for i := range long {
		long[i] = 'a'
	}
	for name, c := range map[string]struct {
		storeID int64
		f       model.EarningsFilter
		size    int32
	}{
		"沒有店家":    {0, model.EarningsFilter{}, 10},
		"起點等於終點":  {1, model.EarningsFilter{From: &now, To: &now}, 10},
		"起點晚於終點":  {1, model.EarningsFilter{From: &now, To: &earlier}, 10},
		"訂單編號太長":  {1, model.EarningsFilter{OrderNo: string(long)}, 10},
		"負數的每頁筆數": {1, model.EarningsFilter{}, -1},
	} {
		if _, err := s.ListEarnings(context.Background(), c.storeID, c.f, nil, c.size); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：err=%v", name, err)
		}
	}
	if _, err := s.OrderEarnings(context.Background(), 1, "  "); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Errorf("空的訂單編號：err=%v", err)
	}
}
