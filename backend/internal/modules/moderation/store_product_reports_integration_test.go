//go:build integration

package moderation

import (
	"bytes"
	"context"
	"fmt"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/orderfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type shop struct {
	storeID ids.StoreID
	account ids.AccountID
	product ids.ProductID
}

func (f *fixture) shop(t *testing.T) shop {
	t.Helper()
	s := shop{}
	s.storeID, s.account = f.exposableStore(t)
	f.everExposed(t, s.storeID)
	s.product = f.listedProduct(t, s.storeID, "有機蜂蜜")
	return s
}

func (f *fixture) listedProduct(t *testing.T, storeID ids.StoreID, title string) ids.ProductID {
	t.Helper()
	id := ids.New[ids.ProductID](uuid.NewV7)
	f.exec(t, `INSERT INTO catalog.products (id, store_id, category_id, title, status, first_published_at, min_price, max_price, currency, created_at, updated_at)
		SELECT $1, $2, id, $3, 'ACTIVE', $4::timestamptz, 100, 100, 'TWD', $4::timestamptz, $4::timestamptz FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY id LIMIT 1`, id, storeID, title, f.clock())
	return id
}

func productTarget(id ids.ProductID) Target { return Target{Kind: TargetProduct, ContentID: id.UUID()} }

func storeTarget(storeID ids.StoreID) Target { return Target{Kind: TargetStore, StoreID: storeID} }

func storeReport(reporter ids.BuyerID, target Target, category policy.Category) SubmitInput {
	return SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: target, Category: category, Description: "商品標示不實"}
}

func (f *fixture) send(t *testing.T, in SubmitInput) SubmitResult {
	t.Helper()
	return mustV[SubmitResult](t)(f.module.SubmitReport(context.Background(), in))
}

func (f *fixture) attachments(t *testing.T, accountID ids.AccountID, n int) ([]string, []ids.AssetID) {
	t.Helper()
	tokens, assets := make([]string, n), make([]ids.AssetID, n)
	for i := range n {
		data := sellerfixture.EvidencePDF(fmt.Sprintf("附件%d-%s", i, uuid.New()))
		put, err := f.media.PutSecure(context.Background(), sellerfixture.Uploader{AccountID: accountID}, bytes.NewReader(data), int64(len(data)))
		must(t, err)
		tokens[i], assets[i] = put.Token, sellerfixture.AssetIDOfToken(t, f.db, put.Token)
	}
	return tokens, assets
}

func (f *fixture) accountOfBuyer(t *testing.T, buyerID ids.BuyerID) ids.AccountID {
	t.Helper()
	id, err := f.buyer.AccountIDByBuyerID(context.Background(), buyerID)
	must(t, err)
	return id
}

func (f *fixture) deletionsRequested(t *testing.T, assets []ids.AssetID) int {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM media.asset_deletion_requests WHERE asset_id = ANY($1)", assets)
}

func (f *fixture) dismiss(t *testing.T, c Case) CaseDetail {
	t.Helper()
	return mustV[CaseDetail](t)(f.module.DecideCase(context.Background(), f.chosen(DecideInput{
		CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionNoViolation,
	})))
}

func TestProductAndStoreReportsFreezeTheOwnersEvidence(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.shop(t)
	reporter, _ := f.newBuyer(t)
	for name, c := range map[string]struct {
		target Target
		owner  string
		join   string
	}{
		"商品": {productTarget(s.product), "CATALOG", "catalog.evidence_snapshots"},
		"店家": {storeTarget(s.storeID), "SELLER", "seller.evidence_snapshots"},
	} {
		r := f.send(t, storeReport(reporter, c.target, policy.Fraud))
		if !r.Created || r.Case.Target != c.target || r.Case.SubjectStoreID != s.storeID {
			t.Fatalf("%s：%+v", name, r)
		}
		if n := f.count(t, "SELECT count(*) FROM moderation.report_submissions x JOIN "+c.join+` e ON e.id = x.evidence_snapshot_id
			JOIN preservation.holds h ON h.holder_kind = 'REPORT_CASE' AND h.holder_id = $1
			WHERE x.report_id = $2 AND x.evidence_owner_kind = $3 AND e.store_id = $4`, r.Case.ID, r.Report.ID, c.owner, s.storeID); n == 0 {
			t.Errorf("%s：送出要參照 %s 的快照並以案件登記保存", name, c.owner)
		}
		other, _ := f.newBuyer(t)
		if joined := f.send(t, storeReport(other, c.target, policy.Fraud)); joined.Case.ID != r.Case.ID {
			t.Errorf("%s：同一個對象只能有一個進行中案件", name)
		}
	}
}

