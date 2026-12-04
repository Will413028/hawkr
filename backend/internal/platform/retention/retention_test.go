package retention

import (
	"testing"
	"time"
)

func TestUntilTakesTheLatestApplicableReason(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	got, ok := Until(
		Applicable{Reason: Appeal, From: base.Add(48 * time.Hour)},
		Applicable{Reason: AuthorityOrder, From: base.Add(24 * time.Hour)},
		Applicable{Reason: StoreClosure, From: base},
	)
	want := base.Add(48*time.Hour + sixMonths)
	if !ok || !got.Equal(want) {
		t.Fatalf("got %v %v want %v", got, ok, want)
	}
	got, _ = Until(Applicable{Reason: Appeal, From: base.Add(5000 * time.Hour)}, Applicable{Reason: AuthorityOrder, From: base})
	if want := base.Add(5000*time.Hour + AppealPeriod); !got.Equal(want) {
		t.Fatalf("later start of a shorter reason must win: got %v want %v", got, want)
	}
}

func TestUntilWithNothingApplicable(t *testing.T) {
	if _, ok := Until(); ok {
		t.Fatal("no reason, no date")
	}
	if _, ok := Until(Applicable{Reason: Appeal}); ok {
		t.Fatal("zero start point must not count")
	}
}

func TestEveryReasonHasOneRow(t *testing.T) {
	seen := map[Reason]bool{}
	for _, r := range Rows() {
		if seen[r.Reason] || r.Period <= 0 || r.Start == "" {
			t.Fatalf("bad row %+v", r)
		}
		seen[r.Reason] = true
	}
}
