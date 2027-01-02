//go:build integration

package moderation

import (
	"context"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

const appealWindow = 4416 * time.Hour

func (f *fixture) holdsOfHolder(t *testing.T, holderID uuid.UUID) int64 {
	t.Helper()
	return f.countRows(t, "SELECT count(*) FROM preservation.holds WHERE holder_id = $1", holderID)
}

func (f *fixture) storeHold(t *testing.T, storeID ids.StoreID, holderKind string, holderID uuid.UUID) int64 {
	t.Helper()
	return f.countRows(t, "SELECT count(*) FROM preservation.holds WHERE subject_kind = 'STORE' AND owner_module = 'seller' AND subject_id = ($1::uuid)::text AND holder_kind = $2 AND holder_id = $3", storeID, holderKind, holderID)
}

func (f *fixture) revokeOrder(t *testing.T, o AdminAuthorityOrder) {
	t.Helper()
	_, err := f.module.RevokeAuthorityOrder(context.Background(), RevokeAuthorityOrderInput{ID: o.ID, AdminID: authorityRegistrar, Action: "/test/RevokeAuthorityOrder", ExpectedVersion: o.Version, Reason: "登記錯誤"})
	must(t, err)
}

func TestReleasingOneOfTwoOverlappingHoldsKeepsTheStore(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.closedStore(t)
	closedAt := f.now
	byAccount := f.holdOrderAt(t, accountID, nil, 0)
	byStore := f.holdOrderAt(t, accountID, &s.StoreID, 0)
	if f.holdsOfHolder(t, byAccount.ID.UUID()) != 1 || f.holdsOfHolder(t, byStore.ID.UUID()) != 1 || f.storeHold(t, s.StoreID, "AUTHORITY_ORDER", byStore.ID.UUID()) != 1 {
		t.Fatal("指名帳號寫帳號一列、指名店家寫店家一列")
	}
	f.revokeOrder(t, byAccount)
	f.now = closedAt.Add(seller.StoreRetireAfter + time.Hour)
	_, err := f.seller.PurgePII(ctx)
	must(t, err)
	if f.retired(t, s.StoreID) {
		t.Fatal("還有店家的保存")
	}
	f.revokeOrder(t, f.orderOf(t, byStore.ID))
	if f.holdsOfHolder(t, byStore.ID.UUID()) != 0 {
		t.Fatal("撤銷來函要刪掉它的保留列")
	}
	_, err = f.seller.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, s.StoreID) {
		t.Fatal("保留都解除之後要退場")
	}
}

func TestExtendingAnOrderMovesTheStoreAndAccountHolds(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountID, s := f.closedStore(t)
	o := f.holdOrderAt(t, accountID, nil, 0)
	byStore := f.holdOrderAt(t, accountID, &s.StoreID, 0)
	for _, order := range []AdminAuthorityOrder{o, byStore} {
		to := f.now.Add(400 * 24 * time.Hour)
		_, err := f.module.ExtendAuthorityOrderHold(context.Background(), ExtendAuthorityOrderHoldInput{
			ID: order.ID, AdminID: authorityRegistrar, Action: "/test/ExtendAuthorityOrderHold", ExpectedVersion: order.Version, HoldUntil: to, Reason: "進入訴訟",
		})
		must(t, err)
		if f.countRows(t, "SELECT count(*) FROM preservation.holds WHERE holder_id = $1 AND until = $2", order.ID, to) != 1 {
			t.Fatalf("延長要改保留的期限：%s", order.ID)
		}
	}
}

func TestSelfClosedStoreRetiresAtThirtyDaysDespiteATerminationOfTheAccount(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, old := f.closedStore(t)
	closedAt := f.now
	f.now = closedAt.Add(10 * 24 * time.Hour)
	second, err := f.seller.Apply(ctx, validApply(accountID))
	must(t, err)
	m := f.terminate(t, second.StoreID, seller.GroundOtherSerious)
	f.effect(t, m)
	if f.storeHold(t, old.StoreID, "MEASURE", m.ID.UUID()) != 0 || f.storeHold(t, second.StoreID, "MEASURE", m.ID.UUID()) != 1 {
		t.Fatal("只有因終止關閉的店寫處分的保留")
	}
	f.now = closedAt.Add(seller.StoreRetireAfter + 11*24*time.Hour)
	_, err = f.seller.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, old.StoreID) || f.retired(t, second.StoreID) {
		t.Fatalf("old=%v second=%v", f.retired(t, old.StoreID), f.retired(t, second.StoreID))
	}
}