func TestOwnAndNeverPublicTargetsCannotBeReported(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.shop(t)
	owner := mustV[buyer.Profile](t)(f.buyer.Profile(ctx, s.account)).BuyerID
	reporter, _ := f.newBuyer(t)
	otherStore, _ := f.exposableStore(t)
	_, hidden := f.open(t)
	draft := f.listedProduct(t, s.storeID, "草稿")
	f.exec(t, "UPDATE catalog.products SET status = 'DRAFT', first_published_at = NULL WHERE id = $1", draft)
	for name, c := range map[string]struct {
		in   SubmitInput
		want apperr.Kind
	}{
		"自己的店":     {storeReport(owner, storeTarget(s.storeID), policy.Fraud), apperr.KindInvalidInput},
		"自己店的商品":   {storeReport(owner, productTarget(s.product), policy.Fraud), apperr.KindInvalidInput},
		"店家身分檢舉商品": {SubmitInput{RequestID: new(uuid.New()), ReporterStoreID: otherStore, Target: productTarget(s.product), Category: policy.Fraud, Description: "x"}, apperr.KindInvalidInput},
		"店家身分檢舉店家": {SubmitInput{RequestID: new(uuid.New()), ReporterStoreID: otherStore, Target: storeTarget(s.storeID), Category: policy.Fraud, Description: "x"}, apperr.KindInvalidInput},
		"從沒公開過的店":  {storeReport(reporter, storeTarget(hidden.StoreID), policy.Fraud), apperr.KindNotFound},
		"不存在的店":    {storeReport(reporter, storeTarget(ids.New[ids.StoreID](uuid.NewV7)), policy.Fraud), apperr.KindNotFound},
		"沒上架過的商品":  {storeReport(reporter, productTarget(draft), policy.Fraud), apperr.KindNotFound},
		"沒有說明":     {SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: storeTarget(s.storeID), Category: policy.Fraud}, apperr.KindInvalidInput},
		"不認得的類別":   {storeReport(reporter, storeTarget(s.storeID), policy.Category("NOT_A_CATEGORY")), apperr.KindInvalidInput},
	} {
		if _, err := f.module.SubmitReport(ctx, c.in); kindOf(err) != c.want {
			t.Errorf("%s：%v，預期 %s", name, err, c.want)
		}
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.cases"); n != 0 {
		t.Fatalf("被拒絕的送出不能開案件：%d", n)
	}
}

func TestFoodSafetyFromAProductOrAStoreIsFourHoursAndNotPaused(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.shop(t)
	reporter, _ := f.newBuyer(t)
	for _, target := range []Target{productTarget(s.product), storeTarget(s.storeID)} {
		c := f.send(t, storeReport(reporter, target, policy.FoodSafety)).Case
		if n := f.count(t, "SELECT count(*) FROM moderation.cases WHERE id = $1 AND due_at = $2 AND paused_at IS NULL", c.ID, f.clock().Add(4*time.Hour)); n != 1 {
			t.Errorf("%s：預期 4 小時到期且不暫停", target.Kind)
		}
	}
}

