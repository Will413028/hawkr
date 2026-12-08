package worker

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/timeutil"
)

func TestIsTrackScanSlot(t *testing.T) {
	const base = 1

	utc := func(s string) time.Time {
		ts, err := time.Parse("2006-01-02T15:04:05Z", s)
		if err != nil {
			t.Fatalf("bad fixture %q: %v", s, err)
		}
		return ts
	}

	cases := []struct {
		name string
		at   string
		want bool
	}{
		{"雙月 base 小時 → 跑", "2026-08-20T01:00:00Z", true},
		{"雙月 base+4 → 不跑（加頻只在期初）", "2026-08-20T05:00:00Z", false},
		{"雙月 非 base 小時 → 不跑", "2026-08-20T13:00:00Z", false},

		{"單月 3 日 base → 跑", "2026-09-03T01:00:00Z", true},
		{"單月 3 日 base+4 → 跑", "2026-09-03T05:00:00Z", true},
		{"單月 3 日 base+8 → 跑", "2026-09-03T09:00:00Z", true},
		{"單月 3 日 base+2 → 不跑（相位不對）", "2026-09-03T03:00:00Z", false},

		{"UTC 08-31T16:00 ＝ 台北 09-01 00:00 期初 → 應加頻", "2026-08-31T17:00:00Z", true},

		{"單月 5 日 base+4（台北）→ 跑", "2026-09-05T05:00:00Z", true},
		{"單月 6 日 base+4（台北）→ 不跑", "2026-09-06T05:00:00Z", false},
		{"單月 6 日 base（台北）→ 跑（回到每日）", "2026-09-06T01:00:00Z", true},
	}

	for _, c := range cases {
		at := utc(c.at)
		if got := isTrackScanSlot(at, base); got != c.want {
			lt := at.In(timeutil.LocationTaipei)
			t.Errorf("%s：isTrackScanSlot(%s, %d)=%v want %v（台北 %s）",
				c.name, c.at, base, got, c.want, lt.Format("2006-01-02 15:04"))
		}
	}
}

func TestIsTrackScanSlot_PeriodStartCoversEveryOddMonth(t *testing.T) {
	const base = 1
	for m := 1; m <= 12; m++ {
		tp := time.Date(2026, time.Month(m), 2, 5, 0, 0, 0, timeutil.LocationTaipei)
		got := isTrackScanSlot(tp, base)
		want := m%2 == 1
		if got != want {
			t.Errorf("%d 月 2 日 05:00（台北）加頻=%v want %v", m, got, want)
		}
	}
}
