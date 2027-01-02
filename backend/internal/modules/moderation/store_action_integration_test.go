//go:build integration

package moderation

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) beginDeletion(t *testing.T, accountID ids.AccountID, storeID ids.StoreID) {
	t.Helper()
	ctx := context.Background()
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.identity.LockAccount(ctx, accountID); err != nil {
			return err
		}
		return f.seller.BeginDeletion(ctx, storeID)
	}))
}

func (f *fixture) kycReviewStarts(t *testing.T, at time.Time) map[ids.StoreID]time.Time {
	t.Helper()
	out := map[ids.StoreID]time.Time{}
	for _, r := range f.reviewOf(t, "review_kyc_application", at) {
		out[*r.StoreID] = *r.Start
		if want := r.Start.Add(168 * time.Hour); !r.Due.Equal(want) {
			t.Fatalf("店家 %s 的期限 %v，應該是開始加 168 小時 %v", *r.StoreID, r.Due, want)
		}
	}
	return out
}

func (f *fixture) deadlineOf(t *testing.T, storeID ids.StoreID) *seller.Deadline {
	t.Helper()
	a, ok, err := f.seller.StoreKYC(context.Background(), storeID)
	must(t, err)
	if !ok {
		t.Fatalf("店家 %s 沒有申請", storeID)
	}
	return a.DecideDeadline
}

func (f *fixture) reasonsOf(t *testing.T, a seller.KYCApplication) (approve, reject, requery []seller.StoreActionUnavailableReason) {
	t.Helper()
	v, err := f.seller.AdminKYCApplication(context.Background(), a.ID)
	must(t, err)
	return v.ApproveUnavailable, v.RejectUnavailable, v.RequeryUnavailable
}

func (f *fixture) liftedAt(t *testing.T, accountID ids.AccountID, at time.Time) *time.Time {
	t.Helper()
	var out *time.Time
	ctx := context.Background()
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT seller.account_sanction_lifted_at($1, $2::timestamptz)", accountID, at).Scan(&out))
	return out
}

func (f *fixture) effectiveAt(t *testing.T, accountID ids.AccountID, at time.Time) bool {
	t.Helper()
	return sellerfixture.EffectiveAt(t, f.db, accountID, at)
}

func TestCreateMeasureOnAClosedStoreIsFailedPreconditionWithOneSentenceEverywhere(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	open, err := f.module.StoreWithActiveMeasures(ctx, s.StoreID)
	must(t, err)
	if len(open.CreateMeasure) != 0 {
		t.Fatalf("營運中的店可以建立措施：%v", open.CreateMeasure)
	}
	_, err = sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	closed, err := f.module.StoreWithActiveMeasures(ctx, s.StoreID)
	must(t, err)
	if !slices.Equal(closed.CreateMeasure, []seller.StoreActionUnavailableReason{seller.StoreReasonStoreClosed}) {
		t.Fatalf("create measure reasons=%v", closed.CreateMeasure)
	}
	want := seller.StoreActionUnavailableText(seller.StoreReasonStoreClosed, seller.StoreActionCreateMeasure).String()
	if want != "店家已關閉，不能建立警告、停權或風險措施。" {
		t.Fatalf("核可的句子：%q", want)
	}
	_, err = f.module.CreateMeasure(ctx, f.warningFrom(s.StoreID))
	if apperr.KindOf(err) != apperr.KindFailedPrecondition || !strings.Contains(errsentence.Of(err), want) {
		t.Fatalf("CreateMeasure：%v", err)
	}
}

