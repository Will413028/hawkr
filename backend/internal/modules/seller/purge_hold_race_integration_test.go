//go:build integration

package seller_test

import (
	"context"
	"sync"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type purgeHold struct {
	locked  chan struct{}
	proceed chan struct{}
	done    chan struct{}
	resumed sync.Once
	n       int
	err     error
}

func (f *fixture) holdPurgeAfterCandidates(t *testing.T) *purgeHold {
	t.Helper()
	return f.holdPurgeStage(t, 1, f.module.SetPurgeAfterCandidates)
}

func (f *fixture) holdPurgeStageTwoAfterCandidates(t *testing.T) *purgeHold {
	t.Helper()
	return f.holdPurgeStage(t, 1, f.module.SetPurgeAfterPurgeCandidates)
}

func (f *fixture) holdPurgeStage(t *testing.T, nth int, set func(func())) *purgeHold {
	t.Helper()
	h := &purgeHold{locked: make(chan struct{}), proceed: make(chan struct{}), done: make(chan struct{})}
	reached := 0
	set(func() {
		reached++
		if reached < nth {
			return
		}
		if reached == nth {
			close(h.locked)
		}
		<-h.proceed
	})
	t.Cleanup(func() {
		h.resume()
		<-h.done
		set(nil)
	})
	go func() {
		defer close(h.done)
		h.n, h.err = f.module.PurgePII(context.Background())
	}()
	select {
	case <-h.locked:
	case <-h.done:
		t.Fatalf("清理沒有候選，hook 沒有執行（n=%d err=%v）", h.n, h.err)
	case <-time.After(20 * time.Second):
		t.Fatal("清理沒有到達 hook")
	}
	return h
}

func (h *purgeHold) resume() { h.resumed.Do(func() { close(h.proceed) }) }

func (h *purgeHold) release(t *testing.T) {
	t.Helper()
	h.resume()
	select {
	case <-h.done:
	case <-time.After(20 * time.Second):
		t.Fatal("清理沒有結束")
	}
	must(t, h.err)
}

func TestPurgeRechecksTheAppealHoldAfterLockingTheCandidates(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, old := f.open(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	closedAt := f.now
	f.now = closedAt.Add(10 * 24 * time.Hour)
	second, err := f.module.Apply(ctx, validApply(accountID))
	must(t, err)
	m := f.terminate(t, second.StoreID, GroundOtherSerious)
	f.effect(t, m)
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Hour)

	writer, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = writer.Rollback(ctx) }()
	_, err = writer.Exec(ctx, `INSERT INTO preservation.holds (subject_kind, owner_module, subject_id, holder_kind, holder_id, placed_at)
		VALUES ('STORE', 'seller', ($1::uuid)::text, 'APPEAL', gen_random_uuid(), $2)`, old.StoreID, f.now)
	must(t, err)

	h := f.holdPurgeAfterCandidates(t)
	must(t, writer.Commit(ctx))
	h.release(t)
	if h.n != 0 || f.purged(t, old.StoreID) {
		t.Fatalf("再判斷看到 hold，舊 stint 不能被清（n=%d）", h.n)
	}
}

func (f *fixture) holdTerminationLonger(t *testing.T, storeID ids.StoreID, measureID uuid.UUID) {
	t.Helper()
	tag, err := f.db.Pool().Exec(context.Background(), `UPDATE preservation.holds SET until = $3
		WHERE subject_kind = 'STORE' AND subject_id = ($1::uuid)::text AND holder_id = $2`, storeID, measureID, f.now.Add(time.Hour))
	must(t, err)
	if tag.RowsAffected() != 1 {
		t.Fatalf("要有終止的保留列：%d", tag.RowsAffected())
	}
}

