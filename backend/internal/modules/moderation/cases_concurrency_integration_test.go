//go:build integration

package moderation

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/testdb"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func isDeadlock(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "40P01") || strings.Contains(err.Error(), "deadlock"))
}

func race(a, b func() error) (error, error) {
	var ea, eb error
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Go(func() { <-start; ea = a() })
	wg.Go(func() { <-start; eb = b() })
	close(start)
	wg.Wait()
	return ea, eb
}

func TestConcurrentTriageOfTheSameStoreAndCategoryOpensExactlyOneCase(t *testing.T) {
	t.Parallel()
	const workers = 6
	f := setupSanctions(t)
	_, s := f.open(t)
	reports := make([]uuid.UUID, workers)
	for i := range reports {
		reports[i] = f.reportBy(t, s.StoreID, policy.Fraud).ID
	}
	ctx := context.Background()
	errs := make([]error, workers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range workers {
		wg.Go(func() {
			<-start
			sev := SeverityHigh
			_, errs[i] = f.module.TriageReport(ctx, TriageReportInput{
				ReportID: reports[i], AdminID: int64(20 + i), AssessedCategory: policy.Fraud, Target: CaseTarget{OpenNew: &sev}, ExpectedVersion: 1,
			})
		})
	}
	close(start)
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case apperr.KindOf(err) != apperr.KindVersionConflict:
			t.Fatalf("其餘的要看到進行中的案件而被拒絕（案件版本衝突），不是資料庫錯誤：%v", err)
		}
	}
	if ok != 1 || f.countRows(t, "SELECT count(*) FROM moderation.store_cases WHERE store_id = $1 AND closed_at IS NULL", s.StoreID) != 1 {
		t.Fatalf("開了 %d 個案件，errs=%v", ok, errs)
	}
	f.assertCaseInvariants(t)
}

func TestDecideAndAConcurrentTriageNeverLeaveAnUnresolvedMemberInAClosedCase(t *testing.T) {
	testdb.RequireStress(t)
	t.Parallel()
	const rounds = 200
	f := setupSanctions(t)
	ctx := context.Background()
	for i := range rounds {
		_, s := f.open(t)
		c, _ := f.newCase(t, s.StoreID, policy.Fraud, SeverityLow, 2)
		late := f.reportBy(t, s.StoreID, policy.Fraud)
		version := f.caseOf(t, c.ID).Version
		lateVersion := f.reportOf(t, late.ID).Version
		a, b := race(func() error {
			_, err := f.module.DecideStoreCase(ctx, DecideCaseInput{CaseID: c.ID, AdminID: 10, Decision: DecisionNoAction, ExpectedVersion: version})
			return err
		}, func() error {
			_, err := f.module.TriageReport(ctx, TriageReportInput{
				ReportID: late.ID, AdminID: 7, AssessedCategory: policy.Fraud, Target: CaseTarget{Join: &JoinCase{CaseID: c.ID, ExpectedVersion: version}}, ExpectedVersion: lateVersion,
			})
			return err
		})
		if isDeadlock(a) || isDeadlock(b) {
			t.Fatalf("round %d: deadlock %v / %v", i, a, b)
		}
		if a != nil && apperr.KindOf(a) != apperr.KindVersionConflict {
			t.Fatalf("round %d: decide %v", i, a)
		}
		if b != nil && apperr.KindOf(b) != apperr.KindVersionConflict {
			t.Fatalf("round %d: triage %v", i, b)
		}
		if n := f.countRows(t, "SELECT count(*) FROM moderation.store_reports r JOIN moderation.store_cases c ON c.id = r.case_id WHERE c.closed_at IS NOT NULL AND r.outcome IS NULL"); n != 0 {
			t.Fatalf("round %d: 已結案的案件有 %d 筆沒有結果的成員", i, n)
		}
	}
	f.assertCaseInvariants(t)
}