func TestKYCReviewPausesWhileTheStoreIsClosedAndResumesFromTheReopening(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s, sub := f.submitted(t)
	submittedAt := f.now
	if got := f.kycReviewStarts(t, f.now); !got[s.StoreID].Equal(submittedAt) {
		t.Fatalf("營運中：開始是送出時間：%v", got)
	}
	if d := f.deadlineOf(t, s.StoreID); d == nil || !d.Due.Equal(submittedAt.Add(168*time.Hour)) {
		t.Fatalf("營運中：期限是送出加 168 小時（對照暫停期間的 nil）：%+v", d)
	}
	m := f.terminate(t, s.StoreID, seller.GroundFraud)
	f.effect(t, m)
	if f.storeRow(t, s.StoreID).Status != seller.Closed {
		t.Fatal("終止生效要關店")
	}
	closedText := "店家已關閉，這份商家認證申請暫停審核，店家恢復營業後才能審核或重新查詢。"
	approveR, rejectR, requeryR := f.reasonsOf(t, sub)
	closedOnly := []seller.StoreActionUnavailableReason{seller.StoreReasonStoreClosed}
	if !slices.Equal(approveR, []seller.StoreActionUnavailableReason{seller.StoreReasonStoreClosed, seller.StoreReasonAccountSuspended}) || !slices.Equal(rejectR, closedOnly) || !slices.Equal(requeryR, []seller.StoreActionUnavailableReason{seller.StoreReasonKYCNotBusiness, seller.StoreReasonStoreClosed}) {
		t.Fatalf("approve=%v reject=%v requery=%v", approveR, rejectR, requeryR)
	}
	if v, err := f.seller.AdminKYCApplication(ctx, sub.ID); err != nil || v.Status != seller.KYCStatusSubmitted {
		t.Fatalf("暫停：申請維持審核中：%+v", v)
	}
	if d := f.deadlineOf(t, s.StoreID); d != nil {
		t.Fatalf("暫停期間沒有審核期限：%+v", d)
	}
	if err := approve(f, sub); apperr.KindOf(err) != apperr.KindFailedPrecondition || !strings.Contains(errsentence.Of(err), closedText) {
		t.Fatalf("approve：%v", err)
	}
	_, err := f.seller.RejectKYC(ctx, seller.RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9), Reason: "x", Issues: anIssue()})
	if apperr.KindOf(err) != apperr.KindFailedPrecondition || !strings.Contains(errsentence.Of(err), closedText) {
		t.Fatalf("reject：%v", err)
	}
	if _, err := f.seller.RequeryKYCRegistration(ctx, seller.RequeryKYCRegistrationInput{ApplicationID: sub.ID, AdminID: idfixture.Admin(9)}); apperr.KindOf(err) != apperr.KindFailedPrecondition || !strings.Contains(errsentence.Of(err), "只有公司型的申請有登記資料可以查詢。") {
		t.Fatalf("requery（個人型：結構性原因在前）：%v", err)
	}
	if got := f.kycReviewStarts(t, f.now); len(got) != 0 {
		t.Fatalf("暫停期間不在待辦：%v", got)
	}
	f.tick(48 * time.Hour)
	f.revoke(t, m)
	if f.storeRow(t, s.StoreID).Status != seller.Active {
		t.Fatal("撤銷終止要恢復營業")
	}
	reopened := f.now
	if got := f.kycReviewStarts(t, f.now); !got[s.StoreID].Equal(reopened) || reopened.Equal(submittedAt) {
		t.Fatalf("恢復營業之後開始是恢復時間 %v：%v", reopened, got)
	}
	if d := f.deadlineOf(t, s.StoreID); d == nil || !d.Due.Equal(reopened.Add(168*time.Hour)) {
		t.Fatalf("期限從恢復營業起算：%+v", d)
	}
	if a, r, _ := f.reasonsOf(t, sub); len(a) != 0 || len(r) != 0 {
		t.Fatalf("恢復之後可以核准、退回：%v %v", a, r)
	}
}

func TestKYCReviewStartsFromTheReopeningWhenItIsTheLatest(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s, _ := f.submitted(t)
	submittedAt := f.now
	m := f.terminate(t, s.StoreID, seller.GroundFraud)
	f.effect(t, m)
	f.tick(48 * time.Hour)
	f.revoke(t, m)
	liftedAt := f.now
	if l := f.liftedAt(t, accountID, liftedAt); l == nil || !l.Equal(liftedAt) {
		t.Fatalf("撤銷的那一刻停權結束：%v", l)
	}
	reopened := f.tick(2 * time.Hour)
	tag, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.store_closures SET reopened_at = $2 WHERE store_id = $1 AND reopened_at IS NOT NULL", s.StoreID, reopened)
	must(t, err)
	if tag.RowsAffected() != 1 {
		t.Fatalf("應該只有一筆已恢復的關店紀錄：%d", tag.RowsAffected())
	}
	if !reopened.After(liftedAt) || !reopened.After(submittedAt) {
		t.Fatal("前提：reopened_at 晚於送出與停權結束")
	}
	if got := f.kycReviewStarts(t, f.now); !got[s.StoreID].Equal(reopened) {
		t.Fatalf("開始是恢復營業時間 %v（不是停權結束 %v）：%v", reopened, liftedAt, got)
	}
	if d := f.deadlineOf(t, s.StoreID); d == nil || !d.Due.Equal(reopened.Add(168*time.Hour)) {
		t.Fatalf("期限從恢復營業起算：%+v", d)
	}
}
func TestKYCReviewPausesWhileTheStoreIsPendingDeletion(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountID, s, sub := f.submitted(t)
	f.beginDeletion(t, accountID, s.StoreID)
	text := "店家關閉中，這份商家認證申請暫不審核。"
	pending := []seller.StoreActionUnavailableReason{seller.StoreReasonStoreClosing}
	a, r, _ := f.reasonsOf(t, sub)
	if !slices.Equal(a, pending) || !slices.Equal(r, pending) {
		t.Fatalf("approve=%v reject=%v", a, r)
	}
	if err := approve(f, sub); apperr.KindOf(err) != apperr.KindFailedPrecondition || !strings.Contains(errsentence.Of(err), text) {
		t.Fatalf("approve：%v", err)
	}
	_, err := f.seller.RejectKYC(context.Background(), seller.RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9), Reason: "x", Issues: anIssue()})
	if apperr.KindOf(err) != apperr.KindFailedPrecondition || !strings.Contains(errsentence.Of(err), text) {
		t.Fatalf("reject：%v", err)
	}
	if got := f.kycReviewStarts(t, f.now); len(got) != 0 {
		t.Fatalf("等待刪除不在待辦：%v", got)
	}
}

