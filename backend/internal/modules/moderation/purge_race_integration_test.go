//go:build integration

package moderation

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func TestAppealAfterTheRetirementLockedTheStoreSeesItRetired(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s, m := f.terminated(t, seller.GroundCeasedBusiness)
	deadline := m.StartsAt.Add(4416 * time.Hour)
	_, early := f.newModulesAt(t, sealtest.MAC(t), func() time.Time { return deadline.Add(-time.Hour) })
	f.now = deadline.Add(time.Millisecond)

	h := f.holdPurgeAtRetirement(t, s.StoreID)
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
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measure_requests WHERE measure_id = $1", m.ID); n != 0 {
		t.Fatalf("已退場的店家上不能留下申覆：%d", n)
	}
}

func TestAppealStillWorksWhenAnOlderStintOfTheAccountWasRetired(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, old := f.open(t)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	f.now = f.now.Add(seller.StoreRetireAfter + time.Second)
	_, err = f.seller.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, old.StoreID) {
		t.Fatal("舊 stint 要已退場")
	}
	second, err := f.seller.Apply(ctx, validApply(accountID))
	must(t, err)
	m := f.terminate(t, second.StoreID, seller.GroundOtherSerious)
	f.effect(t, m)
	f.now = f.now.Add(24 * time.Hour)
	got := f.appeal(t, accountID, f.measureOf(t, m.ID), "異議")
	if got.Appeal() == nil {
		t.Fatalf("申覆要成功：%+v", got)
	}
}

func TestSuspensionAppealStillWorksAfterTheSelfClosedStoreWasRetired(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	m := f.suspend(t, s.StoreID)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	f.now = f.now.Add(seller.StoreRetireAfter + time.Second)
	_, err = f.seller.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, s.StoreID) {
		t.Fatal("自己關閉的店家要已退場")
	}
	got := f.measureOf(t, m.ID)
	if !got.CanAppeal() {
		t.Fatalf("停權申覆期限還沒到，讀取模型可申覆：%v", got.AppealUnavailableReasons())
	}
	got = f.appeal(t, accountID, got, "異議")
	if got.Appeal() == nil {
		t.Fatalf("申覆要成功：%+v", got)
	}
}

func TestNoticeTerminationAppealStillWorksAfterTheSelfClosedStoreWasRetired(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	notice := f.terminate(t, s.StoreID, seller.GroundNotice)
	f.now = f.now.Add(time.Hour)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	f.now = f.now.Add(seller.StoreRetireAfter + time.Second)
	_, err = f.seller.PurgePII(ctx)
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
	f := setupSanctions(t)
	ctx := context.Background()
	accountA, sA, _ := f.submittedCompany(t, taxIDOne)
	accountB, sB, _ := f.submittedCompany(t, taxIDOne)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountB)
	must(t, err)
	closedAt := f.now
	f.now = closedAt.Add(10 * 24 * time.Hour)
	source := f.terminate(t, sA.StoreID, seller.GroundFraud)
	_, err = f.createTermination(sB.StoreID, seller.GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
	must(t, err)
	f.effect(t, source)
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Hour)

	done := make(chan struct{})
	linked := f.stopPurgeAt(t, "retired_at", sB.StoreID)
	reached, proceed := make(chan struct{}), make(chan struct{})
	var once, resume sync.Once
	purger, _ := f.newModulesAt(t, sealtest.MAC(t), func() time.Time {
		var retired bool
		err := f.db.Pool().QueryRow(ctx, "SELECT retired_at IS NOT NULL FROM seller.stores WHERE store_id = $1", sB.StoreID).Scan(&retired)
		if err == nil && retired {
			once.Do(func() {
				close(reached)
				<-proceed
			})
		}
		return f.now
	})
	f.seller = purger
	h := f.startHeldPurge(t, linked)
	t.Cleanup(func() { resume.Do(func() { close(proceed) }) })
	lockable := func(storeID ids.StoreID) int64 {
		return f.countRows(t, "SELECT count(*) FROM (SELECT 1 FROM seller.stores WHERE store_id = $1 FOR UPDATE SKIP LOCKED) s", storeID)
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
	linked.unlock()
	select {
	case <-reached:
	case <-time.After(20 * time.Second):
		t.Fatal("清理沒有走到第二段清理之前")
	}
	<-done
	resume.Do(func() { close(proceed) })
	h.release(t)
	if !blocked {
		t.Fatalf("來源申覆要被被關聯帳號的店家列擋住（它鎖了被關聯帳號）：%v", appealErr)
	}
	must(t, appealErr)
	if !f.retired(t, sB.StoreID) || f.purged(t, sB.StoreID) {
		t.Fatalf("申覆晚於退場的鎖：被關聯帳號的舊 stint 已退場（%v），個資被來源的申覆擋下（purged=%v）", f.retired(t, sB.StoreID), f.purged(t, sB.StoreID))
	}
	if f.countRows(t, "SELECT count(*) FROM moderation.measure_requests WHERE measure_id = $1 AND state = 'PENDING'", source.ID) != 1 {
		t.Fatal("來源的申覆要成功")
	}
}

