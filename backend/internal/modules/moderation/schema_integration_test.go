//go:build integration

package moderation

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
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
		{"cases", "cases_decision_category_check", stringsOf(policy.Assessable())},
		{"cases", "cases_decision_action_check", stringsOf(model.Actions())},
		{"reports", "reports_category_check", stringsOf(policy.CommunityReporterSelectable())},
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
		{"match_reviews", "match_reviews_admin_check", stringsOf(MeasureSystemCauseValues())},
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
	insert := func(kind string, decision, category, action *string, adminID *int64, closedAt *time.Time, measureOverride ...bool) error {
		var contentID *uuid.UUID
		var buyerID *int64
		if kind == "BUYER" {
			b := int64(7)
			buyerID = &b
		} else {
			c := uuid.NewV7()
			contentID = &c
		}
		hasMeasure := action != nil && *action != "HIDE"
		if len(measureOverride) > 0 {
			hasMeasure = measureOverride[0]
		}
		var measureID *uuid.UUID
		if hasMeasure {
			m := uuid.NewV7()
			measureID = &m
		}
		_, err := f.db.Conn(context.Background()).Exec(context.Background(), `INSERT INTO moderation.cases
			(id, target_kind, content_id, buyer_id, opened_at, decision, decision_category, decision_action, decided_by_admin_id, closed_at, measure_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`, uuid.NewV7(), kind, contentID, buyerID, opened, decision, category, action, adminID, closedAt, measureID)
		return err
	}
	violation, noViolation := ptr("VIOLATION"), ptr("NO_VIOLATION")
	for name, c := range map[string]struct {
		kind                    string
		decision, category, act *string
		admin                   *int64
		closedAt                *time.Time
		measure                 bool
	}{
		"下架沒有措施 ID":  {"POST", violation, ptr("FOOD_SAFETY"), ptr("TAKEDOWN"), &admin, &closed, false},
		"警告沒有措施 ID":  {"COMMENT", violation, ptr("SPAM"), ptr("WARN"), &admin, &closed, false},
		"停權沒有措施 ID":  {"COMMENT", violation, ptr("SPAM"), ptr("BAN"), &admin, &closed, false},
		"隱藏帶了措施 ID":  {"COMMENT", violation, ptr("SPAM"), ptr("HIDE"), &admin, &closed, true},
		"進行中帶了措施 ID": {"POST", none, none, none, nil, nil, true},
	} {
		if err := insert(c.kind, c.decision, c.category, c.act, c.admin, c.closedAt, c.measure); err == nil {
			t.Errorf("%s：要被 cases_measure_check 擋下", name)
		}
	}
	for name, c := range map[string]struct {
		kind                    string
		decision, category, act *string
		admin                   *int64
		closedAt                *time.Time
	}{
		"決定沒有管理員與結案時間":  {"COMMENT", noViolation, none, none, nil, nil},
		"有結案時間沒有決定":     {"COMMENT", none, none, none, nil, &closed},
		"違規沒有類別":        {"COMMENT", violation, none, ptr("HIDE"), &admin, &closed},
		"違規沒有處置":        {"COMMENT", violation, ptr("SPAM"), none, &admin, &closed},
		"不違規帶了類別":       {"COMMENT", noViolation, ptr("SPAM"), none, &admin, &closed},
		"貼文不能隱藏":        {"POST", violation, ptr("SPAM"), ptr("HIDE"), &admin, &closed},
		"貼文不能停權":        {"POST", violation, ptr("SPAM"), ptr("BAN"), &admin, &closed},
		"買家不能下架":        {"BUYER", violation, ptr("SPAM"), ptr("TAKEDOWN"), &admin, &closed},
		"買家不能隱藏":        {"BUYER", violation, ptr("SPAM"), ptr("HIDE"), &admin, &closed},
		"評價不能下架":        {"REVIEW", violation, ptr("FOOD_SAFETY"), ptr("TAKEDOWN"), &admin, &closed},
		"評價回覆不能隱藏":      {"REVIEW_REPLY", violation, ptr("SPAM"), ptr("HIDE"), &admin, &closed},
		"評價回覆不能警告":      {"REVIEW_REPLY", violation, ptr("SPAM"), ptr("WARN"), &admin, &closed},
		"評價回覆不能停權":      {"REVIEW_REPLY", violation, ptr("HARASSMENT"), ptr("BAN"), &admin, &closed},
		"OTHER 不能當認定類別": {"COMMENT", violation, ptr("OTHER"), ptr("HIDE"), &admin, &closed},
		"結案早於開案":        {"COMMENT", noViolation, none, none, &admin, ptr(opened.Add(-time.Hour))},
	} {
		if err := insert(c.kind, c.decision, c.category, c.act, c.admin, c.closedAt); err == nil {
			t.Errorf("%s：要被 CHECK 擋下", name)
		}
	}
	for name, c := range map[string]struct {
		kind                    string
		decision, category, act *string
	}{
		"進行中":    {"COMMENT", none, none, none},
		"不違規":    {"FORUM_ENTRY", noViolation, none, none},
		"留言隱藏":   {"COMMENT", violation, ptr("HATE"), ptr("HIDE")},
		"買家警告":   {"BUYER", violation, ptr("SEXUAL_CONTENT"), ptr("WARN")},
		"買家停權":   {"BUYER", violation, ptr("HARASSMENT"), ptr("BAN")},
		"貼文下架":   {"POST", violation, ptr("FOOD_SAFETY"), ptr("TAKEDOWN")},
		"留言警告":   {"COMMENT", violation, ptr("SPAM"), ptr("WARN")},
		"評價隱藏":   {"REVIEW", violation, ptr("SPAM"), ptr("HIDE")},
		"評價警告":   {"REVIEW", violation, ptr("SPAM"), ptr("WARN")},
		"評價停權":   {"REVIEW", violation, ptr("HARASSMENT"), ptr("BAN")},
		"聊天隱藏":   {"CHAT_MESSAGE", violation, ptr("HARASSMENT"), ptr("HIDE")},
		"聊天警告":   {"CHAT_MESSAGE", violation, ptr("HARASSMENT"), ptr("WARN")},
		"聊天停權":   {"CHAT_MESSAGE", violation, ptr("HARASSMENT"), ptr("BAN")},
		"聊天下架":   {"CHAT_MESSAGE", violation, ptr("FOOD_SAFETY"), ptr("TAKEDOWN")},
		"評價回覆下架": {"REVIEW_REPLY", violation, ptr("FOOD_SAFETY"), ptr("TAKEDOWN")},
	} {
		adminID, closedAt := &admin, &closed
		if c.decision == nil {
			adminID, closedAt = nil, nil
		}
		if err := insert(c.kind, c.decision, c.category, c.act, adminID, closedAt); err != nil {
			t.Errorf("%s：合法的組合要通過：%v", name, err)
		}
	}
}