func TestKYCReviewPausesDuringSuspensionAndResumesWhenItEnds(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s, sub := f.submitted(t)
	submittedAt := f.now
	f.tick(time.Hour)
	ends := f.now.Add(24 * time.Hour)
	_, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test", AdminID: idfixture.Admin(7), StoreID: s.StoreID, Kind: MeasureSuspension, Statement: "y", Note: "x", EndsAt: &ends,
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityHigh}}})
	must(t, err)
	a, r, _ := f.reasonsOf(t, sub)
	if !slices.Equal(a, []seller.StoreActionUnavailableReason{seller.StoreReasonAccountSuspended}) || len(r) != 0 {
		t.Fatalf("停權：approve=%v reject=%v", a, r)
	}
	if got := f.kycReviewStarts(t, f.now); len(got) != 0 {
		t.Fatalf("停權期間不在待辦：%v", got)
	}
	if d := f.deadlineOf(t, s.StoreID); d != nil {
		t.Fatalf("停權期間沒有期限：%+v", d)
	}
	if err := approve(f, sub); apperr.KindOf(err) != apperr.KindFailedPrecondition || !strings.Contains(errsentence.Of(err), "帳號停權中，停權解除之後才能核准商家認證。") {
		t.Fatalf("approve：%v", err)
	}
	before := ends.Add(-time.Microsecond)
	if !f.effectiveAt(t, accountID, before) || f.liftedAt(t, accountID, before) != nil || len(f.kycReviewStarts(t, before)) != 0 {
		t.Fatalf("到期前 1µs：effective=%v lifted=%v", f.effectiveAt(t, accountID, before), f.liftedAt(t, accountID, before))
	}
	if f.effectiveAt(t, accountID, ends) || f.liftedAt(t, accountID, ends) == nil || !f.liftedAt(t, accountID, ends).Equal(ends) {
		t.Fatalf("到期的那一刻：effective=%v lifted=%v", f.effectiveAt(t, accountID, ends), f.liftedAt(t, accountID, ends))
	}
	if got := f.kycReviewStarts(t, ends); !got[s.StoreID].Equal(ends) || ends.Equal(submittedAt) {
		t.Fatalf("到期之後開始是停權結束的時間 %v：%v", ends, got)
	}
	account2, s2, _ := f.submitted(t)
	f.tick(time.Hour)
	risk := f.suspend(t, s2.StoreID)
	if len(f.kycReviewStarts(t, f.now)) != 0 || f.liftedAt(t, account2, f.now) != nil {
		t.Fatal("停權中")
	}
	f.tick(time.Hour)
	f.revoke(t, risk)
	revokedAt := f.now
	if f.effectiveAt(t, account2, revokedAt) || f.liftedAt(t, account2, revokedAt) == nil || !f.liftedAt(t, account2, revokedAt).Equal(revokedAt) {
		t.Fatalf("撤銷的那一刻：effective=%v lifted=%v", f.effectiveAt(t, account2, revokedAt), f.liftedAt(t, account2, revokedAt))
	}
	if got := f.kycReviewStarts(t, revokedAt); !got[s2.StoreID].Equal(revokedAt) {
		t.Fatalf("撤銷之後開始是撤銷時間 %v：%v", revokedAt, got)
	}
}