func TestLinkedSourceAppealLockedFirstMakesThePurgeSkipTheLinkedAccount(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountA, sA, _ := f.submittedCompany(t, taxIDOne)
	accountB, sB, _ := f.submittedCompany(t, taxIDOne)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountB)
	must(t, err)
	closedAt := f.now
	f.now = closedAt.Add(10 * 24 * time.Hour)
	source := f.terminate(t, sA.StoreID, seller.GroundFraud)
	_, err = f.createTermination(sB.StoreID, seller.GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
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
		n, err := f.seller.PurgePII(ctx)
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
	n, err := f.seller.PurgePII(ctx)
	must(t, err)
	if n != 0 || f.purged(t, sB.StoreID) {
		t.Fatalf("申覆 commit 之後 hold 成立，被關聯帳號的舊 stint 仍不能清（n=%d）", n)
	}
}

func TestAppealRetriesWhenALinkedTerminationAppearsAfterThePreRead(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountA, sA, _ := f.submittedCompany(t, taxIDOne)
	_, sB, _ := f.submittedCompany(t, taxIDOne)
	source := f.terminate(t, sA.StoreID, seller.GroundFraud)
	f.effect(t, source)
	f.now = f.now.Add(24 * time.Hour)

	var preReads, locks int
	var lockErr error
	f.module.SetRequestHooks(func() {
		preReads++
		if preReads == 1 {
			_, err := f.createTermination(sB.StoreID, seller.GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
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
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s, m := f.terminated(t, seller.GroundCeasedBusiness)
	deadline := m.StartsAt.Add(4416 * time.Hour)
	var revokeErr error
	f.module.SetRequestHooks(func() {
		f.now = deadline.Add(time.Millisecond)
		if n, err := f.seller.PurgePII(ctx); err != nil || n != 1 {
			t.Errorf("店家要被清理（n=%d err=%v）", n, err)
		}
		cur := f.measureOf(t, m.ID)
		_, revokeErr = f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: cur.Version, Reason: RevokeAdminCorrection})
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
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measure_requests WHERE measure_id = $1", m.ID); n != 0 {
		t.Fatalf("不能留下申覆：%d", n)
	}
}

func TestAuthorityOrderRegisteredAfterThePurgeShowsAlreadyPurged(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountID, s := f.closedStore(t)
	closedAt := f.now
	f.now = closedAt.Add(seller.StoreRetireAfter + time.Second)
	_, err := f.seller.PurgePII(context.Background())
	must(t, err)
	if !f.retired(t, s.StoreID) {
		t.Fatal("關店 30 天後要已退場")
	}
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Hour)
	_, registrar := f.newModulesAt(t, sealtest.MAC(t), func() time.Time { return f.now.Add(-time.Hour) })
	h := f.holdPurgeAtPIIPurge(t, s.StoreID)
	var created CreateAuthorityOrderResult
	var createErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		in := f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountID})
		in.ReceivedAt = f.now.Add(-2 * time.Hour)
		created, createErr = registrar.CreateAuthorityOrder(context.Background(), in)
	}()
	if !f.waitBlocked(t, done) {
		t.Fatalf("登記要被清理鎖住的店家列擋住：%v", createErr)
	}
	h.release(t)
	<-done
	must(t, createErr)
	if h.n != 1 || !f.purged(t, s.StoreID) {
		t.Fatalf("清理照常完成：n=%d", h.n)
	}
	stores := created.Order.Targets[0].Stores
	if len(stores) != 1 || stores[0].Coverage != CoveragePurgedBeforeRegistration || stores[0].StoreName != nil {
		t.Fatalf("涵蓋狀態：%+v", stores)
	}
	if !stores[0].PurgedAt.After(created.Order.RegisteredAt) {
		t.Fatalf("測試前提：清理的時間要晚於登記的時間（時鐘差）：purged=%v registered=%v", stores[0].PurgedAt, created.Order.RegisteredAt)
	}
	later := f.orderOf(t, created.Order.ID)
	if got := later.Targets[0].Stores[0].Coverage; got != CoveragePurgedBeforeRegistration {
		t.Fatalf("重讀的涵蓋狀態：%s", got)
	}
}