func TestDecideAndMoveNeverDeadlockWithASupplementToTheSameReport(t *testing.T) {
	testdb.RequireStress(t)
	t.Parallel()
	const rounds = 200
	f := setupSanctions(t)
	ctx := context.Background()
	for i := range rounds {
		_, s := f.open(t)
		c, members := f.newCase(t, s.StoreID, policy.Fraud, SeverityLow, 2)
		buyer := f.reportOf(t, members[0].ID).ReporterBuyerID
		version := f.caseOf(t, c.ID).Version
		supplement := func() error {
			_, err := f.module.SubmitStoreReport(ctx, SubmitReportInput{StoreID: s.StoreID, ReporterBuyerID: buyer, Category: policy.Fraud, Description: "補充"})
			return err
		}
		a, b := race(func() error {
			_, err := f.module.DecideStoreCase(ctx, DecideCaseInput{CaseID: c.ID, AdminID: 10, Decision: DecisionNoAction, ExpectedVersion: version})
			return err
		}, supplement)
		if isDeadlock(a) || isDeadlock(b) {
			t.Fatalf("round %d: deadlock %v / %v", i, a, b)
		}
		if a != nil || b != nil {
			t.Fatalf("round %d: 結案與補充都要成功（補充不改案件的版本）：decide=%v supplement=%v", i, a, b)
		}
		if n := f.countRows(t, "SELECT count(*) FROM moderation.report_supplements WHERE report_id = $1", members[0].ID) + f.countRows(t, "SELECT count(*) FROM moderation.store_reports WHERE reporter_buyer_id = $1 AND id <> $2", buyer, members[0].ID); n != 1 {
			t.Fatalf("round %d: 補充不見了或重複了：%d", i, n)
		}

		_, s2 := f.open(t)
		_, m2 := f.newCase(t, s2.StoreID, policy.Counterfeit, SeverityLow, 2)
		buyer2 := f.reportOf(t, m2[0].ID).ReporterBuyerID
		moveVersion := f.reportOf(t, m2[0].ID).Version
		a, b = race(func() error {
			sev := SeverityLow
			_, err := f.module.MoveReport(ctx, MoveReportInput{ReportID: m2[0].ID, AdminID: 9, AssessedCategory: policy.Privacy, Target: CaseTarget{OpenNew: &sev}, ExpectedVersion: moveVersion})
			return err
		}, func() error {
			_, err := f.module.SubmitStoreReport(ctx, SubmitReportInput{StoreID: s2.StoreID, ReporterBuyerID: buyer2, Category: policy.Fraud, Description: "補充"})
			return err
		})
		if isDeadlock(a) || isDeadlock(b) {
			t.Fatalf("round %d: deadlock %v / %v", i, a, b)
		}
		if a != nil && apperr.KindOf(a) != apperr.KindVersionConflict || b != nil {
			t.Fatalf("round %d: move=%v supplement=%v", i, a, b)
		}
	}
	f.assertCaseInvariants(t)
}

func TestTriageAndDecideNeverDeadlockWithCreatingMeasures(t *testing.T) {
	testdb.RequireStress(t)
	t.Parallel()
	const rounds = 200
	f := setupSanctions(t)
	ctx := context.Background()
	for i := range rounds {
		_, s := f.open(t)
		report := f.reportBy(t, s.StoreID, policy.Fraud)
		sev := SeverityLow
		a, b := race(func() error {
			_, err := f.module.TriageReport(ctx, TriageReportInput{ReportID: report.ID, AdminID: 7, AssessedCategory: policy.Fraud, Target: CaseTarget{OpenNew: &sev}, ExpectedVersion: report.Version})
			return err
		}, func() error {
			_, err := f.module.CreateMeasure(ctx, f.warningFrom(s.StoreID, report.ID))
			return err
		})
		if isDeadlock(a) || isDeadlock(b) || a != nil || b != nil {
			t.Fatalf("round %d: triage=%v create=%v", i, a, b)
		}

		_, s2 := f.open(t)
		c, _ := f.newCase(t, s2.StoreID, policy.Counterfeit, SeverityLow, 1)
		version := f.caseOf(t, c.ID).Version
		a, b = race(func() error {
			_, err := f.module.DecideStoreCase(ctx, DecideCaseInput{CaseID: c.ID, AdminID: 10, Decision: DecisionNoAction, ExpectedVersion: version})
			return err
		}, func() error {
			in := f.warningFrom(s2.StoreID)
			in.SourceCaseID = &c.ID
			_, err := f.module.CreateMeasure(ctx, in)
			return err
		})
		if isDeadlock(a) || isDeadlock(b) {
			t.Fatalf("round %d: deadlock %v / %v", i, a, b)
		}
		if (a == nil) == (b == nil) {
			t.Fatalf("round %d: 決定不採取措施與連到案件的建立措施只有一個能成功：decide=%v create=%v", i, a, b)
		}
		if n := f.countRows(t, "SELECT count(*) FROM moderation.store_cases c JOIN moderation.measures m ON m.source_case_id = c.id WHERE c.decision = 'NO_ACTION' AND m.status = 'ENFORCED'"); n != 0 {
			t.Fatalf("round %d: 不採取措施的案件有未撤銷的導出措施", i)
		}
	}
	f.assertCaseInvariants(t)
}

