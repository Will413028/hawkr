//go:build integration

package moderation

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

const appealPeriod = 184 * 24 * time.Hour

type enforcementEvents struct {
	ended   []BuyerMeasureEnded
	decided []EnforcementAppealDecided
}

func (f *fixture) watchEnforcements() *enforcementEvents {
	out := &enforcementEvents{}
	events.Subscribe(f.bus, func(_ context.Context, e BuyerMeasureEnded) error {
		out.ended = append(out.ended, e)
		return nil
	})
	events.Subscribe(f.bus, func(_ context.Context, e EnforcementAppealDecided) error {
		out.decided = append(out.decided, e)
		return nil
	})
	return out
}

func (f *fixture) submitEnforcementAppeal(buyerID, accountID int64, id uuid.UUID, reason string, requestID uuid.UUID) (Enforcement, error) {
	return f.module.SubmitEnforcementAppeal(context.Background(), SubmitEnforcementAppeal{
		AccountID: accountID, BuyerID: buyerID, EnforcementID: id, Reason: reason, RequestID: requestID,
	})
}

func (f *fixture) enforcementAppeal(t *testing.T, buyerID, accountID int64, id uuid.UUID) Enforcement {
	t.Helper()
	return mustV[Enforcement](t)(f.submitEnforcementAppeal(buyerID, accountID, id, "我不同意", uuid.New()))
}

func (f *fixture) enforcement(t *testing.T, buyerID int64, id uuid.UUID) Enforcement {
	t.Helper()
	return mustV[Enforcement](t)(f.module.Enforcement(context.Background(), buyerID, id))
}

func (f *fixture) pendingAppealID(t *testing.T, enforcementID uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := f.db.Conn(ctx).QueryRow(ctx, `SELECT id FROM moderation.measure_requests
		WHERE (measure_id = $1 OR hide_violation_id = $1) AND kind = 'APPEAL' AND state = 'PENDING'`, enforcementID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) ruleOnAppeal(t *testing.T, enforcementID uuid.UUID, outcome RequestState) {
	t.Helper()
	version := int64(f.count(t, "SELECT COALESCE((SELECT version FROM moderation.measures WHERE id = $1), 0)", enforcementID))
	mustV[DecideAppealResult](t)(f.module.DecideAppeal(context.Background(), DecideAppealInput{
		Action: "/test/DecideAppeal", RequestID: f.pendingAppealID(t, enforcementID), AdminID: 9, ExpectedVersion: version, Outcome: outcome, Reason: "裁定理由",
	}))
}

func (f *fixture) hiddenComment(t *testing.T) (w world, caseID, violationID uuid.UUID) {
	t.Helper()
	w = f.world(t)
	c := f.openCase(t, commentTarget(w.comment))
	mustV[CaseDetail](t)(f.decide(t, c, ActionHide, policy.Harassment))
	ctx := context.Background()
	if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT id FROM moderation.violations WHERE case_id = $1 AND hide_id IS NOT NULL", c.ID).Scan(&violationID); err != nil {
		t.Fatal(err)
	}
	return w, c.ID, violationID
}

func (f *fixture) indefiniteCaseHolds(t *testing.T, caseID uuid.UUID) int {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM preservation.holds WHERE holder_kind = 'REPORT_CASE' AND holder_id = $1 AND until IS NULL", caseID)
}

func (f *fixture) caseHoldsUntil(t *testing.T, caseID uuid.UUID, until time.Time) int {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM preservation.holds WHERE holder_kind = 'REPORT_CASE' AND holder_id = $1 AND until = $2", caseID, until)
}