func TestASecondTerminationOfATerminationClosedStoreAddsItsOwnHold(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, s, first := f.terminated(t, seller.GroundCeasedBusiness)
	if f.countRows(t, "SELECT count(*) FROM preservation.holds WHERE holder_id = $1 AND until = $2", first.ID, first.StartsAt.Add(appealWindow)) != 1 {
		t.Fatal("終止的保留到生效日加申覆期")
	}
	f.now = f.now.Add(24 * time.Hour)
	second := f.terminate(t, s.StoreID, seller.GroundOtherSerious)
	if f.storeHold(t, s.StoreID, "MEASURE", second.ID.UUID()) != 1 {
		t.Fatal("已因終止關閉的店再成立終止要補一列")
	}
	f.revoke(t, first)
	if f.holdsOfHolder(t, first.ID.UUID()) != 0 || f.storeHold(t, s.StoreID, "MEASURE", second.ID.UUID()) != 1 {
		t.Fatal("撤銷只刪自己的保留")
	}
}

func TestEndingANoticeAtCloseLeavesNoHoldForIt(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, s := f.open(t)
	notice := f.terminate(t, s.StoreID, seller.GroundNotice)
	f.now = f.now.Add(time.Hour)
	immediate := f.terminate(t, s.StoreID, seller.GroundOtherSerious)
	f.effect(t, immediate)
	if f.storeRow(t, s.StoreID).Status != seller.Closed {
		t.Fatal("要已關店")
	}
	if f.holdsOfHolder(t, notice.ID.UUID()) != 0 || f.storeHold(t, s.StoreID, "MEASURE", immediate.ID.UUID()) != 1 {
		t.Fatalf("notice=%d immediate=%d", f.holdsOfHolder(t, notice.ID.UUID()), f.holdsOfHolder(t, immediate.ID.UUID()))
	}
}

func TestAStoreNamedOrderDoesNotReopenAnExpiredStore(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountID, s, m := f.terminated(t, seller.GroundCeasedBusiness)
	o := f.holdOrderAt(t, accountID, &s.StoreID, 0)
	_, err := f.module.ExtendAuthorityOrderHold(context.Background(), ExtendAuthorityOrderHoldInput{
		ID: o.ID, AdminID: authorityRegistrar, Action: "/test/ExtendAuthorityOrderHold", ExpectedVersion: o.Version, HoldUntil: f.now.Add(365 * 24 * time.Hour), Reason: "進入訴訟",
	})
	must(t, err)
	f.now = m.StartsAt.Add(appealWindow + time.Hour)
	f.revoke(t, m)
	if got := f.storeRow(t, s.StoreID); got.Status != seller.Closed {
		t.Fatalf("只有來函保留的已到期店不能重開：%+v", got)
	}
}

