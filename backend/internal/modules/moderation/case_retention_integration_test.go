//go:build integration

package moderation

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/retain"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const clearedDescription = "SELECT count(*) FROM moderation.report_submissions WHERE report_id = $1 AND description IS NULL AND cleared_at IS NOT NULL"

func (f *fixture) purgeReports(t *testing.T) {
	t.Helper()
	must(t, f.module.Retention().PurgeExpiredReports(context.Background()))
}

func (f *fixture) warnedStoreCase(t *testing.T, s shop, c Case) {
	t.Helper()
	mustV[CreateMeasureResult](t)(f.module.CreateMeasure(context.Background(), CreateMeasureInput{Action: "test", CaseID: &c.ID,
		AdminID: idfixture.Admin(7), StoreID: s.storeID, Kind: MeasureWarning, Statement: "警告", Note: "內部紀錄",
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityLow}},
	}))
}

func (f *fixture) upholdCase(t *testing.T, c Case) {
	t.Helper()
	version := int64(f.count(t, "SELECT version FROM moderation.cases WHERE id = $1", c.ID))
	mustV[CaseDetail](t)(f.module.DecideCase(context.Background(), f.chosen(DecideInput{
		CaseID: c.ID, Version: version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation,
	})))
}

func (f *fixture) hiddenReportedComment(t *testing.T) (w world, submitted SubmitResult, measureID ids.MeasureID) {
	t.Helper()
	w = f.world(t)
	reporter, _ := f.newBuyer(t)
	submitted = f.send(t, SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam, Description: "下架前的說明"})
	mustV[CaseDetail](t)(f.decideHide(t, submitted.Case.ID, submitted.Case.Version))
	return w, submitted, f.takedownOf(t, w.comment.ID)
}

func TestCaseDataClearsAtTheLaterOfClosingAndTheAppealDeadline(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.shop(t)
	reporter, _ := f.newBuyer(t)
	r := f.send(t, storeReport(reporter, storeTarget(s.storeID), policy.Fraud))
	issued := f.clock()
	f.warnedStoreCase(t, s, r.Case)
	f.advance(30 * 24 * time.Hour)
	f.upholdCase(t, r.Case)
	f.advance(issued.Add(2*appealPeriod).Sub(f.clock()) - time.Second)
	f.purgeReports(t)
	if n := f.count(t, clearedDescription, r.Report.ID); n != 0 {
		t.Fatalf("起算點是處分的申覆期限，期滿前一秒不清：%d", n)
	}
	f.advance(time.Second)
	f.purgeReports(t)
	if n := f.count(t, clearedDescription, r.Report.ID); n != 1 {
		t.Fatalf("期滿要清：%d", n)
	}
}

func TestAnyPartysLegalHoldKeepsTheCaseData(t *testing.T) {
	t.Parallel()
	type held struct {
		report  ids.ReportID
		account ids.AccountID
	}
	for name, open := range map[string]func(t *testing.T, f *fixture) held{
		"檢舉人是買家": func(t *testing.T, f *fixture) held {
			w := f.world(t)
			reporter, account := f.newBuyer(t)
			r := f.send(t, SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam, Description: "說明"})
			f.dismiss(t, r.Case)
			return held{r.Report.ID, account}
		},
		"被檢舉的買家": func(t *testing.T, f *fixture) held {
			w := f.world(t)
			reporter, _ := f.newBuyer(t)
			r := f.send(t, SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam, Description: "說明"})
			f.dismiss(t, r.Case)
			return held{r.Report.ID, w.authorAccount}
		},
		"被檢舉的店家": func(t *testing.T, f *fixture) held {
			s := f.shop(t)
			reporter, _ := f.newBuyer(t)
			r := f.send(t, storeReport(reporter, storeTarget(s.storeID), policy.Fraud))
			f.dismiss(t, r.Case)
			return held{r.Report.ID, s.account}
		},
		"檢舉人是店家": func(t *testing.T, f *fixture) held {
			storeID, account := f.exposableStoreOnIdentityAccount(t)
			b, _ := f.newBuyer(t)
			_, list := f.seedChat(t, b, storeID, 4, 0)
			r := f.send(t, SubmitInput{RequestID: new(uuid.New()), ReporterStoreID: storeID, Target: Target{Kind: TargetChatMessage, ContentID: list[1]}, Category: policy.Harassment, Description: "說明"})
			f.dismiss(t, r.Case)
			return held{r.Report.ID, account}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := setup(t)
			h := open(t, f)
			f.advance(appealPeriod)
			registry := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
			holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.New()}
			must(t, f.db.InTx(ctx, func(ctx context.Context) error {
				return registry.PlaceSubject(ctx, preservation.Account(h.account), holder, preservation.Indefinite())
			}))
			f.purgeReports(t)
			if n := f.count(t, clearedDescription, h.report); n != 0 {
				t.Fatalf("有法律保存不清：%d", n)
			}
			must(t, f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, preservation.OwnerIdentity, holder) }))
			f.purgeReports(t)
			if n := f.count(t, clearedDescription, h.report); n != 1 {
				t.Fatalf("解除後要清：%d", n)
			}
		})
	}
}

