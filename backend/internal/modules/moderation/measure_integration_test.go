//go:build integration

package moderation

import (
	"context"
	"errors"
	"fmt"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/measure"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) writeRestriction(ctx context.Context, measureID uuid.UUID) error {
	row, err := store.New(f.db.Conn(ctx)).MeasureByID(ctx, measureID)
	if err != nil {
		return err
	}
	r, restricts := measure.RestrictionOf(row)
	if !restricts {
		return nil
	}
	return f.seller.ImposeRestriction(ctx, r)
}

func (f *fixture) openSuspensions(t *testing.T) int64 {
	t.Helper()
	return f.countRows(t, "SELECT count(*) FROM seller.stores WHERE suspension_id IS NOT NULL")
}

func (f *fixture) waitForLockWaiters(t *testing.T, n int64) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for f.countRows(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") < n {
		if time.Now().After(deadline) {
			t.Fatalf("%d requests never waited on the row lock", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func expiryJobs(t *testing.T, f *fixture) map[string]time.Time {
	t.Helper()
	out := map[string]time.Time{}
	for _, job := range f.queuedJobs(t, "seller.measure_expiry") {
		if !job.unique {
			t.Fatalf("expiry job must be unique by args: %s", job.args)
		}
		out[string(job.args)] = job.scheduled
	}
	return out
}

type consumers struct{ store, capability, acting, listed bool }

func (f *fixture) consumersOf(t *testing.T, accountID int64, storeID int64) consumers {
	t.Helper()
	ctx := context.Background()
	s, err := f.seller.Store(ctx, storeID)
	must(t, err)
	statuses := seller.CapabilitiesOf(s)
	missing := false
	for _, st := range statuses {
		if slices.Contains(st.Missing, seller.RequirementNotSuspended) {
			missing = true
		}
	}
	_, actingErr := f.seller.ActingStore(ctx, accountID, seller.CapProductManage)
	yes := true
	page, err := f.seller.AdminStores(ctx, seller.StoreListInput{Suspended: &yes, PageSize: 100})
	must(t, err)
	listed := false
	for _, item := range page.Items {
		listed = listed || item.Store.StoreID == storeID
	}
	return consumers{store: s.Suspended(), capability: missing, acting: apperr.KindOf(actingErr) == apperr.KindPermissionDenied, listed: listed}
}

func (f *fixture) wantSuspended(t *testing.T, label string, accountID, storeID int64, want bool) {
	t.Helper()
	got := f.consumersOf(t, accountID, storeID)
	if got != (consumers{want, want, want, want}) {
		t.Fatalf("%s：停權的消費者要一起是 %v：%+v", label, want, got)
	}
}

func TestEffectiveMeasuresAndStateAgreeAtTheBoundaries(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, s := f.open(t)
	_, risk := f.open(t)
	created := f.now
	ends := created.Add(time.Hour)
	m := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	open := f.riskSuspend(t, risk.StoreID)
	us := time.Microsecond
	for _, c := range []struct {
		name string
		at   time.Time
		want bool
	}{
		{"尚未開始", created.Add(-us), false}, {"開始的那一刻", created, true}, {"開始後 1µs", created.Add(us), true},
		{"結束前 1µs", ends.Add(-us), true}, {"結束的那一刻", ends, false}, {"結束後 1µs", ends.Add(us), false},
	} {
		f.now = c.at
		if got := f.isSuspended(t, s.StoreID); got != c.want {
			t.Errorf("%s：Store.Suspended=%v，預期 %v", c.name, got, c.want)
		}
		if state := f.measureOf(t, m.ID).State; (state == StateActive) != c.want {
			t.Errorf("%s：State=%s，預期 active=%v", c.name, state, c.want)
		}
		if state := f.measureOf(t, open.ID).State; c.at.After(created) || c.at.Equal(created) {
			if state != StateActive || !f.isSuspended(t, risk.StoreID) {
				t.Errorf("%s：沒有固定期間的 RISK 要一直生效：%s", c.name, state)
			}
		}
	}
	f.now = created.Add(us)
	f.endRisk(t, open)
	if f.isSuspended(t, risk.StoreID) || f.measureOf(t, open.ID).State != StateEnded {
		t.Fatal("結束之後不生效")
	}
}

func TestSuspensionStateChangesTogetherEverywhere(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	f.wantSuspended(t, "沒有措施", accountID, s.StoreID, false)

	risk := f.riskSuspend(t, s.StoreID)
	f.wantSuspended(t, "RISK 停權", accountID, s.StoreID, true)
	f.endRisk(t, risk)
	f.wantSuspended(t, "結束 RISK", accountID, s.StoreID, false)

	ends := f.now.Add(2 * time.Hour)
	m := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	f.wantSuspended(t, "認定停權", accountID, s.StoreID, true)
	shorter := f.now.Add(30 * time.Minute)
	m, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: m.Version, ChangeEndsAt: true, EndsAt: &shorter})
	must(t, err)
	f.wantSuspended(t, "縮短到未來", accountID, s.StoreID, true)
	f.now = shorter.Add(time.Minute)
	f.wantSuspended(t, "縮短的結束時間過了", accountID, s.StoreID, false)

	f.now = f.now.Add(time.Hour)
	second := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, ptr(f.now.Add(48*time.Hour)))
	f.wantSuspended(t, "第二個認定停權", accountID, s.StoreID, true)
	_, err = f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: second.ID, ExpectedVersion: second.Version, AdminID: 7, Reason: RevokeAdminCorrection})
	must(t, err)
	f.wantSuspended(t, "撤銷", accountID, s.StoreID, false)
	_ = m
}

func TestThereIsNoSeparateSuspensionsTable(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	if n := f.countRows(t, "SELECT count(*) FROM information_schema.tables WHERE table_schema IN ('seller', 'moderation') AND table_name IN ('suspensions', 'suspension_identities', 'violation_revisions', 'violation_notes', 'appeal_evidence')"); n != 0 {
		t.Fatalf("舊的處分表還在：%d", n)
	}
	if n := f.countRows(t, "SELECT count(*) FROM information_schema.columns WHERE table_schema = 'moderation' AND table_name = 'measures' AND column_name IN ('suspended', 'lifted_at', 'effective')"); n != 0 {
		t.Fatalf("措施不存推導出來的效果（ends_at 是賣家看得到的結束時間的目前值，不是推導的效果）：%d", n)
	}
}

func TestTwoRiskMeasuresOnOneAccountBothSucceedAndShareOnePeriod(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	suspended := record[seller.StoreSuspended](f)
	unsuspended := record[seller.StoreUnsuspended](f)
	accountID, s := f.open(t)
	first := f.riskSuspend(t, s.StoreID)
	second := f.riskSuspend(t, s.StoreID)
	if first.ID == second.ID || len(suspended.all()) != 1 || f.openSuspensions(t) != 1 {
		t.Fatalf("兩個 RISK 停權：events=%d open=%d", len(suspended.all()), f.openSuspensions(t))
	}
	f.endRisk(t, first)
	f.wantSuspended(t, "還有一個 RISK", accountID, s.StoreID, true)
	if len(unsuspended.all()) != 0 {
		t.Fatalf("還有生效中的措施就不能恢復：%+v", unsuspended.all())
	}
	f.endRisk(t, second)
	f.wantSuspended(t, "全部結束", accountID, s.StoreID, false)
	if got := unsuspended.all(); len(got) != 1 || got[0].SuspensionID != suspended.all()[0].SuspensionID || f.openSuspensions(t) != 0 {
		t.Fatalf("StoreUnsuspended 只發一次、帶同一段期間：%+v", got)
	}
}

func TestMeasureSchemaConstraints(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s, m := f.appealable(t)
	f.appeal(t, accountID, m, "誤判")
	request := f.measureOf(t, m.ID).Appeal().ID
	for name, sql := range map[string]string{
		"接受不附理由":      "UPDATE moderation.measure_requests SET state = 'ACCEPTED', decided_by_admin_id = 1, decided_at = now() WHERE id = $1",
		"駁回不附理由":      "UPDATE moderation.measure_requests SET state = 'REJECTED', decided_by_admin_id = 1, decided_at = now() WHERE id = $1",
		"接受附空白理由":     "UPDATE moderation.measure_requests SET state = 'ACCEPTED', decision_reason = '', decided_by_admin_id = 1, decided_at = now() WHERE id = $1",
		"結案帶理由":       "UPDATE moderation.measure_requests SET state = 'CLOSED', close_cause = 'REVOKED', decision_reason = 'x', decided_by_admin_id = 1, decided_at = now() WHERE id = $1",
		"待處理卻已有裁定者":   "UPDATE moderation.measure_requests SET decided_by_admin_id = 1 WHERE id = $1",
		"不認得的狀態":      "UPDATE moderation.measure_requests SET state = 'WITHDRAWN' WHERE id = $1",
		"第二筆待處理的請求":   "INSERT INTO moderation.measure_requests (id, measure_id, kind, state, reason, revision, submitted_at, basis) SELECT uuidv7(), measure_id, kind, 'PENDING', 'x', revision, submitted_at, basis FROM moderation.measure_requests WHERE id = $1",
		"第二次申訴":       "INSERT INTO moderation.measure_requests (id, measure_id, kind, state, reason, revision, submitted_at, decision_reason, decided_by_admin_id, decided_at, basis) SELECT uuidv7(), measure_id, kind, 'REJECTED', 'x', revision, submitted_at, 'x', 1, submitted_at, basis FROM moderation.measure_requests WHERE id = $1",
		"RISK 沒有複審期限": "UPDATE moderation.measures SET basis = 'RISK', risk_ground = 'FRAUD', lead_finding_id = NULL, review_by = NULL WHERE id = $1",
		"撤銷沒有原因":      "UPDATE moderation.measures SET status = 'REVOKED' WHERE id = $1",
		"不認得的撤銷原因":    "UPDATE moderation.measures SET status = 'REVOKED', revoked_reason = 'WHATEVER', revoked_by_admin_id = 1, revoked_at = now() WHERE id = $1",
	} {
		id := any(request)
		if name == "RISK 沒有複審期限" || name == "撤銷沒有原因" || name == "不認得的撤銷原因" {
			id = m.ID
		}
		if _, err := f.db.Conn(ctx).Exec(ctx, sql, id); err == nil {
			t.Errorf("%s：資料庫不該接受", name)
		}
	}

	id := uuid.NewV7()
	tx, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `INSERT INTO moderation.measures (id, account_id, store_id, kind, basis, lead_finding_id, statement, current_revision, created_by_admin_id, created_at, updated_at, starts_at)
		VALUES ($1, $4, $2, 'WARNING', 'VIOLATION', $3, 'x', 1, 1, now(), now(), now())`, id, s.StoreID, m.Findings[0].ID, accountID)
	must(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO moderation.measure_revisions (measure_id, revision, statement, admin_id, created_at) VALUES ($1, 1, 'x', 1, now())`, id)
	must(t, err)
	if err := tx.Commit(ctx); err == nil {
		t.Fatal("沒有 measure_findings 的 VIOLATION 措施必須在 commit 時失敗")
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO moderation.measures (id, account_id, store_id, kind, basis, risk_ground, review_by, statement, current_revision, created_by_admin_id, created_at, updated_at, starts_at)
		VALUES ($1, $3, $2, 'WARNING', 'RISK', 'FRAUD', now() + interval '1 day', 'x', 1, 1, now(), now(), now())`, uuid.NewV7(), s.StoreID, accountID); err == nil {
		t.Fatal("警告不能依據風險類型")
	}
	endsInFuture := time.Now().Add(24 * time.Hour)
	for name, c := range map[string]struct {
		kind string
		ends *time.Time
	}{
		"警告有結束時間":       {"WARNING", &endsInFuture},
		"依據認定的停權沒有結束時間": {"SUSPENSION", nil},
	} {
		_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO moderation.measures (id, account_id, store_id, kind, basis, lead_finding_id, statement, ends_at, current_revision, created_by_admin_id, created_at, updated_at, starts_at)
			VALUES ($1, $3, $2, $4, 'VIOLATION', $5, 'x', $6, 1, 1, now(), now(), now())`, uuid.NewV7(), s.StoreID, accountID, c.kind, uuid.NewV7(), c.ends)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.ConstraintName != "measures_period_check" {
			t.Errorf("%s：要被 measures_period_check 擋下：%v", name, err)
		}
	}
	for name, statement := range map[string]string{"理由是空字串": "", "理由超過 2000 字": strings.Repeat("字", 2001)} {
		_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO moderation.measures (id, account_id, store_id, kind, basis, lead_finding_id, statement, current_revision, created_by_admin_id, created_at, updated_at, starts_at)
			VALUES ($1, $3, $2, 'WARNING', 'VIOLATION', $4, $5, 1, 1, now(), now(), now())`, uuid.NewV7(), s.StoreID, accountID, uuid.NewV7(), statement)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.ConstraintName != "measures_statement_check" {
			t.Errorf("%s：要被 measures_statement_check 擋下：%v", name, err)
		}
	}
	tx, err = f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `INSERT INTO moderation.violations (id, store_id, account_id, category, severity, origin_measure_id, created_by_admin_id, created_at, updated_at)
		VALUES (uuidv7(), $1, $2, 'FRAUD', 'LOW', uuidv7(), 1, now(), now())`, s.StoreID, accountID)
	must(t, err)
	if err := tx.Commit(ctx); err == nil {
		t.Fatal("沒有建立它的措施的認定必須在 commit 時失敗")
	}
}

