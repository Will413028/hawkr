package seller

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1alpha1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type governanceModule struct {
	GovernanceModule
	report     moderation.AdminReport
	cases      moderation.AdminCase
	reportList moderation.ReportListInput
	reportPage moderation.AdminReportPage
	caseList   moderation.CaseListInput
	casePage   moderation.AdminCasePage
	caseNotes  moderation.CaseNoteListInput
	notePage   moderation.NotePage
	triage     moderation.TriageReportInput
	resolve    moderation.ResolveReportInput
	markSeen   moderation.MarkSupplementsSeenInput
	move       moderation.MoveReportInput
	moveResult moderation.MoveReportResult
	decideCase moderation.DecideCaseInput
	severity   moderation.ChangeCaseSeverityInput
	caseNote   moderation.CreateCaseNoteInput
	calls      int
}

func (m *governanceModule) AdminReports(_ context.Context, in moderation.ReportListInput) (moderation.AdminReportPage, error) {
	m.reportList = in
	return m.reportPage, nil
}

func (m *governanceModule) Report(context.Context, uuid.UUID) (moderation.AdminReport, error) {
	return m.report, nil
}

func (m *governanceModule) TriageReport(_ context.Context, in moderation.TriageReportInput) (moderation.AdminReport, error) {
	m.triage, m.calls = in, m.calls+1
	return m.report, nil
}

func (m *governanceModule) MarkReportSupplementsSeen(_ context.Context, in moderation.MarkSupplementsSeenInput) (moderation.AdminReport, error) {
	m.markSeen, m.calls = in, m.calls+1
	return m.report, nil
}

func (m *governanceModule) ResolveReport(_ context.Context, in moderation.ResolveReportInput) (moderation.AdminReport, error) {
	m.resolve, m.calls = in, m.calls+1
	return m.report, nil
}

func (m *governanceModule) MoveReport(_ context.Context, in moderation.MoveReportInput) (moderation.MoveReportResult, error) {
	m.move, m.calls = in, m.calls+1
	return m.moveResult, nil
}

func (m *governanceModule) AdminCases(_ context.Context, in moderation.CaseListInput) (moderation.AdminCasePage, error) {
	m.caseList = in
	return m.casePage, nil
}

func (m *governanceModule) StoreCase(context.Context, uuid.UUID) (moderation.AdminCase, error) {
	return m.cases, nil
}

func (m *governanceModule) DecideStoreCase(_ context.Context, in moderation.DecideCaseInput) (moderation.AdminCase, error) {
	m.decideCase, m.calls = in, m.calls+1
	return m.cases, nil
}

func (m *governanceModule) ChangeCaseSeverity(_ context.Context, in moderation.ChangeCaseSeverityInput) (moderation.AdminCase, error) {
	m.severity, m.calls = in, m.calls+1
	return m.cases, nil
}

func (m *governanceModule) CreateCaseNote(_ context.Context, in moderation.CreateCaseNoteInput) (moderation.GovernanceNote, error) {
	m.caseNote, m.calls = in, m.calls+1
	return moderation.GovernanceNote{ID: uuid.NewV7(), AdminID: in.AdminID, Body: in.Body, CreatedAt: governanceNow}, nil
}

func (m *governanceModule) CaseNotes(_ context.Context, in moderation.CaseNoteListInput) (moderation.NotePage, error) {
	m.caseNotes = in
	return m.notePage, nil
}

var governanceNow = time.Date(2026, 10, 4, 2, 0, 0, 0, time.UTC)

func foodSafetyReport() moderation.AdminReport {
	r := moderation.StoreReport{
		ID: uuid.NewV7(), StoreID: 12, Category: policy.FoodSafety, Description: "吃了不舒服", Version: 4,
		ReporterBuyerID: 500, CreatedAt: governanceNow, UpdatedAt: governanceNow,
		Evidence:       []moderation.Evidence{{AssetID: secretAssets[0], ObjectKey: "secure/governance/k1"}, {AssetID: secretAssets[1], ObjectKey: "secure/governance/k2"}},
		TriageDeadline: &model.Deadline{Start: governanceNow, Due: governanceNow.Add(4 * time.Hour)},
	}
	return moderation.AdminReport{Report: r, Availability: moderation.ReportFacts{Report: r}.Availability()}
}

func caseFixture(facts moderation.CaseFacts) moderation.AdminCase {
	facts.Case.ID, facts.Case.StoreID, facts.Case.Category, facts.Case.Severity = uuid.NewV7(), 12, policy.FoodSafety, moderation.SeverityHigh
	facts.Case.Version, facts.Case.OpenedAt, facts.Case.OpenedByAdminID, facts.Case.UpdatedAt = 6, governanceNow, 7, governanceNow
	return moderation.AdminCase{Case: facts.Case, Availability: facts.Availability()}
}

func adminIDOf(id int64) *int64 { return &id }