func TestAnAppealFiledJustBeforeTheDeadlineKeepsTheCaseDataUntilItIsDecided(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w, r, hidden := f.hiddenReportedComment(t)
	f.advance(appealPeriod - time.Second)
	f.enforcementAppeal(t, w.author, w.authorAccount, hidden)
	f.advance(2 * appealPeriod)
	f.purgeReports(t)
	if n := f.count(t, clearedDescription, r.Report.ID); n != 0 {
		t.Fatalf("待決申覆不清：%d", n)
	}
	f.ruleOnAppeal(t, hidden, RequestRejected)
	f.purgeReports(t)
	if n := f.count(t, clearedDescription, r.Report.ID); n != 1 {
		t.Fatalf("裁定後起算點已過期滿，要清：%d", n)
	}
}

func TestPurgeCandidatesAreASupersetOfWhatTheRuleClears(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.shop(t)
	reporter, _ := f.newBuyer(t)
	warned := f.send(t, storeReport(reporter, storeTarget(s.storeID), policy.Fraud))
	w, appealed, hidden := f.hiddenReportedComment(t)
	f.enforcementAppeal(t, w.author, w.authorAccount, hidden)
	other := f.comment(t, w.post.ID, w.author, "不成立的留言")
	dismissed := f.send(t, SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: commentTarget(other), Category: policy.Spam, Description: "說明"})
	f.dismiss(t, dismissed.Case)
	open := f.send(t, storeReport(reporter, productTarget(s.product), policy.Fraud))
	f.advance(appealPeriod)
	f.warnedStoreCase(t, s, warned.Case)
	f.upholdCase(t, warned.Case)
	f.advance(appealPeriod + time.Hour)
	latest := f.comment(t, w.post.ID, w.author, "剛結案的留言")
	recent := f.send(t, SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: commentTarget(latest), Category: policy.Spam, Description: "說明"})
	f.dismiss(t, recent.Case)

	rows, err := store.New(f.db.Conn(ctx)).ListPurgeCandidates(ctx, store.ListPurgeCandidatesParams{ClosedBy: f.clock().Add(-appealPeriod), MaxRows: 100})
	must(t, err)
	var candidates []ids.ReportID
	for _, row := range rows {
		candidates = append(candidates, row.ID)
	}
	reports := map[string]SubmitResult{"不成立": dismissed, "期限未滿": warned, "待決申覆": appealed, "進行中": open, "剛結案": recent}
	caseIDs := make([]ids.CaseID, 0, len(reports))
	for _, r := range reports {
		caseIDs = append(caseIDs, r.Case.ID)
	}
	clocks, err := retain.New(f.db, f.clock, preservation.New(preservation.Deps{DB: f.db, Now: f.clock})).CaseClocks(ctx, caseIDs)
	must(t, err)
	want := map[string]struct{ candidate, clearable bool }{
		"不成立": {true, true}, "期限未滿": {true, false}, "待決申覆": {true, false}, "進行中": {false, false}, "剛結案": {false, false},
	}
	for name, r := range reports {
		candidate, clearable := slices.Contains(candidates, r.Report.ID), retain.ClearableBy(clocks[r.Case.ID], f.clock())
		if candidate != want[name].candidate || clearable != want[name].clearable {
			t.Errorf("%s：候選=%v 可清=%v，預期 %+v", name, candidate, clearable, want[name])
		}
	}
	f.purgeReports(t)
	for name, r := range reports {
		if got := f.count(t, clearedDescription, r.Report.ID) == 1; got != want[name].clearable {
			t.Errorf("%s：清除結果=%v", name, got)
		}
	}
}

