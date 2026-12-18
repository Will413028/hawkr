package charge

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestEarningsStatusCoversEverySourceStatus(t *testing.T) {
	type c struct {
		kind model.EarningsType
		raw  string
		want model.EarningsStatus
	}
	var cases []c
	for _, kind := range []model.EarningsType{model.EarningsTransfer, model.EarningsReversal} {
		for _, st := range model.MovementStatusValues() {
			want := map[model.MovementStatus]model.EarningsStatus{
				model.MovementSucceeded: model.EarningsCompleted, model.MovementFailed: model.EarningsFailed,
				model.MovementCalling: model.EarningsPending, model.MovementAnomaly: model.EarningsPending,
			}[st]
			cases = append(cases, c{kind, string(st), want})
		}
	}
	cases = append(cases,
		c{model.EarningsOrder, "", model.EarningsCompleted},
		c{model.EarningsRefund, "SUCCEEDED", model.EarningsCompleted},
	)
	for _, tc := range cases {
		got, err := earningsStatus(tc.kind, tc.raw)
		if err != nil || got != tc.want {
			t.Errorf("%s/%s = %q, %v，預期 %q", tc.kind, tc.raw, got, err, tc.want)
		}
	}
	for _, bad := range []c{{model.EarningsReversal, "RELEASED", ""}, {model.EarningsTransfer, "PENDING", ""}, {"OTHER", "DONE", ""}} {
		if got, err := earningsStatus(bad.kind, bad.raw); err == nil {
			t.Errorf("%s/%s 應該回錯誤，得到 %q", bad.kind, bad.raw, got)
		}
	}
}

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