func TestTheEndNoticeFollowsTheCurrentEndTime(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	seen := f.watchEnforcements()
	s := f.module.Sanctions()
	buyerID, _ := f.newBuyer(t)
	first := f.clock().Add(24 * time.Hour)
	m := f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{EndsAt: &first})

	later := first.Add(48 * time.Hour)
	m = mustV[BuyerMeasure](t)(f.module.UpdateBuyerMeasure(ctx, UpdateBuyerMeasureInput{Actor: buyerMeasureActor, MeasureID: m.ID, ExpectedVersion: m.Version, Period: BuyerMeasurePeriod{EndsAt: &later}}))
	f.advance(25 * time.Hour)
	must(t, s.NotifyBuyerMeasureEnd(ctx, m.ID, first))
	if len(seen.ended) != 0 || !f.restricted(t, buyerID) {
		t.Fatalf("延長後舊工作不發通知也不解除：%+v", seen.ended)
	}

	sooner := f.clock().Add(time.Hour)
	mustV[BuyerMeasure](t)(f.module.UpdateBuyerMeasure(ctx, UpdateBuyerMeasureInput{Actor: buyerMeasureActor, MeasureID: m.ID, ExpectedVersion: m.Version, Period: BuyerMeasurePeriod{EndsAt: &sooner}}))
	if err := s.NotifyBuyerMeasureEnd(ctx, m.ID, sooner); err == nil || len(seen.ended) != 0 {
		t.Fatalf("還沒到期的工作要回錯讓它重排：%v %+v", err, seen.ended)
	}
	f.advance(2 * time.Hour)
	if f.restricted(t, buyerID) {
		t.Fatal("工作還沒跑，到期時間一過就不受限")
	}
	must(t, s.NotifyBuyerMeasureEnd(ctx, m.ID, sooner))
	must(t, s.NotifyBuyerMeasureEnd(ctx, m.ID, sooner))
	if len(seen.ended) != 1 || seen.ended[0].Cause != BuyerMeasureExpired || seen.ended[0].OtherActive || seen.ended[0].MeasureID != m.ID {
		t.Fatalf("縮短後新工作發一次到期事件：%+v", seen.ended)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures WHERE id = $1 AND status = 'ENFORCED' AND end_notified_at = $2", m.ID, f.clock()); n != 1 {
		t.Fatal("到期只記已通知，措施狀態不改")
	}
}

func TestTheEndNoticeSaysAnotherRestrictionIsStillActive(t *testing.T) {
	t.Parallel()
	f := setup(t)
	seen := f.watchEnforcements()
	buyerID, _ := f.newBuyer(t)
	end := f.clock().Add(time.Hour)
	ending := f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{EndsAt: &end})
	f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{UntilLifted: true})
	f.advance(2 * time.Hour)
	must(t, f.module.Sanctions().NotifyBuyerMeasureEnd(context.Background(), ending.ID, end))
	if len(seen.ended) != 1 || !seen.ended[0].OtherActive || !f.restricted(t, buyerID) {
		t.Fatalf("另一筆仍生效：%+v", seen.ended)
	}
}

func TestTheEndNoticeSweepSchedulesOnlyDueMeasuresNotYetNotified(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.module.Sanctions()
	buyerID, _ := f.newBuyer(t)
	soon, far := f.clock().Add(time.Hour), f.clock().Add(48*time.Hour)
	due := f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{EndsAt: &soon})
	notified := f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{EndsAt: &soon})
	revoked := f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{EndsAt: &soon})
	f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{EndsAt: &far})
	f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{UntilLifted: true})
	f.revokeBuyerMeasure(t, revoked)
	f.advance(2 * time.Hour)
	must(t, s.NotifyBuyerMeasureEnd(ctx, notified.ID, soon))
	f.exec(t, "DELETE FROM "+jobs.Schema+".river_job WHERE kind = 'moderation.notify_buyer_measure_end'")

	n := mustV[int](t)(s.SweepBuyerMeasureEndNotices(ctx))
	if n != 1 {
		t.Fatalf("補排了 %d 筆", n)
	}
	if got := f.count(t, "SELECT count(*) FROM "+jobs.Schema+".river_job WHERE kind = 'moderation.notify_buyer_measure_end' AND args->>'measure_id' = $1", due.ID.String()); got != 1 {
		t.Fatalf("到期未通知的那筆要有工作：%d", got)
	}
}