func TestPurgeConcurrentWithAppealsDoesNotDeadlock(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	type hide struct {
		w         world
		submitted SubmitResult
		violation ids.MeasureID
	}
	var pending, late []hide
	for range 3 {
		w, r, v := f.hiddenReportedComment(t)
		f.enforcementAppeal(t, w.author, w.authorAccount, v)
		pending = append(pending, hide{w, r, v})
		w, r, v = f.hiddenReportedComment(t)
		late = append(late, hide{w, r, v})
	}
	f.advance(2*appealPeriod + time.Hour)
	var requests []ids.MeasureRequestID
	for _, p := range pending {
		requests = append(requests, f.pendingAppealID(t, p.violation))
	}
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	wg.Go(func() { errs <- f.module.Retention().PurgeExpiredReports(ctx) })
	for _, id := range requests {
		version := int64(f.count(t, "SELECT m.version FROM moderation.measures m JOIN moderation.measure_requests r ON r.measure_id = m.id WHERE r.id = $1", id))
		wg.Go(func() {
			_, err := f.module.DecideAppeal(ctx, DecideAppealInput{Action: "/test/DecideAppeal", RequestID: id, AdminID: idfixture.Admin(9), ExpectedVersion: version, Outcome: RequestRejected, Reason: "裁定理由"})
			errs <- err
		})
	}
	for _, l := range late {
		wg.Go(func() {
			_, err := f.submitEnforcementAppeal(l.w.author, l.w.authorAccount, l.violation, "太晚", ids.New[ids.MeasureRequestID](uuid.New))
			if apperr.KindOf(err) != apperr.KindFailedPrecondition {
				errs <- err
				return
			}
			errs <- nil
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("並行清除與申覆：%v", err)
		}
	}
	f.purgeReports(t)
	for _, h := range slices.Concat(pending, late) {
		if n := f.count(t, clearedDescription, h.submitted.Report.ID); n != 1 {
			t.Errorf("裁定與清除交錯後仍要清掉：%d", n)
		}
	}
}

func TestPurgeConcurrentWithAttachmentReadsDoesNotDeadlock(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.shop(t)
	reporter, account := f.newBuyer(t)
	in := storeReport(reporter, storeTarget(s.storeID), policy.Fraud)
	in.EvidenceTokens, _ = f.attachments(t, account, 2)
	r := f.send(t, in)
	f.dismiss(t, r.Case)
	f.advance(appealPeriod)
	var wg sync.WaitGroup
	errs := make(chan error, 9)
	wg.Go(func() { errs <- f.module.Retention().PurgeExpiredReports(ctx) })
	for i := range 8 {
		wg.Go(func() {
			read, err := f.module.ReadEvidence(ctx, ReadEvidenceInput{AdminID: idfixture.Admin(9), Kind: EvidenceReport, RefID: r.Report.ID.UUID(), Position: i % 2})
			if err == nil {
				err = read.Body.Close()
			} else if apperr.KindOf(err) == apperr.KindNotFound {
				err = nil
			}
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("並行清除與讀附件：%v", err)
		}
	}
	if n := f.count(t, clearedDescription, r.Report.ID); n != 1 {
		t.Fatalf("清除要完成：%d", n)
	}
}

func TestStoreMeasuresTakeAnAppealFor184Days(t *testing.T) {
	t.Parallel()
	for name, issue := range map[string]func(t *testing.T, f *fixture, storeID ids.StoreID) Measure{
		"警告": func(t *testing.T, f *fixture, storeID ids.StoreID) Measure {
			return f.violate(t, storeID, SeverityLow, MeasureWarning, nil)
		},
		"停權": func(t *testing.T, f *fixture, storeID ids.StoreID) Measure {
			ends := f.now.Add(2 * appealPeriod)
			return f.violate(t, storeID, SeverityHigh, MeasureSuspension, &ends)
		},
		"下架": func(t *testing.T, f *fixture, storeID ids.StoreID) Measure {
			return f.takedown(t, storeID, []contentkind.ContentRef{{Kind: contentkind.Post, ID: uuid.NewV7()}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := setupSanctions(t)
			accountID, s := f.open(t)
			m := issue(t, f, s.StoreID)
			deadline := m.CreatedAt.Add(appealPeriod)
			if got := m.AppealDeadline(); !got.Equal(deadline) {
				t.Fatalf("期限=%v 預期 %v", got, deadline)
			}
			submit := func() error {
				_, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: f.measureOf(t, m.ID).SellerVersion(), Reason: "我不同意"})
				return err
			}
			f.now = deadline
			if got := f.measureOf(t, m.ID); got.CanAppeal() || !slices.Contains(got.AppealUnavailableReasons(), AppealReasonWindowEnded) {
				t.Fatalf("期限那一刻不可申覆：%v", got.AppealUnavailableReasons())
			}
			wantKind(t, submit(), apperr.KindFailedPrecondition)
			f.now = deadline.Add(-time.Second)
			if got := f.measureOf(t, m.ID); !got.CanAppeal() {
				t.Fatalf("期限前一秒可以申覆：%v", got.AppealUnavailableReasons())
			}
			must(t, submit())
		})
	}
}

func TestAuthorityOrderAndMeasureNoteWritesLeaveOneAuditRecordEach(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setupSanctions(t)
	accountID, s := f.open(t)
	audited := func(action, targetType, targetID string, before int64) {
		t.Helper()
		if got := f.auditRows(t) - before; got != 1 {
			t.Fatalf("%s：新增 %d 列稽核，預期 1", action, got)
		}
		if n := f.countRows(t, "SELECT count(*) FROM adminaudit.records WHERE action = $1 AND target_type = $2 AND target_id = $3", action, targetType, targetID); n != 1 {
			t.Fatalf("%s：動作或對象不符（%d 列）", action, n)
		}
	}

	m := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	before := f.auditRows(t)
	_, err := f.module.CreateMeasureNote(ctx, CreateMeasureNoteInput{Action: "/test/CreateMeasureNote", MeasureID: m.ID, AdminID: idfixture.Admin(7), Body: " "})
	f.assertNoAudit(t, "/test/CreateMeasureNote", before, err, apperr.KindInvalidInput)
	mustV[GovernanceNote](t)(f.module.CreateMeasureNote(ctx, CreateMeasureNoteInput{Action: "/test/CreateMeasureNote", MeasureID: m.ID, AdminID: idfixture.Admin(7), Body: "備註"}))
	audited("/test/CreateMeasureNote", "measure", m.ID.String(), before)

	in := f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountID})
	invalid := in
	invalid.Agency = " "
	before = f.auditRows(t)
	_, err = f.module.CreateAuthorityOrder(ctx, invalid)
	f.assertNoAudit(t, in.Action, before, err, apperr.KindInvalidInput)
	o := f.createOrder(t, in)
	audited(in.Action, "authority_order", o.ID.String(), before)

	extend := ExtendAuthorityOrderHoldInput{ID: o.ID, AdminID: idfixture.Admin(34), Action: "/test/ExtendAuthorityOrderHold", ExpectedVersion: o.Version, HoldUntil: o.HoldUntil, Reason: "進入訴訟"}
	before = f.auditRows(t)
	_, err = f.module.ExtendAuthorityOrderHold(ctx, extend)
	if err == nil || f.auditRows(t) != before {
		t.Fatalf("沒有延長要失敗且不留稽核：%v", err)
	}
	extend.HoldUntil = o.HoldUntil.Add(24 * time.Hour)
	o = mustV[AdminAuthorityOrder](t)(f.module.ExtendAuthorityOrderHold(ctx, extend))
	audited(extend.Action, "authority_order", o.ID.String(), before)

	before = f.auditRows(t)
	stale := o
	stale.Version += 100
	_, err = f.completeOrder(stale, nil, f.notifyAll(o))
	f.assertNoAudit(t, "/test/CompleteAuthorityOrder", before, err, apperr.KindVersionConflict)
	recheck := f.now.Add(30 * 24 * time.Hour)
	done, err := f.completeOrder(o, nil, []TargetNoticeInput{{Position: 0, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeWithheld, RecheckOn: &recheck, Note: "機關要求保密"}}})
	must(t, err)
	audited("/test/CompleteAuthorityOrder", "authority_order", done.ID.String(), before)

	notice := RecordAuthorityTargetNoticeInput{ID: done.ID, AdminID: idfixture.Admin(33), Action: "/test/RecordAuthorityTargetNotice", ExpectedVersion: done.Version + 100, Position: 0, Notice: f.notifyAll(done)[0].Notice}
	before = f.auditRows(t)
	_, err = f.module.RecordAuthorityTargetNotice(ctx, notice)
	f.assertNoAudit(t, notice.Action, before, err, apperr.KindVersionConflict)
	notice.ExpectedVersion = done.Version
	done = mustV[AdminAuthorityOrder](t)(f.module.RecordAuthorityTargetNotice(ctx, notice))
	audited(notice.Action, "authority_order", done.ID.String(), before)

	other := f.holdOrder(t, accountID)
	revoke := RevokeAuthorityOrderInput{ID: other.ID, AdminID: idfixture.Admin(35), Action: "/test/RevokeAuthorityOrder", ExpectedVersion: other.Version + 100, Reason: "登錄錯誤"}
	before = f.auditRows(t)
	_, err = f.module.RevokeAuthorityOrder(ctx, revoke)
	f.assertNoAudit(t, revoke.Action, before, err, apperr.KindVersionConflict)
	revoke.ExpectedVersion = other.Version
	mustV[RevokeAuthorityOrderResult](t)(f.module.RevokeAuthorityOrder(ctx, revoke))
	audited(revoke.Action, "authority_order", other.ID.String(), before)
	mustV[RevokeAuthorityOrderResult](t)(f.module.RevokeAuthorityOrder(ctx, revoke))
	audited(revoke.Action, "authority_order", other.ID.String(), before)

	f.exec(t, "CREATE FUNCTION moderation.fail_commit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'fail_commit'; END $$")
	f.exec(t, "CREATE CONSTRAINT TRIGGER fail_commit AFTER INSERT ON moderation.authority_orders DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION moderation.fail_commit()")
	before = f.auditRows(t)
	if _, err := f.module.CreateAuthorityOrder(ctx, f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountID})); err == nil || f.auditRows(t) != before {
		t.Fatalf("寫入在提交時失敗，稽核要一起回滾：%v，稽核列差 %d", err, f.auditRows(t)-before)
	}
}

