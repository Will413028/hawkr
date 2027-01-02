//go:build integration

package moderation

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/jobsfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) deleteComment(t *testing.T, buyerID ids.BuyerID, id uuid.UUID) {
	t.Helper()
	must(t, f.social.DeleteComment(context.Background(), social.Caller{BuyerID: buyerID}, id, 0))
}

func TestWarnAndBanUseTheFrozenAuthorWhenTheContentIsGone(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)

	warned := f.comment(t, w.post.ID, w.author, "會被警告的留言")
	warnCase := f.openCase(t, commentTarget(warned))
	f.deleteComment(t, w.author, warned.ID)
	mustV[CaseDetail](t)(f.decide(t, warnCase, ActionWarn, policy.Spam))
	if f.warnings(t, w.author) != 1 || f.caseMeasures(t, warnCase.ID, BuyerWarning) != 1 {
		t.Fatal("內容刪掉之後警告仍要落在作者身上")
	}

	banned := f.comment(t, w.post.ID, w.author, "會被停權的留言")
	banCase := f.openCase(t, commentTarget(banned))
	f.deleteComment(t, w.author, banned.ID)
	mustV[CaseDetail](t)(f.decide(t, banCase, ActionBan, policy.Fraud))
	if !f.suspended(t, w.authorAccount) {
		t.Fatal("內容刪掉之後停權仍要生效")
	}
}

func TestResendAfterTheContentIsHiddenReturnsTheExistingReport(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	first := f.submit(t, reporter, commentTarget(w.comment), policy.Spam)
	f.takenDown(t, contentkind.Comment, w.comment.ID, w.author)
	again, err := f.module.SubmitReport(context.Background(), SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam})
	if err != nil || again.Created || again.Report.ID != first.Report.ID {
		t.Fatalf("內容被隱藏之後重送要回傳既有的檢舉：%+v %v", again, err)
	}
	other, _ := f.newBuyer(t)
	if _, err := f.module.SubmitReport(context.Background(), SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: other, Target: commentTarget(w.comment), Category: policy.Spam}); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("別的檢舉人看不到被隱藏的內容：%v", err)
	}
}

func TestAReportAttachedAfterTheAdminReadMakesTheCloseConflict(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	r1, _ := f.newBuyer(t)
	r2, _ := f.newBuyer(t)
	read := f.submit(t, r1, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.MisleadingInfo).Case
	if read.Version != 1 {
		t.Fatalf("開案的版本 %d，預期 1", read.Version)
	}
	later := f.submit(t, r2, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.MisleadingInfo)
	if later.Case.ID != read.ID || later.Case.Version != 2 {
		t.Fatalf("掛進同一個案件、版本加一：%+v", later.Case)
	}
	in := f.chosen(DecideInput{
		CaseID: read.ID, Version: read.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation, Category: policy.MisleadingInfo, Action: ActionTakedown,
		Text: "不實", Severity: string(SeverityValues()[0]),
	})
	if _, err := f.module.DecideCase(context.Background(), in); kindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("舊版本結案要 VersionConflict：%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures"); n != 0 || !f.readable(t, social.TargetPost, w.post.ID) {
		t.Fatalf("處置要回滾：措施 %d 個", n)
	}
	if mustV[CaseDetail](t)(f.module.Case(context.Background(), read.ID)).Case.ClosedAt != nil {
		t.Fatal("衝突之後案件仍是進行中")
	}
	in.Version = later.Case.Version
	mustV[CaseDetail](t)(f.module.DecideCase(context.Background(), in))
	if n := f.count(t, "SELECT count(*) FROM moderation.violations WHERE case_id = $1", read.ID); n != 1 {
		t.Fatalf("認定要掛在案件上（檢舉來源由此推導）：%d", n)
	}
}

func TestTakedownNoteCountsEveryReport(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	var c Case
	for range 25 {
		r, _ := f.newBuyer(t)
		c = f.submit(t, r, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.MisleadingInfo).Case
	}
	mustV[CaseDetail](t)(f.module.DecideCase(context.Background(), f.chosen(DecideInput{
		CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation, Category: policy.MisleadingInfo, Action: ActionTakedown,
		Text: "不實", Severity: string(SeverityValues()[0]),
	})))
	if n := f.count(t, "SELECT count(*) FROM moderation.violations WHERE case_id = $1", c.ID); n != 1 {
		t.Fatalf("認定要掛在案件上（檢舉來源由此推導）：%d", n)
	}
	var note string
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT n.body FROM moderation.governance_notes n JOIN moderation.measures m ON m.id = n.measure_id WHERE m.store_id = $1", w.storeID).Scan(&note); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "25 筆") {
		t.Fatalf("備註要寫真正的檢舉數 25：%q", note)
	}
}