func riskMeasureFixture() moderation.Measure {
	ends := governanceNow.Add(72 * time.Hour)
	review := governanceNow.Add(7 * 24 * time.Hour)
	ground := model.RiskFraud
	id := uuid.NewV7()
	return moderation.Measure{
		ID: id, AccountID: 3, StoreID: 12, Kind: moderation.MeasureSuspension, Basis: moderation.BasisRisk, RiskGround: &ground, ReviewBy: &review,
		Status: moderation.MeasureStatusEnforced, Version: 3, CurrentRevision: 2, Creator: moderation.MeasureActor{AdminID: adminIDOf(7)}, CreatedAt: governanceNow, StartsAt: governanceNow, UpdatedAt: governanceNow,
		StatementToSeller: "給賣家", EndsAt: &ends, State: moderation.StateActive,
		Findings: []moderation.Violation{{ID: uuid.NewV7(), StoreID: 12, AccountID: 3, Category: policy.Fraud, Severity: moderation.SeverityHigh, Status: moderation.ViolationStatusEnforced, OriginMeasureID: id, CreatedAt: governanceNow}},
		Revisions: []moderation.MeasureRevision{
			{Revision: 1, StatementToSeller: "原本的理由", Author: moderation.MeasureActor{AdminID: adminIDOf(7)}, CreatedAt: governanceNow},
			{Revision: 2, StatementToSeller: "給賣家", EndsAt: &ends, Author: moderation.MeasureActor{AdminID: adminIDOf(8)}, CreatedAt: governanceNow},
		},
		Requests: []moderation.MeasureRequest{{
			ID: uuid.NewV7(), Kind: moderation.RequestKindAppeal, State: moderation.RequestPending, Reason: "已改善", SubmittedAt: governanceNow, Revision: 1,
			Evidence: []moderation.Evidence{{AssetID: secretAssets[2], ObjectKey: "secure/governance/k3"}},
		}},
	}
}

func TestGovernanceEnumsMatchTheModule(t *testing.T) {
	for name, got := range map[string][]string{
		"PolicyCategory":                 rpc.EnumMismatches[commonpb.PolicyCategory](policy.Values()),
		"ReportOutcome":                  rpc.EnumMismatches[pb.ReportOutcome](moderation.OutcomeValues()),
		"ReportState":                    rpc.EnumMismatches[adminpb.ReportState](moderation.ReportStateValues()),
		"CaseState":                      rpc.EnumMismatches[adminpb.CaseState](moderation.CaseStateValues()),
		"CaseCloseReason":                rpc.EnumMismatches[adminpb.CaseCloseReason](moderation.CaseCloseReasonValues()),
		"CaseDecision":                   rpc.EnumMismatches[adminpb.CaseDecision](moderation.DecisionValues()),
		"ViolationSeverity":              rpc.EnumMismatches[pb.ViolationSeverity](moderation.SeverityValues()),
		"MeasureRequestKind":             rpc.EnumMismatches[pb.MeasureRequestKind](moderation.RequestKindValues()),
		"RemediationUnavailableReason":   rpc.EnumMismatches[pb.RemediationUnavailableReason](moderation.RemediationUnavailableReasonValues()),
		"AppealUnavailableReason":        rpc.EnumMismatches[pb.AppealUnavailableReason](moderation.AppealUnavailableReasonValues()),
		"TerminationGround":              rpc.EnumMismatches[pb.TerminationGround](moderation.TerminationGroundValues()),
		"MeasureKind":                    rpc.EnumMismatches[pb.MeasureKind](moderation.MeasureKindValues()),
		"ContentKind":                    rpc.EnumMismatches[pb.ContentKind](contentkind.Subjects()),
		"ContentSnapshotState":           rpc.EnumMismatches[pb.ContentSnapshotState](moderation.SnapshotStateValues()),
		"MeasureBasis":                   rpc.EnumMismatches[pb.MeasureBasis](moderation.BasisValues()),
		"MeasureState":                   rpc.EnumMismatches[pb.MeasureState](moderation.MeasureStateValues()),
		"RevokeReason":                   rpc.EnumMismatches[pb.RevokeReason](moderation.RevokeReasonValues()),
		"AdminRevokeReason":              rpc.EnumMismatches[modpb.AdminRevokeReason](moderation.ManualRevokeReasonValues()),
		"LinkedIdentity":                 rpc.EnumMismatches[modpb.LinkedIdentity](moderation.LinkedIdentityValues()),
		"MeasureActionUnavailableReason": rpc.EnumMismatches[modpb.MeasureActionUnavailableReason](moderation.MeasureActionUnavailableReasonValues()),
		"MeasureSystemCause":             rpc.EnumMismatches[modpb.MeasureSystemCause](moderation.MeasureSystemCauseValues()),
	} {
		if len(got) != 0 {
			t.Errorf("%s：%v", name, got)
		}
	}
}