func TestSystemMeasureSchemaAcceptsAutomatedContentMatch(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	origin := f.takedownTargetsWithCategory(t, s.StoreID, targetsOf([]contentkind.ContentRef{{Kind: contentkind.Post, ID: uuid.NewV7()}}), policy.Harassment)
	measureID := uuid.NewV7()
	eventID := uuid.NewV7()
	now := f.now
	tx, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `INSERT INTO moderation.measures (
		id, account_id, store_id, kind, basis, lead_finding_id, statement, starts_at, current_revision,
		derived_from_measure_id, derivation, request_id, request_hash, created_by_admin_id, system_cause, automated_detection, automated_decision, created_at, updated_at
	) VALUES ($1, $2, $3, 'CONTENT_TAKEDOWN', 'CONTRACT', NULL, 'x', $4, 1, $5, 'CONTENT_MATCH', $6, $7, NULL, 'CONTENT_MATCH', TRUE, 'FULLY', $4, $4)`,
		measureID, s.AccountID, s.StoreID, now, origin.ID, eventID, make([]byte, 32))
	must(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO moderation.measure_revisions (measure_id, revision, statement, system_cause, created_at) VALUES ($1, 1, 'x', 'CONTENT_MATCH', $2)`, measureID, now)
	must(t, err)
	must(t, tx.Commit(ctx))
	var valid bool
	must(t, f.db.Conn(ctx).QueryRow(ctx, `SELECT created_by_admin_id IS NULL AND system_cause = 'CONTENT_MATCH' AND automated_detection AND automated_decision = 'FULLY' AND basis = 'CONTRACT' AND lead_finding_id IS NULL AND derived_from_measure_id = $2 FROM moderation.measures WHERE id = $1`, measureID, origin.ID).Scan(&valid))
	if !valid {
		t.Fatal("CONTENT_MATCH 系統措施必須是全自動決策且沒有管理員作者")
	}
}

func TestSystemMeasureCannotUseAutomatedDecisionNot(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	root := f.takedown(t, s.StoreID, []contentkind.ContentRef{{Kind: contentkind.Post, ID: uuid.NewV7()}})
	input := CreateContentMatchMeasureInput{
		MatchEventID: uuid.NewV7(), StoreID: s.StoreID, Statement: "比對命中",
		DerivedFromMeasureID: root.ID, Takedown: ContentTakedown{Contents: targetsOf([]contentkind.ContentRef{{Kind: contentkind.Post, ID: uuid.NewV7()}})},
	}
	var result CreateMeasureResult
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		var err error
		result, err = f.module.CreateContentMatchMeasureInTx(ctx, input)
		return err
	}))
	f.wantViolates(t, "系統措施不能標記為非自動決策", "measures_automated_check", "UPDATE moderation.measures SET automated_decision = 'NOT' WHERE id = $1", result.Measure.ID)
}

func TestRevokerChecksRequireExactlyOneActor(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, s := f.open(t)
	measure := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	f.wantViolates(t, "措施撤銷必須有一個撤銷者", "measures_revoked_check", "UPDATE moderation.measures SET status = 'REVOKED', revoked_reason = 'OTHER', revoked_at = created_at, revoked_by_admin_id = NULL, revoked_by_system_cause = NULL WHERE id = $1", measure.ID)
	f.wantViolates(t, "認定撤銷必須有一個撤銷者", "violations_revoked_check", "UPDATE moderation.violations SET status = 'REVOKED', revoked_reason = 'OTHER', revoked_at = created_at, revoked_by_admin_id = NULL, revoked_by_system_cause = NULL WHERE id = $1", measure.Findings[0].ID)
}

func TestSystemActorCanRevokeMeasureWithPendingRequest(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	measure := f.riskMeasure(t, s.StoreID, nil)
	var err error
	measure, err = f.module.RequestRemediation(ctx, RequestRemediationInput{
		AccountID: accountID, MeasureID: measure.ID, ExpectedVersion: measure.SellerVersion(), Reason: "已完成改善",
	})
	must(t, err)
	actor := MeasureActor{SystemCause: ptr(MeasureSystemCauseContentMatch)}
	revoked, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test",
		MeasureID: measure.ID, Revoker: actor, ExpectedVersion: measure.Version, Reason: RevokeOther,
	})
	must(t, err)
	if revoked.RevokedBy.SystemCause == nil || *revoked.RevokedBy.SystemCause != MeasureSystemCauseContentMatch {
		t.Fatalf("system revoke actor was not saved: %+v", revoked.RevokedBy)
	}
	if len(revoked.Requests) != 1 || revoked.Requests[0].CloseCause == nil || *revoked.Requests[0].CloseCause != CloseCauseRevoked ||
		revoked.Requests[0].Decider == nil || revoked.Requests[0].Decider.SystemCause == nil || *revoked.Requests[0].Decider.SystemCause != MeasureSystemCauseContentMatch {
		t.Fatalf("revoked request did not inherit its measure actor: %+v", revoked.Requests)
	}
}

func TestMeasureOnClosedStintIsRejected(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	ends := f.now.Add(24 * time.Hour)
	review := f.now.Add(24 * time.Hour)
	for name, in := range map[string]CreateMeasureInput{
		"警告": f.warningFrom(s.StoreID),
		"認定停權": {Action: "test", AdminID: 7, StoreID: s.StoreID, Kind: MeasureSuspension, Statement: "y", Note: "x", EndsAt: &ends,
			Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityHigh}}},
		"RISK 停權": {Action: "test", AdminID: 7, StoreID: s.StoreID, Kind: MeasureSuspension, Statement: "y", Note: "x", ReviewBy: &review, Risk: &RiskBasis{Ground: seller.RiskFraud}},
	} {
		if _, err := f.module.CreateMeasure(ctx, in); apperr.KindOf(err) != apperr.KindFailedPrecondition || !strings.Contains(errsentence.Of(err), seller.StoreActionUnavailableText(seller.StoreReasonStoreClosed, seller.StoreActionCreateMeasure).String()) {
			t.Fatalf("%s on a closed stint: %v", name, err)
		}
	}
	if f.countRows(t, "SELECT count(*) FROM moderation.violations")+f.countRows(t, "SELECT count(*) FROM moderation.measures") != 0 {
		t.Fatal("measure written on a closed stint")
	}
}

func TestCreateMeasureValidates(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	_, other := f.open(t)
	past, future, far := f.now.Add(-time.Hour), f.now.Add(time.Hour), f.now.Add(31*24*time.Hour)
	week := f.now.Add(7 * 24 * time.Hour)
	foreign := f.buyerReport(t, other.StoreID, 5, policy.Fraud).Report
	finding := &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityLow}}
	risk := &RiskBasis{Ground: seller.RiskFraud}
	_, otherAccountFinding := f.open(t)
	foreignMeasure := f.violate(t, otherAccountFinding.StoreID, SeverityLow, MeasureWarning, nil)
	for name, in := range map[string]CreateMeasureInput{
		"認定停權沒有結束時間":     {Action: "test", Kind: MeasureSuspension, Violation: finding},
		"結束時間在過去":        {Action: "test", Kind: MeasureSuspension, Violation: finding, EndsAt: &past},
		"警告設結束時間":        {Action: "test", Kind: MeasureWarning, Violation: finding, EndsAt: &future},
		"不認得的種類":         {Action: "test", Kind: "FINE", Violation: finding},
		"沒有依據":           {Action: "test", Kind: MeasureWarning},
		"兩種依據":           {Action: "test", Kind: MeasureSuspension, Violation: finding, Risk: risk, ReviewBy: &week, EndsAt: &future},
		"認定沒有任何一筆":       {Action: "test", Kind: MeasureWarning, Violation: &ViolationBasis{}},
		"不認得的類別":         {Action: "test", Kind: MeasureWarning, Violation: &ViolationBasis{Finding: &NewFinding{Category: "X", Severity: SeverityLow}}},
		"不認得的嚴重度":        {Action: "test", Kind: MeasureWarning, Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: "X"}}},
		"店家措施新增其他認定":     {Action: "test", Kind: MeasureWarning, Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Other, Severity: SeverityLow}}},
		"引用別的帳號的認定":      {Action: "test", Kind: MeasureWarning, Violation: &ViolationBasis{CitedFindingIDs: []uuid.UUID{foreignMeasure.Findings[0].ID}}},
		"引用不存在的認定":       {Action: "test", Kind: MeasureWarning, Violation: &ViolationBasis{CitedFindingIDs: []uuid.UUID{uuid.NewV7()}}},
		"重複引用":           {Action: "test", Kind: MeasureWarning, Violation: &ViolationBasis{CitedFindingIDs: []uuid.UUID{foreignMeasure.Findings[0].ID, foreignMeasure.Findings[0].ID}}},
		"來源通報是別的店家的":     {Action: "test", Kind: MeasureWarning, Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityLow, SourceReportIDs: []uuid.UUID{foreign.ID}}}},
		"RISK 缺複審期限":     {Action: "test", Kind: MeasureSuspension, Risk: risk},
		"RISK 複審期限在過去":   {Action: "test", Kind: MeasureSuspension, Risk: risk, ReviewBy: &past},
		"RISK 複審期限超過三十天": {Action: "test", Kind: MeasureSuspension, Risk: risk, ReviewBy: &far},
		"RISK 是警告":       {Action: "test", Kind: MeasureWarning, Risk: risk, ReviewBy: &week},
		"RISK 結束時間在過去":   {Action: "test", Kind: MeasureSuspension, Risk: risk, ReviewBy: &week, EndsAt: &past},
		"不認得的風險類型":       {Action: "test", Kind: MeasureSuspension, Risk: &RiskBasis{Ground: "X"}, ReviewBy: &week},
		"認定依據帶複審期限":      {Action: "test", Kind: MeasureWarning, Violation: finding, ReviewBy: &week},
	} {
		in.StoreID, in.Statement, in.Note, in.AdminID = s.StoreID, "y", "x", 7
		if _, err := f.module.CreateMeasure(ctx, in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v", name, err)
		}
	}
	missing := func(mut func(*CreateMeasureInput)) error {
		in := f.warningFrom(s.StoreID)
		mut(&in)
		_, err := f.module.CreateMeasure(ctx, in)
		return err
	}
	for name, mut := range map[string]func(*CreateMeasureInput){
		"沒有給賣家的理由": func(in *CreateMeasureInput) { in.Statement = " " },
		"沒有第一則註記":  func(in *CreateMeasureInput) { in.Note = "" },
		"沒有管理員":    func(in *CreateMeasureInput) { in.AdminID = 0 },
		"沒有店家":     func(in *CreateMeasureInput) { in.StoreID = 0 },
	} {
		if err := missing(mut); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v", name, err)
		}
	}
	own := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: own.ID, ExpectedVersion: own.Version, AdminID: 7, Reason: RevokeAdminCorrection, RevokeFindings: true})
	must(t, err)
	in := f.warningFrom(s.StoreID)
	in.Violation = &ViolationBasis{CitedFindingIDs: []uuid.UUID{own.Findings[0].ID}}
	if _, err := f.module.CreateMeasure(ctx, in); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Errorf("引用已撤銷的認定：%v", err)
	}
}

func TestEscalationThirdMediumWithinNinetyDays(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	old := f.violate(t, s.StoreID, SeverityMedium, MeasureWarning, nil)
	f.now = f.now.Add(91 * 24 * time.Hour)
	revoked := f.violate(t, s.StoreID, SeverityMedium, MeasureWarning, nil)
	_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: revoked.ID, ExpectedVersion: revoked.Version, AdminID: 7, Reason: RevokeAdminCorrection, RevokeFindings: true})
	must(t, err)
	first := f.violate(t, s.StoreID, SeverityMedium, MeasureWarning, nil)
	second := f.violate(t, s.StoreID, SeverityMedium, MeasureWarning, nil)
	third := f.violate(t, s.StoreID, SeverityMedium, MeasureWarning, nil)
	fourth := f.violate(t, s.StoreID, SeverityMedium, MeasureWarning, nil)
	for _, m := range []Measure{old, first, second} {
		if m.Findings[0].EscalatedFrom != nil {
			t.Fatalf("escalated too early: %+v", m.Findings[0])
		}
	}
	for _, m := range []Measure{third, fourth} {
		if v := m.Findings[0]; v.Severity != SeverityHigh || v.EscalatedFrom == nil || *v.EscalatedFrom != SeverityMedium {
			t.Fatalf("third medium in 90 days must become high: %+v", v)
		}
	}
	if low := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil); low.Findings[0].EscalatedFrom != nil {
		t.Fatal("only MEDIUM escalates")
	}
}

func TestEscalationCountsTheAccountAcrossStints(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, a := f.open(t)
	f.violate(t, a.StoreID, SeverityMedium, MeasureWarning, nil)
	f.violate(t, a.StoreID, SeverityMedium, MeasureWarning, nil)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	b, err := f.seller.Apply(ctx, validApply(accountID))
	must(t, err)
	third := f.violate(t, b.StoreID, SeverityMedium, MeasureWarning, nil)
	if v := third.Findings[0]; v.Severity != SeverityHigh || v.EscalatedFrom == nil || v.AccountID != accountID || v.StoreID != b.StoreID {
		t.Fatalf("關店重開不能讓升級歸零：%+v", v)
	}
	_, other := f.open(t)
	if m := f.violate(t, other.StoreID, SeverityMedium, MeasureWarning, nil); m.Findings[0].EscalatedFrom != nil {
		t.Fatal("別的帳號的累計不能算進來")
	}
}

func TestEscalationIsSerialisedByTheAccountLock(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	f.violate(t, s.StoreID, SeverityMedium, MeasureWarning, nil)
	tx, err := f.db.Pool().Begin(ctx)
	must(t, err)
	_, err = tx.Exec(ctx, "SELECT 1 FROM seller.stores WHERE store_id=$1 FOR UPDATE", s.StoreID)
	must(t, err)
	results := make(chan CreateMeasureResult, 2)
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			in := f.warningFrom(s.StoreID)
			in.Violation.Finding.Severity = SeverityMedium
			r, err := f.module.CreateMeasure(ctx, in)
			results <- r
			errs <- err
		}()
	}
	f.waitForLockWaiters(t, 2)
	must(t, tx.Rollback(ctx))
	escalated := 0
	for range 2 {
		must(t, <-errs)
		if (<-results).Measure.Findings[0].EscalatedFrom != nil {
			escalated++
		}
	}
	if escalated != 1 {
		t.Fatalf("escalated %d of the 2nd and 3rd MEDIUM; want exactly 1", escalated)
	}
}

func TestCreateMeasureRequestIDIsIdempotent(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	created := record[MeasureCreated](f)
	suspended := record[seller.StoreSuspended](f)
	accountID, s := f.open(t)
	review := f.now.Add(7 * 24 * time.Hour)
	requestID := uuid.New()
	in := CreateMeasureInput{Action: "test",
		AdminID: 7, RequestID: &requestID, StoreID: s.StoreID, Kind: MeasureSuspension, Statement: "疑似詐欺", Note: "內部", ReviewBy: &review,
		Risk: &RiskBasis{Ground: seller.RiskFraud},
	}
	first, err := f.module.CreateMeasure(ctx, in)
	must(t, err)
	if first.Replayed {
		t.Fatal("第一次不是重送")
	}

	nano := review.Add(300 * time.Nanosecond)
	same := in
	same.ReviewBy = &nano
	again, err := f.module.CreateMeasure(ctx, same)
	must(t, err)
	if !again.Replayed || again.Measure.ID != first.Measure.ID || again.Measure.Version != first.Measure.Version {
		t.Fatalf("重送要回傳原本的措施：%+v", again)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measures"); n != 1 || len(created.all()) != 1 || len(suspended.all()) != 1 {
		t.Fatalf("measures=%d created=%d suspended=%d", n, len(created.all()), len(suspended.all()))
	}

	statement := "改過的理由"
	updated, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: first.Measure.ID, AdminID: 8, ExpectedVersion: first.Measure.Version, Statement: &statement})
	must(t, err)
	if r, err := f.module.CreateMeasure(ctx, in); err != nil || !r.Replayed || r.Measure.Version != updated.Version || r.Measure.Statement != statement {
		t.Fatalf("重送回傳目前的狀態：%+v err=%v", r, err)
	}

	_, err = sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	if r, err := f.module.CreateMeasure(ctx, in); err != nil || !r.Replayed || r.Measure.ID != first.Measure.ID {
		t.Fatalf("關店之後重送：%+v err=%v", r, err)
	}
	f.now = f.now.Add(40 * 24 * time.Hour)
	if r, err := f.module.CreateMeasure(ctx, in); err != nil || !r.Replayed || r.Measure.ID != first.Measure.ID {
		t.Fatalf("複審期限過了之後重送：%+v err=%v", r, err)
	}
	noID := in
	noID.RequestID = nil
	if _, err := f.module.CreateMeasure(ctx, noID); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("沒有 request_id 的請求照常驗證：%v", err)
	}

	different := in
	different.Statement = "不一樣的理由"
	_, err = f.module.CreateMeasure(ctx, different)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != "RequestID" {
		t.Fatalf("同 id 不同內容：%v", err)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measures"); n != 1 {
		t.Fatalf("measures=%d", n)
	}
}

func TestCreateMeasureRequestIDIsScopedToTheAdminAndFailuresLeaveNoRecord(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	requestID := uuid.New()
	in := f.warningFrom(s.StoreID)
	in.RequestID = &requestID
	invalid := in
	invalid.Statement = " "
	if _, err := f.module.CreateMeasure(ctx, invalid); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("invalid: %v", err)
	}
	if f.countRows(t, "SELECT count(*) FROM moderation.measures WHERE request_id IS NOT NULL") != 0 {
		t.Fatal("驗證失敗不能留下 request_id")
	}
	a, err := f.module.CreateMeasure(ctx, in)
	must(t, err)
	other := in
	other.AdminID = 8
	b, err := f.module.CreateMeasure(ctx, other)
	must(t, err)
	if a.Measure.ID == b.Measure.ID || b.Replayed || f.countRows(t, "SELECT count(*) FROM moderation.measures") != 2 {
		t.Fatalf("另一位管理員用同 id 要各自建立：%+v %+v", a, b)
	}
}

func TestConcurrentCreateMeasureWithTheSameRequestIDWritesOneRow(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	requestID := uuid.New()
	tx, err := f.db.Pool().Begin(ctx)
	must(t, err)
	_, err = tx.Exec(ctx, "SELECT 1 FROM seller.stores WHERE store_id=$1 FOR UPDATE", s.StoreID)
	must(t, err)
	results := make(chan CreateMeasureResult, 2)
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			in := f.warningFrom(s.StoreID)
			in.RequestID = &requestID
			r, err := f.module.CreateMeasure(ctx, in)
			results <- r
			errs <- err
		}()
	}
	f.waitForLockWaiters(t, 2)
	must(t, tx.Rollback(ctx))
	replayed := 0
	ids := map[uuid.UUID]bool{}
	for range 2 {
		must(t, <-errs)
		r := <-results
		ids[r.Measure.ID] = true
		if r.Replayed {
			replayed++
		}
	}
	if f.countRows(t, "SELECT count(*) FROM moderation.measures") != 1 || len(ids) != 1 || replayed != 1 {
		t.Fatalf("rows=%d ids=%v replayed=%d", f.countRows(t, "SELECT count(*) FROM moderation.measures"), ids, replayed)
	}
}

func (f *fixture) cascadeWorld(t *testing.T) (accountID int64, s seller.Store, m1, m2 Measure) {
	t.Helper()
	accountID, s = f.open(t)
	ends := f.now.Add(30 * 24 * time.Hour)
	m1 = f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	r, err := f.module.CreateMeasure(context.Background(), CreateMeasureInput{Action: "test",
		AdminID: 7, StoreID: s.StoreID, Kind: MeasureSuspension, Statement: "加重", Note: "內部", EndsAt: &ends,
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityHigh}, CitedFindingIDs: []uuid.UUID{m1.Findings[0].ID}},
	})
	must(t, err)
	m2 = r.Measure
	if len(m2.Findings) != 2 || m2.Findings[1].ID != m1.Findings[0].ID || m2.Findings[0].OriginMeasureID != m2.ID {
		t.Fatalf("m2 的依據：新的認定第一、引用的第二：%+v", m2.Findings)
	}
	return accountID, s, m1, m2
}

func TestSuspensionCanCiteAnEnforcedCounterfeitFinding(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	originInput := f.warningFrom(s.StoreID)
	originInput.Violation.Finding.Category = policy.Counterfeit
	origin, err := f.module.CreateMeasure(ctx, originInput)
	must(t, err)
	status, _ := f.findingStatus(t, origin.Measure.Findings[0].ID)
	if origin.Measure.Status != MeasureStatusEnforced || status != ViolationStatusEnforced {
		t.Fatalf("COUNTERFEIT 認定要是已執行：%+v", origin.Measure)
	}
	ends := f.now.Add(30 * 24 * time.Hour)
	suspension, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
		AdminID: 7, StoreID: s.StoreID, Kind: MeasureSuspension, Statement: "累犯", Note: "內部紀錄", EndsAt: &ends,
		Violation: &ViolationBasis{CitedFindingIDs: []uuid.UUID{origin.Measure.Findings[0].ID}},
	})
	must(t, err)
	if len(suspension.Measure.Findings) != 1 || suspension.Measure.Findings[0].ID != origin.Measure.Findings[0].ID || suspension.Measure.Findings[0].Category != policy.Counterfeit {
		t.Fatalf("停權要成功引用已執行的 COUNTERFEIT 認定：%+v", suspension.Measure.Findings)
	}
}

func (f *fixture) findingStatus(t *testing.T, id uuid.UUID) (ViolationStatus, *RevokeReason) {
	t.Helper()
	v, err := f.module.Violation(context.Background(), id)
	must(t, err)
	return v.Status, v.RevokedReason
}

func (f *fixture) assertMeasureInvariants(t *testing.T) {
	t.Helper()
	for name, query := range map[string]string{
		"接受申訴 ⇔ APPEAL_ACCEPTED": `SELECT count(*) FROM moderation.measures m
			WHERE EXISTS (SELECT 1 FROM moderation.measure_requests r WHERE r.measure_id = m.id AND r.kind = 'APPEAL' AND r.state = 'ACCEPTED') <> (m.revoked_reason IS NOT DISTINCT FROM 'APPEAL_ACCEPTED')`,
		"接受補正 ⇒ 措施未撤銷、已結束": `SELECT count(*) FROM moderation.measures m WHERE EXISTS (SELECT 1 FROM moderation.measure_requests r WHERE r.measure_id = m.id AND r.kind = 'REMEDIATION' AND r.state = 'ACCEPTED')
			AND (m.status <> 'ENFORCED' OR m.ends_at IS NULL)`,
		"CASCADED measures 帶根措施":   `SELECT count(*) FROM moderation.measures WHERE revoked_reason = 'CASCADED' AND revoked_cascade_from_measure_id IS NULL`,
		"CASCADED violations 帶根措施": `SELECT count(*) FROM moderation.violations WHERE revoked_reason = 'CASCADED' AND revoked_cascade_from_measure_id IS NULL`,
		"撤銷的措施沒有待處理的請求": `SELECT count(*) FROM moderation.measures m WHERE m.status = 'REVOKED'
			AND EXISTS (SELECT 1 FROM moderation.measure_requests r WHERE r.measure_id = m.id AND r.state = 'PENDING')`,
	} {
		if n := f.countRows(t, query); n != 0 {
			t.Errorf("不變量被破壞（%s）：%d", name, n)
		}
	}
}

func TestAcceptingAnAppealWithRevokeFindingsRevokesTheMeasuresThatCiteTheFinding(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	unsuspended := record[seller.StoreUnsuspended](f)
	revokedEvents := record[MeasureRevoked](f)
	accountID, s, m1, m2 := f.cascadeWorld(t)
	m3Input := f.warningFrom(s.StoreID)
	m3Input.Violation.CitedFindingIDs = []uuid.UUID{m2.Findings[0].ID}
	m3Result, err := f.module.CreateMeasure(ctx, m3Input)
	must(t, err)
	m3 := m3Result.Measure
	f.appeal(t, accountID, m1, "誤判")
	admin := f.measureOf(t, m1.ID)
	accepted, err := decideMeasureAppeal(ctx, f.module, m1.ID, DecideAppealInput{Action: "test",
		AdminID: 9, ExpectedVersion: admin.Version, Outcome: RequestAccepted, Reason: "查證不屬實", RevokeFindings: true,
	})
	must(t, err)
	if accepted.Status != MeasureStatusRevoked || *accepted.RevokedReason != RevokeAppealAccepted || accepted.Appeal().State != RequestAccepted {
		t.Fatalf("accepted=%+v", accepted)
	}
	cascaded := f.measureOf(t, m2.ID)
	if cascaded.Status != MeasureStatusRevoked || *cascaded.RevokedReason != RevokeCascaded || cascaded.RevokedBy.AdminID == nil || *cascaded.RevokedBy.AdminID != 9 || cascaded.State != StateRevoked ||
		cascaded.Version != m2.Version+1 {
		t.Fatalf("m2=%+v", cascaded)
	}
	if cascaded.RevokedCascadeFromMeasureID == nil || *cascaded.RevokedCascadeFromMeasureID != m1.ID {
		t.Fatalf("m2 cascade root=%v want %s", cascaded.RevokedCascadeFromMeasureID, m1.ID)
	}
	if status, reason := f.findingStatus(t, m1.Findings[0].ID); status != ViolationStatusRevoked || *reason != RevokeAppealAccepted {
		t.Fatalf("F=%s %v", status, reason)
	}
	for _, id := range []uuid.UUID{m2.Findings[0].ID, m3.Findings[0].ID} {
		finding, err := f.module.Violation(ctx, id)
		must(t, err)
		if finding.Status != ViolationStatusRevoked || finding.RevokedReason == nil || *finding.RevokedReason != RevokeCascaded ||
			finding.RevokedCascadeFromMeasureID == nil || *finding.RevokedCascadeFromMeasureID != m1.ID ||
			finding.RevokedBy.AdminID == nil || *finding.RevokedBy.AdminID != 9 {
			t.Fatalf("cascade finding=%+v root=%s", finding, m1.ID)
		}
	}
	cascadedThird := f.measureOf(t, m3.ID)
	if cascadedThird.Status != MeasureStatusRevoked || cascadedThird.RevokedReason == nil || *cascadedThird.RevokedReason != RevokeCascaded ||
		cascadedThird.RevokedCascadeFromMeasureID == nil || *cascadedThird.RevokedCascadeFromMeasureID != m1.ID {
		t.Fatalf("m3=%+v", cascadedThird)
	}
	if f.isSuspended(t, s.StoreID) {
		t.Fatal("兩個措施都撤銷了，效果要解除")
	}
	if got := unsuspended.all(); len(got) != 1 || f.openSuspensions(t) != 0 {
		t.Fatalf("StoreUnsuspended 只發一次：%+v", got)
	}
	reasons := map[uuid.UUID]RevokeReason{}
	for _, e := range revokedEvents.all() {
		reasons[e.MeasureID] = e.Reason
	}
	if len(revokedEvents.all()) != 3 || reasons[m1.ID] != RevokeAppealAccepted || reasons[m2.ID] != RevokeCascaded || reasons[m3.ID] != RevokeCascaded {
		t.Fatalf("MeasureRevoked=%+v", revokedEvents.all())
	}
	f.assertMeasureInvariants(t)
}

func TestCascadeClosesThePendingAppealOfTheRevokedMeasure(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	closed := record[MeasureRequestClosed](f)
	accountID, _, m1, m2 := f.cascadeWorld(t)
	f.appeal(t, accountID, m2, "我也要申訴")
	revoked, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: m1.ID, ExpectedVersion: m1.Version, AdminID: 9, Reason: RevokeAdminCorrection, RevokeFindings: true})
	must(t, err)
	if *revoked.RevokedReason != RevokeAdminCorrection {
		t.Fatalf("revoked=%+v", revoked)
	}
	got := f.measureOf(t, m2.ID)
	appeal := got.Appeal()
	if got.Status != MeasureStatusRevoked || *got.RevokedReason != RevokeCascaded || appeal.State != RequestClosed || appeal.DecisionReason != nil ||
		appeal.Decider == nil || appeal.Decider.AdminID == nil || *appeal.Decider.AdminID != 9 || appeal.DecidedAt == nil || got.CanDecideAppeal() || got.CanAppeal() {
		t.Fatalf("m2=%+v appeal=%+v", got, appeal)
	}
	if events := closed.all(); len(events) != 1 || events[0].MeasureID != m2.ID || events[0].RequestID != appeal.ID {
		t.Fatalf("MeasureRequestClosed=%+v", events)
	}
	f.assertMeasureInvariants(t)
}

func TestRevokeWithoutRevokeFindingsLeavesTheCitingMeasuresAlone(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s, m1, m2 := f.cascadeWorld(t)
	_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: m1.ID, ExpectedVersion: m1.Version, AdminID: 9, Reason: RevokeAdminCorrection})
	must(t, err)
	after := f.measureOf(t, m2.ID)
	if after.Status != MeasureStatusEnforced || after.Version != m2.Version || after.State != StateActive || !f.isSuspended(t, s.StoreID) {
		t.Fatalf("m2=%+v", after)
	}
	if status, _ := f.findingStatus(t, m1.Findings[0].ID); status != ViolationStatusEnforced {
		t.Fatalf("revoke_findings=false 時認定不動：%s", status)
	}
	_ = accountID
}

func TestRevokeInputRules(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	risk := f.riskSuspend(t, s.StoreID)
	warning := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	for name, in := range map[string]RevokeMeasureInput{
		"不認得的原因":        {Action: "test", MeasureID: warning.ID, ExpectedVersion: warning.Version, AdminID: 7, Reason: RevokeReason("99")},
		"沒有原因":          {Action: "test", MeasureID: warning.ID, ExpectedVersion: warning.Version, AdminID: 7},
		"接受申訴只由裁定寫入":    {Action: "test", MeasureID: warning.ID, ExpectedVersion: warning.Version, AdminID: 7, Reason: RevokeAppealAccepted},
		"連帶撤銷的原因不能手動選":  {Action: "test", MeasureID: warning.ID, ExpectedVersion: warning.Version, AdminID: 7, Reason: RevokeCascaded},
		"RISK 沒有可撤銷的認定": {Action: "test", MeasureID: risk.ID, ExpectedVersion: risk.Version, AdminID: 7, Reason: RevokeOther, RevokeFindings: true},
	} {
		if _, err := f.module.RevokeMeasure(ctx, in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v", name, err)
		}
	}
	if m := f.measureOf(t, warning.ID); m.Status != MeasureStatusEnforced || m.Version != warning.Version {
		t.Fatalf("被拒絕的撤銷不能寫入：%+v", m)
	}
	revoked, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: risk.ID, ExpectedVersion: risk.Version, AdminID: 7, Reason: RevokeOther})
	must(t, err)
	if _, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: risk.ID, ExpectedVersion: revoked.Version, AdminID: 7, Reason: RevokeOther}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("已撤銷：%v", err)
	}
	if _, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: uuid.NewV7(), ExpectedVersion: 1, AdminID: 7, Reason: RevokeOther}); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("不存在：%v", err)
	}
}

func TestUpdateRevokedMeasureIsRejectedEvenWhenNothingChanges(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	warning := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	revoked, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: warning.ID, ExpectedVersion: warning.Version, AdminID: 7, Reason: RevokeOther})
	must(t, err)
	same := revoked.Statement
	changed := "改過的理由"
	for name, in := range map[string]UpdateMeasureInput{
		"沒有任何改動":  {Action: "test", MeasureID: warning.ID, AdminID: 7, ExpectedVersion: revoked.Version, Statement: &same},
		"改給賣家的理由": {Action: "test", MeasureID: warning.ID, AdminID: 7, ExpectedVersion: revoked.Version, Statement: &changed},
	} {
		_, err := f.module.UpdateMeasure(ctx, in)
		if apperr.KindOf(err) != apperr.KindFailedPrecondition || err == nil || !strings.Contains(errsentence.Of(err), "已撤銷") {
			t.Errorf("%s：%v", name, err)
		}
	}
	if got := f.measureOf(t, warning.ID); got.Version != revoked.Version {
		t.Fatalf("被拒絕的修改不能寫入：version=%d→%d", revoked.Version, got.Version)
	}
}

func TestRevokeFindingsOnlyRevokesTheFindingsTheMeasureCreated(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, _, m1, m2 := f.cascadeWorld(t)
	_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: m2.ID, ExpectedVersion: m2.Version, AdminID: 9, Reason: RevokeExternalDecision, RevokeFindings: true})
	must(t, err)
	if status, reason := f.findingStatus(t, m2.Findings[0].ID); status != ViolationStatusRevoked || *reason != RevokeExternalDecision {
		t.Fatalf("G 是 M2 自己建立的，要撤銷：%s %v", status, reason)
	}
	if status, _ := f.findingStatus(t, m1.Findings[0].ID); status != ViolationStatusEnforced {
		t.Fatalf("F 是 M1 建立的，M2 引用而已，不能因為撤銷 M2 被撤銷：%s", status)
	}
	if m := f.measureOf(t, m1.ID); m.Status != MeasureStatusEnforced {
		t.Fatalf("m1=%+v", m)
	}
	f.assertMeasureInvariants(t)
}

func TestRevokeFindingsIsRejectedWhenTheMeasureOnlyCitesOthersFindings(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s, m1, m2 := f.cascadeWorld(t)
	ends := f.now.Add(30 * 24 * time.Hour)
	r, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
		AdminID: 7, StoreID: s.StoreID, Kind: MeasureSuspension, Statement: "只引用", Note: "內部", EndsAt: &ends,
		Violation: &ViolationBasis{CitedFindingIDs: []uuid.UUID{m1.Findings[0].ID}},
	})
	must(t, err)
	m3 := r.Measure
	if m3.Basis != BasisViolation || m3.CanRevokeFindings() || !m2.CanRevokeFindings() || !m1.CanRevokeFindings() {
		t.Fatalf("m3 只引用別人的認定：m3=%+v can(m1,m2)=%v %v", m3, m1.CanRevokeFindings(), m2.CanRevokeFindings())
	}
	if _, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: m3.ID, ExpectedVersion: m3.Version, AdminID: 9, Reason: RevokeOther, RevokeFindings: true}); apperr.KindOf(err) != apperr.KindInvalidInput || !slices.Equal(errField(err), []string{"RevokeFindings"}) {
		t.Fatalf("撤銷：%v %v", err, errField(err))
	}
	f.appeal(t, accountID, m3, "申訴")
	pending := f.measureOf(t, m3.ID)
	if _, err := decideMeasureAppeal(ctx, f.module, m3.ID, DecideAppealInput{Action: "test", ExpectedVersion: pending.Version, AdminID: 9, Outcome: RequestAccepted, Reason: "查證不屬實", RevokeFindings: true}); apperr.KindOf(err) != apperr.KindInvalidInput || !slices.Equal(errField(err), []string{"RevokeFindings"}) {
		t.Fatalf("接受申訴：%v %v", err, errField(err))
	}
	if after := f.measureOf(t, m3.ID); after.Status != MeasureStatusEnforced || after.Version != pending.Version {
		t.Fatalf("被拒絕的請求不能寫入：%+v", after)
	}
	if status, _ := f.findingStatus(t, m1.Findings[0].ID); status != ViolationStatusEnforced {
		t.Fatalf("別人建立的認定不動：%s", status)
	}
	if _, err := decideMeasureAppeal(ctx, f.module, m3.ID, DecideAppealInput{Action: "test", ExpectedVersion: pending.Version, AdminID: 9, Outcome: RequestAccepted, Reason: "查證不屬實"}); err != nil {
		t.Fatalf("不帶 revoke_findings 的接受照常：%v", err)
	}
	f.assertMeasureInvariants(t)
}

func TestCanFlagsMatchWhetherTheActionSucceeds(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	base := f.now
	type scenario struct {
		name  string
		clock time.Duration
		build func() (int64, Measure)
	}
	long := func() *time.Time { return ptr(base.Add(30 * 24 * time.Hour)) }
	violation := func(kind MeasureKind, ends *time.Time) func() (int64, Measure) {
		return func() (int64, Measure) {
			accountID, s := f.open(t)
			return accountID, f.violate(t, s.StoreID, SeverityHigh, kind, ends)
		}
	}
	risk := func(ends *time.Time) func() (int64, Measure) {
		return func() (int64, Measure) {
			accountID, s := f.open(t)
			review := base.Add(7 * 24 * time.Hour)
			r, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
				AdminID: 7, StoreID: s.StoreID, Kind: MeasureSuspension, Statement: "風險", Note: "n", ReviewBy: &review, EndsAt: ends,
				Risk: &RiskBasis{Ground: seller.RiskFraud},
			})
			must(t, err)
			return accountID, r.Measure
		}
	}
	termination := func(ground seller.TerminationGround) func() (int64, Measure) {
		return func() (int64, Measure) {
			accountID, s := f.open(t)
			return accountID, f.terminate(t, s.StoreID, ground)
		}
	}
	takedown := func() (int64, Measure) {
		accountID, s := f.open(t)
		return accountID, f.takedown(t, s.StoreID, takedownContents(2))
	}
	appealed := func(inner func() (int64, Measure)) func() (int64, Measure) {
		return func() (int64, Measure) {
			accountID, m := inner()
			f.appeal(t, accountID, m, "申訴")
			return accountID, f.measureOf(t, m.ID)
		}
	}
	rejected := func(inner func() (int64, Measure)) func() (int64, Measure) {
		return func() (int64, Measure) {
			accountID, m := appealed(inner)()
			_, err := decideMeasureAppeal(ctx, f.module, m.ID, DecideAppealInput{Action: "test", AdminID: 7, ExpectedVersion: m.Version, Outcome: RequestRejected, Reason: "不成立"})
			must(t, err)
			return accountID, f.measureOf(t, m.ID)
		}
	}
	short := func() *time.Time { return ptr(base.Add(time.Hour)) }
	remediating := func(inner func() (int64, Measure)) func() (int64, Measure) {
		return func() (int64, Measure) {
			accountID, m := inner()
			f.remediate(t, accountID, m.ID, "補正")
			return accountID, f.measureOf(t, m.ID)
		}
	}
	rejectedRemediation := func(inner func() (int64, Measure)) func() (int64, Measure) {
		return func() (int64, Measure) {
			accountID, m := remediating(inner)()
			_, err := f.decideRemediation(m.ID, 7, RequestRejected, "佐證不足")
			must(t, err)
			return accountID, f.measureOf(t, m.ID)
		}
	}
	inCooldown := func(inner func() (int64, Measure)) func() (int64, Measure) {
		return func() (int64, Measure) {
			accountID, m := inner()
			for i, kind := range []string{"REMEDIATION", "APPEAL", "REMEDIATION"} {
				_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO moderation.measure_requests (id, measure_id, kind, state, reason, revision, submitted_at, decision_reason, decided_by_admin_id, decided_at, basis)
					VALUES (uuidv7(), $1, $2, 'REJECTED', 'x', 1, $3, 'x', 7, $3, 'RISK')`, m.ID, kind, base.Add(-time.Duration(3-i)*time.Hour))
				must(t, err)
			}
			return accountID, f.measureOf(t, m.ID)
		}
	}
	scenarios := []scenario{
		{"警告", 0, violation(MeasureWarning, nil)},
		{"內容下架", 0, takedown},
		{"內容下架，申訴待裁定", 0, appealed(takedown)},
		{"內容下架，申訴已駁回", 0, rejected(takedown)},
		{"認定停權", 0, violation(MeasureSuspension, long())},
		{"認定停權，申訴待裁定", 0, appealed(violation(MeasureSuspension, long()))},
		{"認定停權，申訴已駁回", 0, rejected(violation(MeasureSuspension, long()))},
		{"風險停權，沒有固定期間", 0, risk(nil)},
		{"風險停權，沒有固定期間，申訴待裁定", 0, appealed(risk(nil))},
		{"風險停權，有結束時間", 0, risk(long())},
		{"風險停權，補正待處理", 0, remediating(risk(nil))},
		{"風險停權有結束時間，補正待處理", 0, remediating(risk(long()))},
		{"風險停權，補正已駁回", 0, rejectedRemediation(risk(nil))},
		{"風險停權，申訴已駁回", 0, rejected(risk(nil))},
		{"風險停權，三次駁回後冷卻中", 0, inCooldown(risk(nil))},
		{"預告終止，預定生效", 0, termination(seller.GroundNotice)},
		{"預告終止，預定生效，申訴待裁定", 0, appealed(termination(seller.GroundNotice))},
		{"預告終止，生效中", 721 * time.Hour, termination(seller.GroundNotice)},
		{"預告終止，申覆期限的最後一刻前", 720*time.Hour + 4416*time.Hour - time.Microsecond, termination(seller.GroundNotice)},
		{"預告終止，申覆期限已過", 720*time.Hour + 4416*time.Hour, termination(seller.GroundNotice)},
		{"預告終止，店家關閉而結束", 25 * time.Hour, func() (int64, Measure) {
			accountID, m := termination(seller.GroundNotice)()
			f.now = base.Add(24 * time.Hour)
			_, err := sellerfixture.Close(ctx, f.db, f.seller, accountID)
			must(t, err)
			f.now = base
			return accountID, f.measureOf(t, m.ID)
		}},
		{"21.3 終止，生效中", 0, termination(seller.GroundCeasedBusiness)},
		{"21.3 終止，申訴已駁回", 0, rejected(termination(seller.GroundFraud))},
		{"21.3 終止，申覆期限已過", 4416*time.Hour + time.Second, termination(seller.GroundCeasedBusiness)},
		{"風險停權，補正待處理而措施已結束", 2 * time.Hour, remediating(risk(short()))},
		{"風險停權，補正待處理，縮短後已結束", 2 * time.Hour, func() (int64, Measure) {
			accountID, m := remediating(risk(long()))()
			_, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: m.Version, ChangeEndsAt: true, EndsAt: short()})
			must(t, err)
			return accountID, f.measureOf(t, m.ID)
		}},
		{"認定停權，已結束", 2 * time.Hour, violation(MeasureSuspension, short())},
		{"認定停權，已結束後才申訴", 2 * time.Hour, func() (int64, Measure) {
			accountID, m := violation(MeasureSuspension, short())()
			f.now = base.Add(2 * time.Hour)
			defer func() { f.now = base }()
			f.appeal(t, accountID, f.measureOf(t, m.ID), "已結束仍申訴")
			return accountID, f.measureOf(t, m.ID)
		}},
		{"風險停權，已由平台結束", time.Microsecond, func() (int64, Measure) {
			accountID, m := risk(nil)()
			return accountID, f.endRisk(t, m)
		}},
		{"內容下架，已撤銷", 0, func() (int64, Measure) {
			accountID, m := takedown()
			_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: m.ID, ExpectedVersion: m.Version, AdminID: 7, Reason: RevokeOther})
			must(t, err)
			return accountID, f.measureOf(t, m.ID)
		}},
		{"已撤銷", 0, func() (int64, Measure) {
			accountID, m := violation(MeasureSuspension, long())()
			_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: m.ID, ExpectedVersion: m.Version, AdminID: 7, Reason: RevokeOther})
			must(t, err)
			return accountID, f.measureOf(t, m.ID)
		}},
	}
	type action struct {
		name string
		can  func(m Measure) bool
		run  func(accountID int64, m Measure) error
		skip func(m Measure) bool
	}
	later := func(m Measure) *time.Time {
		if m.EndsAt == nil {
			return nil
		}
		return ptr(m.EndsAt.Add(24 * time.Hour))
	}
	actions := []action{
		{"改理由", Measure.CanUpdateStatement, func(_ int64, m Measure) error {
			_, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: m.Version, Statement: ptr("新的理由")})
			return err
		}, nil},
		{"延長", Measure.CanExtend, func(_ int64, m Measure) error {
			end := later(m)
			if m.State != StateActive || end == nil {
				end = ptr(f.now.Add(24 * time.Hour))
			}
			_, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: m.Version, ChangeEndsAt: true, EndsAt: end})
			return err
		}, func(m Measure) bool { return m.State == StateActive && m.EndsAt == nil && m.Kind != MeasureTermination }},
		{"縮短", Measure.CanShorten, func(_ int64, m Measure) error {
			_, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: m.Version, ChangeEndsAt: true, EndsAt: ptr(f.now.Add(30 * time.Minute))})
			return err
		}, nil},
		{"結束", Measure.CanEnd, func(_ int64, m Measure) error {
			f.afterCreation(m)
			_, err := f.module.EndMeasure(ctx, EndMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: m.Version})
			return err
		}, nil},
		{"撤銷", Measure.CanRevoke, func(_ int64, m Measure) error {
			_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: m.Version, Reason: RevokeOther})
			return err
		}, nil},
		{"重排複審", Measure.CanScheduleReview, func(_ int64, m Measure) error {
			_, err := f.module.ScheduleMeasureReview(ctx, ScheduleReviewInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: m.Version, ReviewBy: f.now.Add(3 * 24 * time.Hour), Note: "延後"})
			return err
		}, nil},
		{"裁定申訴", Measure.CanDecideAppeal, func(_ int64, m Measure) error {
			_, err := decideMeasureAppeal(ctx, f.module, m.ID, DecideAppealInput{Action: "test", AdminID: 7, ExpectedVersion: m.Version, Outcome: RequestRejected, Reason: "不成立"})
			return err
		}, nil},
		{"賣家申訴", Measure.CanAppeal, func(accountID int64, m Measure) error {
			_, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: "申訴"})
			return err
		}, nil},
		{"賣家請求補正", Measure.CanRequestRemediation, func(accountID int64, m Measure) error {
			_, err := f.module.RequestRemediation(ctx, RequestRemediationInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: "補正"})
			return err
		}, nil},
		{"裁定補正", Measure.CanDecideRemediation, func(_ int64, m Measure) error {
			_, err := f.module.DecideRemediation(ctx, DecideRemediationInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: m.Version, Outcome: RequestRejected, Reason: "不足"})
			return err
		}, nil},
	}
	firstMessages := map[string]func(m Measure) string{
		"賣家申訴": func(m Measure) string {
			if us := m.AppealUnavailabilities(uitext.ZhTW); len(us) > 0 {
				return us[0].Message.String()
			}
			return ""
		},
		"賣家請求補正": func(m Measure) string {
			if us := m.RemediationUnavailabilities(uitext.ZhTW); len(us) > 0 {
				return us[0].Message.String()
			}
			return ""
		},
	}
	for _, sc := range scenarios {
		for _, a := range actions {
			f.now = base
			accountID, built := sc.build()
			f.now = base.Add(sc.clock)
			m := f.measureOf(t, built.ID)
			if a.skip != nil && a.skip(m) {
				continue
			}
			want := a.can(m)
			err := a.run(accountID, m)
			if (err == nil) != want {
				t.Errorf("%s／%s：can=%v，方法結果=%v", sc.name, a.name, want, err)
			}
			if err != nil && apperr.KindOf(err) == apperr.KindInternal {
				t.Errorf("%s／%s：不預期的內部錯誤 %v", sc.name, a.name, err)
			}
			if firstMessage := firstMessages[a.name]; firstMessage != nil {
				first := firstMessage(m)
				var ae *apperr.Error
				switch {
				case want && first != "":
					t.Errorf("%s／%s：可以做卻列出原因 %q", sc.name, a.name, first)
				case !want && first == "":
					t.Errorf("%s／%s：不能做卻沒有原因", sc.name, a.name)
				case !want && (!errors.As(err, &ae) || errsentence.Of(ae) != first):
					t.Errorf("%s／%s：被拒絕的錯誤文字 %v 不是可用性清單第一筆的句子 %q", sc.name, a.name, err, first)
				}
			}
		}
	}
	f.now = base

	_, ended := violation(MeasureSuspension, short())()
	f.now = base.Add(2 * time.Hour)
	ended = f.measureOf(t, ended.ID)
	if ended.State != StateEnded || ended.CanExtend() || ended.CanEnd() || !ended.CanAppeal() {
		t.Fatalf("ENDED：不能延長、不能 End、可以申訴：%+v", ended)
	}
	if _, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: ended.ID, AdminID: 7, ExpectedVersion: ended.Version, ChangeEndsAt: true, EndsAt: ptr(f.now.Add(24 * time.Hour))}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("ENDED 時延長要 failed_precondition：%v", err)
	}
	f.now = base
	accountID, pending := appealed(violation(MeasureSuspension, long()))()
	_ = accountID
	if pending.CanUpdateStatement() || pending.CanExtend() || !pending.CanShorten() || pending.CanRevoke() || !pending.CanDecideAppeal() || pending.CanAppeal() {
		t.Fatalf("申訴待裁定：凍結理由與延長、只能縮短、撤銷只經裁定：%+v", pending)
	}
	_, active := violation(MeasureSuspension, long())()
	if _, err := f.module.EndMeasure(ctx, EndMeasureInput{Action: "test", MeasureID: active.ID, AdminID: 7, ExpectedVersion: active.Version}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("依據認定的措施不能 End：%v", err)
	}

	supplementScenarios := []struct {
		name  string
		build func() SubmitReportResult
	}{
		{"沒有補充", func() SubmitReportResult { _, s := f.open(t); return f.reporterReport(t, s.StoreID) }},
		{"差一則到上限", func() SubmitReportResult {
			_, s := f.open(t)
			r := f.reporterReport(t, s.StoreID)
			for i := range MaxSupplements - 1 {
				_, err := f.addSupplement(t, r.ReportID, fmt.Sprintf("補充 %d", i+1))
				must(t, err)
			}
			return r
		}},
		{"已達上限", func() SubmitReportResult {
			_, s := f.open(t)
			r := f.reporterReport(t, s.StoreID)
			for i := range MaxSupplements {
				_, err := f.addSupplement(t, r.ReportID, fmt.Sprintf("補充 %d", i+1))
				must(t, err)
			}
			return r
		}},
		{"已有結果", func() SubmitReportResult {
			_, s := f.open(t)
			r := f.reporterReport(t, s.StoreID)
			f.mustResolve(t, r.ReportID, OutcomeInsufficient)
			return r
		}},
		{"已有結果且已達上限", func() SubmitReportResult {
			_, s := f.open(t)
			r := f.reporterReport(t, s.StoreID)
			for i := range MaxSupplements {
				_, err := f.addSupplement(t, r.ReportID, fmt.Sprintf("補充 %d", i+1))
				must(t, err)
			}
			f.mustResolve(t, r.ReportID, OutcomeInsufficient)
			return r
		}},
	}
	for _, sc := range supplementScenarios {
		r := sc.build()
		before, err := f.module.BuyerReport(ctx, reporterBuyer, r.ReportID)
		must(t, err)
		want := before.CanSupplement()
		after, err := f.addSupplement(t, r.ReportID, "再補充")
		if (err == nil) != want {
			t.Errorf("補充／%s：can=%v，方法結果=%v", sc.name, want, err)
		}
		if err != nil && apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Errorf("補充／%s：被擋下要是 failed_precondition：%v", sc.name, err)
		}
		if err == nil && after.SupplementCount != len(before.Supplements)+1 {
			t.Errorf("補充／%s：回傳的補充數 %d，預期 %d", sc.name, after.SupplementCount, len(before.Supplements)+1)
		}
	}
}

