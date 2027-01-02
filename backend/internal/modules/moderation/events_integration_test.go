//go:build integration

package moderation

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type recorded[E any] struct {
	mu  sync.Mutex
	got []E
}

func record[E any](f *fixture) *recorded[E] {
	r := &recorded[E]{}
	events.Subscribe(f.bus, func(_ context.Context, e E) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.got = append(r.got, e)
		return nil
	})
	return r
}

func (r *recorded[E]) all() []E {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]E(nil), r.got...)
}

func TestSubmitPublishesReportReceivedForEachSubmissionButNotForResends(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	received := record[ReportReceived](f)
	reporter, _ := f.newBuyer(t)
	rid := uuid.NewV4()
	first := f.submitWith(t, reporter, commentTarget(w.comment), policy.Harassment, &rid)
	got := received.all()
	if len(got) != 1 {
		t.Fatalf("events=%d", len(got))
	}
	e := got[0]
	if e.ReportID != first.Report.ID || e.CaseID != first.Case.ID || e.Target != commentTarget(w.comment) || e.ReporterBuyerID != reporter || !e.ReporterStoreID.IsZero() ||
		e.Category != policy.Harassment || e.EventID == uuid.Nil() || e.OccurredAt.IsZero() {
		t.Fatalf("event=%+v report=%+v", e, first.Report)
	}
	if replay := f.submitWith(t, reporter, commentTarget(w.comment), policy.Harassment, &rid); replay.Created || len(received.all()) != 1 {
		t.Fatalf("同一個 request_id 重送不得再發事件：%+v events=%d", replay, len(received.all()))
	}
	merged := f.submit(t, reporter, commentTarget(w.comment), policy.Harassment)
	if all := received.all(); merged.Created || len(all) != 2 || all[1].ReportID != first.Report.ID || all[1].SubmissionSeq != 1 {
		t.Fatalf("補充要發帶序號的事件：%+v events=%+v", merged, all)
	}
	other, _ := f.newBuyer(t)
	second := f.submit(t, other, commentTarget(w.comment), policy.Spam)
	if all := received.all(); len(all) != 3 || all[2].ReportID != second.Report.ID || all[2].CaseID != first.Case.ID || all[2].ReporterBuyerID != other || all[2].Category != policy.Spam || all[2].SubmissionSeq != 0 {
		t.Fatalf("別的檢舉人掛進同一案是新的檢舉：%+v", all)
	}
}

func TestSubmitEventFailureRollsBackTheReport(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	events.Subscribe(f.bus, func(context.Context, ReportReceived) error { return errors.New("reject") })
	reporter, _ := f.newBuyer(t)
	if _, err := f.module.SubmitReport(context.Background(), SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam}); err == nil {
		t.Fatal("event failure lost")
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.reports"); n != 0 {
		t.Fatalf("reports=%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.cases"); n != 0 {
		t.Fatalf("cases=%d", n)
	}
}

func TestMarkEventFailureRollsBackTheMark(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.markedCase(t)
	events.Subscribe(f.bus, func(context.Context, ReportMarkedInsufficient) error { return errors.New("reject") })
	if _, err := f.markReport(t, c.Case, c.report, MarkInsufficient); err == nil {
		t.Fatal("event failure lost")
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.reports WHERE mark IS NOT NULL"); n != 0 || f.caseNow(t, c.ID).Version != c.Version {
		t.Fatalf("標記要整筆回滾：marks=%d", n)
	}
}

