//go:build integration

package moderation

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type world struct {
	storeID       ids.StoreID
	storeAccount  ids.AccountID
	post          social.Post
	author        ids.BuyerID
	authorAccount ids.AccountID
	comment       social.Comment
}

func (f *fixture) world(t *testing.T) world {
	t.Helper()
	w := world{}
	w.storeID, w.storeAccount = f.exposableStore(t)
	w.post = f.post(t, w.storeID, "貼文")
	w.author, w.authorAccount = f.newBuyer(t)
	w.comment = f.comment(t, w.post.ID, w.author, "留言內容")
	return w
}

func (f *fixture) submit(t *testing.T, reporter ids.BuyerID, target Target, category policy.Category) SubmitResult {
	t.Helper()
	return mustV[SubmitResult](t)(f.module.SubmitReport(context.Background(), SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: target, Category: category}))
}

func (f *fixture) decideHide(t *testing.T, caseID ids.CaseID, version int64) (CaseDetail, error) {
	t.Helper()
	return f.module.DecideCase(context.Background(), f.chosen(DecideInput{
		CaseID: caseID, Version: version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation, Category: policy.Spam, Action: ActionBuyerTakedown, Severity: string(SeverityValues()[0]), Text: "垃圾訊息",
	}))
}

func TestThirtyReportsShareOneOpenCaseAndOutcomesFollowTheDecision(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	var caseID ids.CaseID
	var version int64
	for i := range 30 {
		reporter, _ := f.newBuyer(t)
		r := f.submit(t, reporter, commentTarget(w.comment), policy.Spam)
		if !r.Created || r.Report.Outcome != OutcomeNone {
			t.Fatalf("第 %d 筆：%+v", i, r)
		}
		if i == 0 {
			caseID = r.Case.ID
		} else if r.Case.ID != caseID {
			t.Fatalf("第 %d 筆開了另一個案件", i)
		}
		version = r.Case.Version
		if version != int64(i+1) {
			t.Fatalf("第 %d 筆之後案件版本 %d，預期每筆掛進來加一（從 1 起）", i, version)
		}
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.cases WHERE closed_at IS NULL"); n != 1 {
		t.Fatalf("進行中案件 %d 個", n)
	}
	if n := f.count(t, `SELECT count(*) FROM moderation.reports r JOIN moderation.report_submissions s ON s.report_id = r.id AND s.seq = 0
		JOIN social.evidence_snapshots e ON e.id = s.evidence_snapshot_id
		WHERE r.case_id = (SELECT id FROM moderation.cases WHERE target_kind = 'COMMENT' AND content_id = $1 ORDER BY opened_at DESC LIMIT 1)
		AND s.evidence_owner_kind = 'SOCIAL' AND e.content_kind = 'COMMENT' AND e.content_id = $1`, w.comment.ID); n != 30 {
		t.Fatalf("每筆檢舉都要參照 owner 證據：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM social.evidence_snapshots WHERE content_kind = 'COMMENT' AND content_id = $1", w.comment.ID); n != 1 {
		t.Fatalf("相同版本的檢舉要共用一份 owner 快照：%d", n)
	}
	closed := f.withReports(t, mustV[CaseDetail](t)(f.decideHide(t, caseID, version)))
	if closed.Case.Decision == nil || *closed.Case.Decision != DecisionViolation || len(closed.Reports) != 30 {
		t.Fatalf("%+v", closed.Case)
	}
	for _, r := range f.withReports(t, mustV[CaseDetail](t)(f.module.Case(context.Background(), caseID))).Reports {
		if r.Outcome != OutcomeViolation {
			t.Fatalf("檢舉 %s 的結果 %s，預期 VIOLATION", r.ID, r.Outcome)
		}
	}
	if f.readable(t, social.TargetComment, w.comment.ID) {
		t.Fatal("違規的留言要被隱藏")
	}
}

func TestNoViolationLeavesTheContentAndDerivesTheOutcome(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	r := f.submit(t, reporter, commentTarget(w.comment), policy.Harassment)
	d := f.withReports(t, mustV[CaseDetail](t)(f.module.DecideCase(context.Background(), f.chosen(DecideInput{CaseID: r.Case.ID, Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionNoViolation}))))
	if d.Reports[0].Outcome != OutcomeNoViolation || !f.readable(t, social.TargetComment, w.comment.ID) {
		t.Fatalf("%+v", d)
	}
	if n := f.count(t, "SELECT count(*) FROM social.content_takedowns"); n != 0 {
		t.Fatalf("不違規不處置，得到 %d 筆下架", n)
	}
}

func TestResendReturnsTheExistingReportAndAClosedCaseAllowsANewOne(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	first := f.submit(t, reporter, commentTarget(w.comment), policy.Spam)
	again := f.submit(t, reporter, commentTarget(w.comment), policy.Fraud)
	if again.Created || again.Report.ID != first.Report.ID || again.Report.Category != policy.Spam || again.Case.ID != first.Case.ID {
		t.Fatalf("重送要回傳既有的檢舉：%+v", again)
	}
	must(t, errOf(f.module.DecideCase(context.Background(), f.chosen(DecideInput{CaseID: first.Case.ID, Version: again.Case.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionNoViolation}))))
	next := f.submit(t, reporter, commentTarget(w.comment), policy.Spam)
	if !next.Created || next.Case.ID == first.Case.ID || next.Report.ID == first.Report.ID {
		t.Fatalf("結案後要開新案件：%+v", next)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.cases WHERE closed_at IS NULL"); n != 1 {
		t.Fatalf("進行中案件 %d 個", n)
	}
}

func errOf[T any](_ T, err error) error { return err }

func TestConcurrentCloseHasExactlyOneWinner(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	c := f.submit(t, reporter, commentTarget(w.comment), policy.Spam).Case
	const n = 8
	var wins, conflicts atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := f.module.DecideCase(context.Background(), f.chosen(DecideInput{CaseID: c.ID, Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionNoViolation}))
			switch {
			case err == nil:
				wins.Add(1)
			case kindOf(err) == apperr.KindVersionConflict:
				conflicts.Add(1)
			default:
				t.Errorf("意外的錯誤：%v", err)
			}
		}()
	}
	close(start)
	wg.Wait()
	if wins.Load() != 1 || conflicts.Load() != n-1 {
		t.Fatalf("成功 %d、衝突 %d", wins.Load(), conflicts.Load())
	}
}