type lineage struct {
	source, derived ids.MeasureID
	sourceStore     shop
	report          ids.ReportID
	derivedCase     ids.CaseID
}

func (f *fixture) derivedTerminationCase(t *testing.T) lineage {
	t.Helper()
	first, second := f.shop(t), f.shop(t)
	reporter, _ := f.newBuyer(t)
	own := f.send(t, storeReport(reporter, storeTarget(first.storeID), policy.Fraud))
	f.dismiss(t, own.Case)
	f.advance(time.Second)
	r := f.send(t, storeReport(reporter, storeTarget(second.storeID), policy.Fraud))
	f.dismiss(t, r.Case)
	terminate := func(storeID ids.StoreID) ids.MeasureID {
		return mustV[CreateMeasureResult](t)(f.module.CreateMeasure(context.Background(), CreateMeasureInput{Action: "test",
			AdminID: idfixture.Admin(7), StoreID: storeID, Kind: MeasureTermination, Statement: "終止合作", Note: "內部紀錄",
			Termination: &TerminationBasis{Ground: seller.GroundFraud},
		})).Measure.ID
	}
	l := lineage{source: terminate(first.storeID), derived: terminate(second.storeID), sourceStore: first, report: r.Report.ID, derivedCase: r.Case.ID}
	f.exec(t, "UPDATE moderation.measures SET derived_from_measure_id = $1, derivation = 'LINKED_ACCOUNT', termination_ground = 'LINKED_ACCOUNT', basis = 'CONTRACT' WHERE id = $2", l.source, l.derived)
	const link = "INSERT INTO moderation.case_measures (case_id, measure_id, relation, linked_by_admin_id, linked_at) VALUES ($1, $2, 'LINKED', '00000000-0000-7000-8000-000000000007', $3)"
	f.exec(t, link, own.Case.ID, l.source, f.clock())
	f.exec(t, link, l.derivedCase, l.derived, f.clock())
	return l
}