func TestDecidePublishesCaseClosedWithOutcomeAndCategoryOnly(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	closed := record[CaseClosedEvent](f)

	violation := f.openCase(t, commentTarget(w.comment))
	mustV[CaseDetail](t)(f.decide(t, violation, ActionBuyerTakedown, policy.Harassment))
	got := closed.all()
	if len(got) != 1 {
		t.Fatalf("events=%d", len(got))
	}
	e := got[0]
	if e.CaseID != violation.ID || e.TargetKind != TargetComment || e.Outcome != OutcomeViolation || !slices.Equal(e.Categories, []policy.Category{policy.Harassment}) ||
		e.EventID == uuid.Nil() || e.OccurredAt.IsZero() {
		t.Fatalf("event=%+v", e)
	}

	post := f.post(t, w.storeID, "另一篇")
	clean := f.comment(t, post.ID, w.author, "沒問題的留言")
	noViolation := f.openCase(t, commentTarget(clean))
	mustV[CaseDetail](t)(f.module.DecideCase(context.Background(), f.chosen(DecideInput{
		CaseID: noViolation.ID, Version: noViolation.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionNoViolation,
	})))
	all := closed.all()
	if len(all) != 2 || all[1].CaseID != noViolation.ID || all[1].Outcome != OutcomeNoViolation || all[1].Categories != nil {
		t.Fatalf("不違規的結案不帶政策分類：%+v", all)
	}
}

func TestStaleDecidePublishesNoCaseClosed(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	closed := record[CaseClosedEvent](f)
	c := f.openCase(t, commentTarget(w.comment))
	f.bumpVersion(t, c.ID)
	if _, err := f.decide(t, c, ActionBuyerTakedown, policy.Spam); err == nil {
		t.Fatal("版本過期要失敗")
	}
	if n := len(closed.all()); n != 0 {
		t.Fatalf("events=%d", n)
	}
}

func TestCaseClosedEventFailureRollsBackTheDecisionAndTheTakedown(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	events.Subscribe(f.bus, func(context.Context, CaseClosedEvent) error { return errors.New("reject") })
	c := f.openCase(t, commentTarget(w.comment))
	if _, err := f.decide(t, c, ActionBuyerTakedown, policy.Spam); err == nil {
		t.Fatal("event failure lost")
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.cases WHERE id = $1 AND closed_at IS NULL", c.ID); n != 1 {
		t.Fatalf("案件要維持進行中：%d", n)
	}
	if !f.readable(t, social.TargetComment, w.comment.ID) {
		t.Fatal("下架要跟著回滾")
	}
}

func TestCaseReportersPagesEveryReporterOnce(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	want := map[ids.BuyerID]ids.ReportID{}
	var c Case
	for range 5 {
		reporter, _ := f.newBuyer(t)
		res := f.submit(t, reporter, commentTarget(w.comment), policy.Spam)
		want[reporter], c = res.Report.ID, res.Case
		f.advance(1)
	}
	var got []ids.BuyerID
	var after uuid.UUID
	pages := 0
	for {
		page := mustV[ReporterPage](t)(f.module.CaseReporters(ctx, c.ID, ReporterSideBuyer, after, 2))
		pages++
		for _, r := range page.Items {
			if !r.StoreID.IsZero() || want[r.BuyerID] != r.ReportID || r.BuyerID.Compare(ids.From[ids.BuyerID](after)) <= 0 {
				t.Fatalf("reporter=%+v after=%s", r, after)
			}
			got = append(got, r.BuyerID)
		}
		if page.Next == uuid.Nil() {
			break
		}
		after = page.Next
	}
	if pages != 3 || len(got) != len(want) || !slices.IsSortedFunc(got, ids.BuyerID.Compare) {
		t.Fatalf("pages=%d got=%v want=%v", pages, got, want)
	}
	if stores := mustV[ReporterPage](t)(f.module.CaseReporters(ctx, c.ID, ReporterSideStore, uuid.Nil(), 10)); len(stores.Items) != 0 || stores.Next != uuid.Nil() {
		t.Fatalf("這個案件沒有店家檢舉人：%+v", stores)
	}
	if empty := mustV[ReporterPage](t)(f.module.CaseReporters(ctx, ids.New[ids.CaseID](uuid.NewV4), ReporterSideBuyer, uuid.Nil(), 10)); len(empty.Items) != 0 || empty.Next != uuid.Nil() {
		t.Fatalf("不存在的案件回空頁：%+v", empty)
	}
}