func TestReportRollbackLeavesNoEvidenceCopy(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	for _, stmt := range []string{
		`CREATE FUNCTION moderation.fail_report() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced failure after the copy is confirmed'; END $$`,
		`CREATE TRIGGER fail_report BEFORE INSERT ON moderation.reports FOR EACH ROW EXECUTE FUNCTION moderation.fail_report()`,
	} {
		if _, err := f.db.Conn(ctx).Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	before := f.stagedAssets(t)
	beforeCopies := f.count(t, "SELECT count(*) FROM media.asset_copy_requests")
	reporter, _ := f.newBuyer(t)
	if _, err := f.module.SubmitReport(ctx, SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: Target{Kind: TargetPost, ContentID: w.post.ID}, Category: policy.MisleadingInfo}); err == nil {
		t.Fatal("寫入檢舉被觸發器擋下，送出要失敗")
	}
	if n := f.count(t, "SELECT count(*) FROM social.evidence_snapshots WHERE content_id = $1", w.post.ID); n != 0 {
		t.Fatalf("回滾之後不該有 owner 證據列：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM preservation.holds WHERE owner_module = 'social' AND holder_kind = 'REPORT_CASE'"); n != 0 {
		t.Fatalf("回滾之後不該留下 REPORT_CASE hold：%d", n)
	}
	if n := f.stagedAssets(t); n != before {
		t.Fatalf("回滾不可留下未確認資產：之前 %d，之後 %d", before, n)
	}
	if n := f.count(t, "SELECT count(*) FROM media.asset_copy_requests"); n != beforeCopies {
		t.Fatalf("回滾不可留下媒體複本請求：之前 %d，之後 %d", beforeCopies, n)
	}
}

func TestDescriptionsAreClearedWithTheSnapshots(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	other := f.comment(t, w.post.ID, w.author, "另一則")
	ctx := context.Background()
	reporter, _ := f.newBuyer(t)
	closed := mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam, Description: "已結案的說明"}))
	open := mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: commentTarget(other), Category: policy.Spam, Description: "進行中的說明"}))
	supplemented := mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam, Description: "已結案的補充"}))
	mustV[CaseDetail](t)(f.module.DecideCase(ctx, f.chosen(DecideInput{CaseID: closed.Case.ID, Version: supplemented.Case.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionNoViolation})))
	f.advance(retention.Period(retention.Appeal) - time.Hour)
	must(t, f.module.PurgeExpiredReports(ctx))
	if n := f.count(t, "SELECT count(*) FROM moderation.reports JOIN moderation.report_submissions ON report_id = id WHERE description IS NOT NULL"); n != 3 {
		t.Fatalf("未滿保留期說明都要留著：%d", n)
	}
	f.advance(2 * time.Hour)
	must(t, f.module.PurgeExpiredReports(ctx))
	if n := f.count(t, "SELECT count(*) FROM moderation.reports JOIN moderation.report_submissions ON report_id = id WHERE id = $1 AND description IS NULL AND cleared_at IS NOT NULL", closed.Report.ID); n != 2 {
		t.Fatal("結案滿 184 天的說明要清掉，檢舉列留著")
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.reports JOIN moderation.report_submissions ON report_id = id WHERE id = $1 AND description IS NOT NULL", open.Report.ID); n != 1 {
		t.Fatal("進行中案件的說明不能清")
	}
}

