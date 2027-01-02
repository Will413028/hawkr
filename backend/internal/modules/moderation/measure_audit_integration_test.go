//go:build integration

package moderation

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) auditRows(t *testing.T) int64 {
	t.Helper()
	return f.countRows(t, "SELECT count(*) FROM adminaudit.records")
}

func (f *fixture) assertOneAudit(t *testing.T, action string, measureID ids.MeasureID, adminID ids.AdminID, before int64) {
	t.Helper()
	if got := f.auditRows(t) - before; got != 1 {
		t.Fatalf("%s：新增 %d 列稽核，預期 1", action, got)
	}
	if n := f.countRows(t, "SELECT count(*) FROM adminaudit.records WHERE action = $1 AND target_type = 'measure' AND target_id = $2 AND admin_id = $3", action, measureID.String(), adminID); n != 1 {
		t.Fatalf("%s：動作、對象或管理員不符（%d 列）", action, n)
	}
}

func (f *fixture) assertNoAudit(t *testing.T, action string, before int64, err error, want apperr.Kind) {
	t.Helper()
	if apperr.KindOf(err) != want {
		t.Fatalf("%s：%v，預期 %v", action, err, want)
	}
	if got := f.auditRows(t) - before; got != 0 {
		t.Fatalf("%s 失敗卻新增了 %d 列稽核", action, got)
	}
}

