//go:build integration

package seller_test

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func TestRetiredStoresAndLockNotRetired(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, active := f.open(t)
	_, pending := f.open(t)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, pending.StoreID) }))
	retiredAccount, retired := f.open(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, retiredAccount)
	must(t, err)
	closedAt := f.now
	f.now = closedAt.Add(StoreRetireAfter + time.Second)
	_, err = f.module.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, retired.StoreID) {
		t.Fatal("要先退場")
	}
	_, closed := f.closedStore(t)
	if _, err := f.module.PurgePII(ctx); err != nil || f.retired(t, closed.StoreID) {
		t.Fatalf("剛關店的店不該退場：%v", err)
	}
	isRetired := func(id int64) int64 {
		return f.count(t, "SELECT count(*) FROM seller.pub_retired_stores() r WHERE r.store_id = $1", id)
	}
	if isRetired(active.StoreID) != 0 || isRetired(pending.StoreID) != 0 || isRetired(closed.StoreID) != 0 || isRetired(999999) != 0 {
		t.Fatal("營運中、等待刪除、關店未退場與不存在的店不該在 pub_retired_stores")
	}
	if isRetired(retired.StoreID) != 1 {
		t.Fatal("已退場的店要在 pub_retired_stores")
	}
	if err := f.module.LockNotRetired(ctx, active.StoreID); err == nil {
		t.Fatal("沒有 transaction 時要拒絕：鎖在語句結束就放掉")
	}
	for _, c := range []struct {
		id int64
		ok bool
	}{{active.StoreID, true}, {pending.StoreID, true}, {closed.StoreID, true}, {retired.StoreID, false}, {999999, false}} {
		err := f.db.InTx(ctx, func(ctx context.Context) error { return f.module.LockNotRetired(ctx, c.id) })
		if c.ok {
			must(t, err)
		} else if apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("店 %d：要 NotFound，得到 %v", c.id, err)
		}
	}
}

func TestRetiringTwoStoresLocksAllMeasureEvidenceRefsBeforePublishing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	retiredEvents := record[StoreRetired](f)
	type evidenceHold struct {
		storeID   int64
		measureID uuid.UUID
		snapshot  uuid.UUID
	}
	holds := make([]evidenceHold, 0, 2)
	for i := 0; i < 2; i++ {
		accountID, s := f.open(t)
		snapshotID := uuid.NewV7()
		measure := f.takedownTargets(t, s.StoreID, []TakedownContent{{
			ContentRef:  contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()},
			EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: snapshotID},
		}})
		_, err := f.db.Pool().Exec(ctx, `
			INSERT INTO preservation.holds (subject_kind, owner_module, subject_id, holder_kind, holder_id, until, placed_at)
			VALUES ('EVIDENCE_SNAPSHOT', 'social', ($1::uuid)::text, 'MEASURE', $2, NULL, $3)`, snapshotID, measure.ID, f.now)
		must(t, err)
		_, err = sellerfixture.Close(ctx, f.db, f.module, accountID)
		must(t, err)
		holds = append(holds, evidenceHold{storeID: s.StoreID, measureID: measure.ID, snapshot: snapshotID})
	}
	f.now = f.now.Add(StoreRetireAfter + time.Second)
	if _, err := f.module.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	if events := retiredEvents.all(); len(events) != 2 {
		t.Fatalf("retired events=%d, want 2", len(events))
	}
	for _, hold := range holds {
		if !f.retired(t, hold.storeID) {
			t.Errorf("store %d was not retired", hold.storeID)
		}
		var until time.Time
		if err := f.db.Conn(ctx).QueryRow(ctx, `
			SELECT until FROM preservation.holds
			WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = 'MEASURE' AND holder_id = $2`, hold.snapshot, hold.measureID).Scan(&until); err != nil {
			t.Fatal(err)
		}
		if !until.Equal(f.now.Add(retention.Period(retention.StoreClosure))) {
			t.Errorf("measure %s hold until=%s", hold.measureID, until)
		}
	}
}

func TestLockNotRetiredSkipsTheStoreInRetireBatch(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	retired := record[StoreRetired](f)
	accountID, s := f.open(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	f.now = f.now.Add(StoreRetireAfter + time.Second)
	selected := false
	f.module.SetPurgeAfterCandidates(func() { selected = true })
	t.Cleanup(func() { f.module.SetPurgeAfterCandidates(nil) })

	err = f.db.InTx(ctx, func(txCtx context.Context) error {
		if err := f.module.LockNotRetired(txCtx, s.StoreID); err != nil {
			return err
		}
		n, err := f.module.PurgePII(ctx)
		if err != nil {
			return err
		}
		if n != 0 || selected || f.retired(t, s.StoreID) || len(retired.all()) != 0 {
			t.Errorf("守門鎖還在時退場要跳過這家店：n=%d selected=%v retired=%v", n, selected, f.retired(t, s.StoreID))
		}
		return nil
	})
	must(t, err)

	if _, err := f.module.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	if !f.retired(t, s.StoreID) || len(retired.all()) != 1 {
		t.Fatalf("守門提交之後下一輪要退場並發一次 StoreRetired：retired=%v events=%d", f.retired(t, s.StoreID), len(retired.all()))
	}
	err = f.db.InTx(ctx, func(ctx context.Context) error { return f.module.LockNotRetired(ctx, s.StoreID) })
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("退場之後的寫入要被拒絕：%v", err)
	}
}

func TestPubRetiredStoresIsInlined(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, "EXPLAIN SELECT 1 FROM seller.stores o WHERE o.store_id = 1 AND NOT EXISTS (SELECT 1 FROM seller.pub_retired_stores() r WHERE r.store_id = o.store_id)")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, line)
	}
	if got := strings.Join(plan, "\n"); strings.Contains(got, "Function Scan") || strings.Contains(got, "pub_retired_stores") {
		t.Fatalf("pub_retired_stores 沒有被內聯：\n%s", got)
	}
}

func TestOwnerGuardDoesNotBlockBusinessWritesOnTheSameStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	err := f.db.InTx(ctx, func(txCtx context.Context) error {
		if err := f.module.LockNotRetired(txCtx, s.StoreID); err != nil {
			return err
		}
		writeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		_, err := f.module.UpdateProfile(writeCtx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, Description: ptr("守門不擋業務寫入")}, nil)
		return err
	})
	must(t, err)
}

func TestLockNotRetiredOnRetiredStoreHoldsNoLock(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	f.now = f.now.Add(StoreRetireAfter + time.Second)
	_, err = f.module.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, s.StoreID) {
		t.Fatal("要先退場")
	}
	err = f.db.InTx(ctx, func(txCtx context.Context) error {
		if err := f.module.LockNotRetired(txCtx, s.StoreID); apperr.KindOf(err) != apperr.KindNotFound {
			t.Errorf("已退場要 NotFound：%v", err)
		}
		other, err := f.db.Pool().Begin(ctx)
		if err != nil {
			return err
		}
		defer other.Rollback(ctx) //nolint:errcheck
		var id int64
		return other.QueryRow(ctx, "SELECT store_id FROM seller.stores WHERE store_id = $1 FOR UPDATE NOWAIT", s.StoreID).Scan(&id)
	})
	if err != nil {
		t.Fatalf("守門對已退場的店不該持鎖：%v", err)
	}
}