func TestReporterDeletionDropsRequestsAndDailyCountButKeepsTheDescriptions(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	reporter, reporterAccount := f.newBuyer(t)
	bystander, _ := f.newBuyer(t)
	mineRID, theirRID := uuid.New(), uuid.New()
	mine := mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam, Description: "我的說明", RequestID: &mineRID}))
	theirs := mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{ReporterBuyerID: bystander, Target: commentTarget(w.comment), Category: policy.Spam, Description: "別人的說明", RequestID: &theirRID}))
	mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam, Description: "我的補充"}))
	if n := f.count(t, "SELECT count(*) FROM moderation.report_requests WHERE reporter_buyer_id IN ($1, $2)", reporter, bystander); n != 3 {
		t.Fatalf("送出之後各有一筆冪等紀錄：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.reporter_daily_counts WHERE reporter_buyer_id = $1", reporter); n != 1 {
		t.Fatalf("送出之後有每日計數列：%d", n)
	}
	must(t, sellerfixture.RequestDeletion(ctx, f.db, f.identity, f.buyer, f.seller, reporterAccount, false))
	if n := f.count(t, "SELECT count(*) FROM moderation.reports JOIN moderation.report_submissions ON report_id = id WHERE id = $1 AND description = '我的說明'", mine.Report.ID); n != 1 {
		t.Fatal("只刪帳、還不可清除時說明要留著")
	}
	must(t, f.module.Retention().EraseReporter(ctx, reporter, reporterAccount))
	if n := f.count(t, "SELECT count(*) FROM moderation.reports JOIN moderation.report_submissions ON report_id = id WHERE id = $1 AND reporter_buyer_id = $2 AND description IS NOT NULL AND cleared_at IS NULL", mine.Report.ID, reporter); n != 2 {
		t.Fatal("帳號可清除不提前清說明，檢舉列與 reporter_buyer_id 留著")
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.reporter_daily_counts WHERE reporter_buyer_id = $1", reporter); n != 0 {
		t.Fatalf("每日計數列要刪：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.reports JOIN moderation.report_submissions ON report_id = id WHERE id = $1 AND description = '別人的說明'", theirs.Report.ID); n != 1 {
		t.Fatal("別人的說明不能動")
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.report_requests WHERE reporter_buyer_id = $1", reporter); n != 0 {
		t.Fatalf("說明的雜湊（request_hash）不能比檢舉人的帳號活得久：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.report_requests WHERE reporter_buyer_id = $1", bystander); n != 1 {
		t.Fatal("別人的冪等紀錄不能動")
	}
}

func TestStoreRetirementDropsStoreReporterRequestsButKeepsTheDescriptions(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID, storeAccount := f.exposableStore(t)
	otherStore, _ := f.exposableStore(t)
	b, _ := f.newBuyer(t)
	_, ids := f.seedChat(t, b, storeID, 4, 0)
	_, otherIDs := f.seedChat(t, b, otherStore, 4, 0)
	mineRID, otherRID, buyerRID := uuid.New(), uuid.New(), uuid.New()
	target, otherTarget := Target{Kind: TargetChatMessage, ContentID: ids[1]}, Target{Kind: TargetChatMessage, ContentID: otherIDs[1]}
	buyerTarget := Target{Kind: TargetChatMessage, ContentID: ids[2]}
	mine := mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{ReporterStoreID: storeID, Target: target, Category: policy.Harassment, Description: "店家的說明", RequestID: &mineRID}))
	theirs := mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{ReporterStoreID: otherStore, Target: otherTarget, Category: policy.Harassment, Description: "別的店家的說明", RequestID: &otherRID}))
	buyerReport := mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{ReporterBuyerID: b, Target: buyerTarget, Category: policy.Harassment, Description: "買家的說明", RequestID: &buyerRID}))
	mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{RequestID: new(uuid.New()), ReporterStoreID: storeID, Target: target, Category: policy.Harassment, Description: "店家的補充"}))
	if n := f.count(t, "SELECT count(*) FROM moderation.report_requests WHERE reporter_store_id = $1", storeID); n != 2 {
		t.Fatalf("送出與補充各有一筆冪等紀錄：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.reporter_daily_counts WHERE reporter_store_id = $1", storeID); n != 1 {
		t.Fatalf("送出之後店家有每日計數列：%d", n)
	}
	retire := func() {
		t.Helper()
		err := f.db.InTx(ctx, func(ctx context.Context) error {
			return events.Publish(ctx, f.bus, seller.StoreRetired{OccurredAt: f.clock(), EventID: uuid.NewV7(), StoreID: storeID, AccountID: storeAccount})
		})
		if err != nil {
			t.Fatalf("發 StoreRetired：%v", err)
		}
	}
	check := func(round string) {
		t.Helper()
		if n := f.count(t, "SELECT count(*) FROM moderation.reports JOIN moderation.report_submissions ON report_id = id WHERE id = $1 AND reporter_store_id = $2 AND description IS NOT NULL AND cleared_at IS NULL", mine.Report.ID, storeID); n != 2 {
			t.Fatalf("%s：店家退場不提前清說明，檢舉列與 reporter_store_id 留著", round)
		}
		if n := f.count(t, "SELECT count(*) FROM moderation.report_requests WHERE reporter_store_id = $1", storeID); n != 0 {
			t.Fatalf("%s：店家的冪等紀錄要刪：%d", round, n)
		}
		if n := f.count(t, "SELECT count(*) FROM moderation.reporter_daily_counts WHERE reporter_store_id = $1", storeID); n != 0 {
			t.Fatalf("%s：店家的每日計數列要刪：%d", round, n)
		}
		if n := f.count(t, "SELECT count(*) FROM moderation.reports JOIN moderation.report_submissions ON report_id = id WHERE id = $1 AND description = '別的店家的說明'", theirs.Report.ID); n != 1 {
			t.Fatalf("%s：別的店家的說明不能動", round)
		}
		if n := f.count(t, "SELECT count(*) FROM moderation.reports JOIN moderation.report_submissions ON report_id = id WHERE id = $1 AND reporter_buyer_id = $2 AND description = '買家的說明'", buyerReport.Report.ID, b); n != 1 {
			t.Fatalf("%s：買家檢舉人的說明不能動", round)
		}
		if n := f.count(t, "SELECT count(*) FROM moderation.report_requests WHERE reporter_buyer_id = $1 OR reporter_store_id = $2", b, otherStore); n != 2 {
			t.Fatalf("%s：買家與別的店家的冪等紀錄不能動：%d", round, n)
		}
		if n := f.count(t, "SELECT count(*) FROM moderation.reporter_daily_counts WHERE reporter_buyer_id = $1 OR reporter_store_id = $2", b, otherStore); n != 2 {
			t.Fatalf("%s：買家與別的店家的每日計數列不能動：%d", round, n)
		}
	}
	retire()
	check("退場")
	retire()
	check("重送事件")
}