func errField(err error) []string {
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		return nil
	}
	var out []string
	for _, fv := range ae.FieldViolations() {
		out = append(out, fv.Field)
	}
	return out
}

func TestEndTimeRules(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	update := func(m Measure, ends *time.Time) (Measure, error) {
		return f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: f.measureOf(t, m.ID).Version, ChangeEndsAt: true, EndsAt: ends})
	}
	_, s := f.open(t)
	ends := f.now.Add(24 * time.Hour)
	suspension := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	for name, at := range map[string]time.Time{"現在": f.now, "過去": f.now.Add(-time.Hour)} {
		if _, err := update(suspension, &at); apperr.KindOf(err) != apperr.KindInvalidInput || !slices.Equal(errField(err), []string{"EndsAt"}) {
			t.Errorf("結束時間在%s：%v", name, err)
		}
	}
	if _, err := update(suspension, nil); apperr.KindOf(err) != apperr.KindInvalidInput || !slices.Equal(errField(err), []string{"EndsAt"}) {
		t.Errorf("依據認定的停權不能清除結束時間：%v", err)
	}
	warning := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	unavailable := func(name string, m Measure, ends *time.Time, action MeasureAction) {
		t.Helper()
		_, err := update(m, ends)
		var ae *apperr.Error
		reasons := f.measureOf(t, m.ID).ActionUnavailableReasons(action)
		if apperr.KindOf(err) != apperr.KindFailedPrecondition || len(errField(err)) != 0 || len(reasons) == 0 || !errors.As(err, &ae) ||
			errsentence.Of(ae) != ActionUnavailableText(reasons[0], action).String() {
			t.Errorf("%s：want failed_precondition with %v's text, got %v", name, reasons, err)
		}
	}
	unavailable("警告設結束時間", warning, ptr(f.now.Add(time.Hour)), MeasureActionShorten)
	_, ts := f.open(t)
	termination := f.terminate(t, ts.StoreID, seller.GroundCeasedBusiness)
	unavailable("終止合作設結束時間", termination, ptr(f.now.Add(time.Hour)), MeasureActionShorten)
	if same, err := update(warning, nil); err != nil || same.Version != warning.Version {
		t.Errorf("警告清除結束時間是沒有改變：%+v %v", same, err)
	}

	accountID, rs := f.open(t)
	risk := f.riskSuspend(t, rs.StoreID)
	shortened, err := update(risk, ptr(f.now.Add(48*time.Hour)))
	must(t, err)
	if shortened.EndsAt == nil || shortened.CurrentRevision != risk.CurrentRevision+1 {
		t.Fatalf("shortened=%+v", shortened)
	}
	appealed := f.appeal(t, accountID, shortened, "申訴")
	_ = appealed
	if _, err := update(shortened, nil); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("凍結後清除 RISK 的結束時間是延長：%v", err)
	}
	cleared, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: risk.ID, AdminID: 7, ExpectedVersion: f.measureOf(t, risk.ID).Version, ChangeEndsAt: true, EndsAt: ptr(f.now.Add(24 * time.Hour))})
	must(t, err)
	if cleared.EndsAt == nil {
		t.Fatal("凍結後仍可縮短")
	}
	_, rs2 := f.open(t)
	free := f.riskSuspend(t, rs2.StoreID)
	withEnd, err := update(free, ptr(f.now.Add(10*24*time.Hour)))
	must(t, err)
	back, err := update(withEnd, nil)
	must(t, err)
	if back.EndsAt != nil || back.CurrentRevision != withEnd.CurrentRevision+1 {
		t.Fatalf("沒有申訴時可以清除 RISK 的結束時間：%+v", back)
	}
}

