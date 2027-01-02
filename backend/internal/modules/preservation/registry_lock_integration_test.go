//go:build integration

package preservation_test

import (
	"context"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func registrySteps() testdb.Step {
	return testdb.Migrations(migrate.Module{Name: "preservation", Dir: preservation.Migrations()})
}

func newRegistry(d *db.DB) *preservation.Module {
	return preservation.New(preservation.Deps{DB: d, Now: func() time.Time { return clock }})
}

type hold struct {
	owner  preservation.Owner
	holder preservation.Holder
	id     uuid.UUID
}

func expiredSnapshotHold(t *testing.T, d *db.DB, reg *preservation.Module) hold {
	t.Helper()
	h := hold{preservation.OwnerSocial, preservation.Holder{Kind: preservation.HolderReportCase, ID: uuid.NewV7()}, uuid.NewV7()}
	if err := d.InTx(context.Background(), func(ctx context.Context) error {
		if err := reg.Place(ctx, h.owner, h.id, h.holder); err != nil {
			return err
		}
		return reg.SetUntil(ctx, h.owner, h.holder, clock.Add(-time.Second))
	}); err != nil {
		t.Fatal(err)
	}
	return h
}

func registrations(reg *preservation.Module, h hold) map[string]func(context.Context) error {
	return map[string]func(context.Context) error{
		"登記店家": func(ctx context.Context) error {
			return reg.PlaceSubject(ctx, preservation.Store(idfixture.Store(1)), preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}, preservation.Indefinite())
		},
		"延長期限":  func(ctx context.Context) error { return reg.SetUntil(ctx, h.owner, h.holder, clock.Add(time.Hour)) },
		"改為不定期": func(ctx context.Context) error { return reg.SetIndefinite(ctx, h.owner, h.holder) },
	}
}

func TestClearingWaitsForASubjectHoldBeingPlaced(t *testing.T) {
	t.Parallel()
	d := pg.NewDB(t, registrySteps())
	reg := newRegistry(d)
	var stores map[ids.StoreID]bool
	waited := testdb.WaitsBehind(t, d, func(ctx context.Context) error {
		return reg.PlaceSubject(ctx, preservation.Store(idfixture.Store(1)), preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}, preservation.Indefinite())
	}, func(ctx context.Context) error {
		return d.InTx(ctx, func(ctx context.Context) error {
			var err error
			stores, _, err = reg.HeldPartiesForClearing(ctx, []ids.StoreID{idfixture.Store(1)}, nil)
			return err
		})
	})
	if !waited || !stores[idfixture.Store(1)] {
		t.Fatalf("清除要等正在登記的保留並看到它：waited=%v held=%v", waited, stores[idfixture.Store(1)])
	}
}

func TestClearingSnapshotsWaitsForAnExpiredHoldBeingExtended(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"延長期限", "改為不定期"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := pg.NewDB(t, registrySteps())
			reg := newRegistry(d)
			h := expiredSnapshotHold(t, d, reg)
			var free []uuid.UUID
			waited := testdb.WaitsBehind(t, d, registrations(reg, h)[name], func(ctx context.Context) error {
				return d.InTx(ctx, func(ctx context.Context) error {
					var err error
					free, err = reg.UnheldForClearing(ctx, h.owner, []uuid.UUID{h.id}, clock)
					return err
				})
			})
			if !waited || len(free) != 0 {
				t.Fatalf("清除要等正在延長的保留並看到新期限：waited=%v free=%v", waited, free)
			}
		})
	}
}

func TestRegisteringAHoldWaitsForAClearingInProgress(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"登記店家", "延長期限", "改為不定期"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := pg.NewDB(t, registrySteps())
			reg := newRegistry(d)
			register := registrations(reg, expiredSnapshotHold(t, d, reg))[name]
			waited := testdb.WaitsBehind(t, d, func(ctx context.Context) error {
				_, _, err := reg.HeldPartiesForClearing(ctx, []ids.StoreID{idfixture.Store(1)}, nil)
				return err
			}, func(ctx context.Context) error { return d.InTx(ctx, register) })
			if !waited {
				t.Fatal("登記沒有等進行中的清除")
			}
		})
	}
}

func TestTwoClearingsDoNotWaitForEachOther(t *testing.T) {
	t.Parallel()
	d := pg.NewDB(t, registrySteps())
	reg := newRegistry(d)
	read := func(ctx context.Context) error {
		_, _, err := reg.HeldPartiesForClearing(ctx, []ids.StoreID{idfixture.Store(1)}, []ids.AccountID{idfixture.Account(1)})
		return err
	}
	if testdb.WaitsBehind(t, d, read, func(ctx context.Context) error { return d.InTx(ctx, read) }) {
		t.Fatal("兩個清除互相等待")
	}
}

