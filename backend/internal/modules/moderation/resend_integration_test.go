//go:build integration

package moderation

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

func (f *fixture) countsAsSupplement(reporter ids.BuyerID, target Target, rid uuid.UUID, description string) (bool, error) {
	return f.module.CountsTowardReportLimit(context.Background(), SubmitInput{
		ReporterBuyerID: reporter, Target: target, Category: policy.Spam, Description: description, RequestID: &rid,
	})
}

func TestOnlyNewSupplementsCountAgainstTheRateLimit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	target := commentTarget(w.comment)
	counts := func(rid uuid.UUID, description string) bool {
		t.Helper()
		return mustV[bool](t)(f.countsAsSupplement(reporter, target, rid, description))
	}
	send := func(rid uuid.UUID, description string) SubmitResult {
		t.Helper()
		return mustV[SubmitResult](t)(f.module.SubmitReport(context.Background(), SubmitInput{
			ReporterBuyerID: reporter, Target: target, Category: policy.Spam, Description: description, RequestID: &rid,
		}))
	}
	firstID := uuid.New()
	if counts(firstID, "") {
		t.Fatal("第一次送出不是補充")
	}
	first := send(firstID, "")
	if counts(firstID, "") {
		t.Fatal("第一次送出的重送不是補充")
	}
	var last uuid.UUID
	for range 5 {
		last = uuid.New()
		if !counts(last, "補充") {
			t.Fatal("新的補充要計")
		}
		send(last, "補充")
	}
	if counts(last, "補充") || send(last, "補充").Report.ID != first.Report.ID {
		t.Fatal("補充的重送不計，且回第一次的結果")
	}
	if counts(last, "改過的內容") {
		t.Fatal("request_id 重用是不合法的輸入，不計")
	}
	if _, err := f.countsAsSupplement(reporter, target, uuid.New(), strings.Repeat("字", 2001)); kindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("不合法的輸入在扣額度之前拒絕：%v", err)
	}
	for range 5 {
		send(uuid.New(), "")
	}
	if counts(uuid.New(), "") {
		t.Fatal("超過補充上限的送出不計")
	}
}

func (f *fixture) waitForBlocked(t *testing.T, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND cardinality(pg_blocking_pids(pid)) > 0") >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("等不到 %d 個被擋住的交易", want)
}

func (f *fixture) resendBehindALockedPost(t *testing.T, postID uuid.UUID, in SubmitInput) [2]SubmitResult {
	t.Helper()
	ctx := context.Background()
	owner, err := f.db.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Rollback(context.Background()) })
	if _, err := owner.Exec(ctx, `SELECT id FROM social.posts WHERE id = $1 FOR NO KEY UPDATE`, postID); err != nil {
		t.Fatal(err)
	}
	var results [2]SubmitResult
	var errs [2]error
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { results[i], errs[i] = f.module.SubmitReport(ctx, in) })
	}
	f.waitForBlocked(t, 2)
	if err := owner.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || results[0].Report.ID != results[1].Report.ID {
		t.Fatalf("同一個 request_id 並行要回同一份檢舉：%v %v %+v", errs[0], errs[1], results)
	}
	return results
}

func TestConcurrentResendsOfTheTenthSupplementBothSucceed(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	target := Target{Kind: TargetPost, ContentID: w.post.ID}
	first := f.submit(t, reporter, target, policy.Spam)
	for range 9 {
		mustV[SubmitResult](t)(f.resubmit(t, reporter, target, policy.Spam, ""))
	}
	rid := uuid.New()
	results := f.resendBehindALockedPost(t, w.post.ID, SubmitInput{ReporterBuyerID: reporter, Target: target, Category: policy.Spam, Description: "第十次", RequestID: &rid})
	if !results[0].Supplemented || !results[1].Supplemented || results[0].Report.ID != first.Report.ID {
		t.Fatalf("兩邊都是第十次補充的結果：%+v", results)
	}
	if n := f.submissions(t, first.Report.ID); n != 11 {
		t.Fatalf("送出紀錄 %d 筆，預期 11", n)
	}
}

func TestConcurrentResendsOfTheLastDailyReportBothSucceed(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	f.exec(t, `INSERT INTO moderation.reporter_daily_counts (reporter_buyer_id, day, submitted) VALUES ($1, $2, $3)`, reporter, twtime.Day(f.clock()), DailyReportLimit-1)
	rid := uuid.New()
	f.resendBehindALockedPost(t, w.post.ID, SubmitInput{ReporterBuyerID: reporter, Target: Target{Kind: TargetPost, ContentID: w.post.ID}, Category: policy.Spam, RequestID: &rid})
}

