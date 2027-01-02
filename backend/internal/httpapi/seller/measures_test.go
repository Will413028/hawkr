package seller

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func measureFixture() moderation.Measure {
	decision := "理由不足"
	at := time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC)
	end := at.Add(72 * time.Hour)
	ground := model.RiskFraud
	return moderation.Measure{
		ID: ids.MustParse[ids.MeasureID]("0192f1c0-0000-7000-8000-000000000002"), AccountID: idfixture.Account(7), StoreID: idfixture.Store(11), Kind: moderation.MeasureSuspension, Basis: moderation.BasisRisk,
		RiskGround: &ground, ReviewBy: &end, Status: moderation.MeasureStatusEnforced, Version: 9, CurrentRevision: 2, Creator: moderation.MeasureActor{AdminID: adminIDOf(idfixture.Admin(7771))}, CreatedAt: at, StartsAt: at,
		Statement: "商品說明不實", EndsAt: &end, State: moderation.StateActive,
		Findings: []moderation.Violation{{ID: uuid.MustParse("0192f1c0-0000-7000-8000-000000000003"), Category: policy.MisleadingInfo, Severity: moderation.SeverityMedium, CreatedByAdminID: idfixture.Admin(7772), CreatedAt: at}},
		Requests: []moderation.MeasureRequest{{
			ID: ids.MustParse[ids.MeasureRequestID]("0192f1c0-0000-7000-8000-000000000004"), Kind: moderation.RequestKindAppeal, State: moderation.RequestRejected, Reason: "我沒有",
			SubmittedAt: at, DecisionReason: &decision, DecidedAt: &at, Decider: &moderation.MeasureActor{AdminID: adminIDOf(idfixture.Admin(7773))},
		}},
		Revisions: []moderation.MeasureRevision{{Revision: 1, Statement: "舊的理由不可外流", Author: moderation.MeasureActor{AdminID: adminIDOf(idfixture.Admin(7774))}, CreatedAt: at}},
	}
}

func TestMeasureResponseOmitsInternalFields(t *testing.T) {
	m := measureFixture()
	out := toMeasure(uitext.ZhTW, m)
	if out.GetStatement() != "商品說明不實" || out.GetKind() != pb.MeasureKind_MEASURE_KIND_SUSPENSION || out.GetBasis() != modsharedpb.MeasureBasis_MEASURE_BASIS_RISK ||
		out.GetRiskGround() != modsharedpb.RiskGround_RISK_GROUND_FRAUD || out.GetState() != modsharedpb.MeasureState_MEASURE_STATE_ACTIVE ||
		out.GetRequests()[0].GetKind() != modsharedpb.MeasureRequestKind_MEASURE_REQUEST_KIND_APPEAL ||
		out.GetRequests()[0].GetState() != modsharedpb.MeasureRequestState_MEASURE_REQUEST_STATE_REJECTED || out.GetRequests()[0].GetDecisionReason() != "理由不足" ||
		out.GetRequests()[0].GetDecideTime() == nil || len(out.GetFindings()) != 1 || out.GetEtag() != "2" {
		t.Fatalf("out=%v", out)
	}
	if text := out.String(); strings.Contains(text, "舊的理由") || containsAdminID(text) {
		t.Fatalf("內部欄位出現在回應：%s", text)
	}
	m.Version = 10
	if toMeasure(uitext.ZhTW, m).GetEtag() != "2" {
		t.Fatal("賣家的 etag 不隨後台的版本改變")
	}
}

func TestMeasureCanAppealIsTheModulesSharedRule(t *testing.T) {
	base := measureFixture()
	base.Requests = nil
	appealed := measureFixture()
	revoked := base
	revoked.Status, revoked.State = moderation.MeasureStatusRevoked, moderation.StateRevoked
	ended := base
	ended.State = moderation.StateEnded
	for name, tc := range map[string]struct {
		m    moderation.Measure
		want bool
	}{"active": {base, true}, "ended": {ended, true}, "appealed": {appealed, false}, "revoked": {revoked, false}} {
		if got := toMeasure(uitext.ZhTW, tc.m).GetCanAppeal(); got != tc.want {
			t.Errorf("%s: can_appeal=%v want %v", name, got, tc.want)
		}
	}
}

