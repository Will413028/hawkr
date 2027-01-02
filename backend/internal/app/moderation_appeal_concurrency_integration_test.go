//go:build integration

package app

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/lockorder"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type appealRace struct {
	d         *db.DB
	checker   *lockorder.Checker
	module    *moderation.Module
	sanctions *moderation.Sanctions
	m         *assembly.Modules
	now       time.Time
}

func newAppealRace(t *testing.T) *appealRace {
	t.Helper()
	d, checker := pg.NewDBWithChecker(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	f := &appealRace{d: d, checker: checker, now: time.Now().UTC().Truncate(time.Microsecond)}
	f.m = assembly.New(clockedResources(t, d, bus, func() time.Time { return f.now }))
	serve := newTestServe(t, f.m, fakeModel())
	subscribeAppEvents(f.m, serve.Moderation.Retention(), serve.Moderation.Sanctions())
	f.module, f.sanctions = serve.Moderation, serve.Moderation.Sanctions()
	return f
}

func (f *appealRace) buyer(t *testing.T, subject string) (buyerID ids.BuyerID, accountID ids.AccountID) {
	t.Helper()
	ctx := context.Background()
	accountID = lifecycleAccount(t, ctx, f.m.Identity, subject)
	profile, err := f.m.Buyer.Profile(ctx, accountID)
	if err != nil {
		t.Fatal(err)
	}
	return profile.BuyerID, accountID
}

func (f *appealRace) restriction(t *testing.T, buyerID ids.BuyerID, endsAt *time.Time) moderation.BuyerMeasure {
	t.Helper()
	res, err := f.module.CreateBuyerMeasure(context.Background(), moderation.CreateBuyerMeasureInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Create"}, BuyerID: buyerID, Kind: moderation.BuyerRestriction, Category: policy.Harassment,
		Severity: string(moderation.SeverityValues()[0]), Statement: "違反社群規範", Period: moderation.BuyerMeasurePeriod{EndsAt: endsAt, UntilLifted: endsAt == nil},
	})
	if err != nil {
		t.Fatal(err)
	}
	return res.Measure
}

func (f *appealRace) appeal(accountID ids.AccountID, buyerID ids.BuyerID, id ids.MeasureID, requestID uuid.UUID) error {
	_, err := f.module.SubmitEnforcementAppeal(context.Background(), moderation.SubmitEnforcementAppeal{
		AccountID: accountID, BuyerID: buyerID, EnforcementID: id, Reason: "我不同意", RequestID: requestID,
	})
	return err
}

func (f *appealRace) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.d.Pool().QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *appealRace) assertClean(t *testing.T, failures ...error) {
	t.Helper()
	for _, err := range failures {
		if err != nil && apperr.KindOf(err) == apperr.KindInternal {
			t.Fatalf("不能有死結或內部錯誤：%v", failures)
		}
	}
	if errs := f.checker.Errors(); len(errs) != 0 {
		t.Fatalf("lockorder checker 無法分析 SQL：%v", errs)
	}
	if violations := f.checker.Violations(); len(violations) != 0 {
		t.Fatalf("鎖順序倒退：%v", violations)
	}
}

func TestConcurrentResendsOfOneAppealRecordItOnce(t *testing.T) {
	t.Parallel()
	f := newAppealRace(t)
	buyerID, accountID := f.buyer(t, "appeal-resend")
	m := f.restriction(t, buyerID, nil)
	requestID := uuid.New()
	var first, second error
	runTogether(
		func() { first = f.appeal(accountID, buyerID, m.ID, requestID) },
		func() { second = f.appeal(accountID, buyerID, m.ID, requestID) },
	)
	if first != nil || second != nil {
		t.Fatalf("兩次重送都要成功：%v / %v", first, second)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measure_requests WHERE measure_id = $1", m.ID); n != 1 {
		t.Fatalf("申覆 %d 筆", n)
	}
	f.assertClean(t)
}