func TestAccountDeletionEndsBuyerMeasuresAndClosesTheirAppeals(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	w, caseID, hidden := f.hiddenComment(t)
	seen := f.watchEnforcements()
	restriction := f.buyerMeasure(t, w.author, BuyerRestriction, BuyerMeasurePeriod{UntilLifted: true})
	suspension := f.buyerMeasure(t, w.author, AccountSuspension, BuyerMeasurePeriod{UntilLifted: true})
	warning := f.buyerMeasure(t, w.author, BuyerWarning, BuyerMeasurePeriod{})
	f.enforcementAppeal(t, w.author, w.authorAccount, restriction.ID)
	f.enforcementAppeal(t, w.author, w.authorAccount, warning.ID)
	f.enforcementAppeal(t, w.author, w.authorAccount, hidden)
	f.advance(time.Minute)
	f.exec(t, "UPDATE identity.accounts SET deleted_at = $2 WHERE id = $1", w.authorAccount, f.clock())

	must(t, f.module.Sanctions().CloseDeletedAccount(ctx, w.authorAccount))
	must(t, f.module.Sanctions().CloseDeletedAccount(ctx, w.authorAccount))

	if n := f.count(t, "SELECT count(*) FROM moderation.measures WHERE id = ANY($1) AND ends_at = $2", []uuid.UUID{restriction.ID, suspension.ID}, f.clock()); n != 2 {
		t.Fatalf("限制與停權要結束：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measure_revisions WHERE measure_id = ANY($1) AND system_cause = 'ACCOUNT_DELETED'", []uuid.UUID{restriction.ID, suspension.ID}); n != 2 {
		t.Fatalf("結束的版本要記系統原因：%d", n)
	}
	for _, id := range []uuid.UUID{restriction.ID, suspension.ID} {
		view := mustV[Measure](t)(f.module.Measure(ctx, id))
		last := view.Revisions[len(view.Revisions)-1]
		if last.Author.AdminID != nil || last.Author.SystemCause == nil || *last.Author.SystemCause != MeasureSystemCauseAccountDeleted {
			t.Fatalf("後台版本歷史的作者要是帳號已刪除：%+v", last.Author)
		}
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measure_requests WHERE state = 'CLOSED' AND close_cause = 'ENDED'"); n != 3 {
		t.Fatalf("三筆申覆要關閉：%d", n)
	}
	if len(seen.ended) != 2 {
		t.Fatalf("結束事件 %+v", seen.ended)
	}
	for _, e := range seen.ended {
		if e.Cause != BuyerMeasureAccountClosed {
			t.Fatalf("原因要是刪帳號，通知才不寄：%+v", e)
		}
	}
	if n := f.indefiniteCaseHolds(t, caseID); n != 0 {
		t.Fatalf("申覆關閉後快照要回到有期限：%d", n)
	}
}

func TestAnAppealIsAllowedOncePerEnforcementWithin184Days(t *testing.T) {
	t.Parallel()
	f := setup(t)
	buyerID, accountID := f.newBuyer(t)
	otherBuyer, otherAccount := f.newBuyer(t)
	issued := f.clock()
	early := f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{UntilLifted: true})
	late := f.buyerMeasure(t, buyerID, AccountSuspension, BuyerMeasurePeriod{UntilLifted: true})

	_, err := f.module.Enforcement(context.Background(), otherBuyer, early.ID)
	wantFailure(t, "讀別人的處分", err, apperr.KindNotFound)
	_, err = f.submitEnforcementAppeal(otherBuyer, otherAccount, early.ID, "不是我的", uuid.New())
	wantFailure(t, "申覆別人的處分", err, apperr.KindNotFound)

	f.advance(appealPeriod - time.Second)
	requestID := uuid.New()
	got := mustV[Enforcement](t)(f.submitEnforcementAppeal(buyerID, accountID, early.ID, "受限與停權中也能申覆", requestID))
	if got.Appeal == nil || got.Appeal.State != RequestPending || got.CanAppeal || !got.AppealDeadline.Equal(issued.Add(appealPeriod)) {
		t.Fatalf("申覆後 %+v", got)
	}
	_, err = f.submitEnforcementAppeal(buyerID, accountID, early.ID, "再一次", uuid.New())
	wantFailure(t, "第二次申覆", err, apperr.KindFailedPrecondition)

	f.advance(time.Second)
	_, err = f.submitEnforcementAppeal(buyerID, accountID, late.ID, "太晚", uuid.New())
	wantFailure(t, "滿 184 天", err, apperr.KindFailedPrecondition)
	if e := f.enforcement(t, buyerID, late.ID); e.CanAppeal {
		t.Fatalf("期限過了不能申覆：%+v", e)
	}

	replayed := mustV[Enforcement](t)(f.submitEnforcementAppeal(buyerID, accountID, early.ID, "受限與停權中也能申覆", requestID))
	if replayed.Appeal == nil || replayed.Appeal.Reason != "受限與停權中也能申覆" {
		t.Fatalf("重送回第一次的結果：%+v", replayed)
	}
	_, err = f.submitEnforcementAppeal(buyerID, accountID, early.ID, "換了理由", requestID)
	wantFailure(t, "同一 request_id 換內容", err, apperr.KindInvalidInput)
	_, err = f.submitEnforcementAppeal(buyerID, accountID, late.ID, "受限與停權中也能申覆", requestID)
	wantFailure(t, "同一 request_id 換對象", err, apperr.KindInvalidInput)
	if n := f.count(t, "SELECT count(*) FROM moderation.measure_requests WHERE buyer_id = $1", buyerID); n != 1 {
		t.Fatalf("申覆 %d 筆", n)
	}
}