func TestASourceAppealHoldsBothAccountsWithoutAnEnd(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountA, sA, _ := f.submittedCompany(t, taxIDOne)
	accountB, sB, _ := f.submittedCompany(t, taxIDOne)
	source := f.terminate(t, sA.StoreID, seller.GroundFraud)
	_, err := f.createTermination(sB.StoreID, seller.GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
	must(t, err)
	_, err = sellerfixture.Close(context.Background(), f.db, f.seller, accountB)
	must(t, err)
	f.effect(t, source)
	f.now = f.now.Add(24 * time.Hour)
	request := f.appeal(t, accountA, f.measureOf(t, source.ID), "異議").Appeal().ID
	if f.storeHold(t, sA.StoreID, "APPEAL", request.UUID()) != 1 || f.storeHold(t, sB.StoreID, "APPEAL", request.UUID()) != 1 {
		t.Fatal("申覆要保留本帳號與關聯帳號的店")
	}
	if f.countRows(t, "SELECT count(*) FROM preservation.holds WHERE holder_id = $1 AND until IS NULL", request) != 2 {
		t.Fatal("申覆的保留沒有期限")
	}
}

func TestACascadedRevocationReleasesTheClosedAppealsHold(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, sA, _ := f.submittedCompany(t, taxIDOne)
	accountB, sB, _ := f.submittedCompany(t, taxIDOne)
	source := f.terminate(t, sA.StoreID, seller.GroundFraud)
	linked, err := f.createTermination(sB.StoreID, seller.GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
	must(t, err)
	f.now = f.now.Add(24 * time.Hour)
	request := f.appeal(t, accountB, f.measureOf(t, linked.Measure.ID), "異議").Appeal().ID
	if f.storeHold(t, sB.StoreID, "APPEAL", request.UUID()) != 1 {
		t.Fatal("申覆要保留關聯帳號的店")
	}
	f.revoke(t, source)
	if n := f.countRows(t, "SELECT count(*) FROM preservation.holds WHERE holder_id IN ($1, $2, $3)", request, source.ID, linked.Measure.ID); n != 0 {
		t.Fatalf("連帶撤銷結案的申覆不能留下保留列：%d", n)
	}
}

func TestDecidingAnAppealReleasesItsHold(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountID, s, m := f.terminated(t, seller.GroundOtherSerious)
	f.now = f.now.Add(24 * time.Hour)
	appealed := f.appeal(t, accountID, f.measureOf(t, m.ID), "異議")
	request := appealed.Appeal().ID
	if f.storeHold(t, s.StoreID, "APPEAL", request.UUID()) != 1 {
		t.Fatal("要有申覆的保留")
	}
	cur := f.measureOf(t, m.ID)
	_, err := decideMeasureAppeal(context.Background(), f.module, m.ID, DecideAppealInput{Action: "test", AdminID: idfixture.Admin(9), ExpectedVersion: cur.Version, Outcome: RequestRejected, Reason: "不成立"})
	must(t, err)
	if f.holdsOfHolder(t, request.UUID()) != 0 {
		t.Fatal("裁定之後刪掉申覆的保留")
	}
}

func TestALinkedTerminationAddedDuringAnAppealIsHeldToo(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountA, sA, _ := f.submittedCompany(t, taxIDOne)
	_, sB, _ := f.submittedCompany(t, taxIDOne)
	source := f.terminate(t, sA.StoreID, seller.GroundFraud)
	f.effect(t, source)
	f.now = f.now.Add(24 * time.Hour)
	appealed := f.appeal(t, accountA, f.measureOf(t, source.ID), "異議")
	_, err := f.createTermination(sB.StoreID, seller.GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
	must(t, err)
	if f.storeHold(t, sB.StoreID, "APPEAL", appealed.Appeal().ID.UUID()) != 1 {
		t.Fatal("申覆期間新增的關聯終止要補上來源申覆的保留")
	}
}

func TestRevokingALinkedTerminationWaitsForTheSourceAppealAndLeavesNoHold(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountA, sA, _ := f.submittedCompany(t, taxIDOne)
	_, sB, _ := f.submittedCompany(t, taxIDOne)
	source := f.terminate(t, sA.StoreID, seller.GroundFraud)
	linked, err := f.createTermination(sB.StoreID, seller.GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
	must(t, err)
	f.effect(t, source)
	f.now = f.now.Add(24 * time.Hour)
	current := f.measureOf(t, source.ID)
	linkedVersion := f.measureOf(t, linked.Measure.ID).Version

	locked, proceed, appealed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once, resume sync.Once
	f.module.SetRequestHooks(nil, func() {
		once.Do(func() { close(locked) })
		<-proceed
	})
	t.Cleanup(func() { f.module.SetRequestHooks(nil, nil) })
	var submitted Measure
	var appealErr, revokeErr error
	go func() {
		defer close(appealed)
		submitted, appealErr = f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountA, MeasureID: source.ID, ExpectedVersion: current.SellerVersion(), Reason: "異議"})
	}()
	release := func() { resume.Do(func() { close(proceed) }) }
	defer release()
	select {
	case <-locked:
	case <-appealed:
		t.Fatalf("申覆沒有到達鎖之後的 hook：%v", appealErr)
	case <-time.After(20 * time.Second):
		t.Fatal("申覆沒有到達 hook")
	}
	revoked := make(chan struct{})
	go func() {
		defer close(revoked)
		_, revokeErr = f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: linked.Measure.ID, AdminID: idfixture.Admin(9), ExpectedVersion: linkedVersion, Reason: RevokeAdminCorrection})
	}()
	blocked := f.waitBlocked(t, revoked)
	release()
	<-appealed
	<-revoked
	if !blocked {
		t.Fatalf("撤銷關聯終止要被來源申覆擋住：%v", revokeErr)
	}
	must(t, appealErr)
	must(t, revokeErr)
	request := submitted.Appeal().ID
	if a, b := f.storeHold(t, sA.StoreID, "APPEAL", request.UUID()), f.storeHold(t, sB.StoreID, "APPEAL", request.UUID()); a != 1 || b != 0 {
		t.Fatalf("撤銷後只留來源帳號的申覆保留：來源 %d、被關聯 %d", a, b)
	}
}

