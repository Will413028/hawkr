//go:build integration

package seller_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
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

func (f *fixture) holdPurgeAtCandidate(t *testing.T, nth int) *purgeHold {
	t.Helper()
	return f.holdPurgeStage(t, nth, f.module.SetPurgeAfterCandidates)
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

func (f *fixture) lockWaiters(t *testing.T) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'")
}

func (f *fixture) waitBlocked(t *testing.T, done <-chan struct{}) bool {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case <-done:
			return false
		case <-deadline:
			t.Fatal("等不到被擋住，也等不到結束")
		case <-time.After(20 * time.Millisecond):
			if f.lockWaiters(t) > 0 {
				return true
			}
		}
	}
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
	_, err = writer.Exec(ctx, `INSERT INTO seller.measure_requests (id, measure_id, kind, state, reason, revision, submitted_at, basis)
		SELECT gen_random_uuid(), id, 'APPEAL', 'PENDING', '異議', current_revision, $2, basis FROM seller.measures WHERE id = $1`, m.ID, f.now)
	must(t, err)
	_, err = writer.Exec(ctx, `INSERT INTO preservation.holds (subject_kind, owner_module, subject_id, holder_kind, holder_id, placed_at)
		VALUES ('STORE', 'seller', ($1::bigint)::text, 'APPEAL', gen_random_uuid(), $2)`, old.StoreID, f.now)
	must(t, err)

	h := f.holdPurgeAfterCandidates(t)
	must(t, writer.Commit(ctx))
	h.release(t)
	if h.n != 0 || f.purged(t, old.StoreID) {
		t.Fatalf("再判斷看到 hold，舊 stint 不能被清（n=%d）", h.n)
	}
}

func (f *fixture) holdTerminationLonger(t *testing.T, storeID int64, measureID uuid.UUID) {
	t.Helper()
	tag, err := f.db.Pool().Exec(context.Background(), `UPDATE preservation.holds SET until = $3
		WHERE subject_kind = 'STORE' AND subject_id = ($1::bigint)::text AND holder_id = $2`, storeID, measureID, f.now.Add(time.Hour))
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

func TestAppealAfterTheRetirementLockedTheStoreSeesItRetired(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s, m := f.terminated(t, GroundCeasedBusiness)
	deadline := m.StartsAt.Add(4416 * time.Hour)
	mac := sealtest.MAC(t)
	early := f.newModuleClock(t, f.jobs, mac, func() time.Time { return deadline.Add(-time.Hour) })
	f.now = deadline.Add(time.Millisecond)

	h := f.holdPurgeAfterCandidates(t)
	var appealErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, appealErr = early.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: "異議"})
	}()
	if !f.waitBlocked(t, done) {
		t.Fatalf("申覆要被清理鎖住的店家列擋住：%v", appealErr)
	}
	h.release(t)
	<-done
	if !f.retired(t, s.StoreID) {
		t.Fatal("店家要已退場")
	}
	if apperr.KindOf(appealErr) != apperr.KindFailedPrecondition {
		t.Fatalf("退場之後的申覆要回「申覆期限已過」（FailedPrecondition）：%v", appealErr)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.measure_requests WHERE measure_id = $1", m.ID); n != 0 {
		t.Fatalf("已退場的店家上不能留下申覆：%d", n)
	}
}

func TestAppealStillWorksWhenAnOlderStintOfTheAccountWasRetired(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, old := f.open(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	f.now = f.now.Add(StoreRetireAfter + time.Second)
	_, err = f.module.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, old.StoreID) {
		t.Fatal("舊 stint 要已退場")
	}
	second, err := f.module.Apply(ctx, validApply(accountID))
	must(t, err)
	m := f.terminate(t, second.StoreID, GroundOtherSerious)
	f.effect(t, m)
	f.now = f.now.Add(24 * time.Hour)
	got := f.appeal(t, accountID, f.measureOf(t, m.ID), "異議")
	if got.Appeal() == nil {
		t.Fatalf("申覆要成功：%+v", got)
	}
}

func TestSuspensionAppealStillWorksAfterTheSelfClosedStoreWasRetired(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	m := f.suspend(t, s.StoreID)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	f.now = f.now.Add(StoreRetireAfter + time.Second)
	_, err = f.module.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, s.StoreID) {
		t.Fatal("自己關閉的店家要已退場")
	}
	got := f.measureOf(t, m.ID)
	if !got.CanAppeal() {
		t.Fatalf("停權沒有期限，讀取模型可申覆：%v", got.AppealUnavailableReasons())
	}
	got = f.appeal(t, accountID, got, "異議")
	if got.Appeal() == nil {
		t.Fatalf("申覆要成功：%+v", got)
	}
}

