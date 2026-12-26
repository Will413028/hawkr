//go:build integration

package seller_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/measure"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) terminated(t *testing.T, ground TerminationGround) (int64, Store, Measure) {
	t.Helper()
	accountID, s := f.open(t)
	m := f.terminate(t, s.StoreID, ground)
	f.effect(t, m)
	if got := f.storeRow(t, s.StoreID); got.Status != Closed || got.Closure == nil || !slices.Contains(got.Closure.Reasons, ClosedByTermination) {
		t.Fatalf("終止之後要關店：%+v", got)
	}
	return accountID, s, f.measureOf(t, m.ID)
}

func (f *fixture) revoke(t *testing.T, m Measure) Measure {
	t.Helper()
	cur := f.measureOf(t, m.ID)
	out, err := f.module.RevokeMeasure(context.Background(), RevokeMeasureInput{MeasureID: m.ID, AdminID: 9, ExpectedVersion: cur.Version, Reason: RevokeAdminCorrection})
	must(t, err)
	return out
}

func (f *fixture) storeClosures(t *testing.T, storeID int64) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM seller.store_closures WHERE store_id=$1 AND reopened_at IS NOT NULL", storeID)
}

func TestAppealWindowOfATermination(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	notice := f.terminate(t, s.StoreID, GroundNotice)
	deadline := notice.StartsAt.Add(4416 * time.Hour)
	if got := notice.AppealDeadline(); got == nil || !got.Equal(deadline) || !deadline.Equal(notice.CreatedAt.Add(720*time.Hour+4416*time.Hour)) {
		t.Fatalf("deadline=%v", got)
	}
	f.now = deadline.Add(-time.Microsecond)
	before := f.measureOf(t, notice.ID)
	if !before.CanAppeal() || len(before.AppealUnavailableReasons()) != 0 {
		t.Fatalf("期限前一微秒可以申訴：%v", before.AppealUnavailableReasons())
	}
	f.now = deadline
	after := f.measureOf(t, notice.ID)
	if after.CanAppeal() || !slices.Equal(after.AppealUnavailableReasons(), []AppealUnavailableReason{AppealReasonWindowEnded}) {
		t.Fatalf("期限那一刻不可申訴：%v", after.AppealUnavailableReasons())
	}
	_, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: notice.ID, ExpectedVersion: after.SellerVersion(), Reason: "太晚"})
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("期滿後送出要 failed_precondition：%v", err)
	}
	other, s2 := f.open(t)
	ends := f.now.Add(1000 * 24 * time.Hour)
	susp := f.violate(t, s2.StoreID, SeverityHigh, MeasureSuspension, &ends)
	f.now = f.now.Add(4417 * time.Hour)
	if got := f.measureOf(t, susp.ID); !got.CanAppeal() || got.AppealDeadline() != nil {
		t.Fatalf("停權沒有申覆期限：%v", got.AppealUnavailableReasons())
	}
	_ = other

	f.now = deadline.Add(-time.Hour)
	revoked := f.revoke(t, notice)
	f.now = deadline
	got := f.measureOf(t, revoked.ID)
	if !slices.Equal(got.AppealUnavailableReasons(), []AppealUnavailableReason{AppealReasonRevoked, AppealReasonWindowEnded}) || got.CanAppeal() {
		t.Fatalf("reasons=%v", got.AppealUnavailableReasons())
	}
}

func TestAnAppealFiledInTimeAndDecidedAfterTheDeadlineStillReopensTheStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	retired := record[StoreRetired](f)
	reopened := record[StoreReopened](f)
	accountID, s, m := f.terminated(t, GroundCeasedBusiness)
	f.now = f.now.Add(24 * time.Hour)
	appealed := f.appeal(t, accountID, f.measureOf(t, m.ID), "我沒有停業")
	_ = appealed
	f.now = m.StartsAt.Add(4416*time.Hour + 10*24*time.Hour)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if n != 0 || len(retired.all()) != 0 || f.purged(t, s.StoreID) {
		t.Fatalf("有待處理的申覆時清理暫停：purged=%d", n)
	}
	cur := f.measureOf(t, m.ID)
	_, err = f.module.DecideAppeal(ctx, DecideAppealInput{MeasureID: m.ID, AdminID: 9, ExpectedVersion: cur.Version, Outcome: RequestAccepted, Reason: "證明營業中"})
	must(t, err)
	back := f.storeRow(t, s.StoreID)
	if back.Status != Active || back.Closure != nil || back.StoreCode != s.StoreCode || !f.isSeller(t, accountID) {
		t.Fatalf("back=%+v", back)
	}
	if got := reopened.all(); len(got) != 1 || got[0].StoreID != s.StoreID || len(retired.all()) != 0 {
		t.Fatalf("reopened=%+v retired=%+v", got, retired.all())
	}
	if f.measureOf(t, m.ID).State != StateRevoked || f.storeClosures(t, s.StoreID) != 1 {
		t.Fatal("措施撤銷、關店紀錄移到歷史")
	}
}

func TestRetentionDependsOnWhoClosedTheStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	purge := func() int {
		n, err := f.module.PurgePII(ctx)
		must(t, err)
		return n
	}
	ownerAccount, owner := f.open(t)
	closedAt := f.now
	_, err := sellerfixture.Close(ctx, f.db, f.module, ownerAccount)
	must(t, err)
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) - time.Second)
	if purge() != 0 || f.purged(t, owner.StoreID) {
		t.Fatal("保留期前一秒不清")
	}
	f.now = closedAt.Add(retention.Period(retention.StoreClosure))
	if purge() != 0 || f.purged(t, owner.StoreID) {
		t.Fatal("剛好保留期不清")
	}
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Microsecond)
	if purge() != 1 || !f.purged(t, owner.StoreID) {
		t.Fatal("保留期＋1µs 要清")
	}

	_, s, m := f.terminated(t, GroundBankruptcy)
	deadline := m.StartsAt.Add(4416 * time.Hour)
	f.now = deadline.Add(-time.Second)
	if purge() != 0 || f.purged(t, s.StoreID) {
		t.Fatal("申覆期限前一秒不清")
	}
	f.now = deadline
	if purge() != 0 {
		t.Fatal("剛好是申覆期限不清（要嚴格超過）")
	}
	f.now = deadline.Add(time.Microsecond)
	if purge() != 1 || !f.purged(t, s.StoreID) {
		t.Fatal("超過申覆期限要清")
	}

	account3, s3 := f.open(t)
	late := f.terminate(t, s3.StoreID, GroundBankruptcy)
	f.enterClosing(t, late)
	lateDeadline := late.StartsAt.Add(4416 * time.Hour)
	f.now = lateDeadline.Add(24 * time.Hour)
	f.effect(t, late)
	if f.storeRow(t, s3.StoreID).Status != Closed {
		t.Fatal("訂單結束後關店")
	}
	_ = account3
	closedLate := f.now
	f.now = closedLate.Add(retention.Period(retention.StoreClosure))
	if purge() != 0 {
		t.Fatal("申覆期限之後才關店：關閉剛好保留期不清")
	}
	f.now = closedLate.Add(retention.Period(retention.StoreClosure) + time.Microsecond)
	if purge() != 1 || !f.purged(t, s3.StoreID) {
		t.Fatal("關閉滿保留期要清")
	}

	_, s4, m4 := f.terminated(t, GroundBankruptcy)
	f.now = m4.StartsAt.Add(10 * 24 * time.Hour)
	extra := f.terminate(t, s4.StoreID, GroundFraud)
	extraDeadline := extra.StartsAt.Add(4416 * time.Hour)
	f.now = m4.StartsAt.Add(retention.Period(retention.StoreClosure) + time.Second)
	if !f.now.Before(extraDeadline) {
		t.Fatalf("前提：關店後的保留期先到期（%v），另一筆終止的申覆期限（%v）還沒到", f.now, extraDeadline)
	}
	if purge() != 0 || f.purged(t, s4.StoreID) {
		t.Fatal("關店後的保留期已過，但另一筆未撤銷終止的申覆期限未過：不清")
	}
	f.revoke(t, extra)
	f.now = f.now.Add(time.Second)
	if purge() != 1 || !f.purged(t, s4.StoreID) {
		t.Fatal("另一筆終止已撤銷：只剩關店後的保留期，已過，要清")
	}
}

func TestLegalHoldCoversTheWholeAccountAndLinkedAccounts(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	retired := record[StoreRetired](f)
	accountID, old := f.open(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	closedAt := f.now
	f.now = closedAt.Add(10 * 24 * time.Hour)
	second, err := f.module.Apply(ctx, validApply(accountID))
	must(t, err)
	m := f.terminate(t, second.StoreID, GroundOtherSerious)
	f.effect(t, m)
	f.now = f.now.Add(24 * time.Hour)
	f.appeal(t, accountID, f.measureOf(t, m.ID), "異議")
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Hour)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if n != 0 || f.purged(t, old.StoreID) || len(retired.all()) != 0 {
		t.Fatalf("申覆待處理：舊 stint 過期也不清（purged=%d）", n)
	}
	cur := f.measureOf(t, m.ID)
	_, err = f.module.DecideAppeal(ctx, DecideAppealInput{MeasureID: m.ID, AdminID: 9, ExpectedVersion: cur.Version, Outcome: RequestRejected, Reason: "不成立"})
	must(t, err)
	n, err = f.module.PurgePII(ctx)
	must(t, err)
	if n != 1 || !f.purged(t, old.StoreID) || f.purged(t, second.StoreID) {
		t.Fatalf("裁定之後下一輪清理舊 stint（終止關閉的那個還在申覆期間內）：purged=%d", n)
	}
}

func TestRevokingAfterTheRetentionButBeforeThePurgeJobDoesNotReopen(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, s, m := f.terminated(t, GroundCeasedBusiness)
	f.now = m.StartsAt.Add(60 * 24 * time.Hour)
	other, s2, m2 := f.terminated(t, GroundCeasedBusiness)
	f.now = m2.StartsAt.Add(40 * 24 * time.Hour)
	f.revoke(t, m2)
	if back := f.storeRow(t, s2.StoreID); back.Status != Active || !f.isSeller(t, other) {
		t.Fatalf("申覆期限之前撤銷要重開：%+v", back)
	}
	f.now = m.StartsAt.Add(4416*time.Hour + time.Hour)
	revoked := f.revoke(t, m)
	if revoked.Status != MeasureStatusRevoked {
		t.Fatalf("revoked=%+v", revoked)
	}
	if got := f.storeRow(t, s.StoreID); got.Status != Closed || f.isSeller(t, accountID) || f.storeClosures(t, s.StoreID) != 0 {
		t.Fatalf("不重開、只撤銷紀錄：%+v", got)
	}
	if f.count(t, "SELECT count(*) FROM seller.measure_identities mi JOIN seller.restrictions r ON r.id = mi.restriction_id WHERE r.source_id = $1::uuid::text", m.ID) != 0 {
		t.Fatal("快照刪除")
	}
	n, err := f.module.PurgePII(context.Background())
	must(t, err)
	if n != 1 || !f.purged(t, s.StoreID) {
		t.Fatalf("之後清理照常：n=%d", n)
	}
	fresh, err := f.module.Apply(context.Background(), validApply(accountID))
	must(t, err)
	if fresh.StoreID == s.StoreID {
		t.Fatal("新店有新的 store_id")
	}
}

