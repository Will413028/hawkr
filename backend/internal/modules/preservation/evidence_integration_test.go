//go:build integration

package preservation_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/evidence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"
)

var clock = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)

type fakeMedia struct {
	mu    sync.Mutex
	calls [][]ids.AssetID
	err   error
}

func (m *fakeMedia) MarkDeleted(_ context.Context, assetIDs []ids.AssetID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, slices.Clone(assetIDs))
	return m.err
}

type world struct {
	t     *testing.T
	d     *db.DB
	reg   *preservation.Module
	media *fakeMedia
	ret   evidence.Retention[preservation.Owner]
}

func newWorld(t *testing.T) *world {
	t.Helper()
	d := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "preservation", Dir: preservation.Migrations()}))
	if _, err := d.Pool().Exec(context.Background(), `CREATE TABLE evidence_rows (id uuid PRIMARY KEY, content bytea NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	reg := preservation.New(preservation.Deps{DB: d, Now: func() time.Time { return clock }})
	media := &fakeMedia{}
	w := &world{t: t, d: d, reg: reg, media: media}
	w.ret = evidence.Retention[preservation.Owner]{
		DB: d, Registry: reg, Owner: preservation.OwnerSocial, Media: media,
		Gate:   retention.NewGate(reg, partyfixture.DB(d)),
		Policy: retention.Policy[evidence.Row]{Job: "test.cleanup_evidence_snapshots", Buyers: evidence.BuyersOf, Stores: evidence.StoresOf}, Now: func() time.Time { return clock },
		SecureIDs: func(raw []byte) ([]ids.AssetID, error) {
			if len(raw) == 0 {
				return nil, nil
			}
			var out []ids.AssetID
			for off := 0; off+16 <= len(raw); off += 16 {
				id := ids.From[ids.AssetID](uuid.UUID(raw[off : off+16]))
				out = append(out, id)
			}
			return out, nil
		},
		Delete: func(ctx context.Context, id uuid.UUID) error {
			_, err := d.Conn(ctx).Exec(ctx, `DELETE FROM evidence_rows WHERE id = $1`, id)
			return err
		},
	}
	return w
}

func (w *world) insert(content ...ids.AssetID) uuid.UUID {
	w.t.Helper()
	id := uuid.NewV7()
	var raw []byte
	for _, c := range content {
		u := c.UUID()
		raw = append(raw, u[:]...)
	}
	if raw == nil {
		raw = []byte{}
	}
	if _, err := w.d.Pool().Exec(context.Background(), `INSERT INTO evidence_rows (id, content) VALUES ($1, $2)`, id, raw); err != nil {
		w.t.Fatal(err)
	}
	return id
}

func (w *world) hold(id uuid.UUID, kind preservation.HolderKind, until *time.Time) {
	w.t.Helper()
	holder := preservation.Holder{Kind: kind, ID: uuid.NewV7()}
	err := w.d.InTx(context.Background(), func(ctx context.Context) error {
		if err := w.reg.Place(ctx, preservation.OwnerSocial, id, holder); err != nil {
			return err
		}
		if until != nil {
			return w.reg.SetUntil(ctx, preservation.OwnerSocial, holder, *until)
		}
		return nil
	})
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) count() int {
	w.t.Helper()
	var n int
	if err := w.d.Pool().QueryRow(context.Background(), `SELECT count(*) FROM evidence_rows`).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *world) exists(id uuid.UUID) bool {
	w.t.Helper()
	var n int
	if err := w.d.Pool().QueryRow(context.Background(), `SELECT count(*) FROM evidence_rows WHERE id = $1`, id).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n == 1
}

func (w *world) claim(ctx context.Context, _ time.Time, after uuid.UUID, limit int32) ([]evidence.Row, error) {
	rows, err := w.d.Conn(ctx).Query(ctx, `SELECT id, content FROM evidence_rows WHERE id > $1 ORDER BY id FOR UPDATE SKIP LOCKED LIMIT $2`, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []evidence.Row
	for rows.Next() {
		var r evidence.Row
		if err := rows.Scan(&r.ID, &r.Content); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func TestSweepKeepsHeldSnapshotsAndDeletesTheRest(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	held := w.insert(ids.New[ids.AssetID](uuid.NewV7))
	w.hold(held, preservation.HolderMatchReview, nil)
	expired := w.insert()
	past := clock.Add(-time.Hour)
	w.hold(expired, preservation.HolderMeasure, &past)
	future := w.insert()
	later := clock.Add(time.Hour)
	w.hold(future, preservation.HolderAuthorityOrder, &later)
	free := w.insert()

	n, err := w.ret.Sweep(context.Background(), w.claim)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("deleted %d, want 2", n)
	}
	if !w.exists(held) || !w.exists(future) {
		t.Fatalf("held snapshot was deleted: held=%v future=%v", w.exists(held), w.exists(future))
	}
	if w.exists(expired) || w.exists(free) {
		t.Fatalf("unheld snapshot survived: expired=%v free=%v", w.exists(expired), w.exists(free))
	}
}

func (w *world) rows(owner preservation.Owner, id uuid.UUID) int {
	w.t.Helper()
	var n int
	if err := w.d.Pool().QueryRow(context.Background(), `SELECT count(*) FROM preservation.holds WHERE owner_module = $1 AND subject_id = ($2::uuid)::text`, string(owner), id).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *world) expiredRowsAroundADeletion() (gone, kept uuid.UUID) {
	w.t.Helper()
	past := clock.Add(-time.Hour)
	gone = w.insert()
	w.hold(gone, preservation.HolderMeasure, &past)
	w.hold(gone, preservation.HolderReportCase, &past)
	kept = w.insert()
	w.hold(kept, preservation.HolderMeasure, &past)
	w.hold(kept, preservation.HolderReportCase, nil)
	if err := w.d.InTx(context.Background(), func(ctx context.Context) error {
		return w.reg.Place(ctx, preservation.OwnerIM, gone, preservation.Holder{Kind: preservation.HolderMeasure, ID: uuid.NewV7()})
	}); err != nil {
		w.t.Fatal(err)
	}
	return gone, kept
}

func TestSweepRemovesTheHoldRowsOfTheSnapshotsItDeletes(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	gone, kept := w.expiredRowsAroundADeletion()

	if n, err := w.ret.Sweep(context.Background(), w.claim); err != nil || n != 1 {
		t.Fatalf("Sweep = %d, %v", n, err)
	}
	if w.exists(gone) || w.rows(preservation.OwnerSocial, gone) != 0 {
		t.Fatalf("deleted snapshot left %d hold rows", w.rows(preservation.OwnerSocial, gone))
	}
	if !w.exists(kept) || w.rows(preservation.OwnerSocial, kept) != 2 {
		t.Fatalf("held snapshot has %d hold rows, want 2", w.rows(preservation.OwnerSocial, kept))
	}
	if w.rows(preservation.OwnerIM, gone) != 1 {
		t.Fatal("another owner's hold row was removed")
	}
}

func TestSnapshotReleaseWaitsForTheCallersOtherWork(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	gone, _ := w.expiredRowsAroundADeletion()
	if err := w.d.InTx(context.Background(), func(ctx context.Context) error {
		if n, err := w.ret.SweepInTx(ctx, w.claim); err != nil || n != 1 {
			t.Fatalf("SweepInTx = %d, %v", n, err)
		}
		var left int
		if err := w.d.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM preservation.holds WHERE owner_module = $1 AND subject_id = $2", string(preservation.OwnerSocial), gone.String()).Scan(&left); err != nil {
			return err
		}
		if left != 2 {
			t.Errorf("%d hold rows inside the transaction, want 2 until it commits", left)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if n := w.rows(preservation.OwnerSocial, gone); n != 0 {
		t.Fatalf("%d hold rows after the commit, want 0", n)
	}
}

func TestSweepRollbackKeepsSnapshotsAndHoldRows(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	gone, _ := w.expiredRowsAroundADeletion()
	boom := errors.New("caller failed")

	err := w.d.InTx(context.Background(), func(ctx context.Context) error {
		if n, err := w.ret.SweepInTx(ctx, w.claim); err != nil || n != 1 {
			t.Fatalf("SweepInTx = %d, %v", n, err)
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if !w.exists(gone) || w.rows(preservation.OwnerSocial, gone) != 2 {
		t.Fatalf("rollback kept %d hold rows, want 2", w.rows(preservation.OwnerSocial, gone))
	}
}

func TestSweepMarksSecureCopiesDeletedOnceWithoutDuplicatesOrNil(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	a, b := ids.New[ids.AssetID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7)
	heldCopy := ids.New[ids.AssetID](uuid.NewV7)
	held := w.insert(heldCopy)
	w.hold(held, preservation.HolderReportCase, nil)
	w.insert(a, b, a, ids.AssetID{})
	w.insert(a)

	if _, err := w.ret.Sweep(context.Background(), w.claim); err != nil {
		t.Fatal(err)
	}
	if len(w.media.calls) != 1 {
		t.Fatalf("MarkDeleted calls = %d, want 1", len(w.media.calls))
	}
	got := slices.Clone(w.media.calls[0])
	slices.SortFunc(got, ids.AssetID.Compare)
	want := []ids.AssetID{a, b}
	slices.SortFunc(want, ids.AssetID.Compare)
	if !slices.Equal(got, want) {
		t.Fatalf("MarkDeleted ids = %v, want %v (no duplicates, no nil, nothing from held rows)", got, want)
	}
}

func TestSweepWithoutSecureCopiesDoesNotTouchMedia(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.insert()
	if _, err := w.ret.Sweep(context.Background(), w.claim); err != nil {
		t.Fatal(err)
	}
	if len(w.media.calls) != 0 || w.count() != 0 {
		t.Fatalf("media calls = %d, rows left = %d", len(w.media.calls), w.count())
	}
}

func TestSweepRollsTheBatchBackWhenMarkDeletedFails(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.media.err = errors.New("media down")
	w.insert(ids.New[ids.AssetID](uuid.NewV7))
	w.insert()
	if _, err := w.ret.Sweep(context.Background(), w.claim); err == nil {
		t.Fatal("sweep swallowed the MarkDeleted failure")
	}
	if w.count() != 2 {
		t.Fatalf("rows left = %d, want 2: a failed MarkDeleted must not lose the snapshots", w.count())
	}
}

func TestSweepWithoutMediaFailsWhenCopiesExist(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.ret.Media = nil
	w.insert(ids.New[ids.AssetID](uuid.NewV7))
	if _, err := w.ret.Sweep(context.Background(), w.claim); err == nil {
		t.Fatal("sweep deleted snapshots whose secure copies it cannot release")
	}
	if w.count() != 1 {
		t.Fatalf("rows left = %d, want 1", w.count())
	}
}

func TestSweepContinuesPastTheFirstBatchAndSkipsHeldRowsInEveryBatch(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	total := evidence.BatchSize*2 + 50
	var heldIDs []uuid.UUID
	for i := 0; i < total; i++ {
		id := w.insert()
		if i%7 == 0 {
			w.hold(id, preservation.HolderMatchReview, nil)
			heldIDs = append(heldIDs, id)
		}
	}
	n, err := w.ret.Sweep(context.Background(), w.claim)
	if err != nil {
		t.Fatal(err)
	}
	if want := int64(total - len(heldIDs)); n != want {
		t.Fatalf("deleted %d, want %d", n, want)
	}
	if w.count() != len(heldIDs) {
		t.Fatalf("rows left = %d, want the %d held ones", w.count(), len(heldIDs))
	}
}

func TestSweepOfAFullBatchOfHeldRowsStillReachesTheNextBatch(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	for i := 0; i < evidence.BatchSize; i++ {
		w.hold(w.insert(), preservation.HolderMeasure, nil)
	}
	free := w.insert()
	if _, err := w.ret.Sweep(context.Background(), w.claim); err != nil {
		t.Fatal(err)
	}
	if w.exists(free) {
		t.Fatal("a full batch of held rows hid the unheld row behind it")
	}
}

func TestSweepInTxRequiresTheCallersTransactionAndRollsBackWithIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	id := w.insert()
	if _, err := w.ret.SweepInTx(context.Background(), w.claim); err == nil {
		t.Fatal("SweepInTx ran without a transaction")
	}
	boom := errors.New("caller failed")
	err := w.d.InTx(context.Background(), func(ctx context.Context) error {
		n, err := w.ret.SweepInTx(ctx, w.claim)
		if err != nil || n != 1 {
			t.Fatalf("n=%d err=%v", n, err)
		}
		return boom
	})
	if !errors.Is(err, boom) || !w.exists(id) {
		t.Fatalf("the caller's rollback must restore the snapshot: err=%v exists=%v", err, w.exists(id))
	}
	if err := w.d.InTx(context.Background(), func(ctx context.Context) error {
		_, err := w.ret.SweepInTx(ctx, w.claim)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if w.exists(id) {
		t.Fatal("SweepInTx did not delete the unheld snapshot")
	}
}

func TestHoldsPlaceLocksAndRequiresTheSnapshot(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	locked := 0
	holds := evidence.Holds[preservation.Owner, preservation.Holder]{Registry: w.reg, Owner: preservation.OwnerSocial, Lock: func(ctx context.Context, id uuid.UUID) error {
		locked++
		var got uuid.UUID
		return w.d.Conn(ctx).QueryRow(ctx, `SELECT id FROM evidence_rows WHERE id = $1 FOR UPDATE`, id).Scan(&got)
	}}
	holder := preservation.Holder{Kind: preservation.HolderMatchReview, ID: uuid.NewV7()}
	err := w.d.InTx(context.Background(), func(ctx context.Context) error {
		return holds.Place(ctx, uuid.NewV7(), holder)
	})
	if apperr.KindOf(err) != apperr.KindNotFound || locked != 1 {
		t.Fatalf("missing snapshot: err=%v locked=%d", err, locked)
	}
	id := w.insert()
	if err := w.d.InTx(context.Background(), func(ctx context.Context) error { return holds.Place(ctx, id, holder) }); err != nil {
		t.Fatal(err)
	}
	other := preservation.Holder{Kind: preservation.HolderReportCase, ID: uuid.NewV7()}
	if err := w.d.InTx(context.Background(), func(ctx context.Context) error { return holds.Place(ctx, id, other) }); err != nil {
		t.Fatal(err)
	}
	if locked != 3 {
		t.Fatalf("locked = %d, want every Place to take the snapshot lock", locked)
	}
	var n int
	if err := w.d.Pool().QueryRow(context.Background(), `SELECT count(*) FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text`, id).Scan(&n); err != nil || n != 2 {
		t.Fatalf("holds = %d err=%v, want 2", n, err)
	}
	none := evidence.Holds[preservation.Owner, preservation.Holder]{Registry: w.reg, Owner: preservation.OwnerSocial}
	if err := w.d.InTx(context.Background(), func(ctx context.Context) error { return none.Place(ctx, id, holder) }); err == nil {
		t.Fatal("Place without a lock function must fail")
	}
}

func TestSweepDoesNotSkipTheBatchWhoseTransactionWasRerun(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.insert()
	w.insert()
	testdb.FailFirstCommit(t, w.d, "evidence_rows", "40001")

	n, err := w.ret.Sweep(context.Background(), w.claim)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 || w.count() != 0 {
		t.Fatalf("deleted %d, %d rows left; want 2 and 0", n, w.count())
	}
}

func TestSweepWaitsForAnExpiredSnapshotHoldBeingExtended(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	id := w.insert()
	holder := preservation.Holder{Kind: preservation.HolderReportCase, ID: uuid.NewV7()}
	if err := w.d.InTx(context.Background(), func(ctx context.Context) error {
		if err := w.reg.Place(ctx, preservation.OwnerSocial, id, holder); err != nil {
			return err
		}
		return w.reg.SetUntil(ctx, preservation.OwnerSocial, holder, clock.Add(-time.Second))
	}); err != nil {
		t.Fatal(err)
	}
	waited := testdb.WaitsBehind(t, w.d, func(ctx context.Context) error {
		return w.reg.SetUntil(ctx, preservation.OwnerSocial, holder, clock.Add(time.Hour))
	}, func(ctx context.Context) error {
		_, err := w.ret.Sweep(ctx, w.claim)
		return err
	})
	if !waited || !w.exists(id) {
		t.Fatalf("清掃要等正在延長的保留並留住快照：waited=%v exists=%v", waited, w.exists(id))
	}
}