func TestReportRequestsArePurgedWithTheDescriptions(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	other := f.comment(t, w.post.ID, w.author, "另一則")
	ctx := context.Background()
	reporter, _ := f.newBuyer(t)
	closedRID, openRID := uuid.New(), uuid.New()
	closed := mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam, Description: "已結案的說明", RequestID: &closedRID}))
	mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{ReporterBuyerID: reporter, Target: commentTarget(other), Category: policy.Spam, Description: "進行中的說明", RequestID: &openRID}))
	mustV[CaseDetail](t)(f.module.DecideCase(ctx, f.chosen(DecideInput{CaseID: closed.Case.ID, Version: closed.Case.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionNoViolation})))
	f.advance(retention.Period(retention.Appeal) - time.Hour)
	must(t, f.module.PurgeExpiredReports(ctx))
	if n := f.count(t, "SELECT count(*) FROM moderation.report_requests WHERE reporter_buyer_id = $1", reporter); n != 2 {
		t.Fatalf("未滿保留期冪等紀錄都要留著：%d", n)
	}
	f.advance(2 * time.Hour)
	must(t, f.module.PurgeExpiredReports(ctx))
	if n := f.count(t, "SELECT count(*) FROM moderation.report_requests WHERE report_id = $1", closed.Report.ID); n != 0 {
		t.Fatalf("結案滿 184 天的冪等紀錄要清掉：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.report_requests WHERE reporter_buyer_id = $1 AND request_id = $2", reporter, openRID); n != 1 {
		t.Fatal("進行中案件的冪等紀錄不能清")
	}
}

func TestTakedownOfDeletedBuyerContentIsRefused(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	gone := f.comment(t, w.post.ID, w.author, "已刪除的留言")
	c := f.openCase(t, commentTarget(gone))
	f.deleteComment(t, w.author, gone.ID)
	if _, err := f.decide(t, c, ActionBuyerTakedown, policy.Spam); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("內容已刪除不能隱藏：%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM social.content_takedowns") + f.count(t, "SELECT count(*) FROM moderation.violations"); n != 0 {
		t.Fatalf("被拒絕的隱藏不留紀錄：%d", n)
	}
	if mustV[CaseDetail](t)(f.module.Case(ctx, c.ID)).Case.ClosedAt != nil {
		t.Fatal("案件要維持進行中")
	}
}