func TestASupplementNeverInvalidatesTheCaseVersion(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, s := f.open(t)
	c, members := f.newCase(t, s.StoreID, policy.Fraud, SeverityLow, 2)
	buyer := f.reportOf(t, members[0].ID).ReporterBuyerID
	for range 3 {
		f.now = f.now.Add(time.Minute)
		if r, err := f.module.SubmitStoreReport(context.Background(), SubmitReportInput{StoreID: s.StoreID, ReporterBuyerID: buyer, Category: policy.Fraud, Description: "補充"}); err != nil || !r.Supplemented {
			t.Fatalf("r=%+v err=%v", r, err)
		}
	}
	after := f.caseOf(t, c.ID)
	if after.Version != c.Version || after.UnseenSupplementReports == 0 {
		t.Fatalf("案件的版本不變、顯示有新的補充：%+v", after.Case)
	}
	if _, err := f.module.DecideStoreCase(context.Background(), DecideCaseInput{CaseID: c.ID, AdminID: 10, Decision: DecisionNoAction, ExpectedVersion: c.Version}); err != nil {
		t.Fatalf("以補充之前讀到的案件版本結案仍成立（補充由 unseen_supplement_report_count 提醒，不擋結案）：%v", err)
	}
}

func (f *fixture) changeReportCaseWhileWaiting(t *testing.T, held, reportID, next uuid.UUID, category policy.Category, write func() error) error {
	t.Helper()
	ctx := context.Background()
	holder, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = holder.Rollback(context.Background()) }()
	var pid int
	must(t, holder.QueryRow(ctx, "SELECT pg_backend_pid() FROM moderation.store_cases WHERE id = $1 FOR UPDATE", held).Scan(&pid))
	done := make(chan error, 1)
	go func() { done <- write() }()
	for {
		var blocked bool
		must(t, f.db.Pool().QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND $1::int = ANY(pg_blocking_pids(pid)))", pid).Scan(&blocked))
		if blocked {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("寫入沒有等案件鎖就結束：%v", err)
		default:
		}
	}
	_, err = holder.Exec(ctx, "UPDATE moderation.store_reports SET case_id = $2, assessed_category = $3 WHERE id = $1", reportID, next, string(category))
	must(t, err)
	must(t, holder.Commit(ctx))
	return <-done
}

func TestResolveRefusesAReportWhoseCaseChangedBeforeItWasLocked(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, s := f.open(t)
	from, members := f.newCase(t, s.StoreID, policy.Fraud, SeverityLow, 2)
	to, _ := f.newCase(t, s.StoreID, policy.Counterfeit, SeverityLow, 1)
	version := f.reportOf(t, members[0].ID).Version
	err := f.changeReportCaseWhileWaiting(t, from.ID, members[0].ID, to.ID, policy.Counterfeit, func() error {
		_, err := f.module.ResolveReport(context.Background(), ResolveReportInput{ReportID: members[0].ID, AdminID: 8, Outcome: OutcomeInsufficient, ExpectedVersion: version})
		return err
	})
	if apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("案件換掉了要回版本衝突：%v", err)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.store_reports WHERE id = $1 AND outcome IS NULL", members[0].ID); n != 1 {
		t.Fatalf("檢舉不得被處理：%d", n)
	}
}

func TestMoveRefusesAReportWhoseCaseChangedBeforeItWasLocked(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, s := f.open(t)
	from, members := f.newCase(t, s.StoreID, policy.Fraud, SeverityLow, 2)
	to, _ := f.newCase(t, s.StoreID, policy.Counterfeit, SeverityLow, 1)
	version := f.reportOf(t, members[0].ID).Version
	severity := SeverityLow
	err := f.changeReportCaseWhileWaiting(t, from.ID, members[0].ID, to.ID, policy.Counterfeit, func() error {
		_, err := f.module.MoveReport(context.Background(), MoveReportInput{ReportID: members[0].ID, AdminID: 9, AssessedCategory: policy.Privacy, Target: CaseTarget{OpenNew: &severity}, ExpectedVersion: version})
		return err
	})
	if apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("案件換掉了要回版本衝突：%v", err)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.report_case_moves WHERE report_id = $1", members[0].ID); n != 0 {
		t.Fatalf("不得留下移動紀錄：%d", n)
	}
}