func (f *fixture) appealSource(t *testing.T, l lineage) {
	t.Helper()
	m := mustV[Measure](t)(f.module.Measure(context.Background(), l.source))
	mustV[Measure](t)(f.module.SubmitAppeal(context.Background(), SubmitAppealInput{AccountID: l.sourceStore.account, MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: "沒有詐欺"}))
}

func (f *fixture) ruleSource(t *testing.T, l lineage, outcome RequestState) {
	t.Helper()
	m := mustV[Measure](t)(f.module.Measure(context.Background(), l.source))
	mustV[Measure](t)(decideMeasureAppeal(context.Background(), f.module, l.source, DecideAppealInput{Action: "test", AdminID: idfixture.Admin(9), ExpectedVersion: m.Version, Outcome: outcome, Reason: "查證"}))
}

func (f *fixture) finiteCaseHolds(t *testing.T, caseID ids.CaseID) int {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM preservation.holds WHERE holder_kind = 'REPORT_CASE' AND holder_id = $1 AND until IS NOT NULL", caseID)
}

func TestAnAppealOnTheSourceMeasureCoversTheCasesOfDerivedMeasures(t *testing.T) {
	t.Parallel()
	for _, outcome := range []RequestState{RequestRejected, RequestAccepted} {
		t.Run(string(outcome), func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			l := f.derivedTerminationCase(t)
			f.appealSource(t, l)
			if f.indefiniteCaseHolds(t, l.derivedCase) == 0 || f.finiteCaseHolds(t, l.derivedCase) != 0 {
				t.Fatal("來源處分的申覆待決時，衍生處分的案件改為不定期保存")
			}
			f.advance(2 * appealPeriod)
			f.purgeReports(t)
			if n := f.count(t, clearedDescription, l.report); n != 0 {
				t.Fatalf("待決時期滿也不清：%d", n)
			}
			f.ruleSource(t, l, outcome)
			if f.indefiniteCaseHolds(t, l.derivedCase) != 0 || f.finiteCaseHolds(t, l.derivedCase) == 0 {
				t.Fatal("裁定後衍生處分的案件要有期限")
			}
			f.purgeReports(t)
			if n := f.count(t, clearedDescription, l.report); n != 1 {
				t.Fatalf("裁定後期滿要清：%d", n)
			}
		})
	}
}

