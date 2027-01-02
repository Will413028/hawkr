//go:build integration

package moderation

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) conclude(c Case, decision Decision) (CaseDetail, error) {
	return f.module.DecideCase(context.Background(), f.chosen(DecideInput{
		CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: decision,
	}))
}

func (f *fixture) reload(t *testing.T, c Case) Case {
	t.Helper()
	return mustV[CaseDetail](t)(f.module.Case(context.Background(), c.ID)).Case
}

func (f *fixture) caseMeasure(buyerID ids.BuyerID, kind BuyerMeasureKind, caseID *ids.CaseID) (CreateBuyerMeasureResult, error) {
	in := CreateBuyerMeasureInput{
		Actor: buyerMeasureActor, BuyerID: buyerID, Kind: kind, Category: policy.Harassment, Severity: string(SeverityValues()[0]), Statement: "違反社群規範", CaseID: caseID,
	}
	if kind != BuyerWarning {
		in.Period = BuyerMeasurePeriod{UntilLifted: true}
	}
	return f.module.CreateBuyerMeasure(context.Background(), in)
}

func TestACaseWithTwoMeasuresStaysAViolationAfterOneIsRevoked(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	c := f.openCase(t, Target{Kind: TargetBuyer, BuyerID: w.author})
	warning := mustV[CreateBuyerMeasureResult](t)(f.caseMeasure(w.author, BuyerWarning, &c.ID))
	mustV[CreateBuyerMeasureResult](t)(f.caseMeasure(w.author, BuyerRestriction, &c.ID))
	if _, err := f.conclude(c, DecisionViolation); kindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("掛處分後舊版本的決定要衝突：%v", err)
	}
	d := mustV[CaseDetail](t)(f.conclude(f.reload(t, c), DecisionViolation))
	if len(d.Findings) != 2 || len(d.Measures) != 2 || d.Measures[0].Relation != RelationCreated || d.Measures[1].Relation != RelationCreated {
		t.Fatalf("一案兩筆處分：%+v %+v", d.Findings, d.Measures)
	}
	f.revokeBuyerMeasure(t, warning.Measure)
	after := mustV[CaseDetail](t)(f.module.Case(context.Background(), c.ID))
	enforced := 0
	for _, finding := range after.Findings {
		if finding.Enforced {
			enforced++
		}
	}
	if after.Case.Decision == nil || *after.Case.Decision != DecisionViolation || enforced != 1 {
		t.Fatalf("撤其中一筆後案件仍是違規：%+v %+v", after.Case, after.Findings)
	}
}

func TestConclusionsAreCheckedAgainstTheCaseRecords(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	c := f.openCase(t, Target{Kind: TargetBuyer, BuyerID: w.author})
	if _, err := f.conclude(c, DecisionViolation); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("沒有任何認定或沿用不能結成違規：%v", err)
	}
	m := mustV[CreateBuyerMeasureResult](t)(f.caseMeasure(w.author, BuyerWarning, &c.ID))
	if _, err := f.conclude(f.reload(t, c), DecisionNoViolation); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("本案建立的處分生效中不能結成未違規：%v", err)
	}
	f.revokeBuyerMeasure(t, m.Measure)
	mustV[CaseDetail](t)(f.conclude(f.reload(t, c), DecisionNoViolation))
}

func TestADirectBuyerMeasureIsLinkedToTheOpenBuyerCaseWithoutBlockingNoViolation(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	buyerCase := f.openCase(t, Target{Kind: TargetBuyer, BuyerID: w.author})
	contentCase := f.openCase(t, commentTarget(w.comment))
	mustV[CreateBuyerMeasureResult](t)(f.caseMeasure(w.author, BuyerWarning, nil))

	d := mustV[CaseDetail](t)(f.module.Case(context.Background(), buyerCase.ID))
	if d.Case.Version != buyerCase.Version+1 || len(d.Findings) != 0 || len(d.Measures) != 1 || d.Measures[0].Relation != RelationLinked {
		t.Fatalf("直接處分要連上買家案件並前進版本：%+v %+v %+v", d.Case, d.Findings, d.Measures)
	}
	other := mustV[CaseDetail](t)(f.module.Case(context.Background(), contentCase.ID))
	if other.Case.Version != contentCase.Version || len(other.Measures) != 0 {
		t.Fatalf("作者的內容案件不連：%+v %+v", other.Case, other.Measures)
	}
	mustV[CaseDetail](t)(f.conclude(d.Case, DecisionNoViolation))
}

func TestACaseBoundMeasureMustMatchTheCaseAndTheCaseMustBeOpen(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	stranger, _ := f.newBuyer(t)
	c := f.openCase(t, commentTarget(w.comment))
	if _, err := f.caseMeasure(stranger, BuyerWarning, &c.ID); kindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("對象不是案件當事人：%v", err)
	}
	missing := ids.New[ids.CaseID](uuid.NewV7)
	if _, err := f.caseMeasure(w.author, BuyerWarning, &missing); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("不存在的案件：%v", err)
	}
	mustV[CaseDetail](t)(f.conclude(c, DecisionNoViolation))
	if _, err := f.caseMeasure(w.author, BuyerWarning, &c.ID); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("已結案的案件：%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures") + f.count(t, "SELECT count(*) FROM moderation.violations"); n != 0 {
		t.Fatalf("被拒絕的請求不留紀錄：%d", n)
	}
}

func TestAStoreMeasureCanBeCreatedForTheCaseOfTheStoresPost(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	c := f.openCase(t, Target{Kind: TargetPost, ContentID: w.post.ID})
	mustV[CreateMeasureResult](t)(f.module.CreateMeasure(context.Background(), CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(3), StoreID: w.storeID, Kind: MeasureWarning, Statement: "警告", Note: "n", CaseID: &c.ID,
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Harassment, Severity: SeverityLow}},
	}))
	d := mustV[CaseDetail](t)(f.conclude(f.reload(t, c), DecisionViolation))
	if len(d.Findings) != 1 || d.Findings[0].Category != policy.Harassment || len(d.Measures) != 1 || d.Measures[0].Relation != RelationCreated || d.Measures[0].StoreID != w.storeID {
		t.Fatalf("店家處分掛案件：%+v %+v", d.Findings, d.Measures)
	}
}