func TestRevokingATerminationOfASuspendedAccountDoesNotReopen(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, s, m := f.terminated(t, GroundCeasedBusiness)
	_, _, err := f.identity.SuspendAccount(context.Background(), identity.SuspendInput{AccountID: accountID, Category: policy.Other, Reason: "停權"})
	must(t, err)
	revoked := f.revoke(t, m)
	if revoked.Status != MeasureStatusRevoked {
		t.Fatalf("revoked=%+v", revoked)
	}
	if got := f.storeRow(t, s.StoreID); got.Status != Closed || f.isSeller(t, accountID) || f.storeClosures(t, s.StoreID) != 0 {
		t.Fatalf("被停權的帳號不重開：%+v", got)
	}
}

func TestRevokingATerminationInsideTheAppealWindowReopensTheSameStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	reopened, retired := record[StoreReopened](f), record[StoreRetired](f)
	accountID, s := f.exposable(t)
	before := f.storeRow(t, s.StoreID)
	f.jobs.args = nil
	m := f.terminate(t, s.StoreID, GroundCeasedBusiness)
	f.effect(t, m)
	if f.storeRow(t, s.StoreID).Status != Closed {
		t.Fatal("應該已關店")
	}
	if exposable := len(f.exposed(t, s.StoreID)) == 1; exposable {
		t.Fatal("關店之後不可曝光")
	}
	kycBefore := f.row(t, "kyc_applications", "store_id", s.StoreID)
	f.now = f.now.Add(40 * 24 * time.Hour)
	f.revoke(t, m)
	back := f.storeRow(t, s.StoreID)
	if back.Status != Active || back.Closure != nil || back.StoreCode != s.StoreCode || back.StoreName != before.StoreName ||
		back.LogoKey == nil || !f.isSeller(t, accountID) {
		t.Fatalf("back=%+v", back)
	}
	if kycAfter := f.row(t, "kyc_applications", "store_id", s.StoreID); kycAfter["product_type"] != kycBefore["product_type"] || kycAfter["product_type"] == nil {
		t.Fatal("KYC 欄位仍在")
	}
	if exposable := len(f.exposed(t, s.StoreID)) == 1; !exposable {
		t.Fatal("可曝光恢復（沒有其他停權）")
	}
	if len(reopened.all()) != 1 || len(retired.all()) != 0 || f.storeClosures(t, s.StoreID) != 1 {
		t.Fatalf("reopened=%d retired=%d closures=%d", len(reopened.all()), len(retired.all()), f.storeClosures(t, s.StoreID))
	}
	var closedBy string
	var closedMeasure string
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(), closureRowSQL+" AND c.reopened_at IS NOT NULL GROUP BY c.store_id, c.closed_at", s.StoreID).Scan(&closedBy, &closedMeasure))
	if closedBy != "TERMINATION" || closedMeasure != m.ID.String() {
		t.Fatalf("歷史：%s %s", closedBy, closedMeasure)
	}
	if f.isSuspended(t, s.StoreID) {
		t.Fatal("撤銷之後帳號恢復")
	}
}

func TestRevokeDoesNotReopenWhenTheAccountHasANewStoreOrIsLeaving(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	notice := f.terminate(t, s.StoreID, GroundNotice)
	f.now = notice.StartsAt
	f.effect(t, notice)
	if f.storeRow(t, s.StoreID).Status != Closed {
		t.Fatal("預告終止生效、沒有未結訂單：關店")
	}
	fresh, err := f.module.Apply(ctx, validApply(accountID))
	must(t, err)
	f.revoke(t, notice)
	if f.storeRow(t, s.StoreID).Status != Closed || f.storeRow(t, fresh.StoreID).Status != Active || f.storeClosures(t, s.StoreID) != 0 {
		t.Fatal("已開新店：只撤銷、不重開")
	}
	if got := f.measureOf(t, notice.ID); got.Status != MeasureStatusRevoked {
		t.Fatalf("got=%+v", got)
	}
}