func TestConcurrentSubmitsAreCappedAtTheDailyLimit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	var targets []Target
	for range 25 {
		targets = append(targets, commentTarget(f.comment(t, w.post.ID, w.author, "留言")))
	}
	var ok, exhausted atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, tg := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := f.module.SubmitReport(context.Background(), SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: tg, Category: policy.Spam})
			switch {
			case err == nil:
				ok.Add(1)
			case kindOf(err) == apperr.KindResourceExhausted:
				exhausted.Add(1)
			default:
				t.Errorf("意外的錯誤：%v", err)
			}
		}()
	}
	close(start)
	wg.Wait()
	if ok.Load() != DailyReportLimit || exhausted.Load() != 5 {
		t.Fatalf("成功 %d、被上限拒絕 %d，預期 20 與 5", ok.Load(), exhausted.Load())
	}
	if n := f.count(t, "SELECT submitted FROM moderation.reporter_daily_counts WHERE reporter_buyer_id = $1", reporter); n != DailyReportLimit {
		t.Fatalf("計數 %d", n)
	}
}

func TestAtTheLimitAResendSucceedsButANewTargetIsRefused(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	var targets []Target
	for range DailyReportLimit {
		targets = append(targets, commentTarget(f.comment(t, w.post.ID, w.author, "留言")))
	}
	for _, tg := range targets {
		f.submit(t, reporter, tg, policy.Spam)
	}
	again := f.submit(t, reporter, targets[0], policy.Spam)
	if again.Created {
		t.Fatalf("重送要回傳既有的：%+v", again)
	}
	extra := commentTarget(f.comment(t, w.post.ID, w.author, "第 21 則"))
	_, err := f.module.SubmitReport(context.Background(), SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: extra, Category: policy.Spam})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindResourceExhausted || ae.RetryAfter <= 0 {
		t.Fatalf("對新對象要被上限拒絕：%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.reports WHERE reporter_buyer_id = $1", reporter); n != DailyReportLimit {
		t.Fatalf("檢舉 %d 筆", n)
	}
	f.advance(25 * time.Hour)
	if r := f.submit(t, reporter, extra, policy.Spam); !r.Created {
		t.Fatalf("換日後額度重算：%+v", r)
	}
}