func TestRetireRechecksTheTerminationHoldAfterLockingTheCandidates(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s, m := f.terminated(t, GroundCeasedBusiness)
	f.now = m.StartsAt.Add(4416*time.Hour + time.Hour)
	h := f.holdPurgeAfterCandidates(t)
	f.holdTerminationLonger(t, s.StoreID, m.ID)
	h.release(t)
	if f.retired(t, s.StoreID) {
		t.Fatal("鎖住之後看到保留，這一輪不能退場")
	}
}

func TestPurgeRechecksTheTerminationHoldAfterLockingTheCandidates(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s, m := f.terminated(t, GroundCeasedBusiness)
	f.now = m.StartsAt.Add(4416*time.Hour + time.Hour)
	h := f.holdPurgeStageTwoAfterCandidates(t)
	f.holdTerminationLonger(t, s.StoreID, m.ID)
	h.release(t)
	if !f.retired(t, s.StoreID) {
		t.Fatal("第一段已退場")
	}
	if f.purged(t, s.StoreID) {
		t.Fatal("鎖住之後看到保留，這一輪不能清個資")
	}
}

func TestPurgeRechecksTheAuthorityHoldAfterLockingTheCandidates(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.closedStore(t)
	f.now = f.now.Add(StoreRetireAfter + time.Hour)

	writer, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = writer.Rollback(ctx) }()
	_, err = writer.Exec(ctx, `INSERT INTO preservation.holds (subject_kind, owner_module, subject_id, holder_kind, holder_id, until, placed_at)
		VALUES ('ACCOUNT', 'identity', ($1::uuid)::text, 'AUTHORITY_ORDER', gen_random_uuid(), $2, $3)`, accountID, f.now.Add(24*time.Hour), f.now)
	must(t, err)

	h := f.holdPurgeAfterCandidates(t)
	must(t, writer.Commit(ctx))
	h.release(t)
	if f.retired(t, s.StoreID) || f.purged(t, s.StoreID) {
		t.Fatal("鎖住之後看到保存，店家不能退場")
	}
}

func TestPurgeStageTwoRechecksTheAuthorityHoldAfterLockingTheCandidates(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.closedStore(t)
	closedAt := f.now
	f.now = closedAt.Add(StoreRetireAfter + time.Second)
	_, err := f.module.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, s.StoreID) {
		t.Fatal("要先退場")
	}
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Hour)

	writer, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = writer.Rollback(ctx) }()
	_, err = writer.Exec(ctx, `INSERT INTO preservation.holds (subject_kind, owner_module, subject_id, holder_kind, holder_id, until, placed_at)
		VALUES ('ACCOUNT', 'identity', ($1::uuid)::text, 'AUTHORITY_ORDER', gen_random_uuid(), $2, $3)`, accountID, f.now.Add(24*time.Hour), f.now)
	must(t, err)

	h := f.holdPurgeStageTwoAfterCandidates(t)
	must(t, writer.Commit(ctx))
	h.release(t)
	if h.n != 0 || f.purged(t, s.StoreID) {
		t.Fatalf("鎖住之後看到保存，個資不能被清（n=%d）", h.n)
	}
}

func TestPurgeStageTwoRechecksTheAppealHoldAfterLockingTheCandidates(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.closedStore(t)
	closedAt := f.now
	f.now = closedAt.Add(StoreRetireAfter + time.Second)
	_, err := f.module.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, s.StoreID) {
		t.Fatal("要先退場")
	}
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Hour)

	writer, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = writer.Rollback(ctx) }()
	_, err = writer.Exec(ctx, `INSERT INTO preservation.holds (subject_kind, owner_module, subject_id, holder_kind, holder_id, placed_at)
		VALUES ('STORE', 'seller', ($1::uuid)::text, 'APPEAL', gen_random_uuid(), $2)`, s.StoreID, f.now)
	must(t, err)

	h := f.holdPurgeStageTwoAfterCandidates(t)
	must(t, writer.Commit(ctx))
	h.release(t)
	if h.n != 0 || f.purged(t, s.StoreID) {
		t.Fatalf("鎖住之後看到申覆的 legal hold，個資不能被清（n=%d）", h.n)
	}
}
