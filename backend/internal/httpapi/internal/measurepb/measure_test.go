package measurepb

import (
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"google.golang.org/protobuf/encoding/protojson"

	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var governanceNow = time.Date(2026, 10, 4, 2, 0, 0, 0, time.UTC)

func adminIDOf(id ids.AdminID) *ids.AdminID { return &id }

func riskMeasureFixture() moderation.Measure {
	ends := governanceNow.Add(72 * time.Hour)
	review := governanceNow.Add(7 * 24 * time.Hour)
	ground := model.RiskFraud
	id := ids.New[ids.MeasureID](uuid.NewV7)
	return moderation.Measure{
		ID: id, AccountID: idfixture.Account(3), StoreID: idfixture.Store(12), Kind: moderation.MeasureSuspension, Basis: moderation.BasisRisk, RiskGround: &ground, ReviewBy: &review,
		Status: moderation.MeasureStatusEnforced, Version: 3, CurrentRevision: 2, Creator: moderation.MeasureActor{AdminID: adminIDOf(idfixture.Admin(7))}, CreatedAt: governanceNow, StartsAt: governanceNow, UpdatedAt: governanceNow,
		Statement: "給賣家", EndsAt: &ends, State: moderation.StateActive,
		Findings: []moderation.Violation{{ID: uuid.NewV7(), StoreID: idfixture.Store(12), AccountID: idfixture.Account(3), Category: policy.Fraud, Severity: moderation.SeverityHigh, Status: moderation.ViolationStatusEnforced, OriginMeasureID: id, CreatedAt: governanceNow}},
		Revisions: []moderation.MeasureRevision{
			{Revision: 1, Statement: "原本的理由", Author: moderation.MeasureActor{AdminID: adminIDOf(idfixture.Admin(7))}, CreatedAt: governanceNow},
			{Revision: 2, Statement: "給賣家", EndsAt: &ends, Author: moderation.MeasureActor{AdminID: adminIDOf(idfixture.Admin(8))}, CreatedAt: governanceNow},
		},
		Requests: []moderation.MeasureRequest{{
			ID: ids.New[ids.MeasureRequestID](uuid.NewV7), Kind: moderation.RequestKindAppeal, State: moderation.RequestPending, Reason: "已改善", SubmittedAt: governanceNow, Revision: 1,
			Evidence: []moderation.Evidence{{AssetID: secretAssets[2], ObjectKey: "secure/governance/k3"}},
		}},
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

func TestGovernanceEnumsMatchTheModule(t *testing.T) {
	for name, got := range map[string][]string{
		"PolicyCategory":                 rpc.EnumMismatches[commonpb.PolicyCategory](policy.Values()),
		"ViolationSeverity":              rpc.EnumMismatches[modsharedpb.ViolationSeverity](moderation.SeverityValues()),
		"MeasureRequestKind":             rpc.EnumMismatches[modsharedpb.MeasureRequestKind](moderation.RequestKindValues()),
		"RemediationUnavailableReason":   rpc.EnumMismatches[pb.RemediationUnavailableReason](moderation.RemediationUnavailableReasonValues()),
		"AppealUnavailableReason":        rpc.EnumMismatches[pb.AppealUnavailableReason](moderation.AppealUnavailableReasonValues()),
		"TerminationGround":              rpc.EnumMismatches[modsharedpb.TerminationGround](moderation.TerminationGroundValues()),
		"MeasureKind":                    rpc.EnumMismatches[pb.MeasureKind](moderation.MeasureKindValues()),
		"ContentKind":                    rpc.EnumMismatches[commonpb.SubjectKind](contentkind.Subjects()),
		"ContentSnapshotState":           rpc.EnumMismatches[modsharedpb.ContentSnapshotState](moderation.SnapshotStateValues()),
		"MeasureBasis":                   rpc.EnumMismatches[modsharedpb.MeasureBasis](moderation.BasisValues()),
		"MeasureState":                   rpc.EnumMismatches[modsharedpb.MeasureState](moderation.MeasureStateValues()),
		"RevokeReason":                   rpc.EnumMismatches[modsharedpb.RevokeReason](moderation.RevokeReasonValues()),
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
	admin := idfixture.Admin(9)
	endedBySystem := moderation.MeasureSystemCauseMeasureEnded
	rejectedAt := governanceNow.Add(-time.Hour)
	reason := "佐證不足"
	m.Requests = []moderation.MeasureRequest{
		{ID: ids.New[ids.MeasureRequestID](uuid.NewV7), Kind: moderation.RequestKindRemediation, State: moderation.RequestPending, Reason: "第四次", SubmittedAt: governanceNow, Revision: 2,
			Evidence: []moderation.Evidence{{AssetID: secretAssets[3], ObjectKey: "secure/governance/k4"}}},
		{ID: ids.New[ids.MeasureRequestID](uuid.NewV7), Kind: moderation.RequestKindRemediation, State: moderation.RequestClosed, Reason: "第三次", SubmittedAt: governanceNow.Add(-2 * time.Hour), CloseCause: &ended,
			DecidedAt: &rejectedAt, Decider: &moderation.MeasureActor{SystemCause: &endedBySystem}},
		{ID: ids.New[ids.MeasureRequestID](uuid.NewV7), Kind: moderation.RequestKindRemediation, State: moderation.RequestClosed, Reason: "第二次", SubmittedAt: governanceNow.Add(-3 * time.Hour), CloseCause: &revoked,
			DecidedAt: &rejectedAt, Decider: &moderation.MeasureActor{AdminID: &admin}},
		{ID: ids.New[ids.MeasureRequestID](uuid.NewV7), Kind: moderation.RequestKindRemediation, State: moderation.RequestRejected, Reason: "第一次", SubmittedAt: governanceNow.Add(-4 * time.Hour), DecisionReason: &reason,
			DecidedAt: &rejectedAt, Decider: &moderation.MeasureActor{AdminID: &admin}},
		{ID: ids.New[ids.MeasureRequestID](uuid.NewV7), Kind: moderation.RequestKindAppeal, State: moderation.RequestRejected, Reason: "申訴", SubmittedAt: governanceNow.Add(-5 * time.Hour), DecisionReason: &reason,
			DecidedAt: &rejectedAt, Decider: &moderation.MeasureActor{AdminID: &admin}},
	}
	out := ToAdminMeasure(m)
	got := out.GetRequests()
	if len(got) != 5 || got[0].GetReason() != "第四次" || got[3].GetReason() != "第一次" || got[4].GetReason() != "申訴" ||
		got[0].GetKind() != modsharedpb.MeasureRequestKind_MEASURE_REQUEST_KIND_REMEDIATION || got[4].GetKind() != modsharedpb.MeasureRequestKind_MEASURE_REQUEST_KIND_APPEAL {
		t.Fatalf("申訴與補正在同一個清單、新到舊、帶 kind：%v", out)
	}
	if e := got[0].GetEvidence(); len(e) != 1 || e[0].GetViewUri() != "/api/files/admin/moderation/measure_requests/"+m.Requests[0].ID.String()+"/evidence/0" || got[0].GetRevision() != 2 {
		t.Fatalf("pending=%v", got[0])
	}
	if got[1].GetCloseCause() != modsharedpb.MeasureRequestCloseCause_MEASURE_REQUEST_CLOSE_CAUSE_ENDED || got[1].GetDecider().GetSystemCause() != modpb.MeasureSystemCause_MEASURE_SYSTEM_CAUSE_MEASURE_ENDED ||
		got[2].GetCloseCause() != modsharedpb.MeasureRequestCloseCause_MEASURE_REQUEST_CLOSE_CAUSE_REVOKED || got[2].GetDecider().GetAdminId() != idfixture.Admin(9).String() ||
		got[3].GetCloseCause() != modsharedpb.MeasureRequestCloseCause_MEASURE_REQUEST_CLOSE_CAUSE_UNSPECIFIED || got[3].GetDecisionReason() != "佐證不足" {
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

func TestAdminTerminationCarriesGroundDeadlineSourceAndLinkedAccounts(t *testing.T) {
	m := terminationFixture(model.GroundLinkedAccount, moderation.BasisContract)
	source, linked := ids.New[ids.MeasureID](uuid.NewV7), ids.New[ids.MeasureID](uuid.NewV7)
	derivation := moderation.MeasureDerivationLinkedAccount
	m.DerivedFromMeasureID = &source
	m.Derivation = &derivation
	m.LinkedAccounts = []moderation.LinkedAccount{{AccountID: idfixture.Account(5), StoreID: idfixture.Store(21), StoreCode: 2600000021, Matched: model.LinkedUBN, LinkedMeasureID: &linked, CanCreateLinkedTermination: true}, {AccountID: idfixture.Account(6), StoreID: idfixture.Store(22), StoreCode: 2600000022, Matched: model.LinkedUBN}}
	cause := moderation.MeasureSystemCauseStoreClosed
	m.Revisions = []moderation.MeasureRevision{{Revision: 1, Statement: "s", Author: moderation.MeasureActor{AdminID: adminIDOf(idfixture.Admin(7))}, CreatedAt: governanceNow}, {Revision: 2, Statement: "s", Author: moderation.MeasureActor{SystemCause: &cause}, CreatedAt: governanceNow}}
	out := ToAdminMeasure(m)
	if out.GetKind() != modpb.MeasureKind_MEASURE_KIND_TERMINATION || out.GetBasis() != modsharedpb.MeasureBasis_MEASURE_BASIS_CONTRACT ||
		out.GetTerminationGround() != modsharedpb.TerminationGround_TERMINATION_GROUND_LINKED_ACCOUNT || out.GetSourceMeasureId() != source.String() ||
		out.GetState() != modsharedpb.MeasureState_MEASURE_STATE_SCHEDULED {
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
	if l.GetAccountId() != idfixture.Account(5).String() || l.GetStoreId() != idfixture.Store(21).String() || l.GetStoreCode() != "2600000021" || l.GetMatchedIdentity() != modpb.LinkedIdentity_LINKED_IDENTITY_UBN || l.GetLinkedMeasureId() != linked.String() {
		t.Fatalf("linked=%v", l)
	}
	if r := out.GetRevisions(); r[0].GetAuthor().GetAdminId() != idfixture.Admin(7).String() || r[0].GetAuthor().GetActor() == nil ||
		r[1].GetAuthor().GetAdminId() != "" || r[1].GetAuthor().GetSystemCause() != modpb.MeasureSystemCause_MEASURE_SYSTEM_CAUSE_STORE_CLOSED {
		t.Fatalf("revisions=%v", r)
	}
	if out.GetCanExtend() || out.GetCanShorten() || out.GetCanEnd() || out.GetCanScheduleReview() || !out.GetCanRevoke() || !out.GetCanUpdateStatement() {
		t.Fatalf("終止合作的操作：%v", out)
	}
	risk := riskMeasureFixture()
	if plain := ToAdminMeasure(risk); plain.GetTerminationGround() != modsharedpb.TerminationGround_TERMINATION_GROUND_UNSPECIFIED || !plain.GetAppealDeadlineTime().AsTime().Equal(risk.CreatedAt.Add(moderation.AppealWindow)) ||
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
	root := ids.New[ids.MeasureID](uuid.NewV7)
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

func TestToLinkedAccountCarriesTheSharedBankAccountFields(t *testing.T) {
	reviewed := governanceNow
	got := toLinkedAccount(moderation.LinkedAccount{AccountID: idfixture.Account(5), StoreID: idfixture.Store(21), Matched: model.LinkedBankAccount, SharedBankAccountPending: true})
	if !got.GetSharedBankAccountPending() || got.GetReviewedTime() != nil {
		t.Errorf("待辦中：%v", got)
	}
	got = toLinkedAccount(moderation.LinkedAccount{AccountID: idfixture.Account(5), StoreID: idfixture.Store(21), Matched: model.LinkedBankAccount, ReviewedAt: &reviewed})
	if got.GetSharedBankAccountPending() || !got.GetReviewedTime().AsTime().Equal(reviewed) {
		t.Errorf("已檢視：%v", got)
	}
}