func TestMeasureIsFrozenFromTheAppealSubmission(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	review := f.now.Add(7 * 24 * time.Hour)
	r, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
		AdminID: 7, StoreID: s.StoreID, Kind: MeasureSuspension, Statement: "風險", Note: "n", ReviewBy: &review,
		EndsAt: ptr(f.now.Add(10 * 24 * time.Hour)), Risk: &RiskBasis{Ground: seller.RiskFraud},
	})
	must(t, err)
	m := r.Measure

	freeStatement := "沒申訴過可以改的理由"
	free, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test",
		MeasureID: m.ID, AdminID: 7, ExpectedVersion: m.Version, Statement: &freeStatement, ChangeEndsAt: true, EndsAt: ptr(m.EndsAt.Add(48 * time.Hour)),
	})
	must(t, err)
	if free.Statement != freeStatement || !free.EndsAt.Equal(m.EndsAt.Add(48*time.Hour)) {
		t.Fatalf("沒申訴過的措施要可以改：%+v", free)
	}

	frozen := func(stage string, cur Measure) Measure {
		t.Helper()
		changed := "加重的理由"
		for name, c := range map[string]struct {
			in     UpdateMeasureInput
			action MeasureAction
		}{
			"extend":    {UpdateMeasureInput{Action: "test", ChangeEndsAt: true, EndsAt: ptr(cur.EndsAt.Add(time.Hour))}, MeasureActionExtend},
			"statement": {UpdateMeasureInput{Action: "test", Statement: &changed}, MeasureActionUpdateStatement},
			"clear":     {UpdateMeasureInput{Action: "test", ChangeEndsAt: true}, MeasureActionExtend},
		} {
			in := c.in
			in.MeasureID, in.AdminID, in.ExpectedVersion = m.ID, 7, cur.Version
			_, err := f.module.UpdateMeasure(ctx, in)
			if apperr.KindOf(err) != apperr.KindFailedPrecondition || len(errField(err)) != 0 {
				t.Fatalf("%s: %s must be failed_precondition without a field: %v", stage, name, err)
			}
			reasons := cur.ActionUnavailableReasons(c.action)
			var ae *apperr.Error
			if len(reasons) == 0 || !errors.As(err, &ae) || errsentence.Of(ae) != ActionUnavailableText(reasons[0], c.action).String() {
				t.Fatalf("%s: %s error text %v must be the first reason's text (reasons=%v)", stage, name, err, reasons)
			}
		}
		unchanged, ends := cur.Statement, *cur.EndsAt
		same, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: cur.Version, Statement: &unchanged, ChangeEndsAt: true, EndsAt: &ends})
		must(t, err)
		if same.Version != cur.Version {
			t.Fatalf("%s: resending the current values must stay a no-op: %+v", stage, same)
		}
		shorter := ends.Add(-time.Hour)
		shortened, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: cur.Version, ChangeEndsAt: true, EndsAt: &shorter})
		must(t, err)
		if !shortened.EndsAt.Equal(shorter) || shortened.Version != cur.Version+1 {
			t.Fatalf("%s: shortening must stay allowed: %+v", stage, shortened)
		}
		return shortened
	}
	f.appeal(t, accountID, free, "誤判")
	pending := frozen("pending", f.measureOf(t, m.ID))
	rejected, err := decideMeasureAppeal(ctx, f.module, m.ID, DecideAppealInput{Action: "test", ExpectedVersion: pending.Version, AdminID: 7, Outcome: RequestRejected, Reason: "證據不足"})
	must(t, err)
	after := frozen("rejected", rejected)
	reviewed, err := f.module.ScheduleMeasureReview(ctx, ScheduleReviewInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: after.Version, ReviewBy: f.now.Add(3 * 24 * time.Hour), Note: "延後"})
	must(t, err)
	f.afterCreation(reviewed)
	if _, err := f.module.EndMeasure(ctx, EndMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: reviewed.Version}); err != nil {
		t.Fatalf("凍結後仍可 End：%v", err)
	}
}

