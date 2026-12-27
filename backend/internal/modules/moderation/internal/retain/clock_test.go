package retain

import (
	"testing"
	"time"
)

func TestCaseDataIsClearableOnlyAfterEveryConditionHasPassed(t *testing.T) {
	closed := time.Date(2026, 3, 1, 4, 0, 0, 0, time.UTC)
	const window = 184 * 24 * time.Hour
	later := closed.Add(30 * 24 * time.Hour)
	earlier := closed.Add(-24 * time.Hour)
	for name, c := range map[string]struct {
		clock CaseClock
		at    time.Time
		ok    bool
	}{
		"沒結案":          {CaseClock{AppealDeadlines: []time.Time{later}}, time.Time{}, false},
		"結案、沒有處分":      {CaseClock{ClosedAt: &closed}, closed.Add(window), true},
		"申覆期限晚於結案":     {CaseClock{ClosedAt: &closed, AppealDeadlines: []time.Time{later}}, later.Add(window), true},
		"申覆期限早於結案":     {CaseClock{ClosedAt: &closed, AppealDeadlines: []time.Time{earlier}}, closed.Add(window), true},
		"多個處分取最晚的期限":   {CaseClock{ClosedAt: &closed, AppealDeadlines: []time.Time{later, later.Add(window), earlier}}, later.Add(window).Add(window), true},
		"有待決申覆":        {CaseClock{ClosedAt: &closed, AppealPending: true}, time.Time{}, false},
		"任一方有法律保存":     {CaseClock{ClosedAt: &closed, LegalHold: true}, time.Time{}, false},
		"待決申覆與法律保存都成立": {CaseClock{ClosedAt: &closed, AppealPending: true, LegalHold: true}, time.Time{}, false},
	} {
		at, ok := ClearableAt(c.clock)
		if ok != c.ok || !at.Equal(c.at) {
			t.Errorf("%s：ClearableAt=%v,%v，預期 %v,%v", name, at, ok, c.at, c.ok)
		}
		if !c.ok {
			if ClearableBy(c.clock, closed.Add(100*window)) {
				t.Errorf("%s：任何時間都不可清", name)
			}
			continue
		}
		if !ClearableBy(c.clock, c.at) {
			t.Errorf("%s：期滿當下可清", name)
		}
		if ClearableBy(c.clock, c.at.Add(-time.Second)) {
			t.Errorf("%s：期滿前一秒不可清", name)
		}
	}
}
