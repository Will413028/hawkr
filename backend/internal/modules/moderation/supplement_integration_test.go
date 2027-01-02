//go:build integration

package moderation

import (
	"context"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func (f *fixture) resubmit(t *testing.T, reporter ids.BuyerID, target Target, category policy.Category, description string) (SubmitResult, error) {
	t.Helper()
	return f.module.SubmitReport(context.Background(), SubmitInput{
		RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: target, Category: category, Description: description,
	})
}

func (f *fixture) submissions(t *testing.T, reportID ids.ReportID) int {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM moderation.report_submissions WHERE report_id = $1", reportID)
}

func TestSupplementSkipsTheQuotaAndMakesAStaleDecisionConflict(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	first := f.submit(t, reporter, commentTarget(w.comment), policy.Spam)
	more := mustV[SubmitResult](t)(f.resubmit(t, reporter, commentTarget(w.comment), policy.Harassment, "後來又貼了一次"))
	if !more.Supplemented || more.Created || more.Report.ID != first.Report.ID || more.Case.Version != first.Case.Version+1 {
		t.Fatalf("補充要掛在同一份檢舉並推進案件版本：%+v", more)
	}
	if n := f.submissions(t, first.Report.ID); n != 2 {
		t.Fatalf("送出紀錄 %d 筆，預期 2", n)
	}
	if n := f.count(t, "SELECT coalesce(sum(submitted), 0) FROM moderation.reporter_daily_counts WHERE reporter_buyer_id = $1", reporter); n != 1 {
		t.Fatalf("補充不計入每日額度：%d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM social.evidence_snapshots WHERE capture_id = $1`, first.Case.ID); n != 1 {
		t.Fatalf("內容沒變不多存快照：%d", n)
	}
	detail := f.caseDetail(t, first.Case.ID)
	if len(detail.Reports) != 1 || len(detail.Reports[0].Submissions) != 2 || detail.Reports[0].Category != policy.Spam || detail.Case.ReportCount != 1 {
		t.Fatalf("案件仍是一份檢舉、兩次送出：%+v", detail.Reports)
	}
	if _, err := f.decide(t, first.Case, ActionWarn, policy.Spam); kindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("帶舊版本的決定要衝突：%v", err)
	}
}

func TestCaseReferencesTheEvidenceOfTheLatestSubmission(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	reporter, _ := f.newBuyer(t)
	first := f.submit(t, reporter, commentTarget(w.comment), policy.Spam)
	mustV[social.Comment](t)(f.social.UpdateComment(ctx, social.Caller{BuyerID: w.author}, w.comment.ID, w.comment.Version, "改過的留言"))
	f.advance(time.Second)
	mustV[SubmitResult](t)(f.resubmit(t, reporter, commentTarget(w.comment), policy.Spam, ""))
	page := mustV[CasePage](t)(f.module.Cases(ctx, CaseFilter{}, nil, 10))
	detail := f.caseDetail(t, first.Case.ID)
	latest := detail.Case.EvidenceSnapshotID
	if latest == first.Report.EvidenceSnapshotID || latest == uuid.Nil() || len(page.Cases) != 1 || page.Cases[0].EvidenceSnapshotID != latest {
		t.Fatalf("案件要指向最近一次送出的快照：first=%s detail=%s page=%+v", first.Report.EvidenceSnapshotID, latest, page.Cases)
	}
	if detail.Reports[0].EvidenceSnapshotID != first.Report.EvidenceSnapshotID {
		t.Fatalf("檢舉本身仍是第一次送出的快照：%+v", detail.Reports[0])
	}
}

func TestCaseReportsArePagedAndEachSnapshotNamesItsLatestSubmission(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	first, _ := f.newBuyer(t)
	second, _ := f.newBuyer(t)
	a := f.submit(t, first, commentTarget(w.comment), policy.Spam)
	f.advance(time.Second)
	b := f.submit(t, second, commentTarget(w.comment), policy.Spam)
	mustV[social.Comment](t)(f.social.UpdateComment(ctx, social.Caller{BuyerID: w.author}, w.comment.ID, w.comment.Version, "改過的留言"))
	f.advance(time.Second)
	mustV[SubmitResult](t)(f.resubmit(t, first, commentTarget(w.comment), policy.Spam, ""))

	page := mustV[CaseReportPage](t)(f.module.CaseReports(ctx, CaseReportListInput{CaseID: a.Case.ID, PageSize: 1}))
	if len(page.Items) != 1 || page.Items[0].ID != a.Report.ID || len(page.Items[0].Submissions) != 2 || page.Next == nil {
		t.Fatalf("第一頁：%+v", page)
	}
	rest := mustV[CaseReportPage](t)(f.module.CaseReports(ctx, CaseReportListInput{CaseID: a.Case.ID, PageSize: 1, After: page.Next}))
	if len(rest.Items) != 1 || rest.Items[0].ID != b.Report.ID || rest.Next != nil {
		t.Fatalf("第二頁：%+v", rest)
	}
	if _, err := f.module.CaseReports(ctx, CaseReportListInput{CaseID: ids.New[ids.CaseID](uuid.NewV7)}); kindOf(err) != apperr.KindNotFound {
		t.Errorf("不存在的案件：%v", err)
	}
	if _, err := f.module.CaseReports(ctx, CaseReportListInput{CaseID: a.Case.ID, PageSize: -1}); kindOf(err) != apperr.KindInvalidInput {
		t.Errorf("負的 page_size：%v", err)
	}

	d := mustV[CaseDetail](t)(f.module.Case(ctx, a.Case.ID))
	if len(d.Snapshots) != 2 || d.Snapshots[0].SnapshotID == d.Snapshots[1].SnapshotID {
		t.Fatalf("每個快照一筆：%+v", d.Snapshots)
	}
	newest, older := d.Snapshots[0], d.Snapshots[1]
	if newest.ReportID != a.Report.ID || newest.Seq != 1 || newest.ReporterBuyerID != first {
		t.Errorf("新快照的最新送出是第一位的補充：%+v", newest)
	}
	if older.ReportID != b.Report.ID || older.Seq != 0 || older.ReporterBuyerID != second {
		t.Errorf("舊快照的最新送出是第二位的檢舉：%+v", older)
	}
}

func TestSupplementRaisesSeverityAndNeverDelaysTheDeadline(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	first := f.submit(t, reporter, commentTarget(w.comment), policy.Spam)
	opened := f.clock()
	state := func() (severity string, due time.Time) {
		if err := f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT severity, due_at FROM moderation.cases WHERE id = $1", first.Case.ID).Scan(&severity, &due); err != nil {
			t.Fatal(err)
		}
		return severity, due
	}
	high, _ := policy.Harassment.ResponseLimit()
	f.advance(time.Hour)
	mustV[SubmitResult](t)(f.resubmit(t, reporter, commentTarget(w.comment), policy.Harassment, ""))
	severity, due := state()
	if want := opened.Add(time.Hour + high); severity != string(policy.SeverityHigh) || !due.Equal(want) {
		t.Fatalf("較嚴重的補充：severity=%s due=%s，預期 %s %s", severity, due, policy.SeverityHigh, want)
	}
	f.advance(time.Hour)
	mustV[SubmitResult](t)(f.resubmit(t, reporter, commentTarget(w.comment), policy.Spam, ""))
	if severity2, due2 := state(); severity2 != severity || !due2.Equal(due) {
		t.Fatalf("較輕的補充不降嚴重度也不延後期限：%s %s", severity2, due2)
	}
}