func TestReportOrderNumberMustBeTheReportersOwnOrderOfThatStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.shop(t)
	other := f.shop(t)
	reporter, _ := f.newBuyer(t)
	stranger, _ := f.newBuyer(t)
	order := mustV[ids.OrderID](t)(orderfixture.Insert(ctx, f.db, orderfixture.Order{StoreID: s.storeID, BuyerID: reporter, Payable: 100, CompletedAt: f.clock()}))
	must(t, orderfixture.Item(ctx, f.db, order, ids.From[ids.OrderItemID](uuid.NewV7()), s.product, "預設", 100))
	no := "O" + order.String()
	unrelated := f.listedProduct(t, s.storeID, "沒買過")
	for name, c := range map[string]struct {
		reporter ids.BuyerID
		target   Target
	}{
		"別人的訂單":  {stranger, storeTarget(s.storeID)},
		"別家店":    {reporter, storeTarget(other.storeID)},
		"沒買過的商品": {reporter, productTarget(unrelated)},
	} {
		in := storeReport(c.reporter, c.target, policy.Fraud)
		in.OrderNo = no
		if _, err := f.module.SubmitReport(ctx, in); kindOf(err) != apperr.KindNotFound {
			t.Errorf("%s：%v，預期 NotFound", name, err)
		}
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.reports"); n != 0 {
		t.Fatalf("訂單不符不能留下檢舉：%d", n)
	}
	for _, target := range []Target{storeTarget(s.storeID), productTarget(s.product)} {
		in := storeReport(reporter, target, policy.Fraud)
		in.OrderNo = no
		r := f.send(t, in)
		if n := f.count(t, "SELECT count(*) FROM moderation.report_submissions WHERE report_id = $1 AND order_no = $2", r.Report.ID, no); n != 1 {
			t.Errorf("%s：訂單編號要存下來", target.Kind)
		}
	}
	w := f.world(t)
	in := storeReport(reporter, commentTarget(w.comment), policy.Spam)
	in.OrderNo = no
	if _, err := f.module.SubmitReport(ctx, in); kindOf(err) != apperr.KindInvalidInput {
		t.Errorf("其他對象不收訂單編號：%v", err)
	}
}

func TestReportAttachmentsAreFivePerSubmissionAndTwentyPerReport(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.shop(t)
	reporter, _ := f.newBuyer(t)
	account := f.accountOfBuyer(t, reporter)
	send := func(n int) (SubmitResult, []ids.AssetID, error) {
		in := storeReport(reporter, storeTarget(s.storeID), policy.Fraud)
		var assets []ids.AssetID
		in.EvidenceTokens, assets = f.attachments(t, account, n)
		r, err := f.module.SubmitReport(ctx, in)
		return r, assets, err
	}
	if _, _, err := send(6); kindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("單次超過 5 個：%v", err)
	}
	var reportID ids.ReportID
	for i := range 4 {
		r, assets, err := send(5)
		must(t, err)
		reportID = r.Report.ID
		for _, id := range assets {
			if got := f.assetState(t, id); got != "ACTIVE" {
				t.Fatalf("第 %d 次的附件要確認：%s", i, got)
			}
		}
	}
	_, assets, err := send(1)
	if kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("第 21 個附件：%v", err)
	}
	if got := f.assetState(t, assets[0]); got != "STAGED" {
		t.Fatalf("被拒絕的送出不能確認附件：%s", got)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.submission_evidence WHERE report_id = $1", reportID); n != 20 {
		t.Fatalf("附件 %d 個", n)
	}
}

func TestResendingAReportWithAttachmentsReturnsTheFirstResult(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.shop(t)
	reporter, _ := f.newBuyer(t)
	in := storeReport(reporter, productTarget(s.product), policy.Fraud)
	in.EvidenceTokens, _ = f.attachments(t, f.accountOfBuyer(t, reporter), 2)
	const n = 4
	results, errs := make([]SubmitResult, n), make([]error, n)
	done := make(chan int, n)
	start := make(chan struct{})
	for i := range n {
		go func() {
			<-start
			results[i], errs[i] = f.module.SubmitReport(ctx, in)
			done <- i
		}()
	}
	close(start)
	for range n {
		<-done
	}
	for i := range n {
		must(t, errs[i])
		if results[i].Report.ID != results[0].Report.ID {
			t.Fatalf("同一個 request_id 要回同一筆：%+v", results[i])
		}
	}
	again := f.send(t, in)
	if again.Created || again.Report.ID != results[0].Report.ID {
		t.Fatalf("重送要回第一次的結果：%+v", again)
	}
	if f.count(t, "SELECT count(*) FROM moderation.report_submissions") != 1 || f.count(t, "SELECT count(*) FROM moderation.submission_evidence") != 2 ||
		f.count(t, "SELECT coalesce(sum(submitted), 0) FROM moderation.reporter_daily_counts WHERE reporter_buyer_id = $1", reporter) != 1 {
		t.Fatal("重送只能有一則、附件不重複、額度只扣一次")
	}
}