func TestSupplementOfAClosedBuyerTargetKeepsOnlyTheText(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	target, _ := f.newBuyer(t)
	reporter, _ := f.newBuyer(t)
	buyerTarget := Target{Kind: TargetBuyer, BuyerID: target}
	first := f.submit(t, reporter, buyerTarget, policy.Spam)
	must(t, f.buyer.BeginDeletion(ctx, target))
	must(t, f.buyer.CloseForDeletion(ctx, target))
	more, err := f.resubmit(t, reporter, buyerTarget, policy.Spam, "關閉之前的行為")
	if err != nil || !more.Supplemented {
		t.Fatalf("對方關閉帳號後仍收文字：%v %+v", err, more)
	}
	if n := f.count(t, `SELECT count(*) FROM moderation.report_submissions WHERE report_id = $1 AND seq = 1
		AND description = '關閉之前的行為' AND evidence_snapshot_id IS NULL`, first.Report.ID); n != 1 {
		t.Fatalf("補充只有文字：%d", n)
	}
	other, _ := f.newBuyer(t)
	if _, err := f.resubmit(t, other, buyerTarget, policy.Spam, ""); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("已關閉的買家不能開始新的檢舉：%v", err)
	}
	must(t, f.buyer.BeginDeletion(ctx, reporter))
	must(t, f.buyer.CloseForDeletion(ctx, reporter))
	if _, err := f.resubmit(t, reporter, buyerTarget, policy.Spam, ""); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("檢舉人自己關閉帳號後不能補充：%v", err)
	}
}

func TestFirstProductAndStoreReportsCountAgainstTheRateLimit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.shop(t)
	reporter, _ := f.newBuyer(t)
	for name, target := range map[string]Target{"商品": productTarget(s.product), "店家": storeTarget(s.storeID)} {
		in := storeReport(reporter, target, policy.Fraud)
		if !mustV[bool](t)(f.module.CountsTowardReportLimit(context.Background(), in)) {
			t.Fatalf("%s：第一次送出要計", name)
		}
		f.send(t, in)
		if mustV[bool](t)(f.module.CountsTowardReportLimit(context.Background(), in)) {
			t.Fatalf("%s：重送不扣額度", name)
		}
	}
}

func TestSupplementByReportIDAddsToThatReportOnlyWhileItsCaseIsOpen(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.shop(t)
	reporter, _ := f.newBuyer(t)
	stranger, _ := f.newBuyer(t)
	first := f.send(t, storeReport(reporter, productTarget(s.product), policy.Fraud))
	supplement := func() SubmitInput {
		in := storeReport(reporter, productTarget(s.product), policy.Fraud)
		in.ReportID = &first.Report.ID
		return in
	}
	in := supplement()
	if r := f.send(t, in); !r.Supplemented || r.Report.ID != first.Report.ID {
		t.Fatalf("補充：%+v", r)
	}
	mine := mustV[MyReport](t)(f.module.MyReport(context.Background(), reporter, first.Report.ID))
	if len(mine.Item.Report.Submissions) != 2 || !mine.CanSupplement || mine.Item.Target != productTarget(s.product) {
		t.Fatalf("我的檢舉：%+v", mine)
	}
	_, err := f.module.MyReport(context.Background(), stranger, first.Report.ID)
	wantKind(t, err, apperr.KindNotFound)
	f.exec(t, "UPDATE moderation.cases SET decision = 'NO_VIOLATION', decided_by_admin_id = '00000000-0000-7000-8000-000000000009', closed_at = opened_at + interval '1 second' WHERE id = $1", first.Case.ID)
	if r := f.send(t, in); r.Report.ID != first.Report.ID {
		t.Fatalf("結案後的重送回第一次的結果：%+v", r)
	}
	late := supplement()
	if mustV[bool](t)(f.module.CountsTowardReportLimit(context.Background(), late)) {
		t.Fatal("結案後的補充不扣額度")
	}
	_, err = f.module.SubmitReport(context.Background(), late)
	wantKind(t, err, apperr.KindFailedPrecondition)
	if mine = mustV[MyReport](t)(f.module.MyReport(context.Background(), reporter, first.Report.ID)); mine.CanSupplement {
		t.Fatal("結案後不能補充")
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.reports WHERE reporter_buyer_id = $1", reporter); n != 1 {
		t.Fatalf("結案後的補充不開新檢舉：%d", n)
	}
}
