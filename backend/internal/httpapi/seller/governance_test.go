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

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"

	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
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

var governanceNow = time.Date(2026, 10, 4, 2, 0, 0, 0, time.UTC)

func adminIDOf(id int64) *int64 { return &id }

func riskMeasureFixture() moderation.Measure {
	ends := governanceNow.Add(72 * time.Hour)
	review := governanceNow.Add(7 * 24 * time.Hour)
	ground := model.RiskFraud
	id := uuid.NewV7()
	return moderation.Measure{
		ID: id, AccountID: 3, StoreID: 12, Kind: moderation.MeasureSuspension, Basis: moderation.BasisRisk, RiskGround: &ground, ReviewBy: &review,
		Status: moderation.MeasureStatusEnforced, Version: 3, CurrentRevision: 2, Creator: moderation.MeasureActor{AdminID: adminIDOf(7)}, CreatedAt: governanceNow, StartsAt: governanceNow, UpdatedAt: governanceNow,
		Statement: "給賣家", EndsAt: &ends, State: moderation.StateActive,
		Findings: []moderation.Violation{{ID: uuid.NewV7(), StoreID: 12, AccountID: 3, Category: policy.Fraud, Severity: moderation.SeverityHigh, Status: moderation.ViolationStatusEnforced, OriginMeasureID: id, CreatedAt: governanceNow}},
		Revisions: []moderation.MeasureRevision{
			{Revision: 1, Statement: "原本的理由", Author: moderation.MeasureActor{AdminID: adminIDOf(7)}, CreatedAt: governanceNow},
			{Revision: 2, Statement: "給賣家", EndsAt: &ends, Author: moderation.MeasureActor{AdminID: adminIDOf(8)}, CreatedAt: governanceNow},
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
	reportPath := "/api/files/admin/moderation/reports/" + report.String() + "/submissions/2/evidence/1"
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
		m.in != (moderation.ReadEvidenceInput{AdminID: 42, Kind: moderation.EvidenceReport, RefID: report, SubmissionSeq: 2, Position: 1}) {
		t.Fatalf("report：code=%d in=%+v", rec.Code, m.in)
	}
	if rec := serveEvidence(m, nil, adminCtx(42), appealPath); rec.Code != 200 || m.in != (moderation.ReadEvidenceInput{AdminID: 42, Kind: moderation.EvidenceRequest, RefID: request, Position: 0}) {
		t.Fatalf("appeal：code=%d in=%+v", rec.Code, m.in)
	}
	for _, bad := range []string{
		"/api/files/admin/moderation/reports/not-a-uuid/submissions/0/evidence/0", "/api/files/admin/moderation/reports/" + report.String() + "/submissions/0/evidence/x",
		"/api/files/admin/moderation/reports/" + report.String() + "/submissions/0/evidence/-1",
		"/api/files/admin/moderation/reports/" + report.String() + "/submissions/-1/evidence/0",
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
	m.Revisions = []moderation.MeasureRevision{{Revision: 1, Statement: "s", Author: moderation.MeasureActor{AdminID: adminIDOf(7)}, CreatedAt: governanceNow}, {Revision: 2, Statement: "s", Author: moderation.MeasureActor{SystemCause: &cause}, CreatedAt: governanceNow}}
	out := ToAdminMeasure(m)
	if out.GetKind() != modpb.MeasureKind_MEASURE_KIND_TERMINATION || out.GetBasis() != pb.MeasureBasis_MEASURE_BASIS_CONTRACT ||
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
	risk := riskMeasureFixture()
	if plain := ToAdminMeasure(risk); plain.GetTerminationGround() != pb.TerminationGround_TERMINATION_GROUND_UNSPECIFIED || !plain.GetAppealDeadlineTime().AsTime().Equal(risk.CreatedAt.Add(moderation.AppealWindow)) ||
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
	m.Revisions = []moderation.MeasureRevision{{Revision: 1, Statement: "自動下架", Author: moderation.MeasureActor{SystemCause: &cause}, CreatedAt: governanceNow}}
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

func TestMeasureFieldPathsExistInTheRequests(t *testing.T) {
	for name, c := range map[string]struct {
		paths rpc.FieldPaths
		req   interface{ ProtoReflect() protoreflect.Message }
	}{
		"appeal": {appealPaths, &pb.SubmitAppealRequest{}},
		"remedy": {appealPaths, &pb.RequestRemediationRequest{}},
		"myList": {measurePaths, &pb.ListMyMeasuresRequest{}},
	} {
		if missing := rpc.CheckFieldPaths(c.req.ProtoReflect().Descriptor(), c.paths); len(missing) > 0 {
			t.Errorf("%s：不存在的路徑 %v", name, missing)
		}
	}
}