func TestRevokingTheTerminationAfterThePurgeLetsTheAccountOpenANewStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, s, _ := f.submittedCompany(t, taxIDOne)
	m := f.terminate(t, s.StoreID, GroundFraud)
	f.effect(t, m)
	if f.storeRow(t, s.StoreID).Status != Closed || f.count(t, "SELECT count(*) FROM seller.measure_identities mi JOIN seller.restrictions r ON r.id = mi.restriction_id WHERE r.source_id = $1::uuid::text", m.ID) == 0 {
		t.Fatal("終止關店，並取了身分快照")
	}
	f.now = m.StartsAt.Add(4416*time.Hour + 24*time.Hour)
	n, err := f.module.PurgePII(context.Background())
	must(t, err)
	if n != 1 {
		t.Fatalf("purged=%d", n)
	}
	if f.count(t, "SELECT count(*) FROM seller.kyc_applications WHERE store_id=$1 AND tax_id IS NOT NULL", s.StoreID) != 0 {
		t.Fatal("KYC 的統編隨個資清理")
	}
	if f.count(t, "SELECT count(*) FROM seller.measure_identities mi JOIN seller.restrictions r ON r.id = mi.restriction_id WHERE r.source_id = $1::uuid::text", m.ID) == 0 {
		t.Fatal("個資清理之後身分快照仍在")
	}
	if _, err := f.module.Apply(context.Background(), validApply(accountID)); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("撤銷之前仍禁止入駐：%v", err)
	}
	f.revoke(t, m)
	if f.count(t, "SELECT count(*) FROM seller.measure_identities mi JOIN seller.restrictions r ON r.id = mi.restriction_id WHERE r.source_id = $1::uuid::text", m.ID) != 0 {
		t.Fatal("撤銷之後快照刪除")
	}
	fresh, err := f.module.Apply(context.Background(), validApply(accountID))
	must(t, err)
	if fresh.StoreID == s.StoreID {
		t.Fatal("新 store_id")
	}
}

func TestLinkedAccountsListCreateAndCascade(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountA, sA, _ := f.submittedCompany(t, taxIDOne)
	accountB, sB, _ := f.submittedCompany(t, taxIDOne)
	_, sC, _ := f.submittedCompany(t, taxIDTwo)
	source := f.terminate(t, sA.StoreID, GroundFraud)

	detail := f.measureOf(t, source.ID)
	if len(detail.LinkedAccounts) != 1 {
		t.Fatalf("linked=%+v", detail.LinkedAccounts)
	}
	l := detail.LinkedAccounts[0]
	if l.AccountID != accountB || l.StoreID != sB.StoreID || l.StoreCode != sB.StoreCode || l.Matched != LinkedUBN || l.LinkedMeasureID != nil {
		t.Fatalf("linked=%+v", l)
	}
	for _, other := range detail.LinkedAccounts {
		if other.AccountID == accountA || other.StoreID == sC.StoreID {
			t.Fatalf("不列本帳號與未命中者：%+v", other)
		}
	}
	linkedInput := func(storeID int64, src uuid.UUID) func(*CreateMeasureInput) {
		return func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &src }
	}
	if _, err := f.createTermination(sB.StoreID, GroundLinkedAccount, linkedInput(sB.StoreID, uuid.NewV7())); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("不存在的來源：%v", err)
	}
	if _, err := f.createTermination(sA.StoreID, GroundLinkedAccount, linkedInput(sA.StoreID, source.ID)); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("來源在同一個帳號：%v", err)
	}
	if _, err := f.createTermination(sC.StoreID, GroundLinkedAccount, linkedInput(sC.StoreID, source.ID)); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("目標沒有命中來源的身分快照：%v", err)
	}
	_, sN := f.open(t)
	notice := f.terminate(t, sN.StoreID, GroundNotice)
	if _, err := f.createTermination(sB.StoreID, GroundLinkedAccount, linkedInput(sB.StoreID, notice.ID)); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("預告終止不能當來源：%v", err)
	}
	created := record[MeasureCreated](f)
	linked, err := f.createTermination(sB.StoreID, GroundLinkedAccount, linkedInput(sB.StoreID, source.ID))
	must(t, err)
	lm := linked.Measure
	if lm.Basis != BasisContract || lm.DerivedFromMeasureID == nil || *lm.DerivedFromMeasureID != source.ID || lm.Derivation == nil || *lm.Derivation != "LINKED_ACCOUNT" ||
		lm.State != StateActive || *lm.TerminationGround != GroundLinkedAccount {
		t.Fatalf("lm=%+v", lm)
	}
	createdEvents := created.all()
	if len(createdEvents) != 1 || createdEvents[0].MeasureID != lm.ID || createdEvents[0].DerivedFromMeasureID == nil || *createdEvents[0].DerivedFromMeasureID != source.ID {
		t.Fatalf("衍生措施事件必須包含來源措施：%+v", createdEvents)
	}
	if f.count(t, "SELECT count(*) FROM seller.measure_identities mi JOIN seller.restrictions r ON r.id = mi.restriction_id WHERE r.source_id = $1::uuid::text", lm.ID) == 0 {
		t.Fatal("關聯終止取身分快照")
	}
	if _, err := f.createTermination(sB.StoreID, GroundLinkedAccount, linkedInput(sB.StoreID, source.ID)); apperr.KindOf(err) != apperr.KindAlreadyExists {
		t.Fatalf("同來源同帳號第二筆：%v", err)
	}
	if got := f.measureOf(t, source.ID).LinkedAccounts; len(got) != 1 || got[0].LinkedMeasureID == nil || *got[0].LinkedMeasureID != lm.ID {
		t.Fatalf("linked_measure_id：%+v", got)
	}
	if _, err := f.createTermination(sA.StoreID, GroundLinkedAccount, linkedInput(sA.StoreID, lm.ID)); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("關聯終止不能當來源：%v", err)
	}

	f.effect(t, f.measureOf(t, lm.ID))
	f.appeal(t, accountB, f.measureOf(t, lm.ID), "我不是同一人")
	cur := f.measureOf(t, lm.ID)
	_, err = f.module.DecideAppeal(ctx, DecideAppealInput{MeasureID: lm.ID, AdminID: 9, ExpectedVersion: cur.Version, Outcome: RequestAccepted, Reason: "查證"})
	must(t, err)
	if f.measureOf(t, lm.ID).Status != MeasureStatusRevoked || f.measureOf(t, source.ID).Status != MeasureStatusEnforced || f.storeRow(t, sB.StoreID).Status != Active {
		t.Fatal("關聯措施撤銷不影響來源、店家重開")
	}
	_ = accountA
}

