package views

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestBetweenRejectsPeriodsThatAreNotWholeTaipeiDays(t *testing.T) {
	day := time.Date(2026, 10, 3, 0, 0, 0, 0, twtime.Taipei)
	utc := time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC)
	s := New(Deps{})
	for name, c := range map[string]struct {
		store    ids.StoreID
		from, to time.Time
	}{
		"store 0":      {ids.StoreID{}, day, day.AddDate(0, 0, 1)},
		"起點不是台北 00:00": {idfixture.Store(1), day.Add(time.Hour), day.AddDate(0, 0, 2)},
		"終點不是台北 00:00": {idfixture.Store(1), day, day.AddDate(0, 0, 2).Add(-time.Nanosecond)},
		"UTC 午夜不是台北午夜": {idfixture.Store(1), utc, utc.AddDate(0, 0, 2)},
		"空的期間":         {idfixture.Store(1), day, day},
		"倒置":           {idfixture.Store(1), day.AddDate(0, 0, 1), day},
	} {
		if _, err := s.Between(context.Background(), c.store, c.from, c.to); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRecordIgnoresBotsAndUnidentifiedVisitorsBeforeTouchingStorage(t *testing.T) {
	s := New(Deps{})
	for name, v := range map[string]Visitor{
		"bot":          {IP: "203.0.113.7", UserAgent: "Mozilla/5.0 (compatible; bingbot/2.0)"},
		"signed bot":   {AccountID: idfixture.Account(5), UserAgent: "Twitterbot/1.0"},
		"no identity":  {UserAgent: "Mozilla/5.0"},
		"meta crawler": {IP: "203.0.113.7", UserAgent: "facebookexternalhit/1.1"},
	} {
		if err := s.Record(context.Background(), ids.New[ids.ProductID](uuid.NewV7), v); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPurgeRunsDaily(t *testing.T) {
	if PurgeInterval != 24*time.Hour {
		t.Fatalf("interval=%s", PurgeInterval)
	}
	if jobs := PeriodicJobs(); len(jobs) != 1 {
		t.Fatalf("periodic jobs=%d", len(jobs))
	}
	if (PurgeArgs{}).Kind() != "catalog.product_views_purge" {
		t.Fatal(PurgeArgs{}.Kind())
	}
}