func TestRegisteringAnOrderDuringThePurgeWaitsAndSeesThePurge(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.closedStore(t)
	closedAt := f.now
	f.now = closedAt.Add(seller.StoreRetireAfter + time.Second)
	_, err := f.seller.PurgePII(ctx)
	must(t, err)
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Hour)

	h := f.holdPurgeAtPIIPurge(t, s.StoreID)
	var order AdminAuthorityOrder
	var orderErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		r, err := f.module.CreateAuthorityOrder(ctx, f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountID}))
		order, orderErr = r.Order, err
	}()
	blocked := f.waitBlocked(t, done)
	h.release(t)
	<-done
	must(t, orderErr)
	if !blocked || !f.purged(t, s.StoreID) || order.Targets[0].Stores[0].Coverage != CoveragePurgedBeforeRegistration {
		t.Fatalf("blocked=%v purged=%v coverage=%s", blocked, f.purged(t, s.StoreID), order.Targets[0].Stores[0].Coverage)
	}
}

func TestRegisteringAnOrderDuringTheIdentityHashExpiryWaits(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s, _ := f.submittedCompany(t, taxIDOne)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	f.now = f.now.Add(retention.Period(retention.IdentityHash) + time.Hour)

	h := f.holdPurgeAtHashExpiry(t, s.StoreID)
	var orderErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, orderErr = f.module.CreateAuthorityOrder(ctx, f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountID, StoreID: &s.StoreID}))
	}()
	blocked := f.waitBlocked(t, done)
	h.release(t)
	<-done
	must(t, orderErr)
	if !blocked {
		t.Fatal("身分雜湊清除持有店家鎖時，新增保留要等")
	}
}

func TestEndingANoticeReleasesItsHoldOnAnEarlierTerminationClosedStore(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, old, first := f.terminated(t, seller.GroundCeasedBusiness)
	f.now = first.StartsAt.Add(appealWindow + time.Hour)
	f.revoke(t, first)
	second, err := f.seller.Apply(ctx, validApply(accountID))
	must(t, err)
	notice := f.terminate(t, second.StoreID, seller.GroundNotice)
	if f.storeHold(t, old.StoreID, "MEASURE", notice.ID.UUID()) != 1 {
		t.Fatal("已因終止關閉的店要有新終止的保留")
	}
	f.now = f.now.Add(time.Hour)
	_, err = sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	if f.holdsOfHolder(t, notice.ID.UUID()) != 0 {
		t.Fatal("預告終止隨關店結束要刪掉它的保留")
	}
}

func (f *fixture) holdAccountLock(t *testing.T, accountID ids.AccountID) (release func()) {
	t.Helper()
	locked, proceed, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- f.db.InTx(context.Background(), func(ctx context.Context) error {
			if _, err := f.identity.LockAccount(ctx, accountID); err != nil {
				return err
			}
			close(locked)
			<-proceed
			return nil
		})
	}()
	select {
	case <-locked:
	case err := <-done:
		t.Fatalf("鎖不到帳號列：%v", err)
	}
	return func() {
		close(proceed)
		must(t, <-done)
	}
}

func TestRegisteringAnOrderWaitsForTheAccountLock(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountID, _ := f.closedStore(t)
	release := f.holdAccountLock(t, accountID)
	var orderErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, orderErr = f.module.CreateAuthorityOrder(context.Background(), f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountID}))
	}()
	blocked := f.waitBlocked(t, done)
	release()
	<-done
	must(t, orderErr)
	if !blocked {
		t.Fatal("新增保留要先鎖帳號列")
	}
}