func TestMyEnforcementsListsMeasuresAndHidesNewestFirst(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	w, _, hidden := f.hiddenComment(t)
	f.advance(time.Hour)
	warning := f.buyerMeasure(t, w.author, BuyerWarning, BuyerMeasurePeriod{})

	first := mustV[EnforcementPage](t)(f.module.Enforcements(ctx, w.author, nil, 1))
	if len(first.Items) != 1 || first.Items[0].ID != warning.ID || first.Items[0].Kind != EnforcementWarning || first.Next == nil {
		t.Fatalf("第一頁 %+v", first)
	}
	second := mustV[EnforcementPage](t)(f.module.Enforcements(ctx, w.author, first.Next, 1))
	if len(second.Items) != 1 || second.Items[0].ID != hidden || second.Items[0].Kind != EnforcementHiddenContent || second.Items[0].Hidden == nil || second.Items[0].Hidden.OwnerKind != HideOwnerSocial || second.Next != nil {
		t.Fatalf("第二頁 %+v", second)
	}
	other, _ := f.newBuyer(t)
	if page := mustV[EnforcementPage](t)(f.module.Enforcements(ctx, other, nil, 10)); len(page.Items) != 0 {
		t.Fatalf("別人的清單 %+v", page)
	}
}

func TestAnAcceptedAppealRevokesEachKindAndARejectedOneChangesNothing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	seen := f.watchEnforcements()
	for _, kind := range []BuyerMeasureKind{BuyerWarning, BuyerRestriction, AccountSuspension} {
		period := BuyerMeasurePeriod{UntilLifted: kind != BuyerWarning}
		buyerID, accountID := f.newBuyer(t)
		kept := f.buyerMeasure(t, buyerID, kind, period)
		f.enforcementAppeal(t, buyerID, accountID, kept.ID)
		f.ruleOnAppeal(t, kept.ID, RequestRejected)
		if e := f.enforcement(t, buyerID, kept.ID); e.State != EnforcementActive || e.Appeal.State != RequestRejected || e.Appeal.DecisionReason != "裁定理由" {
			t.Fatalf("%s 駁回後 %+v", kind, e)
		}
		lifted := f.buyerMeasure(t, buyerID, kind, period)
		f.enforcementAppeal(t, buyerID, accountID, lifted.ID)
		f.ruleOnAppeal(t, lifted.ID, RequestAccepted)
		if e := f.enforcement(t, buyerID, lifted.ID); e.State != EnforcementRevoked || e.Appeal.State != RequestAccepted || e.CanAppeal {
			t.Fatalf("%s 成立後 %+v", kind, e)
		}
		if n := f.count(t, "SELECT count(*) FROM moderation.violations WHERE origin_measure_id = $1 AND status = 'ENFORCED'", lifted.ID); n != 0 {
			t.Fatalf("%s 成立後認定要撤銷：%d", kind, n)
		}
		switch kind {
		case BuyerWarning:
		case BuyerRestriction:
			if !f.restricted(t, buyerID) {
				t.Fatal("駁回的那筆限制仍生效")
			}
		case AccountSuspension:
			if !f.suspended(t, accountID) {
				t.Fatal("駁回的那筆停權仍生效")
			}
		}
	}
	if len(seen.ended) != 3 {
		t.Fatalf("三種處分成立各一個結束事件：%+v", seen.ended)
	}
	for _, e := range seen.ended {
		if e.Reason != RevokeAppealAccepted {
			t.Fatalf("結束事件要帶申覆成立，通知才只寄申覆結果：%+v", e)
		}
	}
	if len(seen.decided) != 6 {
		t.Fatalf("裁定事件 %d 筆", len(seen.decided))
	}
}