func TestAdminMeasureWritesLeaveOneAuditRecordEach(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("create", func(t *testing.T) {
		t.Parallel()
		f := setupSanctions(t)
		_, s := f.open(t)
		requestID := uuid.NewV7()
		in := CreateMeasureInput{Action: "/test/Create", AdminID: idfixture.Admin(7), StoreID: s.StoreID, Kind: MeasureWarning, Statement: "警告", Note: "內部紀錄", RequestID: &requestID,
			Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.MisleadingInfo, Severity: SeverityLow}},
		}
		before := f.auditRows(t)
		expired := in
		past := f.now.Add(-time.Hour)
		expired.Kind, expired.EndsAt, expired.RequestID = MeasureSuspension, &past, nil
		_, err := f.module.CreateMeasure(ctx, expired)
		f.assertNoAudit(t, in.Action, before, err, apperr.KindInvalidInput)
		first, err := f.module.CreateMeasure(ctx, in)
		must(t, err)
		f.assertOneAudit(t, in.Action, first.Measure.ID, idfixture.Admin(7), before)
		replay, err := f.module.CreateMeasure(ctx, in)
		must(t, err)
		if !replay.Replayed {
			t.Fatalf("前提：第二次是重送：%+v", replay)
		}
		f.assertOneAudit(t, in.Action, first.Measure.ID, idfixture.Admin(7), before)
	})

	t.Run("update", func(t *testing.T) {
		t.Parallel()
		f := setupSanctions(t)
		_, s := f.open(t)
		m := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
		statement := "改過的理由"
		in := UpdateMeasureInput{Action: "/test/Update", MeasureID: m.ID, AdminID: idfixture.Admin(8), ExpectedVersion: m.Version + 100, Statement: &statement}
		before := f.auditRows(t)
		_, err := f.module.UpdateMeasure(ctx, in)
		f.assertNoAudit(t, in.Action, before, err, apperr.KindVersionConflict)
		in.ExpectedVersion = m.Version
		_, err = f.module.UpdateMeasure(ctx, in)
		must(t, err)
		f.assertOneAudit(t, in.Action, m.ID, idfixture.Admin(8), before)
	})

	t.Run("end", func(t *testing.T) {
		t.Parallel()
		f := setupSanctions(t)
		_, s := f.open(t)
		m := f.riskSuspend(t, s.StoreID)
		f.afterCreation(m)
		in := EndMeasureInput{Action: "/test/End", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: m.Version + 100}
		before := f.auditRows(t)
		_, err := f.module.EndMeasure(ctx, in)
		f.assertNoAudit(t, in.Action, before, err, apperr.KindVersionConflict)
		in.ExpectedVersion = m.Version
		_, err = f.module.EndMeasure(ctx, in)
		must(t, err)
		f.assertOneAudit(t, in.Action, m.ID, idfixture.Admin(9), before)
	})

	t.Run("schedule review", func(t *testing.T) {
		t.Parallel()
		f := setupSanctions(t)
		_, s := f.open(t)
		m := f.riskSuspend(t, s.StoreID)
		f.afterCreation(m)
		in := ScheduleReviewInput{Action: "/test/ScheduleReview", MeasureID: m.ID, AdminID: idfixture.Admin(7), ExpectedVersion: m.Version + 100, ReviewBy: f.now.Add(3 * 24 * time.Hour), Note: "延後"}
		before := f.auditRows(t)
		_, err := f.module.ScheduleMeasureReview(ctx, in)
		f.assertNoAudit(t, in.Action, before, err, apperr.KindVersionConflict)
		in.ExpectedVersion = m.Version
		_, err = f.module.ScheduleMeasureReview(ctx, in)
		must(t, err)
		f.assertOneAudit(t, in.Action, m.ID, idfixture.Admin(7), before)
	})

	t.Run("revoke", func(t *testing.T) {
		t.Parallel()
		f := setupSanctions(t)
		_, s := f.open(t)
		m := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
		in := RevokeMeasureInput{Action: "/test/Revoke", MeasureID: m.ID, AdminID: idfixture.Admin(7), ExpectedVersion: m.Version + 100, Reason: RevokeOther}
		before := f.auditRows(t)
		_, err := f.module.RevokeMeasure(ctx, in)
		f.assertNoAudit(t, in.Action, before, err, apperr.KindVersionConflict)
		in.ExpectedVersion = m.Version
		_, err = f.module.RevokeMeasure(ctx, in)
		must(t, err)
		f.assertOneAudit(t, in.Action, m.ID, idfixture.Admin(7), before)
	})

	t.Run("decide appeal", func(t *testing.T) {
		t.Parallel()
		f := setupSanctions(t)
		accountID, _, m := f.appealable(t)
		f.appeal(t, accountID, m, "誤判")
		current := f.measureOf(t, m.ID)
		in := DecideAppealInput{Action: "/test/DecideAppeal", AdminID: idfixture.Admin(9), ExpectedVersion: current.Version + 100, Outcome: RequestRejected, Reason: "維持"}
		before := f.auditRows(t)
		_, err := decideMeasureAppeal(ctx, f.module, m.ID, in)
		f.assertNoAudit(t, in.Action, before, err, apperr.KindVersionConflict)
		in.ExpectedVersion = current.Version
		_, err = decideMeasureAppeal(ctx, f.module, m.ID, in)
		must(t, err)
		f.assertOneAudit(t, in.Action, m.ID, idfixture.Admin(9), before)
	})

	t.Run("decide remediation", func(t *testing.T) {
		t.Parallel()
		f := setupSanctions(t)
		accountID, _, m := f.remediable(t)
		current := f.remediate(t, accountID, m.ID, "已補正", "proof")
		in := DecideRemediationInput{Action: "/test/DecideRemediation", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: current.Version + 100, Outcome: RequestRejected, Reason: "不足"}
		before := f.auditRows(t)
		_, err := f.module.DecideRemediation(ctx, in)
		f.assertNoAudit(t, in.Action, before, err, apperr.KindVersionConflict)
		in.ExpectedVersion = current.Version
		_, err = f.module.DecideRemediation(ctx, in)
		must(t, err)
		f.assertOneAudit(t, in.Action, m.ID, idfixture.Admin(9), before)
	})

	t.Run("mark linked account reviewed", func(t *testing.T) {
		t.Parallel()
		f := setupSanctions(t)
		m, linked, _ := f.sanctionedThenShared(t)
		in := MarkLinkedAccountReviewedInput{Action: "/test/MarkReviewed", MeasureID: m.ID, AccountID: m.AccountID, AdminID: idfixture.Admin(9)}
		before := f.auditRows(t)
		err := f.module.MarkLinkedAccountReviewed(ctx, in)
		f.assertNoAudit(t, in.Action, before, err, apperr.KindNotFound)
		in.AccountID = linked
		must(t, f.module.MarkLinkedAccountReviewed(ctx, in))
		f.assertOneAudit(t, in.Action, m.ID, idfixture.Admin(9), before)
		must(t, f.module.MarkLinkedAccountReviewed(ctx, in))
		f.assertOneAudit(t, in.Action, m.ID, idfixture.Admin(9), before)
	})
}