func TestReportAttachmentsAreClearedOnlyByTheRetentionPeriod(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.shop(t)
	reporter, account := f.newBuyer(t)
	in := storeReport(reporter, storeTarget(s.storeID), policy.Fraud)
	var assets []ids.AssetID
	in.EvidenceTokens, assets = f.attachments(t, account, 2)
	r := f.send(t, in)
	must(t, mustV[FileContent](t)(f.module.ReadEvidence(ctx, ReadEvidenceInput{AdminID: idfixture.Admin(9), Kind: EvidenceReport, RefID: r.Report.ID.UUID(), Position: 0})).Body.Close())
	f.dismiss(t, r.Case)
	const cleared = "SELECT count(*) FROM moderation.submission_evidence WHERE cleared_at IS NOT NULL AND asset_id IS NULL AND object_key IS NULL"
	must(t, f.module.Retention().EraseReporter(ctx, reporter, account))
	if n := f.count(t, cleared); n != 0 {
		t.Fatalf("檢舉人帳號可清除不提前清附件：%d", n)
	}
	f.advance(retention.Period(retention.Appeal) - time.Second)
	must(t, f.module.Retention().PurgeExpiredReports(ctx))
	if n := f.count(t, cleared); n != 0 {
		t.Fatalf("期滿前一秒不清：%d", n)
	}
	f.advance(time.Second)
	must(t, f.module.Retention().PurgeExpiredReports(ctx))
	if n := f.count(t, cleared); n != 2 {
		t.Errorf("附件參照要清掉：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.report_submissions WHERE description IS NULL AND order_no IS NULL AND cleared_at IS NOT NULL"); n != 1 {
		t.Errorf("說明與訂單參照要清掉：%d", n)
	}
	if n := f.deletionsRequested(t, assets); n != 2 {
		t.Errorf("附件檔案要登記刪除：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.evidence_accesses WHERE report_id = $1", r.Report.ID); n != 1 {
		t.Errorf("讀取紀錄要留著：%d", n)
	}
	if _, err := f.module.ReadEvidence(ctx, ReadEvidenceInput{AdminID: idfixture.Admin(9), Kind: EvidenceReport, RefID: r.Report.ID.UUID(), Position: 0}); apperr.KindOf(err) != apperr.KindNotFound {
		t.Errorf("清掉的附件讀不到：%v", err)
	}
}

func TestARetiredStoreReportersAttachmentsAreKept(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID, storeAccount := f.exposableStoreOnIdentityAccount(t)
	b, _ := f.newBuyer(t)
	_, ids := f.seedChat(t, b, storeID, 4, 0)
	tokens, assets := f.attachments(t, storeAccount, 1)
	f.send(t, SubmitInput{RequestID: new(uuid.New()), ReporterStoreID: storeID, Target: Target{Kind: TargetChatMessage, ContentID: ids[1]}, Category: policy.Harassment, EvidenceTokens: tokens})
	if _, err := sellerfixture.Close(ctx, f.db, f.seller, storeAccount); err != nil {
		t.Fatal(err)
	}
	f.advance(retention.Period(retention.StoreClosure) + time.Second)
	if _, err := f.seller.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.submission_evidence WHERE cleared_at IS NULL"); n != 1 || f.deletionsRequested(t, assets) != 0 {
		t.Fatalf("店家退場不提前清它送出的附件：未清 %d", n)
	}
}

func TestClosingAProductOrStoreCaseExpiresItsSnapshotHolds(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.shop(t)
	reporter, _ := f.newBuyer(t)
	for _, target := range []Target{productTarget(s.product), storeTarget(s.storeID)} {
		c := f.send(t, storeReport(reporter, target, policy.Fraud)).Case
		if n := f.count(t, "SELECT count(*) FROM preservation.holds WHERE holder_kind = 'REPORT_CASE' AND holder_id = $1 AND until IS NULL", c.ID); n == 0 {
			t.Fatalf("%s：進行中案件的保存登記沒有到期日", target.Kind)
		}
		f.dismiss(t, c)
		if n := f.count(t, "SELECT count(*) FROM preservation.holds WHERE holder_kind = 'REPORT_CASE' AND holder_id = $1 AND until IS NULL", c.ID); n != 0 {
			t.Errorf("%s：結案後還有 %d 筆登記不會到期", target.Kind, n)
		}
	}
}

func TestProductTakedownUsesTheChosenSubmissionOfItsOwnCase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.shop(t)
	first, _ := f.newBuyer(t)
	second, _ := f.newBuyer(t)
	earlier := f.send(t, storeReport(first, productTarget(s.product), policy.Counterfeit))
	f.dismiss(t, earlier.Case)
	f.exec(t, "UPDATE catalog.products SET title = '第二版', content_version = content_version + 1 WHERE id = $1", s.product)
	a := f.send(t, storeReport(first, productTarget(s.product), policy.Counterfeit))
	f.exec(t, "UPDATE catalog.products SET title = '改過的標題', content_version = content_version + 1 WHERE id = $1", s.product)
	b := f.send(t, storeReport(second, productTarget(s.product), policy.Counterfeit))
	snapshot := func(reportID ids.ReportID) (id uuid.UUID) {
		must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT evidence_snapshot_id FROM moderation.report_submissions WHERE report_id = $1 AND seq = 0", reportID).Scan(&id))
		return id
	}
	if snapshot(a.Report.ID) == snapshot(b.Report.ID) {
		t.Fatal("改版後的檢舉要有自己的快照")
	}
	decide := func(ref *SubmissionRef) error {
		_, err := f.module.DecideCase(ctx, f.chosen(DecideInput{
			CaseID: a.Case.ID, Version: b.Case.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"},
			Decision: DecisionViolation, Action: ActionTakedown, Category: policy.Counterfeit, Severity: string(SeverityValues()[0]), Text: "仿冒品", Submission: ref,
		}))
		return err
	}
	if err := decide(nil); kindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("下架商品要指定送出：%v", err)
	}
	if err := decide(&SubmissionRef{ReportID: earlier.Report.ID}); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("同一件商品已結案案件的送出不屬於本案，要拒絕：%v", err)
	}
	must(t, decide(&SubmissionRef{ReportID: a.Report.ID}))
	if n := f.count(t, "SELECT count(*) FROM moderation.measure_contents WHERE content_kind = 'PRODUCT' AND content_id = $1 AND evidence_owner_kind = 'CATALOG' AND evidence_snapshot_id = $2", s.product, snapshot(a.Report.ID)); n != 1 {
		t.Fatal("下架要依據指定的那份快照")
	}
}