func TestSourceRevocationCascadesInTheSameTransactionOnEveryPath(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"revoke", "appeal", "finding"} {
		t.Run(path, func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			revoked := record[MeasureRevoked](f)
			accountA, sA, _ := f.submittedCompany(t, taxIDOne)
			accountB, sB, _ := f.submittedCompany(t, taxIDOne)
			var source Measure
			var finding Measure
			switch path {
			case "finding":
				finding = f.violate(t, sA.StoreID, SeverityLow, MeasureWarning, nil)
				f.now = f.now.Add(8 * 24 * time.Hour)
				res, err := f.createTermination(sA.StoreID, GroundMaterialBreach, func(in *CreateMeasureInput) {
					in.Termination.Violation = &ViolationBasis{CitedFindingIDs: []uuid.UUID{finding.Findings[0].ID}}
				})
				must(t, err)
				source = res.Measure
			default:
				source = f.terminate(t, sA.StoreID, GroundFraud)
			}
			res, err := f.createTermination(sB.StoreID, GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
			must(t, err)
			lm := res.Measure
			f.effect(t, source)
			f.effect(t, lm)
			if f.storeRow(t, sA.StoreID).Status != Closed || f.storeRow(t, sB.StoreID).Status != Closed {
				t.Fatal("兩家都因終止而關店")
			}
			f.appeal(t, accountB, f.measureOf(t, lm.ID), "異議")
			cur := f.measureOf(t, source.ID)
			switch path {
			case "revoke":
				_, err = f.module.RevokeMeasure(ctx, RevokeMeasureInput{MeasureID: source.ID, AdminID: 9, ExpectedVersion: cur.Version, Reason: RevokeOther})
			case "appeal":
				f.appeal(t, accountA, cur, "異議")
				cur = f.measureOf(t, source.ID)
				_, err = f.module.DecideAppeal(ctx, DecideAppealInput{MeasureID: source.ID, AdminID: 9, ExpectedVersion: cur.Version, Outcome: RequestAccepted, Reason: "成立"})
			case "finding":
				origin := f.measureOf(t, finding.ID)
				_, err = f.module.RevokeMeasure(ctx, RevokeMeasureInput{MeasureID: origin.ID, AdminID: 9, ExpectedVersion: origin.Version, Reason: RevokeOther, RevokeFindings: true})
			}
			must(t, err)
			after := f.measureOf(t, lm.ID)
			if after.Status != MeasureStatusRevoked || after.RevokedReason == nil || *after.RevokedReason != RevokeCascaded {
				t.Fatalf("關聯終止要連帶撤銷：%+v", after)
			}
			cascadeRoot := source.ID
			if path == "finding" {
				cascadeRoot = finding.ID
			}
			if after.RevokedCascadeFromMeasureID == nil || *after.RevokedCascadeFromMeasureID != cascadeRoot {
				t.Fatalf("關聯終止的連帶根措施：%v want %s", after.RevokedCascadeFromMeasureID, cascadeRoot)
			}
			if len(after.Requests) != 1 || after.Requests[0].State != RequestClosed || after.Requests[0].CloseCause == nil || *after.Requests[0].CloseCause != CloseCauseRevoked {
				t.Fatalf("待處理請求以 CLOSED 結案：%+v", after.Requests)
			}
			if f.measureOf(t, source.ID).Status != MeasureStatusRevoked {
				t.Fatal("來源撤銷")
			}
			for _, id := range []int64{sA.StoreID, sB.StoreID} {
				if got := f.storeRow(t, id); got.Status != Active || got.Closure != nil {
					t.Fatalf("申覆期間內兩家店都重開：%+v", got)
				}
			}
			reasons := map[uuid.UUID]RevokeReason{}
			for _, e := range revoked.all() {
				reasons[e.MeasureID] = e.Reason
			}
			if reasons[lm.ID] != RevokeCascaded {
				t.Fatalf("MeasureRevoked 帶原因：%+v", reasons)
			}
		})
	}
}