func TestMeasureResponseCarriesThePeriod(t *testing.T) {
	m := measureFixture()
	period := toMeasure(uitext.ZhTW, m).GetPeriod()
	if !period.GetStartTime().AsTime().Equal(m.CreatedAt) || !period.GetEndTime().AsTime().Equal(*m.EndsAt) {
		t.Fatalf("period=%v", period)
	}
	m.EndsAt = nil
	if period = toMeasure(uitext.ZhTW, m).GetPeriod(); period.GetStartTime() == nil || period.GetEndTime() != nil {
		t.Fatalf("沒有固定期間：%v", period)
	}
	m.Kind = moderation.MeasureWarning
	if toMeasure(uitext.ZhTW, m).GetPeriod() != nil {
		t.Fatal("警告沒有期間")
	}
}

func TestSellerMeasureOutputsCascadeRoots(t *testing.T) {
	root := ids.MustParse[ids.MeasureID]("0192f1c0-0000-7000-8000-000000000099")
	m := measureFixture()
	m.RevokedCascadeFromMeasureID = &root
	m.Findings[0].RevokedCascadeFromMeasureID = &root
	out := toMeasure(uitext.ZhTW, m)
	if out.GetRevokedCascadeFromMeasureId() != root.String() || out.GetFindings()[0].GetRevokedCascadeFromMeasureId() != root.String() {
		t.Fatalf("cascade roots not mapped: %v", out)
	}
}

func TestMeasureMethodsScopeByTheCallingAccount(t *testing.T) {
	v := measureFixture()
	m := &kycModule{measure: v, listOut: moderation.MeasurePage{Items: []moderation.Measure{v}, Next: &moderation.MeasureCursor{SortAt: v.CreatedAt, ID: v.ID}}}
	h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	ctx := accountContext(idfixture.Account(7))
	list, err := h.ListMyMeasures(declared(ctx, "ListMyMeasures"), connect.NewRequest(&pb.ListMyMeasuresRequest{PageSize: 5, State: modsharedpb.MeasureState_MEASURE_STATE_ACTIVE}))
	if err != nil || len(list.Msg.GetMeasures()) != 1 || m.listIn.AccountID != idfixture.Account(7) || m.listIn.PageSize != 5 || list.Msg.GetNextPageToken() == "" ||
		m.listIn.State == nil || *m.listIn.State != moderation.StateActive {
		t.Fatalf("resp=%v err=%v input=%+v", list, err, m.listIn)
	}
	next := &pb.ListMyMeasuresRequest{PageToken: list.Msg.GetNextPageToken(), State: modsharedpb.MeasureState_MEASURE_STATE_ACTIVE}
	if _, err := h.ListMyMeasures(declared(ctx, "ListMyMeasures"), connect.NewRequest(next)); err != nil || m.listIn.After == nil || m.listIn.After.ID != v.ID {
		t.Fatalf("err=%v input=%+v", err, m.listIn)
	}
	if _, err := h.ListMyMeasures(declared(accountContext(idfixture.Account(8)), "ListMyMeasures"), connect.NewRequest(next)); err == nil {
		t.Fatal("別的帳號的 page token 被接受")
	}
	if _, err := h.ListMyMeasures(declared(ctx, "ListMyMeasures"), connect.NewRequest(&pb.ListMyMeasuresRequest{PageToken: list.Msg.GetNextPageToken()})); err == nil {
		t.Fatal("換了篩選仍接受上一組的 page token")
	}
	scope := rpc.PageScope(rpc.FilterScope(sellerv1connect.SellerAppServiceListMyMeasuresProcedure, modsharedpb.MeasureState_MEASURE_STATE_UNSPECIFIED.String()), idfixture.Store(7))
	if _, err := h.ListMyMeasures(declared(ctx, "ListMyMeasures"), connect.NewRequest(&pb.ListMyMeasuresRequest{PageToken: rpc.TokenFor(scope, moderation.MeasureCursor{})})); err == nil || !strings.HasPrefix(err.Error(), "invalid_argument") {
		t.Fatalf("內容不合法的 page token：err=%v", err)
	}
	if _, err := h.GetMyMeasure(declared(ctx, "GetMyMeasure"), connect.NewRequest(&pb.GetMyMeasureRequest{MeasureId: v.ID.String()})); err != nil || m.getAccount != idfixture.Account(7) || m.getID != v.ID.UUID() {
		t.Fatalf("err=%v account=%s id=%v", err, m.getAccount, m.getID)
	}
	if _, err := h.SubmitAppeal(declared(ctx, "SubmitAppeal"), connect.NewRequest(&pb.SubmitAppealRequest{MeasureId: v.ID.String(), Etag: "3", Reason: "我沒有", EvidenceStagedTokens: []string{"t1"}})); err != nil {
		t.Fatal(err)
	}
	if want := (moderation.SubmitAppealInput{AccountID: idfixture.Account(7), MeasureID: v.ID, ExpectedVersion: 3, Reason: "我沒有", EvidenceTokens: []string{"t1"}}); !reflect.DeepEqual(m.appealIn, want) {
		t.Fatalf("input=%+v", m.appealIn)
	}
}