func TestStoreCasesTakeOnlyStoreLevelMeasures(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.shop(t)
	reporter, _ := f.newBuyer(t)
	c := f.send(t, storeReport(reporter, storeTarget(s.storeID), policy.Fraud)).Case
	for _, action := range []Action{ActionTakedown, ActionBuyerTakedown, ActionWarn} {
		_, err := f.module.DecideCase(ctx, f.chosen(DecideInput{
			CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"},
			Decision: DecisionViolation, Action: action, Category: policy.Fraud, Severity: string(SeverityValues()[0]), Text: "理由",
		}))
		if kindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v，預期 InvalidInput", action, err)
		}
	}
	mustV[CreateMeasureResult](t)(f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test", CaseID: &c.ID,
		AdminID: idfixture.Admin(7), StoreID: s.storeID, Kind: MeasureWarning, Statement: "警告", Note: "內部紀錄",
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityLow}},
	}))
	version := f.count(t, "SELECT version FROM moderation.cases WHERE id = $1", c.ID)
	mustV[CaseDetail](t)(f.module.DecideCase(ctx, f.chosen(DecideInput{CaseID: c.ID, Version: int64(version), Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation})))
}

func TestADirectStoreMeasureLinksOnlyTheStoreCase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.shop(t)
	reporter, _ := f.newBuyer(t)
	onStore := f.send(t, storeReport(reporter, storeTarget(s.storeID), policy.Fraud)).Case
	onProduct := f.send(t, storeReport(reporter, productTarget(s.product), policy.Fraud)).Case
	m := f.violate(t, s.storeID, SeverityLow, MeasureWarning, nil)
	if n := f.count(t, "SELECT count(*) FROM moderation.case_measures WHERE case_id = $1 AND measure_id = $2 AND relation = 'LINKED' AND linked_by_admin_id = '00000000-0000-7000-8000-000000000007'", onStore.ID, m.ID); n != 1 {
		t.Fatalf("直接處分店家要連上店家案件：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.case_measures WHERE case_id = $1", onProduct.ID); n != 0 {
		t.Fatalf("不連商品案件：%d", n)
	}
	if v := f.count(t, "SELECT version FROM moderation.cases WHERE id = $1", onStore.ID); int64(v) != onStore.Version+1 {
		t.Fatalf("案件版本要前進：%d", v)
	}
}