func TestLinkedAccountStoresAreHeldWhileTheSourceHasAPendingAppeal(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountA, sA, _ := f.submittedCompany(t, taxIDOne)
	accountB, sB, _ := f.submittedCompany(t, taxIDOne)
	source := f.terminate(t, sA.StoreID, GroundFraud)
	res, err := f.createTermination(sB.StoreID, GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
	must(t, err)
	_, err = sellerfixture.Close(ctx, f.db, f.module, accountB)
	must(t, err)
	f.effect(t, source)
	f.now = f.now.Add(24 * time.Hour)
	f.appeal(t, accountA, f.measureOf(t, source.ID), "異議")
	f.now = f.now.Add(60 * 24 * time.Hour)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if f.purged(t, sB.StoreID) || n != 0 {
		t.Fatalf("來源的申覆待處理：關聯帳號的 stint 也不清（n=%d）", n)
	}
	_ = res
}

func TestConcurrentSourceRevokeAndLinkedCreateNeverDeadlock(t *testing.T) {
	testdb.RequireStress(t)
	t.Parallel()
	const rounds = 200
	f := setup(t)
	ctx := context.Background()
	deadlocks := 0
	for i := 0; i < rounds; i++ {
		_, sA, _ := f.submittedCompany(t, taxIDOne)
		_, sB, _ := f.submittedCompany(t, taxIDOne)
		source := f.terminate(t, sA.StoreID, GroundFraud)
		cur := f.measureOf(t, source.ID)
		done := make(chan error, 2)
		go func() {
			_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{MeasureID: source.ID, AdminID: 9, ExpectedVersion: cur.Version, Reason: RevokeOther})
			done <- err
		}()
		go func() {
			_, err := f.createTermination(sB.StoreID, GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
			done <- err
		}()
		for range 2 {
			if err := <-done; err != nil && (strings.Contains(err.Error(), "40P01") || strings.Contains(err.Error(), "deadlock")) {
				deadlocks++
				t.Errorf("round %d: %v", i, err)
			}
		}
	}
	if deadlocks != 0 {
		t.Fatalf("deadlocks=%d", deadlocks)
	}
}

func TestConcurrentMeasureCreationAndCloseOnAnAccountWithTwoStintsNeverDeadlock(t *testing.T) {
	testdb.RequireStress(t)
	t.Parallel()
	const rounds = 200
	f := setup(t)
	ctx := context.Background()
	for i := 0; i < rounds; i++ {
		accountID, first := f.open(t)
		_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
		must(t, err)
		second, err := f.module.Apply(ctx, validApply(accountID))
		must(t, err)
		done := make(chan error, 2)
		go func() {
			_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
			done <- err
		}()
		go func() {
			_, err := f.module.CreateMeasure(ctx, CreateMeasureInput{
				AdminID: 7, StoreID: second.StoreID, Kind: MeasureWarning, StatementToSeller: "警告", Note: "n",
				Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityLow}},
			})
			done <- err
		}()
		for range 2 {
			if err := <-done; err != nil && (strings.Contains(err.Error(), "40P01") || strings.Contains(err.Error(), "deadlock")) {
				t.Errorf("round %d: %v", i, err)
			}
		}
		_ = first
	}
}

func TestSchedulingAndEndingAreSeparatedInTheMeasureLists(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	notice := f.terminate(t, s.StoreID, GroundNotice)
	list := func(state MeasureState) []uuid.UUID {
		page, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{AccountID: accountID, State: &state, PageSize: 50})
		must(t, err)
		var out []uuid.UUID
		for _, m := range page.Items {
			out = append(out, m.ID)
		}
		return out
	}
	if got := list(StateScheduled); !slices.Equal(got, []uuid.UUID{notice.ID}) || len(list(StateEnded)) != 0 || len(list(StateActive)) != 0 {
		t.Fatalf("scheduled=%v ended=%v active=%v", got, list(StateEnded), list(StateActive))
	}
	f.now = f.now.Add(24 * time.Hour)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	if len(list(StateScheduled)) != 0 || !slices.Equal(list(StateEnded), []uuid.UUID{notice.ID}) || len(list(StateActive)) != 0 {
		t.Fatalf("關店之後：scheduled=%v ended=%v active=%v", list(StateScheduled), list(StateEnded), list(StateActive))
	}
	if page, err := f.module.AccountMeasures(ctx, AccountMeasureListInput{AccountID: accountID, State: ptr(StateEnded)}); err != nil || len(page.Items) != 1 {
		t.Fatalf("賣家的清單：%+v err=%v", page, err)
	}
}

