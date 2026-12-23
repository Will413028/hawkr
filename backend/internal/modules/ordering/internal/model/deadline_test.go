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

func TestCompletionDueAfterShipmentTakesTransitPlusFourteenDaysWithAFloorOfTwentyOne(t *testing.T) {
	t.Parallel()
	cal := testCalendar(t, 2026)
	shipped := time.Date(2026, 3, 2, 1, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	for _, tc := range []struct {
		name    string
		transit int
		want    time.Time
	}{
		{"floor of 21 days when transit is short", 3, shipped.Add(21 * day)},
		{"4 business days, 21-day floor", 4, shipped.Add(21 * day)},
		{"10 business days ends 03-16, then end of that Taipei day plus 14 days", 10, taipeiEnd(2026, 3, 16).Add(14 * day)},
		{"8 business days ends 03-12, then end of that Taipei day plus 14 days", 8, taipeiEnd(2026, 3, 12).Add(14 * day)},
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

func TestCompletionDueForReceiptAndClosedAfterSales(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 3, 10, 1, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	for _, tc := range []struct {
		name    string
		trigger CompletionTrigger
		current time.Time
		want    time.Time
	}{
		{"receipt restarts seven days even when the old deadline is later", CompletionReceiptConfirmed, at.Add(30 * day), at.Add(7 * day)},
		{"closing late in the window adds three days", CompletionAfterSaleClosed, at.Add(day), at.Add(3 * day)},
		{"closing after the deadline passed does not complete at once", CompletionAfterSaleClosed, at.Add(-5 * day), at.Add(3 * day)},
		{"closing never pulls the deadline earlier", CompletionAfterSaleClosed, at.Add(10 * day), at.Add(10 * day)},
		{"rejecting a not-received report gives seven days", CompletionNotReceivedRejected, at.Add(day), at.Add(7 * day)},
		{"rejecting never pulls the deadline earlier", CompletionNotReceivedRejected, at.Add(10 * day), at.Add(10 * day)},
	} {
		if got := CompletionDue(tc.trigger, CompletionFacts{At: at, Current: tc.current}); !got.Equal(tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestMinimumReturnRefundNeverDropsBelowHalf(t *testing.T) {
	t.Parallel()
	for refundable, want := range map[int64]int64{0: 0, 1: 1, 2: 1, 3: 2, 100: 50, 101: 51, 9223372036854775807: 4611686018427387904} {
		if got := MinimumReturnRefund(refundable); got != want {
			t.Errorf("MinimumReturnRefund(%d) = %d, want %d", refundable, got, want)
		}
	}
}

func TestOnlySellerFaultReasonsCannotBeRejected(t *testing.T) {
	t.Parallel()
	for reason, want := range map[ReturnReasonCode]bool{
		ReturnReasonDefective: false, ReturnReasonWrongItem: false, ReturnReasonNotAsDescribed: false,
		ReturnReasonChangeOfMind: true, ReturnReasonOther: true,
	} {
		if got := reason.Rejectable(); got != want {
			t.Errorf("%s rejectable = %v, want %v", reason, got, want)
		}
	}
}

func TestCompletionDueKeepsFullFourteenDaysAfterAnEveningDelivery(t *testing.T) {
	t.Parallel()
	cal := testCalendar(t, 2026)
	shipped := time.Date(2026, 3, 2, 1, 0, 0, 0, time.UTC)
	due, ok := CompletionDueAfterShipment(cal, shipped, 10)
	if !ok {
		t.Fatal("covered")
	}
	evening := time.Date(2026, 3, 16, 20, 0, 0, 0, twtime.Taipei)
	if due.Sub(evening) < 14*24*time.Hour {
		t.Fatalf("receiving at 20:00 Taipei on the last transit day leaves %v, want at least 14x24h", due.Sub(evening))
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
	from := time.Date(2026, 12, 1, 0, 30, 0, 0, time.UTC)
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

func TestHandlingWarningAtIsTheEndOfTheBusinessDayBeforeTheDeadlineDay(t *testing.T) {
	t.Parallel()
	cal := testCalendar(t, 2026)
	monday := time.Date(2026, 3, 2, 2, 0, 0, 0, time.UTC)
	saturday := time.Date(2026, 3, 7, 2, 0, 0, 0, time.UTC)
	friday := time.Date(2026, 3, 6, 2, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		paid time.Time
		days int
		want time.Time
		ok   bool
	}{
		{"three days from Monday warns when Thursday begins", monday, 3, taipeiEnd(2026, 3, 4), true},
		{"one day from Monday warns when Tuesday begins", monday, 1, taipeiEnd(2026, 3, 2), true},
		{"two days from Friday warns after the Monday business day", friday, 2, taipeiEnd(2026, 3, 9), true},
		{"zero days has no earlier business day", monday, 0, time.Time{}, false},
		{"one day paid on a Saturday has no business day to warn on before Monday", saturday, 1, time.Time{}, false},
	} {
		due, _ := BusinessDayEnd(cal, tc.paid, tc.days)
		got, ok := HandlingWarningAt(cal, tc.paid, due)
		if ok != tc.ok || !got.Equal(tc.want) {
			t.Errorf("%s: got %v ok=%v, want %v ok=%v", tc.name, got, ok, tc.want, tc.ok)
		}
		if tc.ok {
			next, _ := cal.AddBusinessDays(twtime.Day(got.Add(-time.Nanosecond)), 1)
			if !due.Equal(taipeiEnd(next.Year(), next.Month(), next.Day())) {
				t.Errorf("%s: deadline %v is not one business day after the warning %v", tc.name, due, got)
			}
		}
	}
}

func TestHandlingWarningAtFollowsTheStoredDeadlineWhenAHolidayIsAddedAfterPayment(t *testing.T) {
	t.Parallel()
	monday := time.Date(2026, 3, 2, 2, 0, 0, 0, time.UTC)
	original := testCalendar(t, 2026)
	storedDue, _ := BusinessDayEnd(original, monday, 3)
	before, ok := HandlingWarningAt(original, monday, storedDue)
	if !ok || !before.Equal(taipeiEnd(2026, 3, 4)) {
		t.Fatalf("warning before the holiday = %v ok=%v", before, ok)
	}
	wednesday := time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC).YearDay()
	withHoliday := testCalendar(t, 2026, wednesday)
	after, ok := HandlingWarningAt(withHoliday, monday, storedDue)
	if !ok || !after.Before(storedDue) || !after.After(monday) {
		t.Fatalf("a holiday added after payment must still warn strictly before the stored deadline %v, got %v ok=%v", storedDue, after, ok)
	}
	if !after.Equal(taipeiEnd(2026, 3, 3)) {
		t.Fatalf("warning = %v, want the end of the last business day before the deadline day", after)
	}
}

func TestTransitEndEstimatesWhenTheCalendarDoesNotReachTheDeadline(t *testing.T) {
	t.Parallel()
	from := time.Date(2026, time.December, 30, 4, 0, 0, 0, time.UTC)
	within := time.Date(2026, time.March, 2, 4, 0, 0, 0, time.UTC)
	exact, _ := BusinessDayEnd(testCalendar(t, 2026), within, 5)
	if end, ok := TransitEnd(testCalendar(t, 2026), within, 5); !ok || !end.Equal(exact) {
		t.Fatalf("covered = %v, %v, want %v", end, ok, exact)
	}
	got, ok := TransitEnd(testCalendar(t, 2026), from, 5)
	if want := time.Date(2027, time.January, 10, 0, 0, 0, 0, twtime.Taipei); ok || !got.Equal(want) {
		t.Fatalf("estimate = %v, %v, want %v", got, ok, want)
	}
}