func TestRequestRemediationAndTheRemediationFieldsOfTheMeasure(t *testing.T) {
	v := measureFixture()
	read := v.CreatedAt.Add(time.Hour)
	rejected := func(n int, at time.Time, kind moderation.RequestKind) moderation.MeasureRequest {
		reason := "不足"
		return moderation.MeasureRequest{ID: measureTestID(n), Kind: kind, State: moderation.RequestRejected, Reason: "r", SubmittedAt: at, DecisionReason: &reason, DecidedAt: &at, Decider: &moderation.MeasureActor{AdminID: adminIDOf(idfixture.Admin(7775))}}
	}
	closeCause := moderation.CloseCauseEnded
	v.ReadAt = read
	v.Requests = []moderation.MeasureRequest{
		{ID: measureTestID(10), Kind: moderation.RequestKindRemediation, State: moderation.RequestClosed, Reason: "c", SubmittedAt: read, DecidedAt: &read, CloseCause: &closeCause},
		rejected(11, read.Add(-time.Minute), moderation.RequestKindRemediation),
		rejected(12, read.Add(-2*time.Minute), moderation.RequestKindAppeal),
		rejected(13, read.Add(-3*time.Minute), moderation.RequestKindRemediation),
	}
	out := toMeasure(uitext.ZhTW, v)
	if got := out.GetRequests(); len(got) != 4 || got[0].GetCloseCause() != modsharedpb.MeasureRequestCloseCause_MEASURE_REQUEST_CLOSE_CAUSE_ENDED ||
		got[0].GetKind() != modsharedpb.MeasureRequestKind_MEASURE_REQUEST_KIND_REMEDIATION || got[1].GetDecisionReason() != "不足" ||
		got[2].GetKind() != modsharedpb.MeasureRequestKind_MEASURE_REQUEST_KIND_APPEAL || got[2].GetReason() != "r" {
		t.Fatalf("requests=%v", out.GetRequests())
	}
	if want := read.Add(-time.Minute).Add(7 * 24 * time.Hour); !out.GetNextRemediationTime().AsTime().Equal(want) || out.GetCanRequestRemediation() ||
		out.GetRejectionCooldown().AsDuration() != 14*24*time.Hour {
		t.Fatalf("cooldown: next=%v can=%v warning=%v", out.GetNextRemediationTime(), out.GetCanRequestRemediation(), out.GetRejectionCooldown())
	}
	next := read.Add(-time.Minute).Add(7 * 24 * time.Hour)
	wantTime := uitext.FormatDateTime(uitext.ZhTW, twtime.MinuteCeil(next))
	if us := out.GetRemediationUnavailabilities(); len(us) != 1 || us[0].GetReason() != pb.RemediationUnavailableReason_REMEDIATION_UNAVAILABLE_REASON_COOLDOWN ||
		us[0].GetMessage().GetLocale() != "zh-TW" || us[0].GetMessage().GetMessage() != "解除請求目前在冷卻期內，"+wantTime+" 後可再提出" {
		t.Fatalf("冷卻中的原因與句子：%v", us)
	}
	if containsAdminID(out.String()) {
		t.Fatalf("管理員的識別不得出現在賣家的回應：%s", out)
	}
	v.Requests = nil
	out = toMeasure(uitext.ZhTW, v)
	if !out.GetCanRequestRemediation() || out.GetNextRemediationTime() != nil || out.GetRejectionCooldown() != nil || len(out.GetRequests()) != 0 || len(out.GetRemediationUnavailabilities()) != 0 {
		t.Fatalf("沒有請求：%v", out)
	}
	v.Basis = moderation.BasisViolation
	if out = toMeasure(uitext.ZhTW, v); out.GetCanRequestRemediation() {
		t.Fatal("違規依據沒有補正")
	}

	m := &kycModule{measure: v}
	h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	if _, err := h.RequestRemediation(declared(accountContext(idfixture.Account(7)), "RequestRemediation"), connect.NewRequest(&pb.RequestRemediationRequest{MeasureId: v.ID.String(), Etag: "2", Reason: "已改善", EvidenceStagedTokens: []string{"t1"}})); err != nil {
		t.Fatal(err)
	}
	if want := (moderation.RequestRemediationInput{AccountID: idfixture.Account(7), MeasureID: v.ID, ExpectedVersion: 2, Reason: "已改善", EvidenceTokens: []string{"t1"}}); !reflect.DeepEqual(m.remedyIn, want) {
		t.Fatalf("input=%+v", m.remedyIn)
	}
	m.remedyIn = moderation.RequestRemediationInput{}
	_, err := h.RequestRemediation(declared(accountContext(idfixture.Account(7)), "RequestRemediation"), connect.NewRequest(&pb.RequestRemediationRequest{MeasureId: v.ID.String(), Reason: "x"}))
	if apperr.KindOf(err) != apperr.KindInvalidInput || !m.remedyIn.MeasureID.IsZero() {
		t.Fatalf("沒有 etag：err=%v input=%+v", err, m.remedyIn)
	}
}