func TestDecidingAStoreCaseConcurrentWithADirectMeasure(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.shop(t)
	reporter, _ := f.newBuyer(t)
	c := f.send(t, storeReport(reporter, storeTarget(s.storeID), policy.Fraud)).Case
	decideErr, measureErr := race(func() error {
		_, err := f.module.DecideCase(ctx, f.chosen(DecideInput{CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionNoViolation}))
		return err
	}, func() error {
		_, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test", AdminID: idfixture.Admin(7), StoreID: s.storeID, Kind: MeasureWarning, Statement: "警告", Note: "內部紀錄",
			Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityLow}}})
		return err
	})
	must(t, measureErr)
	if decideErr != nil && kindOf(decideErr) != apperr.KindVersionConflict {
		t.Fatalf("決定只能成功或版本衝突：%v", decideErr)
	}
}

func TestReportingAStoreConcurrentWithItsRetirement(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID, storeAccount := f.exposableStoreOnIdentityAccount(t)
	f.everExposed(t, storeID)
	reporter, _ := f.newBuyer(t)
	if _, err := sellerfixture.Close(ctx, f.db, f.seller, storeAccount); err != nil {
		t.Fatal(err)
	}
	f.advance(retention.Period(retention.StoreClosure) + time.Second)
	submitErr, purgeErr := race(func() error {
		_, err := f.module.SubmitReport(ctx, storeReport(reporter, storeTarget(storeID), policy.Fraud))
		return err
	}, func() error {
		_, err := f.seller.PurgePII(ctx)
		return err
	})
	must(t, purgeErr)
	if submitErr != nil && kindOf(submitErr) != apperr.KindNotFound {
		t.Fatalf("送出只能成功或找不到對象：%v", submitErr)
	}
}

func TestReportingAProductConcurrentWithItsDeletion(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.shop(t)
	reporter, _ := f.newBuyer(t)
	version := int64(f.count(t, "SELECT content_version FROM catalog.products WHERE id = $1", s.product))
	submitErr, deleteErr := race(func() error {
		_, err := f.module.SubmitReport(ctx, storeReport(reporter, productTarget(s.product), policy.Fraud))
		return err
	}, func() error {
		return f.catalog.DeleteProduct(ctx, s.storeID, s.product, version, nil)
	})
	must(t, submitErr)
	must(t, deleteErr)
}

func TestProductAndStoreCasesRefuseATakedownMeasureButTakeStoreLevelOnes(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.shop(t)
	reporter, _ := f.newBuyer(t)
	for _, target := range []Target{productTarget(s.product), storeTarget(s.storeID)} {
		c := f.send(t, storeReport(reporter, target, policy.Counterfeit)).Case
		written := func() [4]int {
			return [4]int{
				f.count(t, "SELECT count(*) FROM moderation.measures"),
				f.count(t, "SELECT count(*) FROM moderation.violations"),
				f.count(t, "SELECT count(*) FROM moderation.case_measures"),
				f.count(t, "SELECT version FROM moderation.cases WHERE id = $1", c.ID),
			}
		}
		before := written()
		in := CreateMeasureInput{Action: "test", CaseID: &c.ID, AdminID: idfixture.Admin(7), StoreID: s.storeID, Kind: MeasureContentTakedown, Statement: "仿冒品", Note: "內部紀錄",
			Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Counterfeit, Severity: SeverityLow}},
			Takedown:  &ContentTakedown{Contents: f.withImages([]TakedownContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Product, ID: s.product.UUID()}}})},
		}
		if _, err := f.module.CreateMeasure(ctx, in); kindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("%s 案件不能用建立處分下架：%v", target.Kind, err)
		}
		if after := written(); after != before {
			t.Fatalf("%s 案件被拒絕時不能寫入：%v → %v", target.Kind, before, after)
		}
		in.Kind, in.Takedown = MeasureWarning, nil
		mustV[CreateMeasureResult](t)(f.module.CreateMeasure(ctx, in))
	}
}

func TestAClosedStoreThatWasEverPublicCanStillBeReported(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	account, s := f.open(t)
	reporter, _ := f.newBuyer(t)
	f.everExposed(t, s.StoreID)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, account)
	must(t, err)
	if _, err := f.module.SubmitReport(ctx, storeReport(reporter, storeTarget(s.StoreID), policy.FoodSafety)); err != nil {
		t.Fatalf("曾經公開過、已關閉的店要能檢舉：%v", err)
	}
}