func TestAnAcceptedAppealAloneLiftsTheRestriction(t *testing.T) {
	t.Parallel()
	f := setup(t)
	seen := f.watchEnforcements()
	buyerID, accountID := f.newBuyer(t)
	m := f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{UntilLifted: true})
	f.enforcementAppeal(t, buyerID, accountID, m.ID)
	f.ruleOnAppeal(t, m.ID, RequestAccepted)
	if f.restricted(t, buyerID) {
		t.Fatal("申覆成立後限制要解除")
	}
	if len(seen.decided) != 1 || seen.decided[0].Outcome != RequestAccepted || seen.decided[0].OtherActive || seen.decided[0].AccountID != accountID {
		t.Fatalf("裁定事件 %+v", seen.decided)
	}
}

func TestAHideAppealRestoresTheContentOnlyWhenAccepted(t *testing.T) {
	t.Parallel()
	for name, outcome := range map[string]RequestState{"成立": RequestAccepted, "駁回": RequestRejected} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			seen := f.watchEnforcements()
			var causes []policy.RestoreCause
			events.Subscribe(f.bus, func(_ context.Context, e social.ContentRestored) error {
				causes = append(causes, e.Cause)
				return nil
			})
			w, caseID, hidden := f.hiddenComment(t)
			f.enforcementAppeal(t, w.author, w.authorAccount, hidden)
			f.ruleOnAppeal(t, hidden, outcome)
			restored := f.count(t, "SELECT count(*) FROM social.hides WHERE comment_id = $1 AND restored_at IS NOT NULL", w.comment.ID) == 1
			revoked := f.count(t, "SELECT count(*) FROM moderation.violations WHERE id = $1 AND status = 'REVOKED'", hidden) == 1
			if restored != (outcome == RequestAccepted) || revoked != (outcome == RequestAccepted) {
				t.Fatalf("restored=%v revoked=%v", restored, revoked)
			}
			if outcome == RequestAccepted && (len(causes) != 1 || causes[0] != policy.RestoreAppealAccepted) {
				t.Fatalf("還原事件要帶申覆成立，通知才只寄申覆結果：%v", causes)
			}
			if len(seen.decided) != 1 || seen.decided[0].Kind != EnforcementHiddenContent || seen.decided[0].Outcome != outcome {
				t.Fatalf("裁定事件 %+v", seen.decided)
			}
			if n := f.indefiniteCaseHolds(t, caseID); n != 0 {
				t.Fatalf("裁定後快照要有期限：%d", n)
			}
		})
	}
}

func TestHideEventsNameTheFindingAsTheEnforcement(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var hides []social.ContentHidden
	var restores []social.ContentRestored
	events.Subscribe(f.bus, func(_ context.Context, e social.ContentHidden) error {
		hides = append(hides, e)
		return nil
	})
	events.Subscribe(f.bus, func(_ context.Context, e social.ContentRestored) error {
		restores = append(restores, e)
		return nil
	})
	decidedAt := f.clock()
	_, _, finding := f.hiddenComment(t)
	if len(hides) != 1 || hides[0].EnforcementID != finding || !hides[0].AppealDeadline.Equal(decidedAt.Add(appealPeriod)) {
		t.Fatalf("隱藏事件 %+v，認定 %s", hides, finding)
	}
	mustV[CaseDetail](t)(f.module.RevokeHide(context.Background(), RevokeHideInput{
		ViolationID: finding, Actor: adminaudit.Actor{AdminID: 9, Action: "/test/RevokeHide"}, Reason: "誤判",
	}))
	if len(restores) != 1 || restores[0].EnforcementID != finding {
		t.Fatalf("還原事件 %+v，認定 %s", restores, finding)
	}
}