func TestADeletedAuthorCanStillBeWarnedButNotBanned(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	author, authorAccount := f.newBuyer(t)
	first := f.comment(t, w.post.ID, author, "要被警告的留言")
	second := f.comment(t, w.post.ID, author, "要被停權的留言")
	warnCase := f.openCase(t, commentTarget(first))
	banCase := f.openCase(t, commentTarget(second))
	f.deleteComment(t, author, first.ID)
	f.deleteComment(t, author, second.ID)
	must(t, sellerfixture.RequestDeletion(ctx, f.db, f.identity, f.buyer, f.seller, authorAccount, false))
	notices := 0
	events.Subscribe(f.bus, func(context.Context, BuyerMeasureCreated) error {
		notices++
		return nil
	})

	d := mustV[CaseDetail](t)(f.decide(t, warnCase, ActionWarn, policy.Spam))
	if d.Case.ClosedAt == nil || d.Case.Decision == nil || *d.Case.Decision != DecisionViolation {
		t.Fatalf("案件要結為違規：%+v", d.Case)
	}
	if n := f.caseMeasures(t, warnCase.ID, BuyerWarning); n != 1 {
		t.Fatalf("認定與措施 %d 筆", n)
	}
	if notices != 0 {
		t.Fatalf("已刪帳號不通知，卻發了 %d 個事件", notices)
	}

	if _, err := f.decide(t, banCase, ActionBan, policy.Spam); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("已刪帳號停權 = %v", err)
	}
	if mustV[CaseDetail](t)(f.module.Case(ctx, banCase.ID)).Case.ClosedAt != nil {
		t.Fatal("被拒絕的案件要仍開著")
	}
}

