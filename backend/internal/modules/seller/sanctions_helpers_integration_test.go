//go:build integration

package seller_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type sanction = sellerfixture.Sanction

func (f *fixture) suspend(t *testing.T, storeID ids.StoreID) sanction {
	t.Helper()
	s, err := sellerfixture.SuspendUntil(context.Background(), f.db, f.module, storeID, f.now, nil, "RISK")
	must(t, err)
	return s
}

func (f *fixture) riskSuspend(t *testing.T, storeID ids.StoreID) sanction {
	return f.suspend(t, storeID)
}

func (f *fixture) violate(t *testing.T, storeID ids.StoreID, endsAt *time.Time) sanction {
	t.Helper()
	s, err := sellerfixture.SuspendUntil(context.Background(), f.db, f.module, storeID, f.now, endsAt, "VIOLATION")
	must(t, err)
	return s
}

func (f *fixture) terminate(t *testing.T, storeID ids.StoreID, ground TerminationGround) sanction {
	t.Helper()
	s, err := sellerfixture.Terminate(context.Background(), f.db, f.module, storeID, f.now, ground)
	must(t, err)
	return s
}

func (f *fixture) effect(t *testing.T, s sanction) {
	t.Helper()
	must(t, sellerfixture.EffectTermination(context.Background(), f.db, f.module, s, f.now))
}

func (f *fixture) enterClosing(t *testing.T, s sanction) {
	t.Helper()
	must(t, sellerfixture.EnterTermination(context.Background(), f.db, f.module, s, f.now))
}

func (f *fixture) terminated(t *testing.T, ground TerminationGround) (ids.AccountID, Store, sanction) {
	t.Helper()
	accountID, s := f.open(t)
	m := f.terminate(t, s.StoreID, ground)
	f.effect(t, m)
	if got := f.storeRow(t, s.StoreID); got.Status != Closed || got.Closure == nil || !slices.Contains(got.Closure.Reasons, ClosedByTermination) {
		t.Fatalf("終止之後要關店：%+v", got)
	}
	return accountID, s, m
}

func (f *fixture) afterStart(s sanction) {
	if !f.now.After(s.StartsAt) {
		f.now = s.StartsAt.Add(time.Microsecond)
	}
}

func (f *fixture) lift(ctx context.Context, s sanction) (sanction, error) {
	f.afterStart(s)
	return sellerfixture.EndSanction(ctx, f.db, f.module, s, f.now)
}

func (f *fixture) revoke(t *testing.T, s sanction) sanction {
	t.Helper()
	out, err := sellerfixture.RevokeSanction(context.Background(), f.db, f.module, s, f.now)
	must(t, err)
	return out
}

func (f *fixture) tick(d time.Duration) time.Time {
	f.now = f.now.Add(d)
	return f.now
}

func (f *fixture) storeRow(t *testing.T, storeID ids.StoreID) Store {
	t.Helper()
	s, err := f.module.Store(context.Background(), storeID)
	must(t, err)
	return s
}

func (f *fixture) closedStore(t *testing.T) (ids.AccountID, Store) {
	t.Helper()
	accountID, s := f.open(t)
	_, err := sellerfixture.Close(context.Background(), f.db, f.module, accountID)
	must(t, err)
	return accountID, s
}

func (f *fixture) waitForLockWaiters(t *testing.T, n int64) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") < n {
		if time.Now().After(deadline) {
			t.Fatalf("%d requests never waited on the row lock", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type recorded[E any] struct {
	mu  sync.Mutex
	got []E
}

func record[E any](f *fixture) *recorded[E] {
	r := &recorded[E]{}
	events.Subscribe(f.bus, func(_ context.Context, e E) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.got = append(r.got, e)
		return nil
	})
	return r
}

func (r *recorded[E]) all() []E {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]E(nil), r.got...)
}

func (f *fixture) effectiveAt(t *testing.T, accountID ids.AccountID, at time.Time) bool {
	t.Helper()
	return sellerfixture.EffectiveAt(t, f.db, accountID, at)
}

func (f *fixture) wantViolates(t *testing.T, name, constraint, sql string, args ...any) {
	t.Helper()
	sellerfixture.WantViolates(t, f.db, name, constraint, sql, args...)
}

func (f *fixture) openSuspensions(t *testing.T) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM seller.stores WHERE suspension_id IS NOT NULL")
}

func (f *fixture) beginDeletion(t *testing.T, accountID ids.AccountID, storeID ids.StoreID) {
	t.Helper()
	ctx := context.Background()
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.identity.LockAccount(ctx, accountID); err != nil {
			return err
		}
		return f.module.BeginDeletion(ctx, storeID)
	}))
}

func (f *fixture) linkedAccountIDs(t *testing.T, s sanction) []ids.AccountID {
	t.Helper()
	hits, err := f.module.LinkedAccountHits(context.Background(), f.now, s.ID, s.AccountID, nil)
	must(t, err)
	var out []ids.AccountID
	for _, h := range hits {
		out = append(out, h.AccountID)
	}
	slices.SortFunc(out, ids.AccountID.Compare)
	return slices.Compact(out)
}

func (f *fixture) insertEndedRisk(t *testing.T, storeID ids.StoreID) {
	t.Helper()
	ctx := context.Background()
	endsAt := f.now.Add(-time.Minute)
	ended, err := sellerfixture.SuspendUntil(ctx, f.db, f.module, storeID, f.now.Add(-time.Hour), &endsAt, "RISK")
	must(t, err)
	_, err = f.db.Conn(ctx).Exec(ctx, `INSERT INTO seller.measure_identities (restriction_id, kind, key_id, hash)
		SELECT r.id, 'TAX_ID', 'x', decode(repeat('00', 32), 'hex') FROM seller.restrictions r WHERE r.source_id = $1::uuid::text`, ended.ID)
	must(t, err)
}
