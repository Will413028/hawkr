package model

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

func testCalendar(t *testing.T, year int, holidays ...int) *bizcalendar.Calendar {
	t.Helper()
	hol := map[int]bool{}
	for _, h := range holidays {
		hol[h] = true
	}
	var days []bizcalendar.Day
	for d := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() == year; d = d.AddDate(0, 0, 1) {
		days = append(days, bizcalendar.Day{Date: d, Holiday: d.Weekday() == time.Saturday || d.Weekday() == time.Sunday || hol[d.YearDay()]})
	}
	cal, err := bizcalendar.NewCalendar(days)
	if err != nil {
		t.Fatal(err)
	}
	return cal
}

func taipeiEnd(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d+1, 0, 0, 0, 0, twtime.Taipei)
}

func TestCompletionDueAfterShipmentCountsTransitInBusinessDaysThenAddsSevenCalendarDays(t *testing.T) {
	t.Parallel()
	cal := testCalendar(t, 2026)
	shipped := time.Date(2026, 3, 2, 1, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	for _, tc := range []struct {
		name    string
		transit int
		want    time.Time
	}{
		{"floor of 14 days when transit is short", 3, shipped.Add(14 * day)},
		{"4 business days, 14-day floor", 4, shipped.Add(14 * day)},
		{"10 business days ends 03-16, then end of that Taipei day plus 7 days", 10, taipeiEnd(2026, 3, 16).Add(7 * day)},
		{"8 business days ends 03-12, then end of that Taipei day plus 7 days", 8, taipeiEnd(2026, 3, 12).Add(7 * day)},
	} {
		got, ok := CompletionDueAfterShipment(cal, shipped, tc.transit)
		if !ok || !got.Equal(tc.want) {
			t.Errorf("%s: got %v ok=%v, want %v", tc.name, got, ok, tc.want)
		}
	}
	if _, ok := CompletionDueAfterShipment(testCalendar(t, 2025), shipped, 3); ok {
		t.Fatal("an uncovered year must report ok=false")
	}
}

func TestCompletionDueKeepsFullSevenDaysAfterAnEveningDelivery(t *testing.T) {
	t.Parallel()
	cal := testCalendar(t, 2026)
	shipped := time.Date(2026, 3, 2, 1, 0, 0, 0, time.UTC)
	due, ok := CompletionDueAfterShipment(cal, shipped, 10)
	if !ok {
		t.Fatal("covered")
	}
	evening := time.Date(2026, 3, 16, 20, 0, 0, 0, twtime.Taipei)
	if due.Sub(evening) < 7*24*time.Hour {
		t.Fatalf("receiving at 20:00 Taipei on the last transit day leaves %v, want at least 7x24h", due.Sub(evening))
	}
}

func TestBusinessDayEndIsTheNextTaipeiMidnight(t *testing.T) {
	t.Parallel()
	cal := testCalendar(t, 2026)
	from := time.Date(2026, 3, 2, 3, 0, 0, 0, time.UTC)
	got, ok := BusinessDayEnd(cal, from, 2)
	if want := taipeiEnd(2026, 3, 4); !ok || !got.Equal(want) {
		t.Fatalf("2 business days after Mon 03-02 = %v ok=%v, want %v", got, ok, want)
	}
	got, ok = BusinessDayEnd(cal, from, 0)
	if want := taipeiEnd(2026, 3, 2); !ok || !got.Equal(want) {
		t.Fatalf("0 days = %v ok=%v, want %v", got, ok, want)
	}
	late := time.Date(2026, 3, 2, 17, 0, 0, 0, time.UTC)
	got, _ = BusinessDayEnd(cal, late, 1)
	if want := taipeiEnd(2026, 3, 4); !got.Equal(want) {
		t.Fatalf("1 day after 01:00 Taipei 03-03 = %v, want %v", got, want)
	}
}

func TestCompletionCoveredRequiresCalendarThroughTheDeadline(t *testing.T) {
	t.Parallel()
	cal := testCalendar(t, 2026)
	from := time.Date(2026, 12, 10, 0, 30, 0, 0, time.UTC)
	if !CompletionCovered(cal, from, 2, 3) {
		t.Fatal("handling 2 + transit 3 ends well inside 2026")
	}
	if CompletionCovered(cal, from, 2, 10) {
		t.Fatal("transit 10 pushes the completion deadline into 2027, which the calendar does not cover")
	}
	if CompletionCovered(cal, time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC), 2, 3) {
		t.Fatal("handling days that leave 2026 must not be covered")
	}
}