func TestTerminationShapesAgreeAcrossStateOfAndTheStateQueries(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	now := f.now
	us := time.Microsecond
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	type shape struct {
		name    string
		kind    string
		ground  string
		created time.Time
		ends    *time.Time
		revoked bool
		want    MeasureState
	}
	notice := 720 * time.Hour
	shapes := []shape{
		{"預告：尚未開始", "TERMINATION", "NOTICE", now.Add(-time.Hour), nil, false, StateScheduled},
		{"預告：剛好開始", "TERMINATION", "NOTICE", now.Add(-notice), nil, false, StateActive},
		{"預告：晚 1µs 才開始", "TERMINATION", "NOTICE", now.Add(-notice + us), nil, false, StateScheduled},
		{"預告：早 1µs 已開始", "TERMINATION", "NOTICE", now.Add(-notice - us), nil, false, StateActive},
		{"預告期間內關店（結束早於開始）", "TERMINATION", "NOTICE", now.Add(-time.Hour), at(-30 * time.Minute), false, StateEnded},
		{"預告期間內關店（結束剛好是 now）", "TERMINATION", "NOTICE", now.Add(-time.Hour), at(0), false, StateEnded},
		{"預告期間內關店（結束晚 now 1µs）", "TERMINATION", "NOTICE", now.Add(-time.Hour), at(us), false, StateScheduled},
		{"預告：生效後關店", "TERMINATION", "NOTICE", now.Add(-notice - time.Hour), at(-time.Minute), false, StateEnded},
		{"21.3 永久", "TERMINATION", "CEASED_BUSINESS", now.Add(-5 * 24 * time.Hour), nil, false, StateActive},
		{"21.3 剛建立", "TERMINATION", "FRAUD", now, nil, false, StateActive},
		{"21.3 撤銷", "TERMINATION", "FRAUD", now.Add(-time.Hour), nil, true, StateRevoked},
		{"預告撤銷", "TERMINATION", "NOTICE", now.Add(-time.Hour), nil, true, StateRevoked},
		{"停權：晚 1µs 才開始", "SUSPENSION", "", now.Add(us), at(time.Hour), false, StateScheduled},
		{"停權：剛好開始", "SUSPENSION", "", now, at(time.Hour), false, StateActive},
	}
	ids := make([]uuid.UUID, len(shapes))
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		c := f.db.Conn(ctx)
		for i, sh := range shapes {
			ids[i] = uuid.NewV7()
			account := int64(200000 + i)
			var storeID int64
			if err := c.QueryRow(ctx, `INSERT INTO seller.stores (store_code, account_id, store_name, currency, created_at, updated_at) VALUES ($1, $2, 'x', 'TWD', $3, $3) RETURNING store_id`,
				3100000000+int64(i), account, now).Scan(&storeID); err != nil {
				return err
			}
			starts := sh.created
			if sh.ground == "NOTICE" {
				starts = sh.created.Add(notice)
			}
			status, reason, by, revokedAt := "ENFORCED", any(nil), any(nil), any(nil)
			if sh.revoked {
				status, reason, by, revokedAt = "REVOKED", "OTHER", int64(1), now.Add(-time.Minute)
			}
			basis, risk, review := "CONTRACT", any(nil), any(nil)
			if sh.kind == "SUSPENSION" {
				basis, risk, review = "RISK", "FRAUD", sh.created.Add(24*time.Hour)
			}
			if _, err := c.Exec(ctx, `INSERT INTO seller.measures (id, account_id, store_id, kind, basis, risk_ground, review_by, termination_ground, statement_to_seller, ends_at, status,
					current_revision, created_by_admin_id, created_at, updated_at, starts_at, revoked_reason, revoked_by_admin_id, revoked_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), 'x', $9, $10, 1, 1, $11, $11, $12, $13, $14, $15)`,
				ids[i], account, storeID, sh.kind, basis, risk, review, sh.ground, sh.ends, status, sh.created, starts, reason, by, revokedAt); err != nil {
				return err
			}
			if _, err := c.Exec(ctx, `INSERT INTO seller.measure_revisions (measure_id, revision, statement_to_seller, ends_at, admin_id, created_at) VALUES ($1, 1, 'x', $2, 1, $3)`,
				ids[i], sh.ends, sh.created); err != nil {
				return err
			}
			if err := writeRestriction(ctx, c, ids[i]); err != nil {
				return err
			}
		}
		return nil
	}))
	q := store.New(f.db.Conn(ctx))
	var accounts []int64
	for i := range shapes {
		accounts = append(accounts, int64(200000+i))
	}
	perAccount := map[uuid.UUID]bool{}
	byAccount, err := stint.EffectiveMany(ctx, q, accounts, now)
	must(t, err)
	for _, s := range byAccount {
		for _, id := range s.IDs() {
			perAccount[id] = true
		}
	}
	all := map[uuid.UUID]bool{}
	rows, err := q.EffectiveRestrictionsAll(ctx, now)
	must(t, err)
	for _, r := range rows {
		all[r.MeasureID] = true
	}
	scheduledIDs, err := measure.ScheduledMeasureIDs(ctx, q, 0, now)
	must(t, err)
	scheduled := map[uuid.UUID]bool{}
	for _, id := range scheduledIDs {
		scheduled[id] = true
	}
	for i, sh := range shapes {
		var row store.SellerMeasure
		stored, err := q.MeasureByID(ctx, ids[i])
		must(t, err)
		row = stored
		got := model.StateOf(model.MeasureStatus(row.Status), model.MeasureKind(row.Kind), row.StartsAt, row.EndsAt, now)
		if got != sh.want {
			t.Errorf("%s：StateOf=%s want=%s", sh.name, got, sh.want)
		}
		wantActive, wantScheduled := sh.want == StateActive, sh.want == StateScheduled
		if perAccount[ids[i]] != wantActive || all[ids[i]] != wantActive {
			t.Errorf("%s：EffectiveRestrictions=%v EffectiveRestrictionsAll=%v want active=%v", sh.name, perAccount[ids[i]], all[ids[i]], wantActive)
		}
		if scheduled[ids[i]] != wantScheduled {
			t.Errorf("%s：ScheduledMeasureIDs=%v want=%v", sh.name, scheduled[ids[i]], wantScheduled)
		}
	}
	state := StateEnded
	page, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{State: &state, PageSize: 100})
	must(t, err)
	endedWant := map[uuid.UUID]bool{}
	for i, sh := range shapes {
		if sh.want == StateEnded {
			endedWant[ids[i]] = true
		}
	}
	endedGot := map[uuid.UUID]bool{}
	for _, m := range page.Items {
		endedGot[m.ID] = true
	}
	if len(endedGot) != len(endedWant) {
		t.Errorf("ENDED 清單=%d 筆，預期 %d", len(endedGot), len(endedWant))
	}
	for id := range endedWant {
		if !endedGot[id] {
			t.Errorf("ENDED 清單缺 %s", id)
		}
	}
	f.assertCurrentValuesMatchHistory(t)
}