func TestRejectingDuringSuspensionStillWorks(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, s, sub := f.submitted(t)
	f.suspend(t, s.StoreID)
	rej := f.reject(t, sub, anIssue()...)
	if rej.Status != seller.KYCStatusRejected {
		t.Fatalf("status=%v", rej.Status)
	}
}

func TestASuspensionThatEndedBeforeSubmittingDoesNotMoveTheStart(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountID, s := f.open(t)
	risk := f.suspend(t, s.StoreID)
	f.tick(time.Hour)
	f.revoke(t, risk)
	f.tick(time.Hour)
	d := f.savedDraft(t, kycDraft(accountID))
	_, err := f.seller.SubmitKYC(context.Background(), seller.SubmitKYCInput{AcceptedAgreements: seller.CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	must(t, err)
	if got := f.kycReviewStarts(t, f.now); !got[s.StoreID].Equal(f.now) {
		t.Fatalf("開始是送出時間 %v：%v", f.now, got)
	}
}

func TestAwaitingReviewIsOneDefinitionAcrossTheQueueTheListAndTheStats(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	sub := func(serial int) (ids.AccountID, seller.Store, seller.KYCApplication) {
		accountID, store := f.open(t)
		return accountID, store, f.submitKYCFor(t, accountID)
	}
	_, operating, _ := sub(1)
	_, closedStore, _ := sub(2)
	closing := f.terminate(t, closedStore.StoreID, seller.GroundFraud)
	f.effect(t, closing)
	pendAccount, pendStore, _ := sub(3)
	f.beginDeletion(t, pendAccount, pendStore.StoreID)
	_, suspendedStore, _ := sub(4)
	f.suspend(t, suspendedStore.StoreID)
	_, reopenedStore, _ := sub(5)
	reopenTerm := f.terminate(t, reopenedStore.StoreID, seller.GroundFraud)
	f.effect(t, reopenTerm)
	f.tick(time.Hour)
	f.revoke(t, reopenTerm)
	_, _, toApprove := sub(6)
	must(t, approve(f, toApprove))
	otherAccount, otherStore := f.open(t)
	f.savedDraft(t, companyDraft(otherAccount, taxIDOne))
	_, hitStore, hitSub := f.submittedCompany(t, taxIDOne)
	f.suspend(t, otherStore.StoreID)
	if err := approve(f, hitSub); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("身分命中核准要失敗：%v", err)
	}
	if a, _, _ := f.reasonsOf(t, hitSub); len(a) != 0 {
		t.Fatalf("身分命中不列在原因裡（不透露）：%v", a)
	}

	queue := map[ids.StoreID]bool{}
	for id := range f.kycReviewStarts(t, f.now) {
		queue[id] = true
	}
	list := map[ids.StoreID]bool{}
	page, err := f.seller.AdminStores(ctx, seller.StoreListInput{KYCAwaitingReview: true, Statuses: []seller.Status{seller.Active, seller.Closing, seller.Closed}})
	must(t, err)
	for _, item := range page.Items {
		list[item.Store.StoreID] = true
	}
	goSet := map[ids.StoreID]bool{}
	all, err := f.seller.AdminKYCApplications(ctx, seller.KYCListInput{Status: ptr(seller.KYCStatusSubmitted)})
	must(t, err)
	for _, item := range all.Items {
		a, r, _ := f.reasonsOf(t, seller.KYCApplication{ID: item.ID})
		_ = r
		if len(a) == 0 {
			goSet[item.StoreID] = true
		}
	}
	stats, err := f.seller.AdminStoreStats(ctx)
	must(t, err)
	want := map[ids.StoreID]bool{operating.StoreID: true, reopenedStore.StoreID: true, hitStore.StoreID: true}
	for name, got := range map[string]map[ids.StoreID]bool{"待辦": queue, "清單": list, "Go（核准原因為空）": goSet} {
		if len(got) != len(want) {
			t.Errorf("%s：%v，預期 %v", name, got, want)
			continue
		}
		for id := range want {
			if !got[id] {
				t.Errorf("%s：缺 %s（%v）", name, id, got)
			}
		}
	}
	if int(stats.KYCAwaitingReview) != len(want) {
		t.Errorf("統計卡 %d，預期 %d", stats.KYCAwaitingReview, len(want))
	}
}