func TestNoticeTerminationAppealStillWorksAfterTheSelfClosedStoreWasRetired(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	notice := f.terminate(t, s.StoreID, GroundNotice)
	f.now = f.now.Add(time.Hour)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	f.now = f.now.Add(StoreRetireAfter + time.Second)
	_, err = f.module.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, s.StoreID) {
		t.Fatal("自己關閉的店家要已退場")
	}
	got := f.measureOf(t, notice.ID)
	if !got.CanAppeal() {
		t.Fatalf("申覆期限還沒到，讀取模型可申覆：%v", got.AppealUnavailableReasons())
	}
	got = f.appeal(t, accountID, got, "異議")
	if got.Appeal() == nil {
		t.Fatalf("申覆要成功：%+v", got)
	}
}

func TestLinkedSourceAppealBlocksThePurgeOfTheLinkedAccount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountA, sA, _ := f.submittedCompany(t, taxIDOne)
	accountB, sB, _ := f.submittedCompany(t, taxIDOne)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountB)
	must(t, err)
	closedAt := f.now
	f.now = closedAt.Add(10 * 24 * time.Hour)
	source := f.terminate(t, sA.StoreID, GroundFraud)
	_, err = f.createTermination(sB.StoreID, GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
	must(t, err)
	f.effect(t, source)
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Hour)

	done := make(chan struct{})
	f.module.SetPurgeBeforePurgeBatch(func() {
		select {
		case <-done:
		case <-time.After(20 * time.Second):
		}
	})
	t.Cleanup(func() { f.module.SetPurgeBeforePurgeBatch(nil) })
	h := f.holdPurgeAtCandidate(t, 2)
	lockable := func(storeID int64) int64 {
		return f.count(t, "SELECT count(*) FROM (SELECT 1 FROM seller.stores WHERE store_id = $1 FOR UPDATE SKIP LOCKED) s", storeID)
	}
	if a, b := lockable(sA.StoreID), lockable(sB.StoreID); a != 1 || b != 0 {
		t.Fatalf("清理要停在被關聯帳號的店家：來源可鎖 %d、被關聯可鎖 %d", a, b)
	}
	cur := f.measureOf(t, source.ID)
	var appealErr error
	go func() {
		defer close(done)
		_, appealErr = f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountA, MeasureID: source.ID, ExpectedVersion: cur.SellerVersion(), Reason: "異議"})
	}()
	blocked := f.waitBlocked(t, done)
	h.release(t)
	<-done
	if !blocked {
		t.Fatalf("來源申覆要被被關聯帳號的店家列擋住（它鎖了被關聯帳號）：%v", appealErr)
	}
	must(t, appealErr)
	if !f.retired(t, sB.StoreID) || f.purged(t, sB.StoreID) {
		t.Fatalf("申覆晚於退場的鎖：被關聯帳號的舊 stint 已退場（%v），個資被來源的申覆擋下（purged=%v）", f.retired(t, sB.StoreID), f.purged(t, sB.StoreID))
	}
	if f.count(t, "SELECT count(*) FROM seller.measure_requests WHERE measure_id = $1 AND state = 'PENDING'", source.ID) != 1 {
		t.Fatal("來源的申覆要成功")
	}
}

func TestLinkedSourceAppealLockedFirstMakesThePurgeSkipTheLinkedAccount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountA, sA, _ := f.submittedCompany(t, taxIDOne)
	accountB, sB, _ := f.submittedCompany(t, taxIDOne)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountB)
	must(t, err)
	closedAt := f.now
	f.now = closedAt.Add(10 * 24 * time.Hour)
	source := f.terminate(t, sA.StoreID, GroundFraud)
	_, err = f.createTermination(sB.StoreID, GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
	must(t, err)
	f.effect(t, source)
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Hour)

	locked, proceed, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	f.module.SetRequestHooks(nil, func() {
		once.Do(func() { close(locked) })
		<-proceed
	})
	t.Cleanup(func() { f.module.SetRequestHooks(nil, nil) })
	cur := f.measureOf(t, source.ID)
	var appealErr error
	go func() {
		defer close(done)
		_, appealErr = f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountA, MeasureID: source.ID, ExpectedVersion: cur.SellerVersion(), Reason: "異議"})
	}()
	select {
	case <-locked:
	case <-done:
		t.Fatalf("申覆沒有到達鎖之後的 hook：%v", appealErr)
	case <-time.After(20 * time.Second):
		t.Fatal("申覆沒有到達 hook")
	}
	released := false
	release := func() {
		if !released {
			released = true
			close(proceed)
		}
	}
	defer release()

	type result struct {
		n   int
		err error
	}
	res := make(chan result, 1)
	go func() {
		n, err := f.module.PurgePII(ctx)
		res <- result{n, err}
	}()
	select {
	case r := <-res:
		must(t, r.err)
		if r.n != 0 || f.purged(t, sB.StoreID) {
			t.Fatalf("申覆先鎖住被關聯帳號的店家列，清理要跳過它（n=%d）", r.n)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("清理被申覆擋住了：第一個語句要 SKIP LOCKED 跳過而不是等")
	}
	release()
	<-done
	must(t, appealErr)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if n != 0 || f.purged(t, sB.StoreID) {
		t.Fatalf("申覆 commit 之後 hold 成立，被關聯帳號的舊 stint 仍不能清（n=%d）", n)
	}
}