func TestSellerAndAdminEtagsFollowWhatEachSideSees(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	risk := f.riskSuspend(t, s.StoreID)
	_, err := f.module.CreateMeasureNote(ctx, CreateMeasureNoteInput{MeasureID: risk.ID, AdminID: 9, Body: "補充"})
	must(t, err)
	afterNote := f.measureOf(t, risk.ID)
	if afterNote.Version != risk.Version || afterNote.SellerVersion() != risk.SellerVersion() {
		t.Fatalf("寫註記兩種 etag 都不變：%d/%d → %d/%d", risk.Version, risk.SellerVersion(), afterNote.Version, afterNote.SellerVersion())
	}
	newReview := f.now.Add(10 * 24 * time.Hour)
	reviewed, err := f.module.ScheduleMeasureReview(ctx, ScheduleReviewInput{Action: "test", MeasureID: risk.ID, AdminID: 9, ExpectedVersion: afterNote.Version, ReviewBy: newReview, Note: "延後複審"})
	must(t, err)
	if reviewed.Version != afterNote.Version+1 || reviewed.SellerVersion() != afterNote.SellerVersion() || !reviewed.ReviewBy.Equal(newReview) {
		t.Fatalf("ScheduleMeasureReview 只改後台的 etag：%+v", reviewed)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.governance_notes WHERE measure_id = $1 AND body = '延後複審'", risk.ID); n != 1 {
		t.Fatalf("重排複審同一個 transaction 寫一則註記：%d", n)
	}
	seller, err := f.module.AccountMeasure(ctx, accountID, risk.ID)
	must(t, err)
	if seller.ReviewBy != nil && !seller.ReviewBy.Equal(newReview) {
		t.Fatalf("seller=%+v", seller)
	}
	statement := "更新後的理由"
	edited, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: risk.ID, AdminID: 9, ExpectedVersion: reviewed.Version, Statement: &statement})
	must(t, err)
	if edited.SellerVersion() == seller.SellerVersion() {
		t.Fatal("改理由要讓賣家的 etag 改變")
	}
	if _, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: risk.ID, ExpectedVersion: seller.SellerVersion(), Reason: "申訴"}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("舊 etag 申訴：%v", err)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measure_requests"); n != 0 {
		t.Fatalf("被擋下的申訴不能寫入：%d", n)
	}
}

func TestReviewDueListsOnlyDueActiveRiskMeasuresOldestFirst(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	mk := func(days float64) Measure {
		_, s := f.open(t)
		review := f.now.Add(time.Duration(days * float64(24*time.Hour)))
		r, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
			AdminID: 7, StoreID: s.StoreID, Kind: MeasureSuspension, Statement: "風險", Note: "n", ReviewBy: &review, Risk: &RiskBasis{Ground: seller.RiskFraud},
		})
		must(t, err)
		return r.Measure
	}
	later, soon, notDue, ended := mk(2.5), mk(1.5), mk(10), mk(1.5)
	f.endRisk(t, ended)
	_, vs := f.open(t)
	f.violate(t, vs.StoreID, SeverityHigh, MeasureSuspension, ptr(f.now.Add(30*24*time.Hour)))
	due := func() []uuid.UUID {
		t.Helper()
		page, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{ReviewDue: true, PageSize: 10})
		must(t, err)
		var ids []uuid.UUID
		for _, m := range page.Items {
			ids = append(ids, m.ID)
		}
		return ids
	}
	if got := due(); len(got) != 0 {
		t.Fatalf("還沒進入複審（review_by 前 24 小時以前）：%v", got)
	}
	f.now = f.now.Add(12 * time.Hour)
	if got := due(); !slices.Equal(got, []uuid.UUID{soon.ID}) {
		t.Fatalf("review_by 前 24 小時進入，還沒到 review_by 也在：%v", got)
	}
	f.now = f.now.Add(36 * time.Hour)
	if got := due(); !slices.Equal(got, []uuid.UUID{soon.ID, later.ID}) {
		t.Fatalf("review_due 只列 RISK、生效中、到期的，依 review_by 舊到新：%v", got)
	}
	page, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{ReviewDue: true, PageSize: 1})
	must(t, err)
	next, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{ReviewDue: true, PageSize: 1, After: page.Next})
	must(t, err)
	if len(page.Items) != 1 || page.Next == nil || len(next.Items) != 1 || next.Items[0].ID != later.ID || next.Next != nil {
		t.Fatalf("keyset：%+v %+v", page, next)
	}
	cur := f.measureOf(t, soon.ID)
	for name, at := range map[string]time.Time{"過去": f.now, "超過三十天": f.now.Add(31 * 24 * time.Hour)} {
		if _, err := f.module.ScheduleMeasureReview(ctx, ScheduleReviewInput{Action: "test", MeasureID: soon.ID, AdminID: 7, ExpectedVersion: cur.Version, ReviewBy: at, Note: "x"}); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("重排到%s：%v", name, err)
		}
	}
	if _, err := f.module.ScheduleMeasureReview(ctx, ScheduleReviewInput{Action: "test", MeasureID: soon.ID, AdminID: 7, ExpectedVersion: cur.Version, ReviewBy: f.now.Add(time.Hour), Note: " "}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Errorf("沒有註記：%v", err)
	}
	if _, err := f.module.ScheduleMeasureReview(ctx, ScheduleReviewInput{Action: "test", MeasureID: soon.ID, AdminID: 7, ExpectedVersion: cur.Version, ReviewBy: f.now.Add(5 * 24 * time.Hour), Note: "再觀察"}); err != nil {
		t.Fatal(err)
	}
	if got := due(); !slices.Equal(got, []uuid.UUID{later.ID}) {
		t.Fatalf("重排之後離開收件匣：%v", got)
	}
	_ = notDue
}

func TestReviewDueAppliesEveryOtherFilterToo(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	review := f.now.Add(24 * time.Hour)
	mk := func() (int64, seller.Store, Measure) {
		accountID, s := f.open(t)
		r, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
			AdminID: 7, StoreID: s.StoreID, Kind: MeasureSuspension, Statement: "風險", Note: "n", ReviewBy: &review, Risk: &RiskBasis{Ground: seller.RiskFraud},
		})
		must(t, err)
		return accountID, s, r.Measure
	}
	accountA, storeA, appealed := mk()
	_, storeB, plain := mk()
	_, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountA, MeasureID: appealed.ID, ExpectedVersion: appealed.SellerVersion(), Reason: "申訴"})
	must(t, err)
	f.now = f.now.Add(2 * 24 * time.Hour)

	pending, risk, violation := RequestPending, BasisRisk, BasisViolation
	active, ended := StateActive, StateEnded
	ids := func(in AdminMeasureListInput) []uuid.UUID {
		t.Helper()
		in.ReviewDue, in.PageSize = true, 10
		page, err := f.module.AdminMeasures(ctx, in)
		must(t, err)
		var out []uuid.UUID
		for _, m := range page.Items {
			out = append(out, m.ID)
		}
		slices.SortFunc(out, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		return out
	}
	both := []uuid.UUID{appealed.ID, plain.ID}
	slices.SortFunc(both, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	for name, c := range map[string]struct {
		in   AdminMeasureListInput
		want []uuid.UUID
	}{
		"沒有其他篩選":         {AdminMeasureListInput{}, both},
		"依據 RISK":        {AdminMeasureListInput{Basis: &risk}, both},
		"依據 VIOLATION":   {AdminMeasureListInput{Basis: &violation}, nil},
		"申訴待裁定":          {AdminMeasureListInput{RequestState: &pending}, []uuid.UUID{appealed.ID}},
		"狀態 ACTIVE":      {AdminMeasureListInput{State: &active}, both},
		"狀態 ENDED":       {AdminMeasureListInput{State: &ended}, nil},
		"店家 A":           {AdminMeasureListInput{StoreID: storeA.StoreID}, []uuid.UUID{appealed.ID}},
		"店家 B":           {AdminMeasureListInput{StoreID: storeB.StoreID}, []uuid.UUID{plain.ID}},
		"帳號 A":           {AdminMeasureListInput{AccountID: accountA}, []uuid.UUID{appealed.ID}},
		"店家 B 且申訴待裁定":    {AdminMeasureListInput{StoreID: storeB.StoreID, RequestState: &pending}, nil},
		"依據 RISK 且申訴待裁定": {AdminMeasureListInput{Basis: &risk, RequestState: &pending}, []uuid.UUID{appealed.ID}},
	} {
		if got := ids(c.in); !slices.Equal(got, c.want) {
			t.Errorf("%s：%v，要 %v", name, got, c.want)
		}
	}
}

func TestEndingAnOpenRiskMeasureEndsTheEffectAndDeletesItsIdentitySnapshot(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	unsuspended := record[seller.StoreUnsuspended](f)
	ended := record[MeasureEnded](f)
	accountID, s := f.open(t)
	f.savedDraft(t, companyDraft(accountID, taxIDOne))
	risk := f.riskSuspend(t, s.StoreID)
	if n := f.countRows(t, "SELECT count(*) FROM seller.measure_identities mi JOIN seller.restrictions r ON r.id = mi.restriction_id WHERE r.source_id = $1::uuid::text", risk.ID); n == 0 {
		t.Fatal("停權措施要快照身分")
	}
	f.endRisk(t, risk)
	if got := unsuspended.all(); len(got) != 1 || f.openSuspensions(t) != 0 || len(ended.all()) != 1 || ended.all()[0].MeasureID != risk.ID || ended.all()[0].RequestID != (uuid.UUID{}) {
		t.Fatalf("unsuspended=%+v open=%d ended=%+v", got, f.openSuspensions(t), ended.all())
	}
	if n := f.countRows(t, "SELECT count(*) FROM seller.measure_identities"); n != 0 {
		t.Fatalf("結束後快照還在：%d", n)
	}
	if _, err := f.seller.ActingStore(ctx, accountID, seller.CapProductManage); err != nil {
		t.Fatalf("結束後恢復：%v", err)
	}
}

func TestRiskAndViolationMeasuresShareThePeriod(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	suspended := record[seller.StoreSuspended](f)
	unsuspended := record[seller.StoreUnsuspended](f)
	created := record[MeasureCreated](f)
	accountID, s := f.open(t)
	ends := f.now.Add(30 * 24 * time.Hour)
	v := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	if !v.EndsAt.Equal(ends) || v.Kind != MeasureSuspension || v.State != StateActive {
		t.Fatalf("v=%+v", v)
	}
	if got := suspended.all(); len(got) != 1 || got[0].AccountID != accountID || got[0].SuspensionID == (uuid.UUID{}) {
		t.Fatalf("suspended=%+v", got)
	}
	if got := created.all(); len(got) != 1 || got[0].MeasureID != v.ID || got[0].AccountID != accountID || got[0].Basis != BasisViolation || got[0].RiskGround != nil || !got[0].EndsAt.Equal(ends) {
		t.Fatalf("created=%+v", got)
	}
	if _, err := f.seller.ActingStore(ctx, accountID, seller.CapProductManage); apperr.KindOf(err) != apperr.KindPermissionDenied {
		t.Fatalf("suspension must deny business capabilities: %v", err)
	}
	if _, err := f.seller.ActingStore(ctx, accountID, seller.CapAccountSelfRead); err != nil {
		t.Fatalf("suspension keeps the whitelist: %v", err)
	}
	risk := f.riskSuspend(t, s.StoreID)
	if len(suspended.all()) != 1 || !f.isSuspended(t, s.StoreID) {
		t.Fatalf("risk over violation: events=%+v", suspended.all())
	}
	f.endRisk(t, risk)
	if !f.isSuspended(t, s.StoreID) || len(unsuspended.all()) != 0 {
		t.Fatalf("ending the risk leaves the violation: events=%+v", unsuspended.all())
	}
	_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: v.ID, ExpectedVersion: v.Version, AdminID: 9, Reason: RevokeAdminCorrection})
	must(t, err)
	if got := unsuspended.all(); len(got) != 1 || got[0].SuspensionID != suspended.all()[0].SuspensionID {
		t.Fatalf("one continuous suspension must carry one period id: suspended=%+v unsuspended=%+v", suspended.all(), got)
	}
	detail := f.measureOf(t, v.ID)
	if detail.Status != MeasureStatusRevoked || detail.State != StateRevoked || detail.RevokedBy.AdminID == nil || *detail.RevokedBy.AdminID != 9 || f.isSuspended(t, s.StoreID) {
		t.Fatalf("revoked measure=%+v", detail)
	}
}

func TestMeasureExpiryJobEnds(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	unsuspended := record[seller.StoreUnsuspended](f)
	suspended := record[seller.StoreSuspended](f)
	accountID, s := f.open(t)
	ends := f.now.Add(24 * time.Hour)
	v := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	jobs := expiryJobs(t, f)
	if len(jobs) != 1 {
		t.Fatalf("expiry jobs=%v", jobs)
	}
	for _, at := range jobs {
		if !at.Equal(ends) {
			t.Fatalf("expiry scheduled at %v, want %v", at, ends)
		}
	}
	f.now = ends
	must(t, f.seller.ExpireMeasure(ctx, v.ID, *v.EndsAt))
	if f.isSuspended(t, s.StoreID) {
		t.Fatal("expired measure still suspends")
	}
	if got := unsuspended.all(); len(got) != 1 || got[0].SuspensionID != suspended.all()[0].SuspensionID {
		t.Fatalf("unsuspended=%+v", got)
	}
	if _, err := f.seller.ActingStore(ctx, accountID, seller.CapProductManage); err != nil {
		t.Fatalf("expired: %v", err)
	}
	must(t, f.seller.ExpireMeasure(ctx, v.ID, *v.EndsAt))
	if len(unsuspended.all()) != 1 {
		t.Fatal("expiry job is not idempotent")
	}
	must(t, f.seller.ExpireMeasure(ctx, uuid.NewV7(), ends))
}

func TestShorteningRecomputesAndAnEndedMeasureCannotBeExtended(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	suspended := record[seller.StoreSuspended](f)
	unsuspended := record[seller.StoreUnsuspended](f)
	_, s := f.open(t)
	start := f.now
	ends := start.Add(48 * time.Hour)
	v := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	f.resetJobs(t)
	shorter := start.Add(24 * time.Hour)
	updated, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: v.ID, AdminID: 7, ExpectedVersion: v.Version, ChangeEndsAt: true, EndsAt: &shorter})
	must(t, err)
	if updated.Version != v.Version+1 || !updated.EndsAt.Equal(shorter) || updated.Statement != v.Statement {
		t.Fatalf("updated=%+v", updated)
	}
	if jobs := expiryJobs(t, f); len(jobs) != 1 {
		t.Fatalf("new expiry job=%v", jobs)
	}
	f.now = start.Add(25 * time.Hour)
	must(t, f.seller.ExpireMeasure(ctx, v.ID, shorter))
	if f.isSuspended(t, s.StoreID) || len(unsuspended.all()) != 1 {
		t.Fatalf("expired: events=%+v", unsuspended.all())
	}
	longer := f.now.Add(5 * 24 * time.Hour)
	if _, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: v.ID, AdminID: 7, ExpectedVersion: updated.Version, ChangeEndsAt: true, EndsAt: &longer}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("extending an ended measure must be refused: %v", err)
	}
	if f.isSuspended(t, s.StoreID) || len(suspended.all()) != 1 {
		t.Fatalf("a refused extension must not suspend again: %+v", suspended.all())
	}
	statement := "  改寫的理由  "
	same, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: v.ID, AdminID: 7, ExpectedVersion: updated.Version, Statement: &statement})
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("改已結束措施的理由：%v %+v", err, same)
	}
	again, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
		AdminID: 7, StoreID: s.StoreID, Kind: MeasureSuspension, Statement: "再限制", Note: "n", EndsAt: &longer,
		Violation: &ViolationBasis{CitedFindingIDs: []uuid.UUID{v.Findings[0].ID}},
	})
	must(t, err)
	if !f.isSuspended(t, s.StoreID) || again.Measure.Findings[0].ID != v.Findings[0].ID || len(suspended.all()) != 2 {
		t.Fatalf("再限制：suspended=%v events=%+v", f.isSuspended(t, s.StoreID), suspended.all())
	}
}

