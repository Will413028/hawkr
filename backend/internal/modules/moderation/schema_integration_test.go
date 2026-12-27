//go:build integration

package moderation

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func stringsOf[T ~string](vs []T) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = string(v)
	}
	return out
}

func TestChecksMatchGo(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	upperSnake := regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)*$`)
	for _, tt := range []struct {
		table, name string
		values      []string
	}{
		{"cases", "cases_target_kind_check", stringsOf(model.TargetKinds())},
		{"cases", "cases_decision_check", []string{string(DecisionViolation), string(DecisionNoViolation)}},
		{"case_measures", "case_measures_relation_check", stringsOf(model.CaseRelations())},
		{"cases", "cases_severity_check", stringsOf(policy.SeverityValues())},
		{"reports", "reports_mark_check", stringsOf(model.ReportMarks())},
		{"report_submissions", "report_submissions_category_check", stringsOf(policy.ReporterSelectableFor(contentkind.Store))},
		{"report_submissions", "report_submissions_evidence_owner_kind_check", stringsOf(model.EvidenceOwners())},
		{"measures", "measures_kind_check", stringsOf(StoredMeasureKindValues())},
		{"measures", "measures_basis_value_check", stringsOf(BasisValues())},
		{"measures", "measures_risk_ground_check", stringsOf(seller.RiskGroundValues())},
		{"measures", "measures_status_check", stringsOf(sanction.MeasureStatusValues())},
		{"measures", "measures_revoked_reason_check", stringsOf(RevokeReasonValues())},
		{"measures", "measures_termination_ground_check", stringsOf(TerminationGroundValues())},
		{"measures", "measures_system_cause_check", stringsOf(MeasureCreatorSystemCauseValues())},
		{"measure_revisions", "measure_revisions_system_cause_check", stringsOf(MeasureRevisionSystemCauseValues())},
		{"measure_requests", "measure_requests_kind_check", stringsOf(RequestKindValues())},
		{"measure_requests", "measure_requests_state_check", stringsOf(RequestStateValues())},
		{"measure_requests", "measure_requests_close_cause_check", stringsOf(RequestCloseCauseValues())},
		{"match_reviews", "match_reviews_status_check", stringsOf(MatchReviewStatusValues())},
		{"match_reviews", "match_reviews_admin_check", stringsOf(MatchReviewSystemCauseValues())},
		{"store_reports", "store_reports_category_check", stringsOf(policy.ReporterSelectable())},
		{"store_reports", "store_reports_outcome_check", stringsOf(OutcomeValues())},
		{"store_cases", "store_cases_category_check", stringsOf(policy.Assessable())},
		{"store_cases", "store_cases_severity_check", stringsOf(SeverityValues())},
		{"store_cases", "store_cases_close_check", append(stringsOf(CaseCloseReasonValues()), stringsOf(DecisionValues())...)},
		{"case_inquiries", "case_inquiries_kind_check", stringsOf(InquiryKindValues())},
		{"case_inquiries", "case_inquiries_reply_check", stringsOf(InquiryReplyChannelValues())},
		{"case_inquiries", "case_inquiries_withdraw_check", stringsOf(InquiryWithdrawCauseValues())},
		{"authority_orders", "authority_orders_kind_check", stringsOf(AuthorityOrderKindValues())},
		{"authority_order_targets", "authority_order_targets_notice_check", stringsOf(AuthorityNoticeKindValues())},
		{"authority_order_hold_extensions", "authority_order_hold_extensions_cause_check", stringsOf(HoldExtensionCauseValues())},
		{"violations", "violations_category_check", stringsOf(policy.Assessable())},
		{"violations", "violations_severity_check", stringsOf(SeverityValues())},
		{"violations", "violations_status_check", stringsOf(ViolationStatusValues())},
		{"violations", "violations_revoked_reason_check", stringsOf(RevokeReasonValues())},
	} {
		for _, v := range tt.values {
			if !upperSnake.MatchString(v) {
				t.Fatalf("%s：%q 不是 UPPER_SNAKE", tt.name, v)
			}
		}
		var def string
		must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = $1::regclass AND conname = $2", "moderation."+tt.table, tt.name).Scan(&def))
		var actual []string
		for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(def, -1) {
			actual = append(actual, m[1])
		}
		want := slices.Clone(tt.values)
		slices.Sort(actual)
		slices.Sort(want)
		if !slices.Equal(actual, want) {
			t.Errorf("%s：DB %v，Go %v", tt.name, actual, want)
		}
	}
	for _, tt := range []struct {
		table, name, column string
		lower, upper        int
	}{
		{"report_evidence", "report_evidence_position_check", "position", 0, MaxEvidence - 1},
		{"report_evidence", "report_evidence_submission_check", "submission_seq", 0, MaxSupplements},
		{"report_supplements", "report_supplements_seq_check", "seq", 1, MaxSupplements},
		{"case_inquiry_reply_evidence", "case_inquiry_reply_evidence_position_check", "position", 0, MaxEvidence - 1},
		{"submission_evidence", "submission_evidence_position_check", "position", 0, MaxEvidence - 1},
	} {
		var def string
		must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid=$1::regclass AND conname=$2", "moderation."+tt.table, tt.name).Scan(&def))
		bound := func(op string) int {
			m := regexp.MustCompile(`"?` + tt.column + `"? ` + op + ` (\d+)\b`).FindStringSubmatch(def)
			if m == nil {
				t.Fatalf("%s：%s 沒有 %s %s 的界限：%s", tt.table, tt.name, tt.column, op, def)
			}
			n, err := strconv.Atoi(m[1])
			must(t, err)
			return n
		}
		if lower, upper := bound(">="), bound("<="); lower != tt.lower || upper != tt.upper {
			t.Errorf("%s：DB 的界限是 [%d, %d]，Go 是 [%d, %d]：%s", tt.name, lower, upper, tt.lower, tt.upper, def)
		}
	}
}

func TestCaseChecksRejectIllegalStates(t *testing.T) {
	t.Parallel()
	f := setup(t)
	opened := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	closed := opened.Add(time.Hour)
	admin := int64(1)
	var none *string
	insert := func(decision, note *string, adminID *int64, closedAt *time.Time) error {
		_, err := f.db.Conn(context.Background()).Exec(context.Background(), `INSERT INTO moderation.cases
			(id, target_kind, content_id, subject_buyer_id, severity, due_at, opened_at, decision, decision_note, decided_by_admin_id, closed_at)
			VALUES ($1, 'COMMENT', $2, 1, 'MEDIUM', $3, $3, $4, $5, $6, $7)`, uuid.NewV7(), uuid.NewV7(), opened, decision, note, adminID, closedAt)
		return err
	}
	violation, noViolation := ptr("VIOLATION"), ptr("NO_VIOLATION")
	for name, c := range map[string]struct {
		decision, note *string
		admin          *int64
		closedAt       *time.Time
	}{
		"決定沒有管理員與結案時間": {noViolation, none, nil, nil},
		"有結案時間沒有決定":    {none, none, nil, &closed},
		"進行中帶了說明":      {none, ptr("說明"), nil, nil},
		"說明是空字串":       {violation, ptr(""), &admin, &closed},
		"說明有尾端空白":      {violation, ptr("說明 "), &admin, &closed},
		"說明太長":         {violation, ptr(strings.Repeat("字", model.MaxDecisionNoteRunes+1)), &admin, &closed},
		"結案早於開案":       {noViolation, none, &admin, ptr(opened.Add(-time.Hour))},
	} {
		if err := insert(c.decision, c.note, c.admin, c.closedAt); err == nil {
			t.Errorf("%s：要被 CHECK 擋下", name)
		}
	}
	for name, c := range map[string]struct{ decision, note *string }{
		"進行中":   {none, none},
		"不違規":   {noViolation, none},
		"違規帶說明": {violation, ptr(strings.Repeat("字", model.MaxDecisionNoteRunes))},
	} {
		adminID, closedAt := &admin, &closed
		if c.decision == nil {
			adminID, closedAt = nil, nil
		}
		if err := insert(c.decision, c.note, adminID, closedAt); err != nil {
			t.Errorf("%s：合法的組合要通過：%v", name, err)
		}
	}
}

func TestAMeasureIsCreatedByOneCaseOnly(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	first := f.openCase(t, commentTarget(w.comment))
	d := mustV[CaseDetail](t)(f.decide(t, first, ActionWarn, policy.Spam))
	other := f.openCase(t, Target{Kind: TargetBuyer, BuyerID: w.author})
	link := func(relation string) error {
		_, err := f.db.Conn(context.Background()).Exec(context.Background(), `INSERT INTO moderation.case_measures (case_id, measure_id, relation, linked_by_admin_id, linked_at)
			VALUES ($1, $2, $3, 1, now())`, other.ID, *decidedMeasure(d), relation)
		return err
	}
	if err := link("CREATED"); err == nil {
		t.Fatal("同一筆處分不能由兩個案件建立")
	}
	if err := link("REUSED"); err != nil {
		t.Fatalf("沿用要可以：%v", err)
	}
}

func ptr[T any](v T) *T { return &v }