func TestSubmitValidatesTheTargetAndForbidsSelfReports(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	other, _ := f.newBuyer(t)
	submit := func(reporter ids.BuyerID, tg Target, c policy.Category) error {
		_, err := f.module.SubmitReport(context.Background(), SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: tg, Category: c})
		return err
	}
	for name, c := range map[string]struct {
		err  error
		want apperr.Kind
	}{
		"不存在的留言":      {submit(other, Target{Kind: TargetComment, ContentID: uuid.NewV7()}, policy.Spam), apperr.KindNotFound},
		"不存在的買家":      {submit(other, Target{Kind: TargetBuyer, BuyerID: idfixture.Buyer(987654)}, policy.Spam), apperr.KindNotFound},
		"檢舉自己的留言":     {submit(w.author, commentTarget(w.comment), policy.Spam), apperr.KindInvalidInput},
		"檢舉自己":        {submit(w.author, Target{Kind: TargetBuyer, BuyerID: w.author}, policy.Spam), apperr.KindInvalidInput},
		"店家本人檢舉自己的貼文": {submit(f.storeOwnerBuyer(t, w), Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam), apperr.KindInvalidInput},
		"店家專用的類別":     {submit(other, commentTarget(w.comment), policy.PlatformAbuse), apperr.KindInvalidInput},
		"不是社群檢舉的類別":   {submit(other, commentTarget(w.comment), policy.Counterfeit), apperr.KindInvalidInput},
		"未指定類別":       {submit(other, commentTarget(w.comment), ""), apperr.KindInvalidInput},
		"對象形狀不合法":     {submit(other, Target{Kind: TargetBuyer, ContentID: w.post.ID}, policy.Spam), apperr.KindInvalidInput},
	} {
		if kindOf(c.err) != c.want {
			t.Errorf("%s：%v，預期 %v", name, c.err, c.want)
		}
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.reports"); n != 0 {
		t.Fatalf("被拒絕的檢舉不能留下列：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.reporter_daily_counts"); n != 0 {
		t.Fatalf("被拒絕的檢舉不能吃額度：%d", n)
	}
	reporter, _ := f.newBuyer(t)
	c := f.submit(t, reporter, commentTarget(w.comment), policy.Spam).Case
	mustV[CaseDetail](t)(f.decideHide(t, c.ID, 1))
	if kindOf(submit(other, commentTarget(w.comment), policy.Spam)) != apperr.KindNotFound {
		t.Fatal("被隱藏的內容要回 NotFound")
	}
}

func (f *fixture) storeOwnerBuyer(t *testing.T, w world) ids.BuyerID {
	t.Helper()
	p, err := f.buyer.Profile(context.Background(), w.storeAccount)
	if err != nil {
		t.Fatal(err)
	}
	return p.BuyerID
}

func TestConcurrentReportsOfOneTargetShareExactlyOneOpenCase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	const n = 25
	reporters := make([]ids.BuyerID, n)
	for i := range reporters {
		reporters[i], _ = f.newBuyer(t)
	}
	caseIDs := make([]ids.CaseID, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, reporter := range reporters {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			r, err := f.module.SubmitReport(context.Background(), SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam})
			if err != nil {
				t.Errorf("檢舉人 %d：%v", i, err)
				return
			}
			caseIDs[i] = r.Case.ID
		}()
	}
	close(start)
	wg.Wait()
	if t.Failed() {
		return
	}
	for i, id := range caseIDs {
		if id != caseIDs[0] {
			t.Fatalf("檢舉人 %d 的案件 %s 不同於 %s", i, id, caseIDs[0])
		}
	}
	if c := f.count(t, "SELECT count(*) FROM moderation.cases WHERE closed_at IS NULL"); c != 1 {
		t.Fatalf("進行中案件 %d 個", c)
	}
	detail := f.caseDetail(t, caseIDs[0])
	if len(detail.Reports) != n || detail.Case.Version != n {
		t.Fatalf("檢舉 %d 筆、版本 %d，預期都是 %d", len(detail.Reports), detail.Case.Version, n)
	}
}