func TestReconcileScansOnlyAccountsWithAnOpenPeriodOrAnEffectiveSuspension(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	unsuspended := record[seller.StoreUnsuspended](f)
	suspended := record[seller.StoreSuspended](f)
	_, lagging := f.open(t)
	_, history := f.open(t)
	_, endedRisk := f.open(t)
	_, lostPeriod := f.open(t)
	_, healthy := f.open(t)
	_, warned := f.open(t)
	_, revoked := f.open(t)
	f.open(t)
	short, long := f.now.Add(time.Hour), f.now.Add(30*24*time.Hour)
	f.violate(t, lagging.StoreID, SeverityHigh, MeasureSuspension, &short)
	h := f.violate(t, history.StoreID, SeverityHigh, MeasureSuspension, &short)
	f.violate(t, healthy.StoreID, SeverityHigh, MeasureSuspension, &long)
	f.violate(t, warned.StoreID, SeverityLow, MeasureWarning, nil)
	f.riskSuspend(t, lostPeriod.StoreID)
	f.endRisk(t, f.riskSuspend(t, endedRisk.StoreID))
	r := f.violate(t, revoked.StoreID, SeverityHigh, MeasureSuspension, &long)
	_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: r.ID, ExpectedVersion: r.Version, AdminID: 7, Reason: RevokeOther})
	must(t, err)

	f.now = short.Add(time.Minute)
	must(t, f.seller.ExpireMeasure(ctx, h.ID, short))
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET suspension_id = NULL WHERE store_id=$1", lostPeriod.StoreID); err != nil {
		t.Fatal(err)
	}
	suspendedBefore, unsuspendedBefore := len(suspended.all()), len(unsuspended.all())

	scanned, err := f.seller.ReconcileSuspensions(ctx)
	must(t, err)
	if scanned != 3 {
		t.Fatalf("scanned=%d, want lagging, lostPeriod and healthy only (history and endedRisk have nothing left to repair)", scanned)
	}
	if got := unsuspended.all(); len(got) != unsuspendedBefore+1 || got[len(got)-1].StoreID != lagging.StoreID {
		t.Fatalf("the lagging account must be unsuspended: %+v", got)
	}
	if got := suspended.all(); len(got) != suspendedBefore+1 || got[len(got)-1].StoreID != lostPeriod.StoreID {
		t.Fatalf("the account without a period must get one: %+v", got)
	}
	if n := f.openSuspensions(t); n != 2 {
		t.Fatalf("open periods=%d, want lostPeriod and healthy", n)
	}
	scanned, err = f.seller.ReconcileSuspensions(ctx)
	must(t, err)
	if scanned != 2 || len(suspended.all()) != suspendedBefore+1 || len(unsuspended.all()) != unsuspendedBefore+1 {
		t.Fatalf("second run scanned=%d must be idempotent", scanned)
	}
}

func TestMeasureFollowsTheAccount(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	unsuspended := record[seller.StoreUnsuspended](f)
	suspended := record[seller.StoreSuspended](f)
	accountID, s := f.open(t)
	ends := f.now.Add(24 * time.Hour)
	f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	if _, err := f.seller.Apply(ctx, validApply(accountID)); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("apply while a measure is active: %v", err)
	}
	f.now = ends
	reopened, err := f.seller.Apply(ctx, validApply(accountID))
	must(t, err)
	if reopened.Suspended() || f.isSuspended(t, s.StoreID) {
		t.Fatalf("reopened=%+v old=%v", reopened, f.isSuspended(t, s.StoreID))
	}
	if f.openSuspensions(t) != 1 || len(unsuspended.all()) != 0 {
		t.Fatal("the stale period belongs to the old stint until the next recompute")
	}
	f.riskSuspend(t, reopened.StoreID)
	if !f.isSuspended(t, reopened.StoreID) {
		t.Fatal("suspending the new stint must mark it")
	}
	gotUn, gotSus := unsuspended.all(), suspended.all()
	if len(gotUn) != 1 || gotUn[0].StoreID != s.StoreID || len(gotSus) != 2 || gotSus[1].StoreID != reopened.StoreID ||
		gotSus[1].SuspensionID == gotSus[0].SuspensionID || f.openSuspensions(t) != 1 {
		t.Fatalf("the old period ends and the new stint gets its own: suspended=%+v unsuspended=%+v", gotSus, gotUn)
	}
}

func TestExpiryOnAnAccountWithoutAStintEndsThePeriodOnTheClosedStint(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	suspended := record[seller.StoreSuspended](f)
	unsuspended := record[seller.StoreUnsuspended](f)
	accountID, s := f.open(t)
	start := f.now
	ends := start.Add(24 * time.Hour)
	v := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	if f.openSuspensions(t) != 1 {
		t.Fatal("the period of a suspended seller stays on the closed stint")
	}
	f.now = start.Add(48 * time.Hour)
	must(t, f.seller.ExpireMeasure(ctx, v.ID, ends))
	if f.openSuspensions(t) != 0 || len(unsuspended.all()) != 1 {
		t.Fatalf("expiry must end the period on the closed stint: events=%+v", unsuspended.all())
	}
	longer := start.Add(5 * 24 * time.Hour)
	if _, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: v.ID, AdminID: 7, ExpectedVersion: v.Version, ChangeEndsAt: true, EndsAt: &longer}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("an ended measure cannot be extended: %v", err)
	}
	if _, err := f.seller.Apply(ctx, validApply(accountID)); err != nil {
		t.Fatalf("the ended measure no longer blocks opening: %v", err)
	}
	if f.openSuspensions(t) != 0 || len(suspended.all()) != 1 {
		t.Fatalf("no extension, no new period: open=%d events=%+v", f.openSuspensions(t), suspended.all())
	}
}

func TestSuspensionIsDerivedAtReadTimeWithoutAnyJob(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	if f.countRows(t, "SELECT count(*) FROM information_schema.columns WHERE table_schema='seller' AND table_name='stores' AND column_name='suspension'") != 0 {
		t.Fatal("stores must not store the suspension")
	}
	accountID, s := f.open(t)
	ends := f.now.Add(24 * time.Hour)
	f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	f.now = ends.Add(-time.Second)
	if !f.isSuspended(t, s.StoreID) {
		t.Fatal("a second before ends_at the account is still suspended")
	}
	if _, err := f.seller.ActingStore(ctx, accountID, seller.CapProductManage); apperr.KindOf(err) != apperr.KindPermissionDenied {
		t.Fatalf("suspended: %v", err)
	}
	f.now = ends
	if f.isSuspended(t, s.StoreID) {
		t.Fatal("expired measure still suspends")
	}
	if _, err := f.seller.ActingStore(ctx, accountID, seller.CapProductManage); err != nil {
		t.Fatalf("expired measure still denies: %v", err)
	}
	current, err := f.seller.CurrentStore(ctx, accountID)
	must(t, err)
	if current.Suspended() || !current.Can(seller.CapStorefrontWrite) {
		t.Fatalf("current=%+v", current)
	}
	if _, err := f.seller.UpdateProfile(ctx, seller.UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, Prize: ptr("金牌")}, nil); err != nil {
		t.Fatalf("write after expiry: %v", err)
	}
	if f.openSuspensions(t) != 1 {
		t.Fatal("the period is the job's business: nothing has recomputed it yet")
	}
}

func TestExpiryJobWithASlowWorkerClockStillEnds(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	suspended := record[seller.StoreSuspended](f)
	unsuspended := record[seller.StoreUnsuspended](f)
	_, s := f.open(t)
	ends := f.now.Add(24 * time.Hour)
	v := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	f.now = ends.Add(-3 * time.Second)
	must(t, f.seller.ExpireMeasure(ctx, v.ID, ends))
	got := unsuspended.all()
	if len(got) != 1 || got[0].SuspensionID != suspended.all()[0].SuspensionID || f.openSuspensions(t) != 0 {
		t.Fatalf("a slow worker clock must not make the job a no-op: unsuspended=%+v open=%d", got, f.openSuspensions(t))
	}
}

func TestStaleExpiryJobAfterExtendingTheMeasureKeepsItEffective(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	unsuspended := record[seller.StoreUnsuspended](f)
	_, s := f.open(t)
	start := f.now
	ends := start.Add(24 * time.Hour)
	v := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	longer := start.Add(5 * 24 * time.Hour)
	_, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: v.ID, AdminID: 7, ExpectedVersion: v.Version, ChangeEndsAt: true, EndsAt: &longer})
	must(t, err)
	f.now = ends
	must(t, f.seller.ExpireMeasure(ctx, v.ID, ends))
	if !f.isSuspended(t, s.StoreID) || len(unsuspended.all()) != 0 || f.openSuspensions(t) != 1 {
		t.Fatalf("the old job must not end a measure that was extended: events=%+v", unsuspended.all())
	}
}

func TestAppealAcceptEndsTheEffectInTheSameTransaction(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	submitted := record[MeasureRequestSubmitted](f)
	unsuspended := record[seller.StoreUnsuspended](f)
	accountID, s, m := f.appealable(t)
	appealed := f.appeal(t, accountID, m, " 已改善 ", "a1")
	if appealed.Appeal() == nil || appealed.Appeal().State != RequestPending || appealed.Appeal().Reason != "已改善" || !appealed.CanDecideAppeal() {
		t.Fatalf("appealed=%+v", appealed.Appeal())
	}
	admin := f.measureOf(t, m.ID)
	if len(admin.Appeal().Evidence) != 1 {
		t.Fatalf("佐證=%+v", admin.Appeal().Evidence)
	}
	if got := submitted.all(); len(got) != 1 || got[0].AccountID != accountID || got[0].RequestID != admin.Appeal().ID || got[0].Kind != RequestKindAppeal {
		t.Fatalf("submitted=%+v", got)
	}
	failing := true
	events.Subscribe(f.bus, func(context.Context, MeasureRequestDecided) error {
		if failing {
			return errors.New("boom")
		}
		return nil
	})
	if _, err := decideMeasureAppeal(ctx, f.module, m.ID, DecideAppealInput{Action: "test", ExpectedVersion: admin.Version, AdminID: 9, Outcome: RequestAccepted, Reason: "接受"}); err == nil {
		t.Fatal("decide must fail with its event")
	}
	rolledBack := f.measureOf(t, m.ID)
	if rolledBack.Status != MeasureStatusEnforced || rolledBack.Appeal().State != RequestPending || !f.isSuspended(t, s.StoreID) || rolledBack.Version != admin.Version {
		t.Fatalf("partial decide committed: %+v", rolledBack)
	}
	unsuspended.got = nil
	failing = false
	accepted, err := decideMeasureAppeal(ctx, f.module, m.ID, DecideAppealInput{Action: "test", ExpectedVersion: admin.Version, AdminID: 9, Outcome: RequestAccepted, Reason: "接受"})
	must(t, err)
	if accepted.Status != MeasureStatusRevoked || *accepted.RevokedReason != RevokeAppealAccepted || accepted.Appeal().State != RequestAccepted ||
		*accepted.Appeal().DecisionReason != "接受" || f.isSuspended(t, s.StoreID) || len(unsuspended.all()) != 1 {
		t.Fatalf("accepted=%+v", accepted)
	}
	f.assertMeasureInvariants(t)
}

func TestAppealRules(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	decided := record[MeasureRequestDecided](f)
	accountID, s, m := f.appealable(t)
	stranger, _ := f.open(t)
	submit := func(account int64, version int64, reason string) error {
		_, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: account, MeasureID: m.ID, ExpectedVersion: version, Reason: reason})
		return err
	}
	if err := submit(stranger, m.SellerVersion(), "x"); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("appeal someone else's measure: %v", err)
	}
	if err := submit(accountID, m.SellerVersion(), " "); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("blank reason: %v", err)
	}
	if err := submit(accountID, m.SellerVersion(), strings.Repeat("字", 2001)); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("too long: %v", err)
	}
	appealed := f.appeal(t, accountID, m, "誤判")
	if err := submit(accountID, appealed.SellerVersion(), "再一次"); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("second appeal: %v", err)
	}
	admin := f.measureOf(t, m.ID)
	if _, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: m.ID, ExpectedVersion: admin.Version, AdminID: 7, Reason: RevokeOther}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("revoke while the appeal is pending: %v", err)
	}
	decide := func(outcome RequestState, reason string, revokeFindings bool) error {
		_, err := decideMeasureAppeal(ctx, f.module, m.ID, DecideAppealInput{Action: "test", ExpectedVersion: f.measureOf(t, m.ID).Version, AdminID: 7, Outcome: outcome, Reason: reason, RevokeFindings: revokeFindings})
		return err
	}
	for name, err := range map[string]error{
		"裁定只能是接受或駁回":      decide(RequestPending, "x", false),
		"駁回不附理由":          decide(RequestRejected, "", false),
		"接受不附理由（條款 18.4）": decide(RequestAccepted, " ", false),
		"駁回不能一併撤銷認定":      decide(RequestRejected, "證據不足", true),
	} {
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v", name, err)
		}
	}
	if err := decide(RequestRejected, "證據不足", false); err != nil {
		t.Fatal(err)
	}
	rejected := f.measureOf(t, m.ID)
	if rejected.Status != MeasureStatusEnforced || rejected.Appeal().State != RequestRejected || *rejected.Appeal().DecisionReason != "證據不足" || !f.isSuspended(t, s.StoreID) {
		t.Fatalf("rejected=%+v", rejected)
	}
	if err := decide(RequestAccepted, "x", false); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("decide twice: %v", err)
	}
	if got := decided.all(); len(got) != 1 || got[0].Outcome != RequestRejected {
		t.Fatalf("decided=%+v", got)
	}
	mine, err := f.module.AccountMeasure(ctx, accountID, m.ID)
	must(t, err)
	if mine.ID != m.ID || mine.CanAppeal() {
		t.Fatalf("mine=%+v", mine)
	}
	if _, err := f.module.AccountMeasure(ctx, stranger, m.ID); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("read someone else's measure: %v", err)
	}
	f.assertMeasureInvariants(t)
}

func TestMeasureListsAcrossStintsAndFilters(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	first := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	reopened, err := f.seller.Apply(ctx, validApply(accountID))
	must(t, err)
	f.now = f.now.Add(time.Minute)
	second := f.violate(t, reopened.StoreID, SeverityLow, MeasureWarning, nil)
	f.now = f.now.Add(time.Minute)
	ends := f.now.Add(24 * time.Hour)
	suspension := f.violate(t, reopened.StoreID, SeverityHigh, MeasureSuspension, &ends)
	_, other := f.open(t)
	f.violate(t, other.StoreID, SeverityLow, MeasureWarning, nil)

	page, err := f.module.AccountMeasures(ctx, AccountMeasureListInput{AccountID: accountID, PageSize: 2})
	must(t, err)
	if len(page.Items) != 2 || page.Items[0].ID != suspension.ID || page.Items[1].ID != second.ID || page.Next == nil {
		t.Fatalf("page=%+v", page)
	}
	page, err = f.module.AccountMeasures(ctx, AccountMeasureListInput{AccountID: accountID, PageSize: 2, After: page.Next})
	must(t, err)
	if len(page.Items) != 1 || page.Items[0].ID != first.ID || page.Next != nil {
		t.Fatalf("second page=%+v", page)
	}
	stateIDs := func(state MeasureState) []uuid.UUID {
		t.Helper()
		got, err := f.module.AccountMeasures(ctx, AccountMeasureListInput{AccountID: accountID, State: &state})
		must(t, err)
		var ids []uuid.UUID
		for _, m := range got.Items {
			ids = append(ids, m.ID)
			if m.State != state {
				t.Errorf("state=%s 的篩選回了 %s", state, m.State)
			}
		}
		return ids
	}
	if got := stateIDs(StateActive); !slices.Equal(got, []uuid.UUID{suspension.ID}) {
		t.Fatalf("active=%v", got)
	}
	if got := stateIDs(StateIssued); !slices.Equal(got, []uuid.UUID{second.ID, first.ID}) {
		t.Fatalf("issued=%v", got)
	}
	f.now = ends.Add(time.Minute)
	if got := stateIDs(StateEnded); !slices.Equal(got, []uuid.UUID{suspension.ID}) || len(stateIDs(StateActive)) != 0 {
		t.Fatalf("ended=%v", got)
	}
	bad := MeasureState("WHATEVER")
	if _, err := f.module.AccountMeasures(ctx, AccountMeasureListInput{AccountID: accountID, State: &bad}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("bad state: %v", err)
	}

	all, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{PageSize: 100})
	must(t, err)
	byStore, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{StoreID: s.StoreID})
	must(t, err)
	byAccount, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{AccountID: accountID})
	must(t, err)
	risk := BasisRisk
	byBasis, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{Basis: &risk})
	must(t, err)
	pending := RequestPending
	appeals, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{RequestState: &pending})
	must(t, err)
	if len(all.Items) != 4 || len(byStore.Items) != 1 || byStore.Items[0].ID != first.ID || len(byAccount.Items) != 3 || len(byBasis.Items) != 0 || len(appeals.Items) != 0 {
		t.Fatalf("all=%d byStore=%d byAccount=%d byBasis=%d appeals=%d", len(all.Items), len(byStore.Items), len(byAccount.Items), len(byBasis.Items), len(appeals.Items))
	}

	f.now = f.now.Add(time.Hour)
	f.appeal(t, accountID, f.measureOf(t, suspension.ID), "晚的申訴")
	f.now = f.now.Add(-time.Minute)
	f.appeal(t, accountID, f.measureOf(t, second.ID), "早的申訴")
	queue, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{RequestState: &pending, PageSize: 1})
	must(t, err)
	if len(queue.Items) != 1 || queue.Items[0].ID != second.ID || queue.Next == nil {
		t.Fatalf("queue=%+v", queue)
	}
	queue, err = f.module.AdminMeasures(ctx, AdminMeasureListInput{RequestState: &pending, PageSize: 1, After: queue.Next})
	must(t, err)
	if len(queue.Items) != 1 || queue.Items[0].ID != suspension.ID || queue.Next != nil {
		t.Fatalf("queue page 2=%+v", queue)
	}
	if _, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{StoreID: -1}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("negative id: %v", err)
	}
}