func TestLinkedAccountsAreFoundAcrossHMACKeyRotation(t *testing.T) {
	t.Parallel()
	for name, sourceFirst := range map[string]bool{"快照用舊金鑰、對方的保存列用新金鑰": true, "快照用新金鑰、對方的保存列用舊金鑰": false} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			rotate := func() { f.module = f.newModuleWithKeys(t, f.jobs, rotatedMAC(t)) }
			var sA, sB Store
			var accountB int64
			if sourceFirst {
				_, sA, _ = f.submittedCompany(t, taxIDOne)
				rotate()
				accountB, sB, _ = f.submittedCompany(t, taxIDOne)
			} else {
				_, sB0, _ := f.submittedCompany(t, taxIDOne)
				sB = sB0
				rotate()
				_, sA, _ = f.submittedCompany(t, taxIDOne)
				accountB = sB.AccountID
			}
			if n := f.count(t, "SELECT count(DISTINCT key_id) FROM seller.account_identity_hashes WHERE field = 'TAX_ID'"); n != 2 {
				t.Fatalf("兩個 stint 要由不同的金鑰寫入：%d", n)
			}
			source := f.terminate(t, sA.StoreID, GroundFraud)
			linked := f.measureOf(t, source.ID).LinkedAccounts
			if len(linked) != 1 || linked[0].AccountID != accountB || linked[0].Matched != LinkedUBN {
				t.Fatalf("輪替後仍要列出同統編的帳號：%+v", linked)
			}
			if _, err := f.createTermination(sB.StoreID, GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID }); err != nil {
				t.Fatalf("輪替後建立關聯終止：%v", err)
			}
		})
	}
}

func TestLinkedTerminationRejectsARevokedSource(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, sA, _ := f.submittedCompany(t, taxIDOne)
	_, sB, _ := f.submittedCompany(t, taxIDOne)
	source := f.terminate(t, sA.StoreID, GroundFraud)
	f.revoke(t, source)
	_, err := f.createTermination(sB.StoreID, GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
	if apperr.KindOf(err) != apperr.KindInvalidInput || !strings.Contains(errsentence.Of(err), "來源措施已撤銷") {
		t.Fatalf("已撤銷的來源：%v", err)
	}
}

func TestSourceRevocationRollsBackTogetherWithTheCascade(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"revoke", "appeal"} {
		t.Run(path, func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			accountA, sA, _ := f.submittedCompany(t, taxIDOne)
			accountB, sB, _ := f.submittedCompany(t, taxIDOne)
			source := f.terminate(t, sA.StoreID, GroundFraud)
			res, err := f.createTermination(sB.StoreID, GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
			must(t, err)
			lm := res.Measure
			f.effect(t, source)
			f.effect(t, lm)
			f.appeal(t, accountB, f.measureOf(t, lm.ID), "異議")
			if path == "appeal" {
				f.appeal(t, accountA, f.measureOf(t, source.ID), "異議")
			}
			var fail atomic.Bool
			fail.Store(true)
			events.Subscribe(f.bus, func(_ context.Context, e MeasureRevoked) error {
				if fail.Load() && e.MeasureID == lm.ID {
					return errors.New("注入的失敗")
				}
				return nil
			})
			run := func() error {
				cur := f.measureOf(t, source.ID)
				if path == "appeal" {
					_, err := f.module.DecideAppeal(ctx, DecideAppealInput{MeasureID: source.ID, AdminID: 9, ExpectedVersion: cur.Version, Outcome: RequestAccepted, Reason: "成立"})
					return err
				}
				_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{MeasureID: source.ID, AdminID: 9, ExpectedVersion: cur.Version, Reason: RevokeOther})
				return err
			}
			if err := run(); err == nil {
				t.Fatal("連帶撤銷失敗時，來源的撤銷要回錯")
			}
			if got := f.measureOf(t, source.ID); got.Status != MeasureStatusEnforced {
				t.Fatalf("來源要回滾：%+v", got)
			}
			after := f.measureOf(t, lm.ID)
			if after.Status != MeasureStatusEnforced || len(after.Requests) != 1 || after.Requests[0].State != RequestPending {
				t.Fatalf("關聯終止與它的申覆要回滾：%+v", after)
			}
			if f.storeRow(t, sA.StoreID).Status != Closed || f.storeRow(t, sB.StoreID).Status != Closed {
				t.Fatal("店家不該被恢復")
			}
			fail.Store(false)
			must(t, run())
			if f.measureOf(t, source.ID).Status != MeasureStatusRevoked || f.measureOf(t, lm.ID).Status != MeasureStatusRevoked {
				t.Fatal("排除失敗後重試：兩者一起撤銷")
			}
		})
	}
}

func TestRevokedLinkedTerminationDoesNotHoldThePurge(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountA, sA, _ := f.submittedCompany(t, taxIDOne)
	accountB, sB, _ := f.submittedCompany(t, taxIDOne)
	source := f.terminate(t, sA.StoreID, GroundFraud)
	res, err := f.createTermination(sB.StoreID, GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &source.ID })
	must(t, err)
	_, err = sellerfixture.Close(ctx, f.db, f.module, accountB)
	must(t, err)
	closedAt := f.now
	f.effect(t, source)
	f.revoke(t, res.Measure)
	f.now = f.now.Add(24 * time.Hour)
	f.appeal(t, accountA, f.measureOf(t, source.ID), "異議")
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Hour)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if !f.purged(t, sB.StoreID) || f.purged(t, sA.StoreID) || n != 1 {
		t.Fatalf("B 的關聯終止已撤銷：B 要清、A 的申覆待處理不清（n=%d）", n)
	}
}

func TestMeasureEndsAfterItIsCreated(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.open(t)
	m := f.suspend(t, s.StoreID)
	_, err := f.db.Conn(context.Background()).Exec(context.Background(), "UPDATE seller.measures SET ends_at = created_at WHERE id = $1", m.ID)
	if err == nil || !strings.Contains(err.Error(), "measures_ends_check") {
		t.Fatalf("ends_at = created_at 要被 CHECK 擋下：%v", err)
	}
}