func TestSubmitAppealRequiresAnEtag(t *testing.T) {
	m := &kycModule{}
	h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	_, err := h.SubmitAppeal(declared(accountContext(idfixture.Account(7)), "SubmitAppeal"), connect.NewRequest(&pb.SubmitAppealRequest{MeasureId: uuid.NewV7().String(), Reason: "x"}))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Errorf("err=%v", err)
	}
	if !m.appealIn.MeasureID.IsZero() {
		t.Fatal("沒有 etag 的申訴不能呼叫模組")
	}
}

func TestMeasureMethodsRejectMalformedIDsAndMissingPrincipals(t *testing.T) {
	h := mustApp(t, &kycModule{}, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	for name, call := range map[string]func(context.Context) error{
		"get": func(ctx context.Context) error {
			_, err := h.GetMyMeasure(declared(ctx, "GetMyMeasure"), connect.NewRequest(&pb.GetMyMeasureRequest{MeasureId: "not-a-uuid"}))
			return err
		},
		"appeal": func(ctx context.Context) error {
			_, err := h.SubmitAppeal(declared(ctx, "SubmitAppeal"), connect.NewRequest(&pb.SubmitAppealRequest{MeasureId: "", Reason: "x"}))
			return err
		},
	} {
		if err := call(accountContext(idfixture.Account(7))); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：err=%v", name, err)
		}
	}
	for name, call := range map[string]func(context.Context) error{
		"list": func(ctx context.Context) error {
			_, err := h.ListMyMeasures(declared(ctx, "ListMyMeasures"), connect.NewRequest(&pb.ListMyMeasuresRequest{}))
			return err
		},
		"get": func(ctx context.Context) error {
			_, err := h.GetMyMeasure(declared(ctx, "GetMyMeasure"), connect.NewRequest(&pb.GetMyMeasureRequest{}))
			return err
		},
		"appeal": func(ctx context.Context) error {
			_, err := h.SubmitAppeal(declared(ctx, "SubmitAppeal"), connect.NewRequest(&pb.SubmitAppealRequest{}))
			return err
		},
	} {
		if err := call(context.Background()); apperr.KindOf(err) != apperr.KindInternal {
			t.Errorf("%s：沒有呼叫者 err=%v", name, err)
		}
	}
}

