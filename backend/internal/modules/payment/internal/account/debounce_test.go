package account

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestStaleBeforeIsOneDebounceWindowBack(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	if got, want := staleBefore(now), now.Add(-10*time.Second); !got.Equal(want) {
		t.Fatalf("staleBefore = %v，要 %v", got, want)
	}
	if ReadDebounce != 10*time.Second {
		t.Fatalf("ReadDebounce = %v，D33 是 10 秒", ReadDebounce)
	}
}

func TestBusyRetryAfterDecidesBetweenSuccessAndRetry(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 11, 12, 0, 10, 0, time.UTC)
	at := func(sec int) *time.Time { v := time.Date(2026, 11, 11, 12, 0, sec, 0, time.UTC); return &v }
	cases := []struct {
		name             string
		claimed, fetched *time.Time
		want             time.Duration
	}{
		{"no seller claim, a job refreshed the cache", nil, at(8), 0},
		{"claimed read wrote the cache", at(5), at(5), 0},
		{"a later write covers the claim", at(5), at(9), 0},
		{"failed read: cache older than the claim", at(5), at(2), 5 * time.Second},
		{"failed read: never fetched", at(8), nil, 8 * time.Second},
		{"in flight: claim just taken", at(10), at(1), 10 * time.Second},
		{"window about to end", at(1), nil, time.Second},
		{"window already over: still at least one second", at(0), nil, time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := busyRetryAfter(tc.claimed, tc.fetched, now); got != tc.want {
				t.Fatalf("busyRetryAfter = %v，要 %v", got, tc.want)
			}
		})
	}
}

func TestBusyOutcomeCarriesTheRetryDelay(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 11, 12, 0, 10, 0, time.UTC)
	claimed := time.Date(2026, 11, 11, 12, 0, 5, 0, time.UTC)
	err := busyOutcome(uitext.ZhTW, &claimed, nil, now)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindResourceExhausted || ae.RetryAfter != 5*time.Second {
		t.Fatalf("busyOutcome = %v，要帶 5 秒的 ResourceExhausted", err)
	}
	if err := busyOutcome(uitext.ZhTW, &claimed, &claimed, now); err != nil {
		t.Fatalf("快取已涵蓋占名額的讀取卻回 %v", err)
	}
}

func TestSyncUnlessFreshWithoutProviderIsFailedPrecondition(t *testing.T) {
	t.Parallel()
	s := New(Deps{DB: &db.DB{}, Audit: adminaudit.New(&db.DB{}, time.Now), Events: events.NewBus(), Jobs: noopJobs{}, Now: time.Now, Logger: slog.Default()})
	if err := s.SyncUnlessFresh(context.Background(), idfixture.Store(1)); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("沒有 provider 的重讀是 %v，要 FailedPrecondition", err)
	}
}