func TestGovernanceResponsesCarryEvidenceOnlyAsViewURIs(t *testing.T) {
	report := foodSafetyReport()
	m := &governanceModule{report: report}
	h := NewTestGovernance(t, m)
	got, err := h.GetReport(adminCtx(1), connect.NewRequest(&adminpb.GetReportRequest{Id: report.ID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	r := got.Msg.GetReport()
	if len(r.GetEvidence()) != 2 || r.GetEvidence()[1].GetPosition() != 1 ||
		r.GetEvidence()[1].GetViewUri() != "/api/files/admin/seller/reports/"+report.ID.String()+"/evidence/1" {
		t.Fatalf("evidence=%v", r.GetEvidence())
	}
	if r.GetReporterBuyerId() != "500" || r.GetState() != adminpb.ReportState_REPORT_STATE_AWAITING_TRIAGE ||
		!r.GetTriageDeadline().GetStartTime().AsTime().Equal(governanceNow) || !r.GetTriageDeadline().GetDueTime().AsTime().Equal(governanceNow.Add(4*time.Hour)) || r.GetTriageTime() != nil || r.GetEtag() != "4" {
		t.Fatalf("report=%v", r)
	}
	for _, raw := range []string{protojson.Format(got.Msg)} {
		if leaksSecretAsset(raw) || strings.Contains(raw, "secure/governance") {
			t.Fatalf("回應不得帶佐證的 asset ID 或 object key：%s", raw)
		}
	}
}

func TestAdminMeasureCarriesTheModulesCanFlags(t *testing.T) {
	m := riskMeasureFixture()
	out := ToAdminMeasure(m)
	if out.GetCanUpdateStatement() != m.CanUpdateStatement() || out.GetCanExtend() != m.CanExtend() || out.GetCanShorten() != m.CanShorten() ||
		out.GetCanEnd() != m.CanEnd() || out.GetCanRevoke() != m.CanRevoke() || out.GetCanScheduleReview() != m.CanScheduleReview() ||
		out.GetCanDecideAppeal() != m.CanDecideAppeal() || out.GetCanDecideRemediation() != m.CanDecideRemediation() ||
		out.GetCanRevokeFindings() != m.CanRevokeFindings() {
		t.Fatalf("out=%v", out)
	}
	if out.GetCanUpdateStatement() || out.GetCanRevoke() || !out.GetCanDecideAppeal() || !out.GetCanEnd() || !out.GetCanShorten() {
		t.Fatalf("有待裁定的申訴的 RISK 停權：out=%v", out)
	}
	m.Version = 8
	if ToAdminMeasure(m).GetEtag() != "8" {
		t.Fatal("後台的 etag 取自 version")
	}
}

func TestAdminMeasureCarriesTheActionUnavailabilitiesAndStoreName(t *testing.T) {
	m := riskMeasureFixture()
	m.StoreName = "小農直送"
	out := ToAdminMeasure(m)
	frozen := modpb.MeasureActionUnavailableReason_MEASURE_ACTION_UNAVAILABLE_REASON_REQUEST_PENDING_FROZEN
	appealPending := modpb.MeasureActionUnavailableReason_MEASURE_ACTION_UNAVAILABLE_REASON_APPEAL_PENDING
	reasonsOf := func(us []*modpb.MeasureActionUnavailability) []modpb.MeasureActionUnavailableReason {
		var out []modpb.MeasureActionUnavailableReason
		for _, u := range us {
			out = append(out, u.GetReason())
		}
		return out
	}
	if out.GetStoreName() != "小農直送" ||
		!slices.Equal(reasonsOf(out.GetUpdateStatementUnavailabilities()), []modpb.MeasureActionUnavailableReason{frozen}) ||
		!slices.Equal(reasonsOf(out.GetExtendUnavailabilities()), []modpb.MeasureActionUnavailableReason{frozen}) ||
		len(out.GetShortenUnavailabilities()) != 0 ||
		!slices.Equal(reasonsOf(out.GetRevokeUnavailabilities()), []modpb.MeasureActionUnavailableReason{appealPending}) {
		t.Fatalf("out=%v", out)
	}
	for _, c := range []struct {
		action moderation.MeasureAction
		can    bool
		items  []*modpb.MeasureActionUnavailability
	}{
		{moderation.MeasureActionUpdateStatement, out.GetCanUpdateStatement(), out.GetUpdateStatementUnavailabilities()},
		{moderation.MeasureActionExtend, out.GetCanExtend(), out.GetExtendUnavailabilities()},
		{moderation.MeasureActionShorten, out.GetCanShorten(), out.GetShortenUnavailabilities()},
		{moderation.MeasureActionRevoke, out.GetCanRevoke(), out.GetRevokeUnavailabilities()},
		{moderation.MeasureActionEnd, out.GetCanEnd(), out.GetEndUnavailabilities()},
	} {
		if c.can != (len(c.items) == 0) {
			t.Errorf("%s：can=%v items=%v", c.action, c.can, c.items)
		}
		want := m.ActionUnavailableReasons(c.action)
		if len(want) != len(c.items) {
			t.Fatalf("%s：items=%v want=%v", c.action, c.items, want)
		}
		for i, u := range c.items {
			if u.GetReason() == modpb.MeasureActionUnavailableReason_MEASURE_ACTION_UNAVAILABLE_REASON_UNSPECIFIED {
				t.Errorf("%s：UNSPECIFIED 不得出現在原因裡", c.action)
			}
			text := moderation.ActionUnavailableText(want[i], c.action).String()
			if text == "" || u.GetMessage().GetMessage() != text || u.GetMessage().GetLocale() != "zh-TW" {
				t.Errorf("%s[%d]：message=%v 要 %q（zh-TW）", c.action, i, u.GetMessage(), text)
			}
		}
	}
}

func TestAdminMeasureCarriesTheRemediationRequests(t *testing.T) {
	m := riskMeasureFixture()
	m.Requests = nil
	m.ReadAt = governanceNow
	ended, revoked := moderation.CloseCauseEnded, moderation.CloseCauseRevoked
	admin := int64(9)
	endedBySystem := moderation.MeasureSystemCauseMeasureEnded
	rejectedAt := governanceNow.Add(-time.Hour)
	reason := "佐證不足"
	m.Requests = []moderation.MeasureRequest{
		{ID: uuid.NewV7(), Kind: moderation.RequestKindRemediation, State: moderation.RequestPending, Reason: "第四次", SubmittedAt: governanceNow, Revision: 2,
			Evidence: []moderation.Evidence{{AssetID: secretAssets[3], ObjectKey: "secure/governance/k4"}}},
		{ID: uuid.NewV7(), Kind: moderation.RequestKindRemediation, State: moderation.RequestClosed, Reason: "第三次", SubmittedAt: governanceNow.Add(-2 * time.Hour), CloseCause: &ended,
			DecidedAt: &rejectedAt, Decider: &moderation.MeasureActor{SystemCause: &endedBySystem}},
		{ID: uuid.NewV7(), Kind: moderation.RequestKindRemediation, State: moderation.RequestClosed, Reason: "第二次", SubmittedAt: governanceNow.Add(-3 * time.Hour), CloseCause: &revoked,
			DecidedAt: &rejectedAt, Decider: &moderation.MeasureActor{AdminID: &admin}},
		{ID: uuid.NewV7(), Kind: moderation.RequestKindRemediation, State: moderation.RequestRejected, Reason: "第一次", SubmittedAt: governanceNow.Add(-4 * time.Hour), DecisionReason: &reason,
			DecidedAt: &rejectedAt, Decider: &moderation.MeasureActor{AdminID: &admin}},
		{ID: uuid.NewV7(), Kind: moderation.RequestKindAppeal, State: moderation.RequestRejected, Reason: "申訴", SubmittedAt: governanceNow.Add(-5 * time.Hour), DecisionReason: &reason,
			DecidedAt: &rejectedAt, Decider: &moderation.MeasureActor{AdminID: &admin}},
	}
	out := ToAdminMeasure(m)
	got := out.GetRequests()
	if len(got) != 5 || got[0].GetReason() != "第四次" || got[3].GetReason() != "第一次" || got[4].GetReason() != "申訴" ||
		got[0].GetKind() != pb.MeasureRequestKind_MEASURE_REQUEST_KIND_REMEDIATION || got[4].GetKind() != pb.MeasureRequestKind_MEASURE_REQUEST_KIND_APPEAL {
		t.Fatalf("申訴與補正在同一個清單、新到舊、帶 kind：%v", out)
	}
	if e := got[0].GetEvidence(); len(e) != 1 || e[0].GetViewUri() != "/api/files/admin/moderation/measure_requests/"+m.Requests[0].ID.String()+"/evidence/0" || got[0].GetRevision() != 2 {
		t.Fatalf("pending=%v", got[0])
	}
	if got[1].GetCloseCause() != pb.MeasureRequestCloseCause_MEASURE_REQUEST_CLOSE_CAUSE_ENDED || got[1].GetDecider().GetSystemCause() != modpb.MeasureSystemCause_MEASURE_SYSTEM_CAUSE_MEASURE_ENDED ||
		got[2].GetCloseCause() != pb.MeasureRequestCloseCause_MEASURE_REQUEST_CLOSE_CAUSE_REVOKED || got[2].GetDecider().GetAdminId() != "9" ||
		got[3].GetCloseCause() != pb.MeasureRequestCloseCause_MEASURE_REQUEST_CLOSE_CAUSE_UNSPECIFIED || got[3].GetDecisionReason() != "佐證不足" {
		t.Fatalf("close causes=%v", got)
	}
	if !out.GetCanDecideRemediation() || out.GetCanEnd() || out.GetNextRemediationTime() != nil {
		t.Fatalf("待處理的補正：可裁定、不能結束、沒有冷卻：%v", out)
	}
	for _, text := range []string{protojson.Format(out)} {
		if leaksSecretAsset(text) || strings.Contains(text, "secure/governance") {
			t.Fatalf("回應不得帶佐證的 asset ID 或 object key：%s", text)
		}
	}
	m.Requests = []moderation.MeasureRequest{
		{Kind: moderation.RequestKindRemediation, State: moderation.RequestRejected, DecidedAt: &rejectedAt},
		{Kind: moderation.RequestKindAppeal, State: moderation.RequestRejected, DecidedAt: &rejectedAt},
		{Kind: moderation.RequestKindRemediation, State: moderation.RequestRejected, DecidedAt: &rejectedAt},
	}
	cooled := ToAdminMeasure(m)
	if want := rejectedAt.Add(7 * 24 * time.Hour); !cooled.GetNextRemediationTime().AsTime().Equal(want) {
		t.Fatalf("三次駁回：冷卻到最近一次駁回後 7 天：%v", cooled.GetNextRemediationTime())
	}
}

func TestGovernanceCommandsUseTheCallingAdmin(t *testing.T) {
	report := foodSafetyReport()
	m := &governanceModule{report: report, cases: caseFixture(moderation.CaseFacts{})}
	h := NewTestGovernance(t, m)
	ctx := adminCtx(42)
	id := report.ID.String()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	caseID := uuid.NewV7()
	_, err := h.TriageReport(ctx, connect.NewRequest(&adminpb.TriageReportRequest{
		Id: id, AssessedCategory: commonpb.PolicyCategory_POLICY_CATEGORY_FOOD_SAFETY, Etag: "4",
		Target: &adminpb.CaseTarget{Target: &adminpb.CaseTarget_OpenNew{OpenNew: &adminpb.OpenNewCase{Severity: pb.ViolationSeverity_VIOLATION_SEVERITY_CRITICAL}}},
	}))
	must(err)
	_, err = h.ResolveReport(ctx, connect.NewRequest(&adminpb.ResolveReportRequest{Id: id, Outcome: pb.ReportOutcome_REPORT_OUTCOME_NO_VIOLATION, Note: "查無", Etag: "5"}))
	must(err)
	moved, err := h.MoveReport(ctx, connect.NewRequest(&adminpb.MoveReportRequest{
		Id: id, AssessedCategory: commonpb.PolicyCategory_POLICY_CATEGORY_FRAUD, Etag: "6",
		Target: &adminpb.CaseTarget{Target: &adminpb.CaseTarget_Join{Join: &adminpb.JoinCase{CaseId: caseID.String(), Etag: "3"}}},
	}))
	must(err)
	_, err = h.DecideCase(ctx, connect.NewRequest(&adminpb.DecideCaseRequest{Id: caseID.String(), Decision: adminpb.CaseDecision_CASE_DECISION_NO_ACTION, Note: "已確認", Etag: "7"}))
	must(err)
	_, err = h.ChangeCaseSeverity(ctx, connect.NewRequest(&adminpb.ChangeCaseSeverityRequest{
		Id: caseID.String(), Severity: pb.ViolationSeverity_VIOLATION_SEVERITY_LOW, Note: "事實更清楚", Etag: "8",
	}))
	must(err)
	if m.triage.AdminID != 42 || m.triage.ReportID != report.ID || m.triage.AssessedCategory != policy.FoodSafety || m.triage.Target.OpenNew == nil || *m.triage.Target.OpenNew != moderation.SeverityCritical || m.triage.Target.Join != nil || m.triage.ExpectedVersion != 4 ||
		m.resolve.AdminID != 42 || m.resolve.Outcome != moderation.StoreOutcomeNoViolation || m.resolve.Note != "查無" || m.resolve.ExpectedVersion != 5 ||
		m.move.AdminID != 42 || m.move.AssessedCategory != policy.Fraud || m.move.Target.Join == nil || m.move.Target.Join.CaseID != caseID || m.move.Target.Join.ExpectedVersion != 3 || m.move.Target.OpenNew != nil || m.move.ExpectedVersion != 6 || moved.Msg.GetSourceCaseClosed() ||
		m.decideCase.AdminID != 42 || m.decideCase.CaseID != caseID || m.decideCase.Decision != moderation.DecisionNoAction || m.decideCase.Note != "已確認" || m.decideCase.ExpectedVersion != 7 ||
		m.severity.AdminID != 42 || m.severity.Severity != moderation.SeverityLow || m.severity.Note != "事實更清楚" || m.severity.ExpectedVersion != 8 {
		t.Fatalf("triage=%+v resolve=%+v move=%+v decide=%+v severity=%+v", m.triage, m.resolve, m.move, m.decideCase, m.severity)
	}
}

func TestListReportsBindsThePageTokenToTheFilters(t *testing.T) {
	cursor := &moderation.StoreReportCursor{CreatedAt: governanceNow, ID: uuid.NewV7()}
	m := &governanceModule{reportPage: moderation.AdminReportPage{Items: []moderation.AdminReport{foodSafetyReport()}, Next: cursor}}
	h := NewTestGovernance(t, m)
	caseID := uuid.NewV7()
	req := &adminpb.ListReportsRequest{
		State: adminpb.ReportState_REPORT_STATE_IN_CASE, Category: commonpb.PolicyCategory_POLICY_CATEGORY_OTHER, StoreId: "12", CaseId: caseID.String(), CitableAsSource: true, PageSize: 1,
	}
	got, err := h.ListReports(adminCtx(1), connect.NewRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	if in := m.reportList; *in.State != moderation.ReportStateInCase || *in.Category != policy.Other || in.StoreID != 12 || in.CaseID == nil || *in.CaseID != caseID || !in.CitableAsSource || in.PageSize != 1 {
		t.Fatalf("in=%+v", in)
	}
	token := got.Msg.GetNextPageToken()
	req.PageToken = token
	if _, err := h.ListReports(adminCtx(1), connect.NewRequest(req)); err != nil || m.reportList.After == nil || *m.reportList.After != *cursor {
		t.Fatalf("after=%+v err=%v", m.reportList.After, err)
	}
	for name, change := range map[string]func(*adminpb.ListReportsRequest){
		"state":    func(r *adminpb.ListReportsRequest) { r.State = adminpb.ReportState_REPORT_STATE_RESOLVED },
		"category": func(r *adminpb.ListReportsRequest) { r.Category = commonpb.PolicyCategory_POLICY_CATEGORY_FRAUD },
		"store":    func(r *adminpb.ListReportsRequest) { r.StoreId = "13" },
		"case":     func(r *adminpb.ListReportsRequest) { r.CaseId = uuid.NewV7().String() },
		"citable":  func(r *adminpb.ListReportsRequest) { r.CitableAsSource = false },
	} {
		changed := proto.Clone(req).(*adminpb.ListReportsRequest)
		change(changed)
		_, err := h.ListReports(adminCtx(1), connect.NewRequest(changed))
		t.Run(name, func(t *testing.T) { wantInvalidArgument(t, err) })
	}
}

type evidenceModule struct {
	in      moderation.ReadEvidenceInput
	content model.FileContent
	err     error
	calls   int
}

func (e *evidenceModule) ReadEvidence(_ context.Context, in moderation.ReadEvidenceInput) (model.FileContent, error) {
	e.in, e.calls = in, e.calls+1
	return e.content, e.err
}

func serveEvidence(m *evidenceModule, log *slog.Logger, ctx context.Context, path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.Handle(EvidenceReportRoute, NewAdminEvidence(m, moderation.EvidenceReport, log))
	mux.Handle(EvidenceRequestRoute, NewAdminEvidence(m, moderation.EvidenceRequest, log))
	mux.Handle(EvidenceInquiryRoute, NewAdminEvidence(m, moderation.EvidenceInquiry, log))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
	return rec
}

func TestEvidenceEndpointsAuthorizeAdminsAndMapErrorsWithoutLeaking(t *testing.T) {
	report, request := uuid.NewV7(), uuid.NewV7()
	reportPath := "/api/files/admin/seller/reports/" + report.String() + "/evidence/1"
	appealPath := "/api/files/admin/moderation/measure_requests/" + request.String() + "/evidence/0"
	customer := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, ID: 5})
	for name, c := range map[string]struct {
		ctx  context.Context
		want int
	}{"visitor": {context.Background(), 401}, "customer": {customer, 403}} {
		m := &evidenceModule{}
		if rec := serveEvidence(m, nil, c.ctx, reportPath); rec.Code != c.want || m.calls != 0 || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("%s：code=%d calls=%d", name, rec.Code, m.calls)
		}
	}
	m := &evidenceModule{content: model.FileContent{Body: io.NopCloser(strings.NewReader("PDF")), ContentType: "application/pdf"}}
	rec := serveEvidence(m, nil, adminCtx(42), reportPath)
	if rec.Code != 200 || rec.Body.String() != "PDF" || rec.Header().Get("Content-Type") != "application/pdf" || rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		m.in != (moderation.ReadEvidenceInput{AdminID: 42, Kind: moderation.EvidenceReport, RefID: report, Position: 1}) {
		t.Fatalf("report：code=%d in=%+v", rec.Code, m.in)
	}
	if rec := serveEvidence(m, nil, adminCtx(42), appealPath); rec.Code != 200 || m.in != (moderation.ReadEvidenceInput{AdminID: 42, Kind: moderation.EvidenceRequest, RefID: request, Position: 0}) {
		t.Fatalf("appeal：code=%d in=%+v", rec.Code, m.in)
	}
	for _, bad := range []string{
		"/api/files/admin/seller/reports/not-a-uuid/evidence/0", "/api/files/admin/seller/reports/" + report.String() + "/evidence/x",
		"/api/files/admin/seller/reports/" + report.String() + "/evidence/-1",
	} {
		m := &evidenceModule{}
		if rec := serveEvidence(m, nil, adminCtx(42), bad); rec.Code != 404 || m.calls != 0 {
			t.Fatalf("%s：code=%d calls=%d", bad, rec.Code, m.calls)
		}
	}
	for name, c := range map[string]struct {
		err        error
		code       int
		retryAfter bool
		level      string
	}{
		"missing in media": {fmt.Errorf("x：%w", model.ErrFileMissing), 404, false, "ERROR"},
		"not secure":       {fmt.Errorf("x：%w", media.ErrNotSecure), 404, false, "ERROR"},
		"not found":        {apperr.DeveloperOnly(apperr.KindNotFound, "evidence not found"), 404, false, ""},
		"media down":       {errors.New("secret internal detail"), 500, false, "ERROR"},
	} {
		var logs strings.Builder
		rec := serveEvidence(&evidenceModule{err: c.err}, slog.New(slog.NewTextHandler(&logs, nil)), adminCtx(42), appealPath)
		if rec.Code != c.code || (rec.Header().Get("Retry-After") != "") != c.retryAfter || strings.Contains(rec.Body.String(), "secret") {
			t.Fatalf("%s：code=%d retry-after=%q body=%q", name, rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
		}
		if c.level == "" && logs.Len() != 0 || c.level != "" && !strings.Contains(logs.String(), "level="+c.level) {
			t.Fatalf("%s：log=%q，要 %q", name, logs.String(), c.level)
		}
	}
}

func terminationFixture(ground model.TerminationGround, basis model.MeasureBasis) moderation.Measure {
	m := riskMeasureFixture()
	m.Kind, m.Basis, m.RiskGround, m.ReviewBy, m.EndsAt = moderation.MeasureTermination, basis, nil, nil, nil
	m.TerminationGround = &ground
	m.StartsAt = governanceNow.Add(720 * time.Hour)
	m.State = moderation.StateScheduled
	m.Requests = nil
	m.ReadAt = governanceNow
	if basis == moderation.BasisContract {
		m.Findings = nil
	}
	return m
}

func TestAdminTerminationCarriesGroundDeadlineSourceAndLinkedAccounts(t *testing.T) {
	m := terminationFixture(model.GroundLinkedAccount, moderation.BasisContract)
	source, linked := uuid.NewV7(), uuid.NewV7()
	derivation := moderation.MeasureDerivationLinkedAccount
	m.DerivedFromMeasureID = &source
	m.Derivation = &derivation
	m.LinkedAccounts = []moderation.LinkedAccount{{AccountID: 5, StoreID: 21, StoreCode: 2600000021, Matched: model.LinkedUBN, LinkedMeasureID: &linked, CanCreateLinkedTermination: true}, {AccountID: 6, StoreID: 22, StoreCode: 2600000022, Matched: model.LinkedUBN}}
	cause := moderation.MeasureSystemCauseStoreClosed
	m.Revisions = []moderation.MeasureRevision{{Revision: 1, StatementToSeller: "s", Author: moderation.MeasureActor{AdminID: adminIDOf(7)}, CreatedAt: governanceNow}, {Revision: 2, StatementToSeller: "s", Author: moderation.MeasureActor{SystemCause: &cause}, CreatedAt: governanceNow}}
	out := ToAdminMeasure(m)
	if out.GetKind() != pb.MeasureKind_MEASURE_KIND_TERMINATION || out.GetBasis() != pb.MeasureBasis_MEASURE_BASIS_CONTRACT ||
		out.GetTerminationGround() != pb.TerminationGround_TERMINATION_GROUND_LINKED_ACCOUNT || out.GetSourceMeasureId() != source.String() ||
		out.GetState() != pb.MeasureState_MEASURE_STATE_SCHEDULED {
		t.Fatalf("out=%v", out)
	}
	if !out.GetPeriod().GetStartTime().AsTime().Equal(m.StartsAt) || out.GetPeriod().GetEndTime() != nil ||
		!out.GetAppealDeadlineTime().AsTime().Equal(m.StartsAt.Add(moderation.AppealWindow)) {
		t.Fatalf("period=%v deadline=%v", out.GetPeriod(), out.GetAppealDeadlineTime())
	}
	if len(out.GetLinkedAccounts()) != 2 || out.GetLinkedAccounts()[0].GetCanCreateLinkedTermination() != true || out.GetLinkedAccounts()[1].GetCanCreateLinkedTermination() {
		t.Fatalf("linked=%v", out.GetLinkedAccounts())
	}
	l := out.GetLinkedAccounts()[0]
	if l.GetAccountId() != "5" || l.GetStoreId() != "21" || l.GetStoreCode() != "2600000021" || l.GetMatchedIdentity() != modpb.LinkedIdentity_LINKED_IDENTITY_UBN || l.GetLinkedMeasureId() != linked.String() {
		t.Fatalf("linked=%v", l)
	}
	if r := out.GetRevisions(); r[0].GetAuthor().GetAdminId() != "7" || r[0].GetAuthor().GetActor() == nil ||
		r[1].GetAuthor().GetAdminId() != "" || r[1].GetAuthor().GetSystemCause() != modpb.MeasureSystemCause_MEASURE_SYSTEM_CAUSE_STORE_CLOSED {
		t.Fatalf("revisions=%v", r)
	}
	if out.GetCanExtend() || out.GetCanShorten() || out.GetCanEnd() || out.GetCanScheduleReview() || !out.GetCanRevoke() || !out.GetCanUpdateStatement() {
		t.Fatalf("終止合作的操作：%v", out)
	}
	if plain := ToAdminMeasure(riskMeasureFixture()); plain.GetTerminationGround() != pb.TerminationGround_TERMINATION_GROUND_UNSPECIFIED || plain.GetAppealDeadlineTime() != nil ||
		plain.GetSourceMeasureId() != "" || len(plain.GetLinkedAccounts()) != 0 {
		t.Fatalf("停權沒有終止的欄位：%v", plain)
	}
}

func TestAdminMeasureOutputsContentMatchSystemActors(t *testing.T) {
	cause := moderation.MeasureSystemCauseContentMatch
	m := riskMeasureFixture()
	m.Creator = moderation.MeasureActor{SystemCause: &cause}
	m.AutomatedDetection = true
	m.AutomatedDecision = moderation.AutomatedDecisionFully
	m.RevokedBy = moderation.MeasureActor{SystemCause: &cause}
	root := uuid.NewV7()
	m.RevokedCascadeFromMeasureID = &root
	revokedAt := governanceNow
	m.RevokedAt = &revokedAt
	m.Revisions = []moderation.MeasureRevision{{Revision: 1, StatementToSeller: "自動下架", Author: moderation.MeasureActor{SystemCause: &cause}, CreatedAt: governanceNow}}
	out := ToAdminMeasure(m)
	if out.GetCreator().GetActor() == nil || out.GetCreator().GetSystemCause() != modpb.MeasureSystemCause_MEASURE_SYSTEM_CAUSE_CONTENT_MATCH ||
		!m.AutomatedDetection || m.AutomatedDecision != moderation.AutomatedDecisionFully || out.GetRevisions()[0].GetAuthor().GetSystemCause() != modpb.MeasureSystemCause_MEASURE_SYSTEM_CAUSE_CONTENT_MATCH ||
		out.GetRevokedBy().GetSystemCause() != modpb.MeasureSystemCause_MEASURE_SYSTEM_CAUSE_CONTENT_MATCH || out.GetRevokedCascadeFromMeasureId() != root.String() {
		t.Fatalf("系統作者必須以 MeasureActor oneof 輸出：%v", out)
	}
}

func TestAdminViolationOutputsRevokerActor(t *testing.T) {
	cause := moderation.MeasureSystemCauseContentMatch
	revokedAt := governanceNow
	reason := moderation.RevokeCascaded
	violation := moderation.Violation{
		ID: uuid.NewV7(), StoreID: 12, AccountID: 3, Category: policy.Fraud, Severity: moderation.SeverityHigh,
		Status: moderation.ViolationStatusRevoked, OriginMeasureID: uuid.NewV7(), CreatedByAdminID: 7, CreatedAt: governanceNow,
		RevokedReason: &reason, RevokedBy: moderation.MeasureActor{SystemCause: &cause}, RevokedAt: &revokedAt,
	}
	root := uuid.NewV7()
	violation.RevokedCascadeFromMeasureID = &root
	out := ToAdminViolation(violation)
	if out.GetRevokeReason() != pb.RevokeReason_REVOKE_REASON_CASCADED || out.GetRevokedBy().GetSystemCause() != modpb.MeasureSystemCause_MEASURE_SYSTEM_CAUSE_CONTENT_MATCH || out.GetRevokedCascadeFromMeasureId() != root.String() {
		t.Fatalf("revoked violation=%v", out)
	}
}

func TestMarkReportSupplementsSeenForwardsTheEtag(t *testing.T) {
	report := foodSafetyReport()
	m := &governanceModule{report: report}
	h := NewTestGovernance(t, m)
	got, err := h.MarkReportSupplementsSeen(adminCtx(42), connect.NewRequest(&adminpb.MarkReportSupplementsSeenRequest{Id: report.ID.String(), Etag: "9"}))
	if err != nil || m.markSeen.ReportID != report.ID || m.markSeen.ExpectedVersion != 9 || got.Msg.GetReport().GetId() != report.ID.String() {
		t.Fatalf("in=%+v err=%v", m.markSeen, err)
	}
	m.calls = 0
	if _, err := h.MarkReportSupplementsSeen(adminCtx(42), connect.NewRequest(&adminpb.MarkReportSupplementsSeenRequest{Id: report.ID.String()})); err == nil || m.calls != 0 {
		t.Fatalf("沒有 etag 不能呼叫模組：calls=%d err=%v", m.calls, err)
	}
}

func TestToLinkedAccountCarriesTheSharedBankAccountFields(t *testing.T) {
	reviewed := governanceNow
	got := toLinkedAccount(moderation.LinkedAccount{AccountID: 5, StoreID: 21, Matched: model.LinkedBankAccount, SharedBankAccountPending: true})
	if !got.GetSharedBankAccountPending() || got.GetReviewedTime() != nil {
		t.Errorf("待辦中：%v", got)
	}
	got = toLinkedAccount(moderation.LinkedAccount{AccountID: 5, StoreID: 21, Matched: model.LinkedBankAccount, ReviewedAt: &reviewed})
	if got.GetSharedBankAccountPending() || !got.GetReviewedTime().AsTime().Equal(reviewed) {
		t.Errorf("已檢視：%v", got)
	}
}

func TestNewGovernanceRejectsMissingDeps(t *testing.T) {
	if g, err := NewGovernance(GovernanceDeps{}); err == nil || g != nil {
		t.Errorf("Module 為 nil 時應回錯誤：g=%v err=%v", g, err)
	}
	if _, err := NewGovernance(GovernanceDeps{Module: &governanceModule{}}); err != nil {
		t.Fatal(err)
	}
}

func TestMeasureFieldPathsExistInTheRequests(t *testing.T) {
	for name, c := range map[string]struct {
		paths rpc.FieldPaths
		req   interface{ ProtoReflect() protoreflect.Message }
	}{
		"caseNote":      {createNotePaths, &adminpb.CreateCaseNoteRequest{}},
		"listReports":   {listReportsPaths, &adminpb.ListReportsRequest{}},
		"triage":        {triagePaths, &adminpb.TriageReportRequest{}},
		"move":          {triagePaths, &adminpb.MoveReportRequest{}},
		"resolveReport": {resolvePaths, &adminpb.ResolveReportRequest{}},
		"markSeen":      {markSeenPaths, &adminpb.MarkReportSupplementsSeenRequest{}},
		"listCases":     {listCasesPaths, &adminpb.ListCasesRequest{}},
		"decideCase":    {decideCasePaths, &adminpb.DecideCaseRequest{}},
		"severity":      {changeSeverityPaths, &adminpb.ChangeCaseSeverityRequest{}},
		"appeal":        {appealPaths, &pb.SubmitAppealRequest{}},
		"remedy":        {appealPaths, &pb.RequestRemediationRequest{}},
		"myList":        {measurePaths, &pb.ListMyMeasuresRequest{}},
	} {
		if missing := rpc.CheckFieldPaths(c.req.ProtoReflect().Descriptor(), c.paths); len(missing) > 0 {
			t.Errorf("%s：不存在的路徑 %v", name, missing)
		}
	}
}