func TestSellerTerminationCarriesGroundDeadlineAndAppealReasons(t *testing.T) {
	m := terminationFixture(model.GroundNotice, moderation.BasisContract)
	source := ids.New[ids.MeasureID](uuid.NewV7)
	m.DerivedFromMeasureID = &source
	out := toMeasure(uitext.ZhTW, m)
	if out.GetKind() != pb.MeasureKind_MEASURE_KIND_TERMINATION || out.GetBasis() != modsharedpb.MeasureBasis_MEASURE_BASIS_CONTRACT || out.GetState() != modsharedpb.MeasureState_MEASURE_STATE_SCHEDULED ||
		out.GetTerminationGround() != modsharedpb.TerminationGround_TERMINATION_GROUND_NOTICE || !out.GetCanAppeal() || len(out.GetAppealUnavailabilities()) != 0 {
		t.Fatalf("out=%v", out)
	}
	deadline := m.StartsAt.Add(moderation.AppealWindow)
	if !out.GetPeriod().GetStartTime().AsTime().Equal(m.StartsAt) || !out.GetAppealDeadlineTime().AsTime().Equal(deadline) {
		t.Fatalf("period=%v deadline=%v", out.GetPeriod(), out.GetAppealDeadlineTime())
	}
	if strings.Contains(out.String(), source.String()) {
		t.Fatal("來源措施的 id 不對賣家輸出")
	}
	m.ReadAt = deadline
	out = toMeasure(uitext.ZhTW, m)
	if us := out.GetAppealUnavailabilities(); out.GetCanAppeal() || len(us) != 1 || us[0].GetReason() != pb.AppealUnavailableReason_APPEAL_UNAVAILABLE_REASON_APPEAL_WINDOW_ENDED ||
		us[0].GetMessage().GetMessage() != "申覆期限已過" || us[0].GetMessage().GetLocale() != "zh-TW" {
		t.Fatalf("期限那一刻：%v", out)
	}
	m.Status, m.State = moderation.MeasureStatusRevoked, moderation.StateRevoked
	us := toMeasure(uitext.ZhTW, m).GetAppealUnavailabilities()
	if len(us) != 2 || us[0].GetReason() != pb.AppealUnavailableReason_APPEAL_UNAVAILABLE_REASON_REVOKED || us[0].GetMessage().GetMessage() != "這筆措施已撤銷，不需要申覆" ||
		us[1].GetReason() != pb.AppealUnavailableReason_APPEAL_UNAVAILABLE_REASON_APPEAL_WINDOW_ENDED {
		t.Fatalf("已撤銷且期滿的順序：%v", us)
	}
	fixture := measureFixture()
	if plain := toMeasure(uitext.ZhTW, fixture); !plain.GetAppealDeadlineTime().AsTime().Equal(fixture.CreatedAt.Add(moderation.AppealWindow)) || plain.GetTerminationGround() != modsharedpb.TerminationGround_TERMINATION_GROUND_UNSPECIFIED {
		t.Fatalf("停權的申覆期限從成立起算：%v", plain)
	}
}

func measureTestID(n int) ids.MeasureRequestID {
	return ids.MustParse[ids.MeasureRequestID](fmt.Sprintf("0192f1c0-0000-7000-8000-%012d", n))
}

func containsAdminID(text string) bool {
	for _, id := range []string{"7771", "7772", "7773", "7774", "7775"} {
		if strings.Contains(text, id) {
			return true
		}
	}
	return false
}

func TestMeasureResponseCarriesTheTakedownContents(t *testing.T) {
	m := measureFixture()
	post, comment := uuid.MustParse("0192f1c0-0000-7000-8000-0000000000a1"), uuid.MustParse("0192f1c0-0000-7000-8000-0000000000a2")
	m.Kind = moderation.MeasureContentTakedown
	m.Contents = []moderation.MeasureContent{
		{ContentRef: contentkind.ContentRef{Kind: contentkind.Post, ID: post}},
		{ContentRef: contentkind.ContentRef{Kind: contentkind.Comment, ID: comment}},
	}
	got := toMeasure(uitext.ZhTW, m).GetContents()
	if len(got) != 2 || got[0].GetKind() != commonpb.SubjectKind_SUBJECT_KIND_POST || got[0].GetId() != post.String() ||
		got[1].GetKind() != commonpb.SubjectKind_SUBJECT_KIND_COMMENT || got[1].GetId() != comment.String() {
		t.Fatalf("contents=%v", got)
	}
	if n := len(toMeasure(uitext.ZhTW, measureFixture()).GetContents()); n != 0 {
		t.Fatalf("其他種類不帶對象：%d", n)
	}
}