func TestAnAppealAndARevocationRunTogether(t *testing.T) {
	t.Parallel()
	f := newAppealRace(t)
	buyerID, accountID := f.buyer(t, "appeal-revoke")
	m := f.restriction(t, buyerID, nil)
	var appealErr, revokeErr error
	runTogether(
		func() { appealErr = f.appeal(accountID, buyerID, m.ID, uuid.New()) },
		func() {
			_, revokeErr = f.module.RevokeBuyerMeasure(context.Background(), moderation.RevokeBuyerMeasureInput{
				Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Revoke"}, MeasureID: m.ID, ExpectedVersion: m.Version, Reason: moderation.RevokeAdminCorrection,
			})
		},
	)
	if n := f.count(t, "SELECT count(*) FROM moderation.measure_requests WHERE measure_id = $1 AND state = 'PENDING' AND EXISTS (SELECT 1 FROM moderation.measures WHERE id = $1 AND status <> 'ENFORCED')", m.ID); n != 0 {
		t.Fatalf("撤銷的措施不能留待決申覆（appeal=%v revoke=%v）", appealErr, revokeErr)
	}
	f.assertClean(t, appealErr, revokeErr)
}

func TestAnAppealAndAccountDeletionRunTogether(t *testing.T) {
	t.Parallel()
	f := newAppealRace(t)
	buyerID, accountID := f.buyer(t, "appeal-delete")
	m := f.restriction(t, buyerID, nil)
	f.now = f.now.Add(time.Minute)
	var appealErr, closeErr error
	runTogether(
		func() { appealErr = f.appeal(accountID, buyerID, m.ID, uuid.New()) },
		func() {
			if _, closeErr = f.d.Pool().Exec(context.Background(), "UPDATE identity.accounts SET deleted_at = $2 WHERE id = $1", accountID, f.now); closeErr != nil {
				return
			}
			closeErr = f.sanctions.CloseDeletedAccount(context.Background(), accountID)
		},
	)
	if closeErr != nil {
		t.Fatalf("收尾要完成：%v", closeErr)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measure_requests WHERE measure_id = $1 AND state = 'PENDING'", m.ID); n != 0 {
		t.Fatalf("刪帳號後不能留待決申覆（appeal=%v）", appealErr)
	}
	f.assertClean(t, appealErr, closeErr)
}

func TestARulingAndTheEndNoticeRunTogether(t *testing.T) {
	t.Parallel()
	for name, outcome := range map[string]moderation.RequestState{"成立": moderation.RequestAccepted, "駁回": moderation.RequestRejected} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := newAppealRace(t)
			buyerID, accountID := f.buyer(t, "appeal-expiry")
			end := f.now.Add(time.Hour)
			m := f.restriction(t, buyerID, &end)
			if err := f.appeal(accountID, buyerID, m.ID, uuid.New()); err != nil {
				t.Fatal(err)
			}
			var requestID ids.MeasureRequestID
			var version int64
			if err := f.d.Pool().QueryRow(ctx, "SELECT r.id, m.version FROM moderation.measure_requests r JOIN moderation.measures m ON m.id = r.measure_id WHERE m.id = $1", m.ID).Scan(&requestID, &version); err != nil {
				t.Fatal(err)
			}
			f.now = end.Add(time.Minute)
			var decideErr, notifyErr error
			runTogether(
				func() {
					_, decideErr = f.module.DecideAppeal(ctx, moderation.DecideAppealInput{
						Action: "/test/DecideAppeal", RequestID: requestID, AdminID: idfixture.Admin(9), ExpectedVersion: version, Outcome: outcome, Reason: "裁定",
					})
				},
				func() { notifyErr = f.sanctions.NotifyMeasureEnd(ctx, m.ID, end) },
			)
			if decideErr != nil || notifyErr != nil {
				t.Fatalf("裁定與到期通知都要完成：%v / %v", decideErr, notifyErr)
			}
			f.assertClean(t, decideErr, notifyErr)
		})
	}
}

type takedownRuling struct {
	f         *moderationDecideFixture
	accountID ids.AccountID
	measureID ids.MeasureID
	requestID ids.MeasureRequestID
	version   int64
}