func TestJudgementReadsDoNotWaitForAHoldBeingPlaced(t *testing.T) {
	t.Parallel()
	d := pg.NewDB(t, registrySteps())
	reg := newRegistry(d)
	waited := testdb.WaitsBehind(t, d, func(ctx context.Context) error {
		return reg.PlaceSubject(ctx, preservation.Store(idfixture.Store(1)), preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}, preservation.Indefinite())
	}, func(ctx context.Context) error {
		return d.InTx(ctx, func(ctx context.Context) error {
			_, err := reg.PeekHeldSubjects(ctx, []preservation.Subject{preservation.Store(idfixture.Store(1))}, clock)
			return err
		})
	})
	if waited {
		t.Fatal("只供判斷的讀取不該等登記")
	}
}

func TestADeadlockBetweenClearingAndRegistrationIsRetried(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	d, err := db.Open(ctx, db.Config{URL: pg.NewURL(t, registrySteps()), MaxConns: 5, ConnectRetryBudget: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	reg := newRegistry(d)
	h := expiredSnapshotHold(t, d, reg)
	lockRow := func(ctx context.Context) error {
		_, err := d.Conn(ctx).Exec(ctx, "SELECT 1 FROM preservation.holds WHERE holder_id = $1 FOR UPDATE", h.holder.ID)
		return err
	}
	rowLocked, registryShared := make(chan struct{}), make(chan struct{})
	var rowOnce, sharedOnce sync.Once
	var registerAttempts, clearAttempts int
	registered, cleared := make(chan error, 1), make(chan error, 1)
	wait := func(ctx context.Context, signal <-chan struct{}) error {
		select {
		case <-signal:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	go func() {
		registered <- d.InTx(ctx, func(ctx context.Context) error {
			registerAttempts++
			if err := lockRow(ctx); err != nil {
				return err
			}
			rowOnce.Do(func() { close(rowLocked) })
			if err := wait(ctx, registryShared); err != nil {
				return err
			}
			return reg.PlaceSubject(ctx, preservation.Store(idfixture.Store(1)), preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}, preservation.Indefinite())
		})
	}()
	go func() {
		cleared <- d.InTx(ctx, func(ctx context.Context) error {
			clearAttempts++
			if err := wait(ctx, rowLocked); err != nil {
				return err
			}
			if _, _, err := reg.HeldPartiesForClearing(ctx, []ids.StoreID{idfixture.Store(1)}, nil); err != nil {
				return err
			}
			sharedOnce.Do(func() { close(registryShared) })
			return lockRow(ctx)
		})
	}()
	registerErr, clearErr := <-registered, <-cleared
	if registerErr != nil || clearErr != nil {
		t.Fatalf("死結要由重試解掉：register=%v clear=%v", registerErr, clearErr)
	}
	if registerAttempts+clearAttempts != 3 {
		t.Fatalf("要恰好重跑一次：register=%d clear=%d", registerAttempts, clearAttempts)
	}
}

func TestShorteningAHoldDoesNotWaitForAClearingAndNeverExtends(t *testing.T) {
	t.Parallel()
	d := pg.NewDB(t, registrySteps())
	reg := newRegistry(d)
	h := hold{preservation.OwnerSocial, preservation.Holder{Kind: preservation.HolderReportCase, ID: uuid.NewV7()}, uuid.NewV7()}
	if err := d.InTx(context.Background(), func(ctx context.Context) error { return reg.Place(ctx, h.owner, h.id, h.holder) }); err != nil {
		t.Fatal(err)
	}
	unheld := func(ctx context.Context) (n int, err error) {
		err = d.InTx(ctx, func(ctx context.Context) error {
			ids, err := reg.UnheldForClearing(ctx, h.owner, []uuid.UUID{h.id}, clock)
			n = len(ids)
			return err
		})
		return n, err
	}
	shorten := func(ctx context.Context, until time.Time) error {
		return d.InTx(ctx, func(ctx context.Context) error { return reg.ShortenUntil(ctx, h.owner, h.holder, until) })
	}

	waited := testdb.WaitsBehind(t, d, func(ctx context.Context) error {
		_, err := reg.UnheldForClearing(ctx, h.owner, []uuid.UUID{h.id}, clock)
		return err
	}, func(ctx context.Context) error { return shorten(ctx, clock.Add(-time.Second)) })

	if waited {
		t.Fatal("只縮短期限不取獨占鎖，不該等清除")
	}
	if n, err := unheld(context.Background()); err != nil || n != 1 {
		t.Fatalf("縮短到過去之後要放行：n=%d err=%v", n, err)
	}
	if err := shorten(context.Background(), clock.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, err := unheld(context.Background()); err != nil || n != 1 {
		t.Fatalf("ShortenUntil 不能延長：n=%d err=%v", n, err)
	}
}