func TestSubmittingATerminationAppealWaitsForTheAccountLock(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountID, _, m := f.terminated(t, seller.GroundOtherSerious)
	f.now = f.now.Add(24 * time.Hour)
	current := f.measureOf(t, m.ID)
	release := f.holdAccountLock(t, accountID)
	var appealErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, appealErr = f.module.SubmitAppeal(context.Background(), SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: current.SellerVersion(), Reason: "異議"})
	}()
	blocked := f.waitBlocked(t, done)
	release()
	<-done
	must(t, appealErr)
	if !blocked {
		t.Fatal("新增申覆保留要先鎖帳號列")
	}
}

func TestAStoreOpenedWhileAnAppealIsPendingIsHeldUntilTheDecision(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	notice := f.terminate(t, s.StoreID, seller.GroundNotice)
	appealed := f.appeal(t, accountID, f.measureOf(t, notice.ID), "異議")
	request := appealed.Appeal().ID
	f.now = f.now.Add(time.Hour)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	second, err := f.seller.Apply(ctx, validApply(accountID))
	must(t, err)
	if f.storeHold(t, second.StoreID, "APPEAL", request.UUID()) != 1 {
		t.Fatal("申覆待處理時開的新店要有申覆的保留")
	}
	_, err = sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	f.now = f.now.Add(seller.StoreRetireAfter + time.Second)
	_, err = f.seller.PurgePII(ctx)
	must(t, err)
	if f.retired(t, second.StoreID) {
		t.Fatal("申覆待處理的新店關閉滿 30 天仍不清除")
	}
	cur := f.measureOf(t, notice.ID)
	_, err = decideMeasureAppeal(ctx, f.module, notice.ID, DecideAppealInput{Action: "test", AdminID: idfixture.Admin(9), ExpectedVersion: cur.Version, Outcome: RequestRejected, Reason: "不成立"})
	must(t, err)
	_, err = f.seller.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, second.StoreID) {
		t.Fatal("裁定之後要清除")
	}
}

func TestAStoreClosedByANoticeTerminationIsHeldThroughTheAppealWindow(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	notice := f.terminate(t, s.StoreID, seller.GroundNotice)
	f.now = notice.StartsAt.Add(time.Second)
	f.effect(t, notice)
	if f.storeRow(t, s.StoreID).Status != seller.Closed || f.measureOf(t, notice.ID).EndsAt == nil {
		t.Fatal("預告終止生效要關店並結束預告")
	}
	if f.storeHold(t, s.StoreID, "MEASURE", notice.ID.UUID()) != 1 {
		t.Fatal("因預告終止而關的店要有處分的保留")
	}
	f.now = f.now.Add(seller.StoreRetireAfter + time.Hour)
	_, err := f.seller.PurgePII(ctx)
	must(t, err)
	if f.retired(t, s.StoreID) {
		t.Fatal("申覆期內不清除")
	}
	f.now = notice.StartsAt.Add(4417 * time.Hour)
	_, err = f.seller.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, s.StoreID) {
		t.Fatal("申覆期滿要清除")
	}
}

func TestRevokingOnlyTheLinkedTerminationReleasesTheSourceAppealHold(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountA, sA, _ := f.submittedCompany(t, taxIDOne)
	_, sB, _ := f.submittedCompany(t, taxIDOne)
	source := f.terminate(t, sA.StoreID, seller.GroundFraud)
	res, err := f.createTermination(sB.StoreID, seller.GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
	must(t, err)
	request := f.appeal(t, accountA, f.measureOf(t, source.ID), "異議").Appeal().ID
	if f.storeHold(t, sA.StoreID, "APPEAL", request.UUID()) != 1 || f.storeHold(t, sB.StoreID, "APPEAL", request.UUID()) != 1 {
		t.Fatal("來源申覆要保留兩個帳號的店")
	}
	f.revoke(t, f.measureOf(t, res.Measure.ID))
	if f.storeHold(t, sB.StoreID, "APPEAL", request.UUID()) != 0 {
		t.Fatal("關聯終止撤銷後，不再保留關聯帳號的店")
	}
	if f.storeHold(t, sA.StoreID, "APPEAL", request.UUID()) != 1 {
		t.Fatal("來源申覆仍待處理，本帳號的店要繼續保留")
	}
}