func TestAdminMeasuresCarryTheStoreNameAndActionReasons(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, a := f.open(t)
	accountB, b := f.open(t)
	if a.StoreName == "" || b.StoreName == "" {
		t.Fatalf("店名：%q %q", a.StoreName, b.StoreName)
	}
	warning := f.violate(t, a.StoreID, SeverityLow, MeasureWarning, nil)
	f.now = f.now.Add(time.Minute)
	other := f.violate(t, b.StoreID, SeverityLow, MeasureWarning, nil)

	names := map[uuid.UUID]string{warning.ID: a.StoreName, other.ID: b.StoreName}
	page, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{PageSize: 100})
	must(t, err)
	if len(page.Items) != 2 {
		t.Fatalf("items=%d", len(page.Items))
	}
	for _, m := range page.Items {
		if m.StoreName != names[m.ID] {
			t.Errorf("列表 %s：店名=%q want=%q", m.ID, m.StoreName, names[m.ID])
		}
	}
	single := f.measureOf(t, warning.ID)
	if single.StoreName != a.StoreName {
		t.Fatalf("單筆店名=%q", single.StoreName)
	}
	if !slices.Equal(single.ExtendUnavailableReasons(), []MeasureActionUnavailableReason{"KIND_HAS_NO_END_TIME", "NOT_ACTIVE"}) ||
		len(single.UpdateStatementUnavailableReasons()) != 0 || len(single.RevokeUnavailableReasons()) != 0 {
		t.Fatalf("警告的原因：extend=%v update=%v revoke=%v", single.ExtendUnavailableReasons(), single.UpdateStatementUnavailableReasons(), single.RevokeUnavailableReasons())
	}

	f.now = f.now.Add(time.Minute)
	ends := f.now.Add(48 * time.Hour)
	suspension := f.violate(t, a.StoreID, SeverityHigh, MeasureSuspension, &ends)
	shorter := f.now.Add(24 * time.Hour)
	updated, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: suspension.ID, AdminID: 7, ExpectedVersion: suspension.Version, ChangeEndsAt: true, EndsAt: &shorter})
	must(t, err)
	if updated.StoreName != a.StoreName {
		t.Fatalf("UpdateMeasure 回應店名=%q want=%q", updated.StoreName, a.StoreName)
	}
	f.now = f.now.Add(time.Minute)
	revoked, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: suspension.ID, AdminID: 7, ExpectedVersion: updated.Version, Reason: RevokeAdminCorrection})
	must(t, err)
	if revoked.StoreName != a.StoreName {
		t.Fatalf("RevokeMeasure 回應店名=%q want=%q", revoked.StoreName, a.StoreName)
	}

	if _, err := sellerfixture.Close(ctx, f.db, f.seller, accountB); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	if n, err := f.seller.PurgePII(ctx); err != nil || n != 1 {
		t.Fatalf("清理：n=%d err=%v", n, err)
	}
	if got := f.measureOf(t, other.ID).StoreName; got != "" {
		t.Fatalf("清除個資後單筆店名=%q", got)
	}
	page, err = f.module.AdminMeasures(ctx, AdminMeasureListInput{StoreID: b.StoreID, PageSize: 10})
	must(t, err)
	if len(page.Items) != 1 || page.Items[0].StoreName != "" {
		t.Fatalf("清除個資後列表：%+v", page.Items)
	}
	if got := f.measureOf(t, warning.ID).StoreName; got != a.StoreName {
		t.Fatalf("其他店不受影響：%q", got)
	}
}

func TestAccountMeasuresCarryThePeriodAndState(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	start := f.now
	ends := start.Add(24 * time.Hour)
	suspension := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	f.now = start.Add(time.Minute)
	warning := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	list := func() map[uuid.UUID]Measure {
		t.Helper()
		page, err := f.module.AccountMeasures(ctx, AccountMeasureListInput{AccountID: accountID, PageSize: 10})
		must(t, err)
		out := make(map[uuid.UUID]Measure, len(page.Items))
		for _, m := range page.Items {
			out[m.ID] = m
		}
		return out
	}
	got := list()
	if m := got[suspension.ID]; m.Kind != MeasureSuspension || !m.CreatedAt.Equal(start) || m.EndsAt == nil || !m.EndsAt.Equal(ends) || m.State != StateActive || len(m.Findings) != 1 || m.Findings[0].Category != policy.MisleadingInfo {
		t.Fatalf("suspension=%+v", m)
	}
	if m := got[warning.ID]; m.EndsAt != nil || m.State != StateIssued || m.Kind != MeasureWarning {
		t.Fatalf("a warning has no end: %+v", m)
	}
	f.now = ends.Add(time.Hour)
	expired := list()[suspension.ID]
	if expired.SellerVersion() != suspension.SellerVersion() || expired.Version != suspension.Version || expired.State != StateEnded {
		t.Fatalf("expiry is derived at read time and must not change either version: %+v", expired)
	}
	f.now = f.now.Add(time.Minute)
	active := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, ptr(f.now.Add(48*time.Hour)))
	shorter := f.now.Add(24 * time.Hour)
	updated, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: active.ID, AdminID: 7, ExpectedVersion: active.Version, ChangeEndsAt: true, EndsAt: &shorter})
	must(t, err)
	if now := list()[active.ID]; now.SellerVersion() != active.SellerVersion()+1 || !now.EndsAt.Equal(shorter) || updated.Version != now.Version {
		t.Fatalf("changing the end time is a seller-visible change: %+v", now)
	}
	f.now = f.now.Add(time.Minute)
	revoked, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: active.ID, AdminID: 7, ExpectedVersion: updated.Version, Reason: RevokeAdminCorrection})
	must(t, err)
	got2 := list()[active.ID]
	if got2.Version != revoked.Version || got2.State != StateRevoked || got2.RevokedAt == nil || !got2.RevokedAt.Equal(f.now) || *got2.RevokedReason != RevokeAdminCorrection {
		t.Fatalf("revoking: %+v", got2)
	}
}

func TestReportSchemaConstraints(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	_, other := f.open(t)
	f.foodSafetyReport(t, s.StoreID, 9)
	c, members := f.newCase(t, s.StoreID, policy.Fraud, SeverityLow, 2)
	foreign, _ := f.newCase(t, other.StoreID, policy.Fraud, SeverityLow, 1)
	foreignSecond, _ := f.newCase(t, other.StoreID, policy.Counterfeit, SeverityLow, 1)
	m := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	if r, err := f.module.SubmitStoreReport(ctx, SubmitReportInput{StoreID: s.StoreID, ReporterBuyerID: members[0].ReporterBuyerID, Category: policy.Fraud, Description: "補充"}); err != nil || !r.Supplemented {
		t.Fatalf("supplement=%+v err=%v", r, err)
	}
	insertReport := "INSERT INTO moderation.store_reports (id, store_id, category, description, created_at, updated_at, "
	insertMove := "INSERT INTO moderation.report_case_moves (id, report_id, store_id, from_case_id, to_case_id, admin_id, moved_at) VALUES (uuidv7(), '"
	storeID, otherStoreID := fmt.Sprint(s.StoreID), fmt.Sprint(other.StoreID)
	report0, report1, caseID, foreignID, foreignSecondID, measureID := members[0].ID.String(), members[1].ID.String(), c.ID.String(), foreign.ID.String(), foreignSecond.ID.String(), m.ID.String()
	for _, v := range []struct{ name, constraint, sql string }{
		{"檢舉人不是正數", "store_reports_reporter_check", insertReport + "reporter_buyer_id) VALUES (uuidv7(), $1, 'FRAUD', 'x', now(), now(), 0)"},
		{"已採取措施而沒有案件", "store_reports_action_taken_check", insertReport + "reporter_buyer_id, outcome, resolved_at, resolved_by_admin_id) VALUES (uuidv7(), $1, 'FRAUD', 'x', now(), now(), 5, 'ACTION_TAKEN', now(), 1)"},
		{"結果不認得", "store_reports_outcome_check", insertReport + "reporter_buyer_id, outcome, resolved_at, resolved_by_admin_id) VALUES (uuidv7(), $1, 'FRAUD', 'x', now(), now(), 5, 'VERIFIED', now(), 1)"},
		{"有結果沒有時間", "store_reports_resolved_check", insertReport + "reporter_buyer_id, outcome) VALUES (uuidv7(), $1, 'FRAUD', 'x', now(), now(), 5, 'NO_VIOLATION')"},
		{"有時間沒有結果", "store_reports_resolved_check", insertReport + "reporter_buyer_id, resolved_at, resolved_by_admin_id) VALUES (uuidv7(), $1, 'FRAUD', 'x', now(), now(), 5, now(), 1)"},
		{"說明只有空白", "store_reports_resolved_check", insertReport + "reporter_buyer_id, outcome, resolved_at, resolved_by_admin_id, resolution_note) VALUES (uuidv7(), $1, 'FRAUD', 'x', now(), now(), 5, 'ABUSIVE', now(), 1, '')"},
		{"版本是 0", "store_reports_counts_check", insertReport + "reporter_buyer_id, version) VALUES (uuidv7(), $1, 'FRAUD', 'x', now(), now(), 5, 0)"},
		{"類別是 PLATFORM_ABUSE（檢舉人不能選）", "store_reports_category_check", insertReport + "reporter_buyer_id) VALUES (uuidv7(), $1, 'PLATFORM_ABUSE', 'x', now(), now(), 5)"},
		{"掛了案件沒有平台判定類別", "store_reports_triage_check", "UPDATE moderation.store_reports SET case_id = (SELECT id FROM moderation.store_cases WHERE store_id = $1 LIMIT 1) WHERE id = (SELECT id FROM moderation.store_reports WHERE case_id IS NULL AND store_id = $1 LIMIT 1)"},
		{"通報掛到別家店的案件", "store_reports_case_fkey", "UPDATE moderation.store_reports SET case_id = '" + foreignID + "', assessed_category = 'FRAUD', triaged_at = now(), triaged_by_admin_id = 1 WHERE id = '" + report0 + "'"},
		{"平台判定類別和案件的不同", "store_reports_case_fkey", "UPDATE moderation.store_reports SET assessed_category = 'COUNTERFEIT' WHERE id = '" + report0 + "'"},
		{"分案時間早於建立", "store_reports_triage_check", "UPDATE moderation.store_reports SET triaged_at = created_at - interval '1 day' WHERE id = '" + report0 + "'"},
		{"佐證的位置是負的", "report_evidence_position_check", "INSERT INTO moderation.report_evidence (report_id, submission_seq, position, asset_id, object_key) VALUES ('" + report0 + "', 0, -1, '019c0000-0000-7000-8000-0000000000a1', 'k')"},
		{"一次送出的佐證超過 5 張（位置 5）", "report_evidence_position_check", fmt.Sprintf("INSERT INTO moderation.report_evidence (report_id, submission_seq, position, asset_id, object_key) VALUES ('%s', 0, %d, '019c0000-0000-7000-8000-0000000000a1', 'k')", report0, MaxEvidence)},
		{"補充的佐證沒有指向補充", "report_evidence_supplement_check", "INSERT INTO moderation.report_evidence (report_id, submission_seq, position, asset_id, object_key) VALUES ('" + report0 + "', 1, 0, '019c0000-0000-7000-8000-0000000000a1', 'k')"},
		{"補充的佐證指向的補充不是這一次送出", "report_evidence_supplement_fkey", "INSERT INTO moderation.report_evidence (report_id, submission_seq, position, supplement_id, asset_id, object_key) SELECT '" + report0 + "', 2, 0, id, '019c0000-0000-7000-8000-0000000000a1', 'k' FROM moderation.report_supplements WHERE report_id = '" + report0 + "'"},
		{"佐證的補充屬於別的通報", "report_evidence_supplement_fkey", "INSERT INTO moderation.report_evidence (report_id, submission_seq, position, supplement_id, asset_id, object_key) SELECT '" + report1 + "', 1, 0, id, '019c0000-0000-7000-8000-0000000000a1', 'k' FROM (SELECT id FROM moderation.report_supplements LIMIT 1) x"},
		{"補充超過 10 則", "report_supplements_seq_check", fmt.Sprintf("INSERT INTO moderation.report_supplements (id, report_id, seq, description, created_at) VALUES (uuidv7(), '%s', %d, 'x', now())", report0, MaxSupplements+1)},
		{"同一筆通報的補充序號重複", "report_supplements_report_seq_key", "INSERT INTO moderation.report_supplements (id, report_id, seq, description, created_at) VALUES (uuidv7(), '" + report0 + "', 1, 'x', now())"},
		{"補充是空的", "report_supplements_description_check", "INSERT INTO moderation.report_supplements (id, report_id, seq, description, created_at) VALUES (uuidv7(), '" + report0 + "', 2, '', now())"},
		{"移動紀錄的來源案件是別家店的", "report_case_moves_from_fkey", insertMove + report0 + "', $1, '" + foreignID + "', '" + caseID + "', 1, now())"},
		{"移動紀錄的目標案件是別家店的", "report_case_moves_to_fkey", insertMove + report0 + "', $1, '" + caseID + "', '" + foreignID + "', 1, now())"},
		{"移動紀錄的通報是別家店的", "report_case_moves_report_fkey", insertMove + report0 + "', " + otherStoreID + ", '" + foreignID + "', '" + foreignSecondID + "', 1, now())"},
		{"移動紀錄的來源和目標相同", "report_case_moves_distinct_check", insertMove + report0 + "', $1, '" + caseID + "', '" + caseID + "', 1, now())"},
		{"措施的來源案件是別家店的", "measures_source_case_fkey", "UPDATE moderation.measures SET source_case_id = '" + foreignID + "' WHERE id = '" + measureID + "'"},
		{"註記兩個都不掛", "governance_notes_owner_check", "INSERT INTO moderation.governance_notes (note_id, admin_id, body, created_at) VALUES (uuidv7(), 1, 'x', now())"},
		{"註記兩個都掛", "governance_notes_owner_check", "INSERT INTO moderation.governance_notes (note_id, measure_id, case_id, admin_id, body, created_at) VALUES (uuidv7(), '" + measureID + "', '" + caseID + "', 1, 'x', now())"},
		{"措施的註記帶嚴重度", "governance_notes_severity_check", "INSERT INTO moderation.governance_notes (note_id, measure_id, admin_id, body, severity_from, severity_to, created_at) VALUES (uuidv7(), '" + measureID + "', 1, 'x', 'LOW', 'HIGH', now())"},
		{"案件的註記改前改後相同", "governance_notes_severity_check", "INSERT INTO moderation.governance_notes (note_id, case_id, admin_id, body, severity_from, severity_to, created_at) VALUES (uuidv7(), '" + caseID + "', 1, 'x', 'LOW', 'LOW', now())"},
		{"案件的註記只有改前", "governance_notes_severity_check", "INSERT INTO moderation.governance_notes (note_id, case_id, admin_id, body, severity_from, created_at) VALUES (uuidv7(), '" + caseID + "', 1, 'x', 'LOW', now())"},
		{"同一家店同一個類別第二個進行中的案件", "store_cases_one_open", "INSERT INTO moderation.store_cases (id, store_id, category, severity, opened_at, opened_by_admin_id, updated_at) VALUES (uuidv7(), $1, 'FRAUD', 'LOW', now(), 1, now())"},
		{"案件的類別是 OTHER", "store_cases_category_check", "INSERT INTO moderation.store_cases (id, store_id, category, severity, opened_at, opened_by_admin_id, updated_at) VALUES (uuidv7(), $1, 'OTHER', 'LOW', now(), 1, now())"},
		{"案件結案沒有原因", "store_cases_close_check", "UPDATE moderation.store_cases SET closed_at = now(), closed_by_admin_id = 1 WHERE id = '" + caseID + "'"},
		{"以沒有通報關閉卻帶決定", "store_cases_close_check", "UPDATE moderation.store_cases SET closed_at = now(), closed_by_admin_id = 1, close_reason = 'NO_REPORTS', decision = 'NO_ACTION' WHERE id = '" + caseID + "'"},
		{"決定了卻沒有決定的值", "store_cases_close_check", "UPDATE moderation.store_cases SET closed_at = now(), closed_by_admin_id = 1, close_reason = 'DECIDED' WHERE id = '" + caseID + "'"},
		{"結案時間早於開案", "store_cases_close_check", "UPDATE moderation.store_cases SET closed_at = opened_at - interval '1 day', closed_by_admin_id = 1, close_reason = 'DECIDED', decision = 'NO_ACTION' WHERE id = '" + caseID + "'"},
		{"案件版本是 0", "store_cases_version_check", "UPDATE moderation.store_cases SET version = 0 WHERE id = '" + caseID + "'"},
		{"認定被撤銷卻沒有撤銷的紀錄", "violations_revoked_check", "UPDATE moderation.violations SET status = 'REVOKED' WHERE id = '" + m.Findings[0].ID.String() + "'"},
		{"認定帶升級前的嚴重度卻沒有升級", "violations_escalation_check", "UPDATE moderation.violations SET escalated_from = 'MEDIUM' WHERE id = '" + m.Findings[0].ID.String() + "'"},
		{"認定的嚴重度不認得", "violations_severity_check", "UPDATE moderation.violations SET severity = 'WHATEVER' WHERE id = '" + m.Findings[0].ID.String() + "'"},
	} {
		f.wantViolates(t, v.name, v.constraint, strings.ReplaceAll(v.sql, "$1", storeID))
	}
	_, nullErr := f.db.Conn(ctx).Exec(ctx, "INSERT INTO moderation.store_reports (id, store_id, category, description, created_at, updated_at) VALUES (uuidv7(), $1, 'FOOD_SAFETY', 'x', now(), now())", s.StoreID)
	var notNull *pgconn.PgError
	if !errors.As(nullErr, &notNull) || notNull.Code != "23502" || notNull.ColumnName != "reporter_buyer_id" {
		t.Errorf("reporter_buyer_id 為 NULL 的通報要被 NOT NULL 擋下：%v", nullErr)
	}
	for _, e := range []struct{ seq, position int }{{0, 0}, {0, MaxEvidence - 1}} {
		if _, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO moderation.report_evidence (report_id, submission_seq, position, asset_id, object_key) VALUES ($1, $2, $3, '019c0000-0000-7000-8000-0000000000a1', 'k')", members[0].ID, e.seq, e.position); err != nil {
			t.Errorf("第 %d 次送出的位置 %d 的佐證要接受：%v", e.seq, e.position, err)
		}
	}
	for _, position := range []int{0, MaxEvidence - 1} {
		if _, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO moderation.report_evidence (report_id, submission_seq, position, supplement_id, asset_id, object_key) SELECT report_id, seq, $2, id, '019c0000-0000-7000-8000-0000000000a1', 'k' FROM moderation.report_supplements WHERE report_id = $1 AND seq = 1", members[0].ID, position); err != nil {
			t.Errorf("補充的位置 %d 的佐證要接受：%v", position, err)
		}
	}
	_, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO moderation.report_evidence (report_id, submission_seq, position, asset_id, object_key) VALUES ($1, 0, 0, '019c0000-0000-7000-8000-0000000000a1', 'k')", members[0].ID)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.ConstraintName != "report_evidence_pkey" {
		t.Errorf("同一次送出的同一個位置要被 report_evidence_pkey 擋下：%v", err)
	}
}