func newTakedownRuling(t *testing.T) takedownRuling {
	t.Helper()
	ctx := context.Background()
	f := newModerationDecideFixture(t)
	post := f.post(t, f.exposableStore(t), "貼文")
	author, accountID := f.newBuyer(t)
	comment, err := f.social.CreateComment(ctx, social.Caller{BuyerID: author}, social.CommentInput{PostID: post.ID, Body: "留言"})
	if err != nil {
		t.Fatal(err)
	}
	reporter, _ := f.newBuyer(t)
	c := f.submit(t, reporter, moderation.Target{Kind: moderation.TargetComment, ContentID: comment.ID}, policy.Harassment).Case
	moderationDecideMustV[moderation.CaseDetail](t)(f.module.DecideCase(ctx, chosenDecision(f.module, moderation.DecideInput{
		CaseID: c.ID, Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: moderation.DecisionViolation, Category: policy.Harassment,
		Action: moderation.ActionBuyerTakedown, Severity: string(moderation.SeverityValues()[0]), Text: "騷擾",
	})))
	out := takedownRuling{f: f, accountID: accountID}
	if err := f.db.Pool().QueryRow(ctx, "SELECT measure_id FROM moderation.case_measures WHERE case_id = $1", c.ID).Scan(&out.measureID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.module.SubmitEnforcementAppeal(ctx, moderation.SubmitEnforcementAppeal{
		AccountID: accountID, BuyerID: author, EnforcementID: out.measureID, Reason: "我不同意", RequestID: uuid.New(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Pool().QueryRow(ctx, "SELECT r.id, m.version FROM moderation.measure_requests r JOIN moderation.measures m ON m.id = r.measure_id WHERE m.id = $1", out.measureID).Scan(&out.requestID, &out.version); err != nil {
		t.Fatal(err)
	}
	return out
}

func (h takedownRuling) accept() error {
	_, err := h.f.module.DecideAppeal(context.Background(), moderation.DecideAppealInput{
		Action: "/test/DecideAppeal", RequestID: h.requestID, AdminID: idfixture.Admin(9), ExpectedVersion: h.version, Outcome: moderation.RequestAccepted, Reason: "裁定",
	})
	return err
}

func (h takedownRuling) assertSettled(t *testing.T, failures ...error) {
	t.Helper()
	for _, err := range failures {
		if err != nil && apperr.KindOf(err) == apperr.KindInternal {
			t.Fatalf("不能有死結或內部錯誤：%v", failures)
		}
	}
	if n := h.f.count(t, "SELECT count(*) FROM moderation.measure_requests WHERE id = $1 AND state = 'PENDING'", h.requestID); n != 0 {
		t.Fatalf("不能留待決申覆：%v", failures)
	}
	h.f.assertNoLockProblems(t)
}

func TestATakedownRulingAndAccountDeletionRunTogether(t *testing.T) {
	t.Parallel()
	h := newTakedownRuling(t)
	var decideErr, closeErr error
	runTogether(
		func() { decideErr = h.accept() },
		func() {
			ctx := context.Background()
			if _, closeErr = h.f.db.Pool().Exec(ctx, "UPDATE identity.accounts SET deleted_at = now() WHERE id = $1", h.accountID); closeErr != nil {
				return
			}
			closeErr = h.f.module.Sanctions().CloseDeletedAccount(ctx, h.accountID)
		},
	)
	if closeErr != nil {
		t.Fatalf("收尾要完成：%v", closeErr)
	}
	accepted := h.f.count(t, "SELECT count(*) FROM moderation.measure_requests WHERE id = $1 AND state = 'ACCEPTED'", h.requestID)
	if (decideErr == nil) != (accepted == 1) {
		t.Fatalf("裁定回成功就要記成成立，失敗就不能記：%v，成立 %d 筆", decideErr, accepted)
	}
	h.assertSettled(t, decideErr, closeErr)
}

func TestATakedownRulingAndARevocationOfTheTakedownRunTogether(t *testing.T) {
	t.Parallel()
	h := newTakedownRuling(t)
	var decideErr, revokeErr error
	runTogether(
		func() { decideErr = h.accept() },
		func() {
			_, revokeErr = h.f.module.RevokeBuyerMeasure(context.Background(), moderation.RevokeBuyerMeasureInput{
				Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/RevokeBuyerMeasure"}, MeasureID: h.measureID, ExpectedVersion: h.version, Reason: moderation.RevokeAdminCorrection,
			})
		},
	)
	if (decideErr == nil) == (revokeErr == nil) {
		t.Fatalf("要剛好一個完成：%v / %v", decideErr, revokeErr)
	}
	if n := h.f.count(t, "SELECT count(*) FROM moderation.violations WHERE origin_measure_id = $1 AND status = 'REVOKED'", h.measureID); n != 1 {
		t.Fatalf("認定要撤銷：%v / %v", decideErr, revokeErr)
	}
	h.assertSettled(t, decideErr, revokeErr)
}