func TestRevokingTheDerivedMeasureBeforeOrAfterTheSourceAppealIsDecided(t *testing.T) {
	t.Parallel()
	for name, revokeFirst := range map[string]bool{"先撤銷衍生處分": true, "先裁定來源申覆": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			l := f.derivedTerminationCase(t)
			f.appealSource(t, l)
			revoke := func() {
				f.advance(time.Second)
				f.revoke(t, mustV[Measure](t)(f.module.Measure(context.Background(), l.derived)))
			}
			if revokeFirst {
				revoke()
				if f.indefiniteCaseHolds(t, l.derivedCase) == 0 {
					t.Fatal("撤銷衍生處分時來源申覆仍待決，保存不能變成有期限")
				}
				f.ruleSource(t, l, RequestRejected)
			} else {
				f.ruleSource(t, l, RequestRejected)
				revoke()
			}
			if f.indefiniteCaseHolds(t, l.derivedCase) != 0 || f.finiteCaseHolds(t, l.derivedCase) == 0 {
				t.Fatal("兩個順序最後都要有期限")
			}
		})
	}
}

func TestSubmittingASourceAppealWhileThePurgeRunsKeepsTheDerivedCase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	l := f.derivedTerminationCase(t)
	f.advance(appealPeriod - time.Second)
	m := mustV[Measure](t)(f.module.Measure(context.Background(), l.source))
	var wg sync.WaitGroup
	var submitErr, purgeErr error
	wg.Go(func() {
		_, submitErr = f.module.SubmitAppeal(context.Background(), SubmitAppealInput{AccountID: l.sourceStore.account, MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: "沒有詐欺"})
	})
	wg.Go(func() { purgeErr = f.module.Retention().PurgeExpiredReports(context.Background()) })
	wg.Wait()
	must(t, submitErr)
	must(t, purgeErr)
	f.advance(2 * appealPeriod)
	f.purgeReports(t)
	if n := f.count(t, clearedDescription, l.report); n != 0 {
		t.Fatalf("待決申覆不清：%d", n)
	}
}