func TestAppealRetriesWhenALinkedTerminationAppearsAfterThePreRead(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountA, sA, _ := f.submittedCompany(t, taxIDOne)
	_, sB, _ := f.submittedCompany(t, taxIDOne)
	source := f.terminate(t, sA.StoreID, GroundFraud)
	f.effect(t, source)
	f.now = f.now.Add(24 * time.Hour)

	var preReads, locks int
	var lockErr error
	f.module.SetRequestHooks(func() {
		preReads++
		if preReads == 1 {
			_, err := f.createTermination(sB.StoreID, GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
			must(t, err)
		}
	}, func() {
		locks++
		conn, err := f.db.Pool().Begin(ctx)
		must(t, err)
		defer func() { _ = conn.Rollback(ctx) }()
		_, lockErr = conn.Exec(ctx, "SELECT 1 FROM seller.stores WHERE store_id = $1 FOR UPDATE NOWAIT", sB.StoreID)
	})
	t.Cleanup(func() { f.module.SetRequestHooks(nil, nil) })

	cur := f.measureOf(t, source.ID)
	got, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountA, MeasureID: source.ID, ExpectedVersion: cur.SellerVersion(), Reason: "異議"})
	must(t, err)
	if got.Appeal() == nil {
		t.Fatalf("申覆要成功：%+v", got)
	}
	if preReads != 2 || locks != 1 {
		t.Fatalf("要重來一次：預讀 %d 次（要 2）、鎖成功 %d 次（要 1）", preReads, locks)
	}
	var pgErr *pgconn.PgError
	if !errors.As(lockErr, &pgErr) || pgErr.Code != "55P03" {
		t.Fatalf("重來之後的鎖要含新增的被關聯帳號的店家列：%v", lockErr)
	}
}

func TestAppealOfARevokedTerminationOnAPurgedStoreReportsRevokedFirst(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s, m := f.terminated(t, GroundCeasedBusiness)
	deadline := m.StartsAt.Add(4416 * time.Hour)
	var revokeErr error
	f.module.SetRequestHooks(func() {
		f.now = deadline.Add(time.Millisecond)
		if n, err := f.module.PurgePII(ctx); err != nil || n != 1 {
			t.Errorf("店家要被清理（n=%d err=%v）", n, err)
		}
		cur := f.measureOf(t, m.ID)
		_, revokeErr = f.module.RevokeMeasure(ctx, RevokeMeasureInput{MeasureID: m.ID, AdminID: 9, ExpectedVersion: cur.Version, Reason: RevokeAdminCorrection})
	}, nil)
	t.Cleanup(func() { f.module.SetRequestHooks(nil, nil) })

	_, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: "異議"})
	must(t, revokeErr)
	if !f.purged(t, s.StoreID) {
		t.Fatal("店家要已被清理")
	}
	reasons := f.measureOf(t, m.ID).AppealUnavailableReasons()
	if len(reasons) < 2 || reasons[0] != AppealReasonRevoked || reasons[1] != AppealReasonWindowEnded {
		t.Fatalf("讀模型的原因要是 [REVOKED APPEAL_WINDOW_ENDED]：%v", reasons)
	}
	if apperr.KindOf(err) != apperr.KindFailedPrecondition || !strings.Contains(errsentence.Of(err), "這筆措施已撤銷，不需要申覆") {
		t.Fatalf("命令要回讀模型的第一個原因（已撤銷），不是「申覆期限已過」：%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.measure_requests WHERE measure_id = $1", m.ID); n != 0 {
		t.Fatalf("不能留下申覆：%d", n)
	}
}
