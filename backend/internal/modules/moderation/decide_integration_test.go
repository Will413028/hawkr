//go:build integration

package moderation

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) openCase(t *testing.T, target Target) Case {
	t.Helper()
	reporter, _ := f.newBuyer(t)
	return f.submit(t, reporter, target, policy.Spam).Case
}

func (f *fixture) bumpVersion(t *testing.T, id ids.CaseID) {
	t.Helper()
	f.exec(t, "UPDATE moderation.cases SET version = version + 1 WHERE id = $1", id)
}

func (f *fixture) decide(t *testing.T, c Case, action Action, category policy.Category) (CaseDetail, error) {
	t.Helper()
	return f.module.DecideCase(context.Background(), f.chosen(DecideInput{
		CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation, Category: category, Action: action, Text: "違反社群規範", Severity: string(SeverityValues()[0]), UntilLifted: action.HasPeriod(),
	}))
}

func decidedMeasure(d CaseDetail) *ids.MeasureID {
	for _, m := range d.Measures {
		if m.Relation != RelationLinked {
			return &m.MeasureID
		}
	}
	return nil
}

func (f *fixture) suspended(t *testing.T, accountID ids.AccountID) bool {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM identity.account_suspensions WHERE account_id = $1 AND released_at IS NULL AND (ends_at IS NULL OR ends_at > $2)", accountID, f.clock()) > 0
}

func (f *fixture) warnings(t *testing.T, buyerID ids.BuyerID) int {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM moderation.measures WHERE buyer_id = $1 AND kind = 'WARNING'", buyerID)
}