func TestTakedownOfDeletedStoreContentVerifiesAgainstTheSnapshotAndStillCreatesTheMeasure(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	reporter, _ := f.newBuyer(t)
	c := f.submit(t, reporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.MisleadingInfo).Case
	st, err := f.sellerRd.Store(ctx, w.storeID)
	if err != nil {
		t.Fatal(err)
	}
	must(t, f.social.DeleteOwnPost(ctx, st, w.post.ID, 0, nil))

	in := f.chosen(DecideInput{
		CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation, Category: policy.MisleadingInfo, Action: ActionTakedown,
		Text: "貼文含不實資訊", Severity: string(SeverityValues()[0]),
	})
	d := mustV[CaseDetail](t)(f.module.DecideCase(ctx, in))
	if d.Case.ClosedAt == nil {
		t.Fatalf("案件要結案：%+v", d.Case)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures WHERE store_id = $1 AND kind = 'CONTENT_TAKEDOWN'", w.storeID); n != 1 {
		t.Fatalf("內容下架措施 %d 個", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measure_contents WHERE content_kind = 'POST' AND content_id = $1", w.post.ID); n != 1 {
		t.Fatalf("措施的對象要是已刪除的貼文：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.violations WHERE case_id = $1", c.ID); n != 1 {
		t.Fatalf("認定要掛在案件上（檢舉來源由此推導）：%d", n)
	}
}

func TestRetiredStoreCannotSubmitAsReporter(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID, storeAccount := f.exposableStoreOnIdentityAccount(t)
	b, _ := f.newBuyer(t)
	_, ids := f.seedChat(t, b, storeID, 4, 0)
	target := Target{Kind: TargetChatMessage, ContentID: ids[1]}
	firstRID, secondRID := uuid.New(), uuid.New()
	in := SubmitInput{ReporterStoreID: storeID, Target: target, Category: policy.Harassment, Description: "退場前的說明", RequestID: &firstRID}
	mustV[SubmitResult](t)(f.module.SubmitReport(ctx, in))
	counts := func() (reports, requests, submitted int) {
		reports = f.count(t, "SELECT count(*) FROM moderation.reports WHERE reporter_store_id = $1", storeID)
		requests = f.count(t, "SELECT count(*) FROM moderation.report_requests WHERE reporter_store_id = $1", storeID)
		submitted = f.count(t, "SELECT coalesce(sum(submitted), 0) FROM moderation.reporter_daily_counts WHERE reporter_store_id = $1", storeID)
		return
	}
	wantReports, wantRequests, wantSubmitted := counts()
	if wantReports != 1 || wantRequests != 1 || wantSubmitted != 1 {
		t.Fatalf("退場前各有一筆：%d %d %d", wantReports, wantRequests, wantSubmitted)
	}
	if _, err := sellerfixture.Close(ctx, f.db, f.seller, storeAccount); err != nil {
		t.Fatalf("關店：%v", err)
	}
	f.advance(retention.Period(retention.StoreClosure) + time.Second)
	if _, err := f.seller.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	wantReports, wantRequests, wantSubmitted = counts()
	for name, rid := range map[string]uuid.UUID{"新的 request_id（併入進行中案件）": secondRID, "同一個 request_id（重送）": firstRID} {
		in.RequestID = &rid
		_, err := f.module.SubmitReport(ctx, in)
		if kindOf(err) != apperr.KindNotFound {
			t.Fatalf("%s：已退場的店送出要 NotFound：%v", name, err)
		}
		if r, q, s := counts(); r != wantReports || q != wantRequests || s != wantSubmitted {
			t.Fatalf("%s：不能新增檢舉、冪等紀錄與每日計數：%d %d %d", name, r, q, s)
		}
	}
}

func TestClosedBuyerCannotSubmitAsReporter(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	reporter, _ := f.newBuyer(t)
	firstRID, secondRID := uuid.New(), uuid.New()
	in := SubmitInput{ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam, Description: "關閉前的說明", RequestID: &firstRID}
	mustV[SubmitResult](t)(f.module.SubmitReport(ctx, in))
	must(t, f.buyer.BeginDeletion(ctx, reporter))
	must(t, f.buyer.CloseForDeletion(ctx, reporter))
	counts := func() (requests, submitted int) {
		requests = f.count(t, "SELECT count(*) FROM moderation.report_requests WHERE reporter_buyer_id = $1", reporter)
		submitted = f.count(t, "SELECT coalesce(sum(submitted), 0) FROM moderation.reporter_daily_counts WHERE reporter_buyer_id = $1", reporter)
		return
	}
	wantRequests, wantSubmitted := counts()
	for name, rid := range map[string]uuid.UUID{"新的 request_id（併入進行中案件）": secondRID, "同一個 request_id（重送）": firstRID} {
		in.RequestID = &rid
		_, err := f.module.SubmitReport(ctx, in)
		if kindOf(err) != apperr.KindNotFound {
			t.Fatalf("%s：已關閉的買家送出要 NotFound：%v", name, err)
		}
		if q, s := counts(); q != wantRequests || s != wantSubmitted {
			t.Fatalf("%s：不能新增冪等紀錄與每日計數：%d %d", name, q, s)
		}
	}
}

func TestMyStoreReportsListsOnlyTheStoresOwnReportsPaged(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID, _ := f.exposableStore(t)
	otherStore, _ := f.exposableStore(t)
	b, _ := f.newBuyer(t)
	_, ids := f.seedChat(t, b, storeID, 6, 0)
	_, otherIDs := f.seedChat(t, b, otherStore, 4, 0)
	chat := func(id uuid.UUID) Target { return Target{Kind: TargetChatMessage, ContentID: id} }
	first := mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{RequestID: new(uuid.New()), ReporterStoreID: storeID, Target: chat(ids[1]), Category: policy.Harassment}))
	f.advance(time.Second)
	second := mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{RequestID: new(uuid.New()), ReporterStoreID: storeID, Target: chat(ids[3]), Category: policy.Harassment}))
	mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{RequestID: new(uuid.New()), ReporterStoreID: otherStore, Target: chat(otherIDs[1]), Category: policy.Harassment}))
	mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: b, Target: chat(ids[2]), Category: policy.Harassment}))

	p1, err := f.module.MyStoreReports(ctx, storeID, nil, 1)
	must(t, err)
	if len(p1.Items) != 1 || p1.Next == nil || p1.Items[0].Report.ID != second.Report.ID || p1.Items[0].Target != chat(ids[3]) {
		t.Fatalf("第一頁要是最新一筆且有下一頁：%+v", p1)
	}
	p2, err := f.module.MyStoreReports(ctx, storeID, p1.Next, 1)
	must(t, err)
	if len(p2.Items) != 1 || p2.Next != nil || p2.Items[0].Report.ID != first.Report.ID {
		t.Fatalf("第二頁：%+v", p2)
	}
	for _, it := range append(p1.Items, p2.Items...) {
		if it.Report.ReporterStoreID != storeID || !it.Report.ReporterBuyerID.IsZero() {
			t.Fatalf("只能有這家店送出的檢舉：%+v", it.Report)
		}
	}
	none, err := f.module.MyStoreReports(ctx, idfixture.OffsetStore(otherStore, 1000), nil, 50)
	must(t, err)
	if len(none.Items) != 0 {
		t.Fatalf("沒送過檢舉的店：%+v", none)
	}
}