func TestTheEleventhSupplementIsRejected(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	first := f.submit(t, reporter, commentTarget(w.comment), policy.Spam)
	canSupplement := func() bool {
		return mustV[MyReport](t)(f.module.MyReport(context.Background(), reporter, first.Report.ID)).CanSupplement
	}
	for i := range 10 {
		if !canSupplement() {
			t.Fatalf("第 %d 次補充之前要能補充", i+1)
		}
		if _, err := f.resubmit(t, reporter, commentTarget(w.comment), policy.Spam, ""); err != nil {
			t.Fatalf("第 %d 次補充：%v", i+1, err)
		}
	}
	if canSupplement() {
		t.Fatal("補滿 10 次後不能再補充")
	}
	if _, err := f.resubmit(t, reporter, commentTarget(w.comment), policy.Spam, ""); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("第 11 次補充：%v", err)
	}
	if n := f.submissions(t, first.Report.ID); n != 11 {
		t.Fatalf("送出紀錄 %d 筆，預期 11", n)
	}
}

func TestSupplementOfAnUnreadableTargetKeepsOnlyTheText(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	first := f.submit(t, reporter, commentTarget(w.comment), policy.Spam)
	f.deleteComment(t, w.author, w.comment.ID)
	more, err := f.resubmit(t, reporter, commentTarget(w.comment), policy.Spam, "刪掉之前還貼了連結")
	if err != nil || !more.Supplemented {
		t.Fatalf("內容讀不到時仍收文字：%v %+v", err, more)
	}
	if n := f.count(t, `SELECT count(*) FROM moderation.report_submissions WHERE report_id = $1 AND seq = 1
		AND description = '刪掉之前還貼了連結' AND evidence_snapshot_id IS NULL`, first.Report.ID); n != 1 {
		t.Fatalf("補充只有文字：%d", n)
	}
	other, _ := f.newBuyer(t)
	if _, err := f.resubmit(t, other, commentTarget(w.comment), policy.Spam, ""); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("讀不到的內容不能開新檢舉：%v", err)
	}
}

func TestConcurrentResendsOfOneSupplementStoreOneSubmission(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	first := f.submit(t, reporter, commentTarget(w.comment), policy.Spam)
	rid := uuid.New()
	errs := make([]error, 4)
	results := make([]SubmitResult, 4)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			<-start
			results[i], errs[i] = f.module.SubmitReport(context.Background(), SubmitInput{
				RequestID: &rid, ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam, Description: "同一次送出",
			})
		})
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil || !results[i].Supplemented {
			t.Fatalf("第 %d 個重送：%v %+v", i, err, results[i])
		}
	}
	if n := f.submissions(t, first.Report.ID); n != 2 {
		t.Fatalf("同一個 request_id 只能有一筆補充：%d 筆送出", n)
	}
}

func TestPausedCasesAreNotTodoItems(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	c := f.submit(t, reporter, commentTarget(w.comment), policy.Spam).Case
	listed := func() int {
		return f.count(t, "SELECT count(*) FROM moderation.pub_review_items($1) WHERE kind = 'MODERATION_CASE' AND item_id = $2", f.clock().Add(1000*time.Hour), c.ID.String())
	}
	if listed() != 1 {
		t.Fatal("進行中的案件要在待辦")
	}
	f.exec(t, "UPDATE moderation.cases SET subject_buyer_id = NULL, subject_store_id = $2, paused_at = $3 WHERE id = $1", c.ID, w.storeID, f.clock())
	if listed() != 0 {
		t.Fatal("暫停中的案件不列待辦")
	}
}