func (f *fixture) caseMeasures(t *testing.T, caseID ids.CaseID, kind BuyerMeasureKind) int {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM moderation.case_measures c
		JOIN moderation.measures m ON m.id = c.measure_id AND c.relation = 'CREATED'
		JOIN moderation.violations v ON v.id = m.lead_finding_id AND v.case_id = c.case_id AND v.origin_measure_id = m.id AND v.status = 'ENFORCED'
		WHERE c.case_id = $1 AND m.kind = $2 AND m.status = 'ENFORCED' AND m.ends_at IS NULL AND v.severity <> ''`, caseID, string(kind))
}

func TestBuyerBranchActionsLeaveRecordsInTheOwningModules(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()

	hideCase := f.openCase(t, commentTarget(w.comment))
	mustV[CaseDetail](t)(f.decide(t, hideCase, ActionBuyerTakedown, policy.Harassment))
	if f.readable(t, social.TargetComment, w.comment.ID) {
		t.Fatal("留言要被隱藏")
	}
	if n := f.count(t, socialTakedownRows, w.comment.ID); n != 1 || f.caseMeasures(t, hideCase.ID, BuyerContentTakedown) != 1 {
		t.Fatalf("下架要是一筆依據這個案件認定的買家措施：%d", n)
	}

	warnComment := f.comment(t, w.post.ID, w.author, "第二則")
	warnCase := f.openCase(t, commentTarget(warnComment))
	mustV[CaseDetail](t)(f.decide(t, warnCase, ActionWarn, policy.Spam))
	if f.warnings(t, w.author) != 1 || f.caseMeasures(t, warnCase.ID, BuyerWarning) != 1 {
		t.Fatal("警告要是一筆依據這個案件認定的買家措施")
	}
	if !f.readable(t, social.TargetComment, warnComment.ID) {
		t.Fatal("警告不隱藏內容")
	}

	banCase := f.openCase(t, Target{Kind: TargetBuyer, BuyerID: w.author})
	mustV[CaseDetail](t)(f.decide(t, banCase, ActionBan, policy.Fraud))
	if !f.suspended(t, w.authorAccount) {
		t.Fatal("帳號要被停權")
	}
	if n := f.caseMeasures(t, banCase.ID, AccountSuspension); n != 1 {
		t.Fatalf("直到解除的停權措施 %d 筆", n)
	}
	closed := mustV[CaseDetail](t)(f.module.Case(ctx, banCase.ID))
	if len(closed.Findings) != 1 || closed.Findings[0].Category != policy.Fraud || len(closed.Measures) != 1 || closed.Measures[0].Relation != RelationCreated || closed.Case.DecidedByAdmin == nil || *closed.Case.DecidedByAdmin != idfixture.Admin(9) {
		t.Fatalf("決定要寫在案件上：%+v", closed.Case)
	}
}

func TestDecideRollsBackTheActionWhenCloseLosesTheRace(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	assertConflict := func(t *testing.T, err error) {
		t.Helper()
		if kindOf(err) != apperr.KindVersionConflict {
			t.Fatalf("要回 VersionConflict：%v", err)
		}
	}

	t.Run("Takedown", func(t *testing.T) {
		c := f.openCase(t, commentTarget(w.comment))
		f.bumpVersion(t, c.ID)
		_, err := f.decide(t, c, ActionBuyerTakedown, policy.Spam)
		assertConflict(t, err)
		if !f.readable(t, social.TargetComment, w.comment.ID) || f.count(t, "SELECT count(*) FROM social.content_takedowns")+f.count(t, "SELECT count(*) FROM moderation.measures") != 0 {
			t.Fatal("下架要整個回滾")
		}
	})
	t.Run("Warn", func(t *testing.T) {
		c := f.openCase(t, commentTarget(w.comment))
		f.bumpVersion(t, c.ID)
		_, err := f.decide(t, c, ActionWarn, policy.Spam)
		assertConflict(t, err)
		if f.warnings(t, w.author) != 0 || f.count(t, "SELECT count(*) FROM moderation.violations") != 0 {
			t.Fatal("警告要整個回滾")
		}
	})
	t.Run("Suspend", func(t *testing.T) {
		c := f.openCase(t, Target{Kind: TargetBuyer, BuyerID: w.author})
		f.bumpVersion(t, c.ID)
		_, err := f.decide(t, c, ActionBan, policy.Spam)
		assertConflict(t, err)
		if f.suspended(t, w.authorAccount) || f.count(t, "SELECT count(*) FROM identity.account_suspensions WHERE account_id = $1", w.authorAccount) != 0 {
			t.Fatal("停權要整個回滾")
		}
	})
	if n := f.count(t, "SELECT count(*) FROM moderation.cases WHERE closed_at IS NOT NULL"); n != 0 {
		t.Fatalf("沒有案件可以結案：%d", n)
	}
}

func TestActionsThatDoNotFitTheTargetAreRejected(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	postCase := f.openCase(t, Target{Kind: TargetPost, ContentID: w.post.ID})
	for _, a := range []Action{ActionBuyerTakedown, ActionWarn, ActionBan} {
		_, err := f.decide(t, postCase, a, policy.Spam)
		if kindOf(err) != apperr.KindInvalidInput {
			t.Errorf("貼文的處置 %s：%v，預期 InvalidInput", a, err)
		}
	}
	commentCase := f.openCase(t, commentTarget(w.comment))
	for name, in := range map[string]DecideInput{
		"類別不適用社群": {CaseID: commentCase.ID, Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation, Category: policy.Counterfeit, Action: ActionBuyerTakedown, Text: "x", Severity: string(SeverityLow)},
		"沒有理由":    {CaseID: commentCase.ID, Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation, Category: policy.Spam, Action: ActionBuyerTakedown, Severity: string(SeverityLow)},
		"不違規帶了處置": {CaseID: commentCase.ID, Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionNoViolation, Action: ActionBuyerTakedown},
		"決定不合法":   {CaseID: commentCase.ID, Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: "MAYBE"},
		"下架沒有嚴重度": {CaseID: commentCase.ID, Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation, Category: policy.Spam, Action: ActionTakedown, Text: "x"},
	} {
		if _, err := f.module.DecideCase(context.Background(), in); kindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v，預期 InvalidInput", name, err)
		}
	}
	if _, err := f.module.DecideCase(context.Background(), f.chosen(DecideInput{CaseID: ids.New[ids.CaseID](uuid.NewV7), Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionNoViolation})); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("不存在的案件：%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.cases WHERE closed_at IS NOT NULL"); n != 0 {
		t.Fatalf("被拒絕的處理不能結案：%d", n)
	}
}

func TestTakedownCategoryMustApplyToTheTargetContentKind(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	c := f.openCase(t, Target{Kind: TargetPost, ContentID: w.post.ID})
	_, err := f.decide(t, c, ActionTakedown, policy.FoodSafety)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != "Category" {
		t.Fatalf("POST 的下架類別要指向 Category 並回 InvalidInput：%v", err)
	}
	if got := mustV[CaseDetail](t)(f.module.Case(context.Background(), c.ID)); got.Case.ClosedAt != nil {
		t.Fatal("類別不適用時案件不能結案")
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures WHERE store_id = $1 AND kind = 'CONTENT_TAKEDOWN'", w.storeID); n != 0 {
		t.Fatalf("類別不適用時不能建立下架措施：%d", n)
	}
}

func TestBanRefusesAnAccountThatOwnsAStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	buyerID, accountID := f.newBuyer(t)
	if _, err := f.seller.Apply(context.Background(), seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: accountID, StoreName: "測試小店"}); err != nil {
		t.Fatal(err)
	}
	c := f.openCase(t, Target{Kind: TargetBuyer, BuyerID: buyerID})
	_, err := f.decide(t, c, ActionBan, policy.Fraud)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Reason != apperr.ReasonAccountHasStore {
		t.Fatalf("要回 ACCOUNT_HAS_STORE：%v", err)
	}
	if f.suspended(t, accountID) || mustV[CaseDetail](t)(f.module.Case(context.Background(), c.ID)).Case.ClosedAt != nil {
		t.Fatal("拒絕後帳號與案件都不能變")
	}
}

func TestTakedownUsesTheSnapshotStoreAndRecordsTheMeasure(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	var reporters []ids.BuyerID
	for range 3 {
		r, _ := f.newBuyer(t)
		reporters = append(reporters, r)
	}
	var c Case
	for _, r := range reporters {
		c = f.submit(t, r, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.MisleadingInfo).Case
	}
	in := f.chosen(DecideInput{
		CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation, Category: policy.MisleadingInfo, Action: ActionTakedown,
		Text: "貼文含不實資訊", Severity: string(SeverityValues()[0]),
	})
	d := f.withReports(t, mustV[CaseDetail](t)(f.module.DecideCase(context.Background(), in)))
	if d.Case.ClosedAt == nil || len(d.Reports) != 3 || d.Case.ReportCount != 3 {
		t.Fatalf("%+v", d)
	}
	if d.Case.SubjectStoreID != w.storeID {
		t.Fatalf("案件的店家要是快照的店家 %s：%v", w.storeID, d.Case.SubjectStoreID)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures WHERE id = $1 AND store_id = $2", decidedMeasure(d.CaseDetail), w.storeID); decidedMeasure(d.CaseDetail) == nil || n != 1 {
		t.Fatalf("案件的 measure_id 要指向下架措施：%v", decidedMeasure(d.CaseDetail))
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures WHERE store_id = $1 AND kind = 'CONTENT_TAKEDOWN'", w.storeID); n != 1 {
		t.Fatalf("內容下架措施 %d 個", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.violations WHERE case_id = $1", c.ID); n != 1 {
		t.Fatalf("認定要掛在案件上（檢舉來源由此推導）：%d", n)
	}
	if f.readable(t, social.TargetPost, w.post.ID) {
		t.Fatal("貼文要隨措施下架")
	}
	if n := f.count(t, "SELECT count(*) FROM adminaudit.records WHERE target_type = 'moderation_case' AND target_id = $1 AND detail->>'action' = 'TAKEDOWN' AND detail->>'store_id' = $2 AND detail->>'severity' = $3",
		c.ID.String(), w.storeID.String(), in.Severity); n != 1 {
		t.Fatalf("下架決定的稽核 detail 要有 store_id 與 severity：%d", n)
	}
}

func TestTakedownBindsToTheExistingActiveMeasure(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	var c Case
	for range 2 {
		r, _ := f.newBuyer(t)
		c = f.submit(t, r, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.MisleadingInfo).Case
	}
	existing := mustV[CreateMeasureResult](t)(f.module.CreateMeasure(context.Background(), CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(3), StoreID: w.storeID, Kind: MeasureContentTakedown, Statement: "後台先下架", Note: "貼文頁",
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.MisleadingInfo, Severity: Severity(SeverityValues()[0])}},
		Takedown: &ContentTakedown{Contents: f.withImages([]TakedownContent{{
			ContentRef: contentkind.ContentRef{Kind: contentkind.Post, ID: w.post.ID},
		}})},
	}))
	in := f.chosen(DecideInput{
		CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation, Category: policy.MisleadingInfo, Action: ActionTakedown,
		Text: "貼文含不實資訊", Severity: string(SeverityValues()[0]),
	})
	selecting := in
	detail := mustV[CaseDetail](t)(f.module.Case(context.Background(), c.ID))
	for _, snapshot := range detail.Snapshots {
		id := snapshot.SnapshotID
		selecting.Submission, selecting.SeenSnapshotID = &SubmissionRef{ReportID: snapshot.ReportID, Seq: snapshot.Seq}, &id
		break
	}
	selecting.Images = &contentaction.ImageChoice{}
	if _, err := f.module.DecideCase(context.Background(), selecting); kindOf(err) != apperr.KindInvalidInput || !slices.Equal(errField(err), []string{"Images"}) {
		t.Fatalf("沿用既有下架時不收圖片選擇：%v", err)
	}
	d := mustV[CaseDetail](t)(f.module.DecideCase(context.Background(), in))
	if d.Case.ClosedAt == nil || decidedMeasure(d) == nil || *decidedMeasure(d) != existing.Measure.ID {
		t.Fatalf("案件要結案並綁定既有措施 %s：%+v", existing.Measure.ID, d.Case)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures WHERE store_id = $1 AND kind = 'CONTENT_TAKEDOWN'", w.storeID); n != 1 {
		t.Fatalf("不建第二個措施：%d 個", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.violations WHERE case_id = $1", c.ID); n != 0 {
		t.Fatalf("不產生新的認定：%d 筆", n)
	}
	if len(d.Measures) != 1 || d.Measures[0].Relation != RelationReused || len(d.Findings) != 0 {
		t.Fatalf("沿用既有下架要記 REUSED 且本案沒有認定：%+v %+v", d.Measures, d.Findings)
	}
}

func TestTakedownAfterThePostIsPurgedStillCreatesTheMeasure(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	var submitted SubmitResult
	for range 3 {
		r, _ := f.newBuyer(t)
		submitted = f.submit(t, r, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.MisleadingInfo)
	}
	f.exec(t, `WITH c AS (SELECT id FROM social.comments WHERE post_id = $1),
a AS (DELETE FROM social.comment_likes WHERE comment_id IN (SELECT id FROM c)),
b AS (DELETE FROM social.comment_stats WHERE comment_id IN (SELECT id FROM c)),
e AS (DELETE FROM social.content_takedowns WHERE post_id = $1 OR comment_id IN (SELECT id FROM c)),
g AS (DELETE FROM social.post_hashtags WHERE post_id = $1),
h AS (DELETE FROM social.post_likes WHERE post_id = $1),
i AS (DELETE FROM social.post_stats WHERE post_id = $1),
j AS (DELETE FROM social.post_views WHERE post_id = $1),
k AS (DELETE FROM social.post_shares WHERE post_id = $1),
l AS (DELETE FROM social.comments WHERE post_id = $1)
DELETE FROM social.posts WHERE id = $1`, w.post.ID)
	d := mustV[CaseDetail](t)(f.module.DecideCase(context.Background(), f.chosen(DecideInput{
		CaseID: submitted.Case.ID, Version: submitted.Case.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation, Category: policy.MisleadingInfo, Action: ActionTakedown,
		Text: "貼文含不實資訊", Severity: string(SeverityValues()[0]),
	})))
	if d.Case.ClosedAt == nil {
		t.Fatalf("%+v", d)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures WHERE store_id = $1 AND kind = 'CONTENT_TAKEDOWN'", w.storeID); n != 1 {
		t.Fatalf("內容下架措施 %d 個", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measure_contents WHERE content_id = $1 AND evidence_snapshot_id = $2", w.post.ID, submitted.Report.EvidenceSnapshotID); n != 1 {
		t.Fatalf("貼文已清除時措施仍參照檢舉時的 owner evidence：%d", n)
	}
}

func TestTakedownWithoutOwnerEvidenceWhileContentExistsFails(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	var submitted SubmitResult
	for range 3 {
		r, _ := f.newBuyer(t)
		submitted = f.submit(t, r, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.MisleadingInfo)
	}
	f.exec(t, "DELETE FROM social.evidence_snapshots WHERE id = $1", submitted.Report.EvidenceSnapshotID)
	_, err := f.module.DecideCase(context.Background(), f.chosen(DecideInput{
		CaseID: submitted.Case.ID, Version: submitted.Case.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation, Category: policy.MisleadingInfo, Action: ActionTakedown,
		Text: "貼文含不實資訊", Severity: string(SeverityValues()[0]),
	}))
	if kindOf(err) != apperr.KindFailedPrecondition || !strings.Contains(errsentence.Of(err), text.DecideTakedownSnapshotMissing().String()) {
		t.Fatalf("%v", err)
	}
}