func TestReporterSweepRequeuesErasableReportersWithDataLeft(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	reporter, reporterAccount := f.newBuyer(t)
	bystander, _ := f.newBuyer(t)
	for _, id := range []ids.BuyerID{reporter, bystander} {
		rid := uuid.New()
		mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{ReporterBuyerID: id, Target: commentTarget(w.comment), Category: policy.Spam, Description: "說明", RequestID: &rid}))
	}
	must(t, sellerfixture.RequestDeletion(ctx, f.db, f.identity, f.buyer, f.seller, reporterAccount, false))
	sweep := func(want int) {
		t.Helper()
		n, err := f.module.SweepReporters(ctx)
		if err != nil || n != want {
			t.Fatalf("補清排了 %d 個 err=%v，預期 %d", n, err, want)
		}
		queued, err := jobsfixture.Take(ctx, f.db, "moderation.erase_reporter")
		must(t, err)
		if queued != want {
			t.Fatalf("清除 job 入列 %d 個，預期 %d", queued, want)
		}
	}
	sweep(0)
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE buyer.buyers SET erasable_at = now() WHERE buyer_id = $1", reporter); err != nil {
		t.Fatal(err)
	}
	sweep(1)
	must(t, f.module.Retention().EraseReporter(ctx, reporter, reporterAccount))
	sweep(0)
}

func TestExpiredReportDataStaysWhileTheReporterIsHeld(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	reporter, account := f.newBuyer(t)
	rid := uuid.New()
	submitted := mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam, Description: "已結案的說明", RequestID: &rid}))
	mustV[CaseDetail](t)(f.module.DecideCase(ctx, f.chosen(DecideInput{CaseID: submitted.Case.ID, Version: submitted.Case.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionNoViolation})))
	f.advance(retention.Period(retention.Appeal) + time.Hour)
	registry := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.New()}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Account(account), holder, preservation.Indefinite())
	}))
	must(t, f.module.PurgeExpiredReports(ctx))
	const kept = "SELECT count(*) FROM moderation.reports JOIN moderation.report_submissions ON report_id = id WHERE id = $1 AND description IS NOT NULL"
	const requests = "SELECT count(*) FROM moderation.report_requests WHERE report_id = $1"
	if f.count(t, kept, submitted.Report.ID) != 1 || f.count(t, requests, submitted.Report.ID) != 1 {
		t.Fatal("檢舉人被保留時說明與冪等紀錄要留著")
	}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, preservation.OwnerIdentity, holder) }))
	must(t, f.module.PurgeExpiredReports(ctx))
	if f.count(t, kept, submitted.Report.ID) != 0 || f.count(t, requests, submitted.Report.ID) != 0 {
		t.Fatal("解除後要清掉")
	}
}

func TestAHoldPlacedAfterTheReleaseKeepsTheReportersRecords(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	reporter, account := f.newBuyer(t)
	rid := uuid.New()
	submitted := mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{ReporterBuyerID: reporter, Target: commentTarget(w.comment), Category: policy.Spam, Description: "我的說明", RequestID: &rid}))
	registry := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.New()}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Account(account), holder, preservation.Indefinite())
	}))
	const kept = "SELECT count(*) FROM moderation.report_requests WHERE report_id = $1"

	must(t, f.module.Retention().EraseReporter(ctx, reporter, account))
	if f.count(t, kept, submitted.Report.ID) != 1 {
		t.Fatal("檢舉人被保留時冪等紀錄要留著")
	}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, preservation.OwnerIdentity, holder) }))
	must(t, f.module.Retention().EraseReporter(ctx, reporter, account))
	if f.count(t, kept, submitted.Report.ID) != 0 {
		t.Fatal("解除後要清掉")
	}
}