func TestCaseReversalChecks(t *testing.T) {
	t.Parallel()
	f := setup(t)
	opened := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	closed := opened.Add(time.Hour)
	insert := func(action string, reversedAt *time.Time, by *int64, reason *string) error {
		var measureID *uuid.UUID
		if action != "HIDE" {
			measureID = ptr(uuid.NewV7())
		}
		_, err := f.db.Conn(context.Background()).Exec(context.Background(), `INSERT INTO moderation.cases
			(id, target_kind, content_id, opened_at, decision, decision_category, decision_action, decided_by_admin_id, closed_at, reversed_at, reversed_by_admin_id, reverse_reason, measure_id)
			VALUES ($1, 'COMMENT', $2, $3, 'VIOLATION', 'SPAM', $4, 1, $5, $6, $7, $8, $9)`, uuid.NewV7(), uuid.NewV7(), opened, action, closed, reversedAt, by, reason, measureID)
		return err
	}
	at, early, admin := closed.Add(time.Hour), closed.Add(-time.Minute), int64(3)
	for name, c := range map[string]struct {
		action string
		at     *time.Time
		by     *int64
		reason *string
	}{
		"只有時間":      {"HIDE", &at, nil, nil},
		"沒有原因":      {"HIDE", &at, &admin, nil},
		"沒有管理員":     {"HIDE", &at, nil, ptr("誤判")},
		"WARN 不能撤銷": {"WARN", &at, &admin, ptr("誤判")},
		"撤銷早於結案":    {"HIDE", &early, &admin, ptr("誤判")},
		"原因有尾端空白":   {"HIDE", &at, &admin, ptr("誤判 ")},
		"原因空字串":     {"HIDE", &at, &admin, ptr("")},
		"管理員不是正數":   {"HIDE", &at, ptr(int64(0)), ptr("誤判")},
	} {
		if err := insert(c.action, c.at, c.by, c.reason); err == nil {
			t.Errorf("%s：要被 CHECK 擋下", name)
		}
	}
	if err := insert("HIDE", &at, &admin, ptr("誤判")); err != nil {
		t.Errorf("合法的撤銷：%v", err)
	}
	if err := insert("HIDE", nil, nil, nil); err != nil {
		t.Errorf("沒有撤銷：%v", err)
	}
	if _, err := f.db.Conn(context.Background()).Exec(context.Background(), `INSERT INTO moderation.cases (id, target_kind, content_id, opened_at, reversed_at, reversed_by_admin_id, reverse_reason)
		VALUES ($1, 'COMMENT', $2, $3, $4, 3, '誤判')`, uuid.NewV7(), uuid.NewV7(), opened, at); err == nil {
		t.Error("進行中的案件不能有撤銷")
	}
}

func ptr[T any](v T) *T { return &v }