func TestRevokingAHideClosesItsPendingAppeal(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var causes []policy.RestoreCause
	events.Subscribe(f.bus, func(_ context.Context, e social.ContentRestored) error {
		causes = append(causes, e.Cause)
		return nil
	})
	w, caseID, hidden := f.hiddenComment(t)
	f.enforcementAppeal(t, w.author, w.authorAccount, hidden)
	detail := mustV[CaseDetail](t)(f.module.Case(context.Background(), caseID))
	if len(detail.Findings) != 1 || detail.Findings[0].Appeal == nil || detail.Findings[0].Appeal.State != RequestPending || detail.Findings[0].Appeal.DecideDeadline == nil {
		t.Fatalf("案件頁要帶待裁定的隱藏申覆：%+v", detail.Findings)
	}
	mustV[CaseDetail](t)(f.module.RevokeHide(context.Background(), RevokeHideInput{
		ViolationID: hidden, Actor: adminaudit.Actor{AdminID: 9, Action: "/test/RevokeHide"}, Reason: "誤判",
	}))
	if n := f.count(t, "SELECT count(*) FROM moderation.measure_requests WHERE hide_violation_id = $1 AND state = 'CLOSED' AND close_cause = 'REVOKED'", hidden); n != 1 {
		t.Fatalf("撤銷要關閉待決申覆：%d", n)
	}
	if n := f.indefiniteCaseHolds(t, caseID); n != 0 {
		t.Fatalf("快照要回到有期限：%d", n)
	}
	if len(causes) != 1 || causes[0] != "" {
		t.Fatalf("直接撤銷隱藏的還原事件不能標成申覆成立，通知才會寄：%v", causes)
	}
}

func TestALateAppealKeepsTheSnapshotsUntilItIsDecided(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w, caseID, hidden := f.hiddenComment(t)
	closed := f.clock()
	if f.caseHoldsUntil(t, caseID, closed.Add(appealPeriod)) == 0 {
		t.Fatal("結案後快照留到申覆期滿")
	}
	f.advance(appealPeriod - time.Minute)
	f.enforcementAppeal(t, w.author, w.authorAccount, hidden)
	if f.indefiniteCaseHolds(t, caseID) == 0 {
		t.Fatal("待決申覆的快照不能到期")
	}
	f.advance(30 * 24 * time.Hour)
	f.ruleOnAppeal(t, hidden, RequestRejected)
	if f.indefiniteCaseHolds(t, caseID) != 0 || f.caseHoldsUntil(t, caseID, f.clock().Add(appealPeriod)) == 0 {
		t.Fatal("裁定後從裁定時間起算期限")
	}
}

func TestBuyerMeasureActionsMatchWhatTheServerAccepts(t *testing.T) {
	t.Parallel()
	for name, rule := range map[string]bool{"申覆待決": false, "申覆駁回後": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := setup(t)
			buyerID, accountID := f.newBuyer(t)
			created := f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{UntilLifted: true})
			f.enforcementAppeal(t, buyerID, accountID, created.ID)
			if rule {
				f.ruleOnAppeal(t, created.ID, RequestRejected)
			}
			m := mustV[Measure](t)(f.module.Measure(ctx, created.ID))
			if !m.CanExtend() || !m.CanShorten() || !m.CanRevoke() || m.CanEnd() || m.CanUpdateStatement() || m.CanDecideAppeal() == rule {
				t.Fatalf("可做的動作：extend=%v shorten=%v revoke=%v end=%v statement=%v decide=%v", m.CanExtend(), m.CanShorten(), m.CanRevoke(), m.CanEnd(), m.CanUpdateStatement(), m.CanDecideAppeal())
			}
			if reasons := m.ActionUnavailableReasons(MeasureActionUpdateStatement); len(reasons) != 1 {
				t.Fatalf("理由不可改只有一個原因：%v", reasons)
			}
			end := f.clock().Add(48 * time.Hour)
			updated := mustV[Measure](t)(f.module.UpdateMeasure(ctx, UpdateMeasureInput{
				MeasureID: m.ID, AdminID: 9, Action: "/test/Update", ExpectedVersion: m.Version, ChangeEndsAt: true, EndsAt: &end,
			}))
			revoked := mustV[Measure](t)(f.module.RevokeMeasure(ctx, RevokeMeasureInput{
				MeasureID: m.ID, AdminID: 9, Action: "/test/Revoke", ExpectedVersion: updated.Version, Reason: RevokeAdminCorrection,
			}))
			if revoked.CanRevoke() || revoked.CanExtend() {
				t.Fatalf("撤銷後不能再改：revoke=%v extend=%v", revoked.CanRevoke(), revoked.CanExtend())
			}
			if _, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{
				MeasureID: m.ID, AdminID: 9, Action: "/test/Revoke", ExpectedVersion: revoked.Version, Reason: RevokeAdminCorrection,
			}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
				t.Fatalf("伺服器要拒絕：%v", err)
			}
		})
	}
}