func TestRecomputeReadsMeasuresAfterLockingTheStores(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	suspended := record[seller.StoreSuspended](f)
	accountID, s := f.open(t)
	measureID := uuid.NewV7()
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		conn := f.db.Conn(ctx)
		if _, err := conn.Exec(ctx, `INSERT INTO moderation.measures (id, account_id, store_id, kind, basis, risk_ground, review_by, statement, current_revision, created_by_admin_id, created_at, updated_at, starts_at)
			VALUES ($1, $2, $3, 'SUSPENSION', 'RISK', 'FRAUD', $4, 'x', 1, 1, $5, $5, $5)`, measureID, accountID, s.StoreID, f.now.Add(7*24*time.Hour), f.now); err != nil {
			return err
		}
		if _, err := conn.Exec(ctx, `INSERT INTO moderation.measure_revisions (measure_id, revision, statement, admin_id, created_at) VALUES ($1, 1, 'x', 1, $2)`, measureID, f.now); err != nil {
			return err
		}
		return f.writeRestriction(ctx, measureID)
	}))
	held, release := make(chan struct{}), make(chan struct{})
	holding := make(chan error, 1)
	go func() {
		holding <- f.db.InTx(ctx, func(ctx context.Context) error {
			conn := f.db.Conn(ctx)
			if _, err := conn.Exec(ctx, "SELECT 1 FROM seller.stores WHERE store_id=$1 FOR UPDATE", s.StoreID); err != nil {
				return err
			}
			close(held)
			<-release
			if _, err := conn.Exec(ctx, "UPDATE moderation.measures SET status = 'REVOKED', revoked_reason = 'OTHER', revoked_by_admin_id = 1, revoked_at = $2 WHERE id = $1", measureID, f.now); err != nil {
				return err
			}
			return f.writeRestriction(ctx, measureID)
		})
	}()
	select {
	case <-held:
	case err := <-holding:
		t.Fatalf("holder: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		done <- f.db.InTx(ctx, func(ctx context.Context) error {
			return f.seller.RecomputeSuspension(ctx, accountID, f.now)
		})
	}()
	f.waitForLockWaiters(t, 1)
	close(release)
	must(t, <-holding)
	must(t, <-done)
	if f.openSuspensions(t) != 0 || len(suspended.all()) != 0 {
		t.Fatalf("recompute used the measure that was revoked while it waited: open=%d events=%+v", f.openSuspensions(t), suspended.all())
	}
}

func TestAppealWorksForAnAccountWhoseStintsAreAllClosed(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, _, m := f.appealable(t)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	if _, err := f.seller.CurrentStore(ctx, accountID); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("the account must have no current store: %v", err)
	}
	appealed := f.appeal(t, accountID, m, "誤判")
	if appealed.Appeal() == nil || appealed.Appeal().State != RequestPending {
		t.Fatalf("appealed=%+v", appealed)
	}
	if _, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: f.account(t), MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: "別人的"}); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("another account: %v", err)
	}
	admin := f.measureOf(t, m.ID)
	accepted, err := decideMeasureAppeal(ctx, f.module, m.ID, DecideAppealInput{Action: "test", ExpectedVersion: admin.Version, AdminID: 9, Outcome: RequestAccepted, Reason: "接受"})
	must(t, err)
	if accepted.State != StateRevoked || f.openSuspensions(t) != 0 {
		t.Fatalf("accepting must end the effect and the period on the closed stint: %+v open=%d", accepted, f.openSuspensions(t))
	}
}

func TestMeasureCommandsRequireTheCurrentVersion(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	revokedEvents := record[MeasureRevoked](f)
	submitted := record[MeasureRequestSubmitted](f)
	decided := record[MeasureRequestDecided](f)
	edits := 0
	stale := func(m Measure) Measure {
		edits++
		statement := fmt.Sprintf("更新後的理由 %d", edits)
		updated, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: f.measureOf(t, m.ID).Version, Statement: &statement})
		must(t, err)
		if updated.Version != m.Version+1 && updated.Version <= m.Version {
			t.Fatalf("UpdateMeasure 必須讓版本前進：%d → %d", m.Version, updated.Version)
		}
		return updated
	}
	accountID, _, m := f.appealable(t)

	if _, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, Reason: RevokeOther}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("revoke 沒帶版本：%v", err)
	}
	if _, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, Reason: "誤判"}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("appeal 沒帶版本：%v", err)
	}
	appellant, _, contested := f.appealable(t)
	f.appeal(t, appellant, contested, "誤判")
	submits := len(submitted.all())
	if _, err := decideMeasureAppeal(ctx, f.module, contested.ID, DecideAppealInput{Action: "test", AdminID: 7, Outcome: RequestAccepted, Reason: "x"}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("decide 沒帶版本：%v", err)
	}

	updated := stale(m)
	if _, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: m.Version, Reason: RevokeOther}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("revoke 過時版本：%v", err)
	}
	if _, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: "誤判"}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("appeal 過時版本：%v", err)
	}
	if got := f.measureOf(t, m.ID); got.Version != updated.Version {
		t.Fatalf("被擋下的指令不能改版本：%d", got.Version)
	}

	appealed := f.appeal(t, accountID, updated, "誤判")
	if appealed.Version != updated.Version+1 || appealed.SellerVersion() != updated.SellerVersion() {
		t.Fatalf("appealed version=%d seller=%d", appealed.Version, appealed.SellerVersion())
	}
	if _, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: updated.SellerVersion(), Reason: "誤判"}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("申訴重送：%v", err)
	}
	if got := f.measureOf(t, m.ID); got.Version != appealed.Version || len(submitted.all()) != submits+1 {
		t.Fatalf("申訴重送不能寫入：version=%d events=%d", got.Version, len(submitted.all()))
	}

	shorter := appealed.EndsAt.Add(-time.Hour)
	changed, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: appealed.Version, ChangeEndsAt: true, EndsAt: &shorter})
	must(t, err)
	if changed.Version != appealed.Version+1 {
		t.Fatalf("縮短必須讓版本加一：%d → %d", appealed.Version, changed.Version)
	}
	if _, err := decideMeasureAppeal(ctx, f.module, m.ID, DecideAppealInput{Action: "test", AdminID: 7, ExpectedVersion: appealed.Version, Outcome: RequestAccepted, Reason: "x"}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("decide 過時版本：%v", err)
	}
	accepted, err := decideMeasureAppeal(ctx, f.module, m.ID, DecideAppealInput{Action: "test", AdminID: 7, ExpectedVersion: changed.Version, Outcome: RequestAccepted, Reason: "接受"})
	must(t, err)
	if accepted.Version != changed.Version+1 || accepted.Status != MeasureStatusRevoked {
		t.Fatalf("accepted=%+v", accepted)
	}
	if _, err := decideMeasureAppeal(ctx, f.module, m.ID, DecideAppealInput{Action: "test", AdminID: 7, ExpectedVersion: changed.Version, Outcome: RequestAccepted, Reason: "接受"}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("裁定重送：%v", err)
	}
	if got := f.measureOf(t, m.ID); got.Version != accepted.Version || len(decided.all()) != 1 || len(revokedEvents.all()) != 1 {
		t.Fatalf("裁定重送不能寫入：version=%d decided=%d revoked=%d", got.Version, len(decided.all()), len(revokedEvents.all()))
	}
	if _, err := decideMeasureAppeal(ctx, f.module, m.ID, DecideAppealInput{Action: "test", AdminID: 7, ExpectedVersion: accepted.Version, Outcome: RequestAccepted, Reason: "接受"}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("帶目前版本再裁定：%v", err)
	}

	_, s := f.open(t)
	w := f.violate(t, s.StoreID, SeverityMedium, MeasureWarning, nil)
	w2 := stale(w)
	if _, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: w.ID, AdminID: 7, ExpectedVersion: w.Version, Reason: RevokeAdminCorrection}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("revoke 過時版本：%v", err)
	}
	revoked, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: w.ID, AdminID: 7, ExpectedVersion: w2.Version, Reason: RevokeAdminCorrection})
	must(t, err)
	before := len(revokedEvents.all())
	if _, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: w.ID, AdminID: 7, ExpectedVersion: w2.Version, Reason: RevokeAdminCorrection}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("撤銷重送：%v", err)
	}
	if got := f.measureOf(t, w.ID); got.Version != revoked.Version || len(revokedEvents.all()) != before {
		t.Fatalf("撤銷重送不能寫入：version=%d events=%d→%d", got.Version, before, len(revokedEvents.all()))
	}
	if _, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: w.ID, AdminID: 7, ExpectedVersion: revoked.Version, Reason: RevokeAdminCorrection}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("帶目前版本再撤銷：%v", err)
	}
}

func TestStaleSellerEtagDoesNotConfirmOrWrite(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	submitted := record[MeasureRequestSubmitted](f)
	accountID, _, m := f.appealable(t)
	statement := "管理員改過的理由"
	_, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: m.Version, Statement: &statement})
	must(t, err)
	newToken, newAsset := f.stageSecure(t, media.Uploader{ID: accountID}, evidencePDF("new1"))
	for _, in := range []SubmitAppealInput{
		{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: "誤判", EvidenceTokens: []string{newToken}},
		{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: "別的理由"},
	} {
		if _, err := f.module.SubmitAppeal(ctx, in); apperr.KindOf(err) != apperr.KindVersionConflict {
			t.Fatalf("過時的 etag：%v", err)
		}
	}
	if len(submitted.all()) != 0 || f.countRows(t, "SELECT count(*) FROM moderation.measure_requests") != 0 {
		t.Fatal("過時的 etag 不能寫入")
	}
	f.wantAsset(t, newAsset, "STAGED")
}

func TestMeasureCanAppealFollowsTheSubmitAppealRule(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s, m := f.appealable(t)
	if !m.CanAppeal() {
		t.Fatal("an enforced measure without an appeal must be appealable")
	}
	appealed := f.appeal(t, accountID, m, "誤判")
	if appealed.CanAppeal() {
		t.Fatal("an appealed measure must not be appealable")
	}
	mine, err := f.module.AccountMeasure(ctx, accountID, m.ID)
	must(t, err)
	if mine.CanAppeal() {
		t.Fatal("the seller read must agree after the appeal")
	}
	other := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	revoked, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: other.ID, ExpectedVersion: other.Version, AdminID: 7, Reason: RevokeAdminCorrection})
	must(t, err)
	if revoked.CanAppeal() {
		t.Fatal("a revoked measure must not be appealable")
	}
	if _, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: other.ID, ExpectedVersion: revoked.SellerVersion(), Reason: "x"}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("appeal a revoked measure: %v", err)
	}
}

func TestUpdateMeasureComparesEndTimeAtMicrosecondPrecision(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, _, m := f.appealable(t)
	resend := func(stage string, cur Measure) {
		t.Helper()
		sub := cur.EndsAt.Add(500 * time.Nanosecond)
		got, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: 7, ExpectedVersion: f.measureOf(t, m.ID).Version, ChangeEndsAt: true, EndsAt: &sub})
		if err != nil {
			t.Fatalf("%s: a sub-microsecond difference must be a no-op, got %v", stage, err)
		}
		if got.Version != f.measureOf(t, m.ID).Version || !got.EndsAt.Equal(*cur.EndsAt) || got.CurrentRevision != cur.CurrentRevision {
			t.Fatalf("%s: revision %d -> %d, end %v -> %v", stage, cur.CurrentRevision, got.CurrentRevision, cur.EndsAt, got.EndsAt)
		}
	}
	resend("not appealed", m)
	f.appeal(t, accountID, m, "誤判")
	resend("appealed", f.measureOf(t, m.ID))
}

func TestEvidenceFailuresPointAtTheFailingToken(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s, m := f.appealable(t)
	f.everExposed(t, s.StoreID)
	f.probe.SetFailConfirm("down", errors.New("media：確認失敗（內部錯誤）"))
	stage := func(uploader media.Uploader, names []string) []string {
		tokens := make([]string, len(names))
		for i, name := range names {
			tokens[i] = name
			if strings.HasPrefix(name, "ok") {
				tokens[i], _ = f.stageSecure(t, uploader, evidencePDF(name))
			}
		}
		return tokens
	}
	submitReport := func(names ...string) error {
		_, err := f.module.SubmitStoreReport(ctx, SubmitReportInput{StoreID: s.StoreID, ReporterBuyerID: 5, AccountID: accountID + 1000, Category: policy.Fraud, Description: "附圖", EvidenceTokens: stage(media.Uploader{ID: accountID + 1000}, names)})
		return err
	}
	submitAppeal := func(names ...string) error {
		_, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: "已改善", EvidenceTokens: stage(media.Uploader{ID: accountID}, names)})
		return err
	}
	fields := func(err error) []string {
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput {
			return nil
		}
		return errField(err)
	}
	for name, submit := range map[string]func(...string) error{"通報": submitReport, "申訴": submitAppeal} {
		for _, c := range []struct {
			name   string
			tokens []string
			want   []string
		}{
			{"media 拒絕第二張", []string{"ok", "expired"}, []string{"EvidenceTokens[1]"}},
			{"兩張被 media 拒絕，一次全部回報", []string{"expired", "ok", "expired2"}, []string{"EvidenceTokens[0]", "EvidenceTokens[2]"}},
			{"第三張空白", []string{"ok", "ok2", " "}, []string{"EvidenceTokens[2]"}},
			{"張數上限指整個欄位", []string{"1", "2", "3", "4", "5", "6"}, []string{"EvidenceTokens"}},
		} {
			if got := fields(submit(c.tokens...)); !slices.Equal(got, c.want) {
				t.Errorf("%s／%s：欄位 = %v，預期 %v", name, c.name, got, c.want)
			}
		}
		if err := submit("ok", "expired"); err == nil || !strings.Contains(err.Error(), "確認 EvidenceTokens[1]") {
			t.Errorf("%s：缺少 media 的原因：%v", name, err)
		}
		if err := submit("ok", "down"); err == nil || apperr.KindOf(err) == apperr.KindInvalidInput {
			t.Errorf("%s：media 的內部錯誤不能變成欄位錯誤：%v", name, err)
		}
		var publicTokens []string
		uploader := media.Uploader{ID: accountID + 1000}
		if name == "申訴" {
			uploader = media.Uploader{ID: accountID}
		}
		for range 2 {
			token, _ := f.stagePublic(t, uploader)
			publicTokens = append(publicTokens, token)
		}
		if got := fields(submit(publicTokens...)); !slices.Equal(got, []string{"EvidenceTokens[0]", "EvidenceTokens[1]"}) {
			t.Errorf("%s：非機敏上傳欄位 = %v", name, got)
		}
	}
}

func TestStoreOwnershipIsTakenFromTheStore(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	_, other := f.open(t)
	missing := other.StoreID + 1000
	root := f.contentMatchRoot(t, s.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
	assess := AssessRepostInput{StoreID: missing, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: candidate, PDQDistance: 18, TitleJaccard: 0.50}
	_, err := f.module.SubmitStoreReport(ctx, SubmitReportInput{StoreID: missing, ReporterBuyerID: 5, Category: policy.Fraud, Description: "x"})
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Errorf("對不存在的店檢舉：%v", err)
	}
	if _, err := f.module.CreateMeasure(ctx, f.warningFrom(missing)); apperr.KindOf(err) != apperr.KindNotFound {
		t.Errorf("對不存在的店處分：%v", err)
	}
	if _, err := f.assessMatch(t, assess); apperr.KindOf(err) != apperr.KindNotFound {
		t.Errorf("對不存在的店送比對：%v", err)
	}
	for _, table := range []string{"store_reports", "violations", "measures", "match_reviews"} {
		if n := f.countRows(t, "SELECT count(*) FROM moderation."+table+" WHERE store_id = $1", missing); n != 0 {
			t.Errorf("%s=%d：不存在的店不得留下任何列", table, n)
		}
	}
	assess.StoreID = s.StoreID
	if _, err := f.assessMatch(t, assess); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"violations", "measures", "match_reviews"} {
		if n := f.countRows(t, "SELECT count(*) FROM moderation."+table+" WHERE store_id = $1", s.StoreID); n == 0 {
			t.Errorf("%s 沒有任何列可驗", table)
		}
		if n := f.countRows(t, "SELECT count(*) FROM moderation."+table+" WHERE store_id = $1 AND account_id <> $2", s.StoreID, accountID); n != 0 {
			t.Errorf("%s=%d：帳號要取自店家", table, n)
		}
	}
	if n := f.countRows(t, `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'moderation' AND table_name = 'measure_requests' AND column_name = 'account_id'`); n != 0 {
		t.Error("measure_requests 不存 account_id（沒有讀者）")
	}
}
