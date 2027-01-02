package moderation

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func newTestAdmin(t *testing.T, m Sanctions, override ...func(*Admin)) *Admin {
	t.Helper()
	a := &Admin{sanctions: m, contents: ownsEverything{storeID: idfixture.Store(12)}, links: fakeLinks{}}
	for _, o := range override {
		o(a)
	}
	return a
}

type fakeLinks struct {
	measurepb.ContentSource
	evidence map[measurepb.EvidenceKey]measurepb.Evidence
}

func (f fakeLinks) AvailableLinks(context.Context, []uuid.UUID, []social.ForumThread) (social.LinkAvailability, error) {
	return social.LinkAvailability{Posts: map[uuid.UUID]bool{}, Threads: map[social.ForumThread]bool{}}, nil
}

func (f fakeLinks) MeasureEvidence(context.Context, []moderation.Measure, bool) (map[measurepb.EvidenceKey]measurepb.Evidence, error) {
	return f.evidence, nil
}

func adminCtx(id ids.AdminID) context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: id})
}

var secretAssets = [...]ids.AssetID{
	ids.MustParse[ids.AssetID]("0192a000-0000-7000-8000-0000000000a1"),
	ids.MustParse[ids.AssetID]("0192a000-0000-7000-8000-0000000000a2"),
	ids.MustParse[ids.AssetID]("0192a000-0000-7000-8000-0000000000a3"),
	ids.MustParse[ids.AssetID]("0192a000-0000-7000-8000-0000000000a4"),
}

func (*governanceModule) ReviewSampleCorrections(context.Context, ids.MatchReviewID) ([]moderation.SampleCorrection, error) {
	return nil, nil
}

func (*governanceModule) ViolatingImagesCleared(context.Context, ids.MeasureID) (bool, error) {
	return false, nil
}

func (*governanceModule) SampleCorrections(context.Context, ids.MeasureID) ([]moderation.SampleCorrection, error) {
	return nil, nil
}

type governanceModule struct {
	Sanctions
	measure            moderation.Measure
	violation          moderation.Violation
	measureList        moderation.AdminMeasureListInput
	violList           moderation.ViolationListInput
	noteList           moderation.MeasureNoteListInput
	notePage           moderation.NotePage
	linkedReviewed     moderation.MarkLinkedAccountReviewedInput
	linkedReviewedErr  error
	create             moderation.CreateMeasureInput
	update             moderation.UpdateMeasureInput
	end                moderation.EndMeasureInput
	note               moderation.CreateMeasureNoteInput
	revoke             moderation.RevokeMeasureInput
	review             moderation.ScheduleReviewInput
	decide             moderation.DecideAppealInput
	remediate          moderation.DecideRemediationInput
	matchReview        moderation.MatchReview
	resolveMatch       moderation.ResolveMatchReviewInput
	resolveMatchResult moderation.ResolveMatchReviewResult
	createErr          error
	calls              int
}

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

type ownsEverything struct{ storeID ids.StoreID }

func (o ownsEverything) ContentOwner(_ context.Context, _ social.Target) (social.ContentOwner, error) {
	return social.ContentOwner{
		Exists: true, Author: social.Actor{Kind: social.ActorStore, ID: o.storeID.UUID()}, StoreID: o.storeID, Readable: true,
	}, nil
}
func (m *governanceModule) CreateMeasure(_ context.Context, in moderation.CreateMeasureInput) (moderation.CreateMeasureResult, error) {
	m.create, m.calls = in, m.calls+1
	if m.createErr != nil {
		return moderation.CreateMeasureResult{}, m.createErr
	}
	return moderation.CreateMeasureResult{Measure: m.measure}, nil
}

func (m *governanceModule) CreateMeasureNote(_ context.Context, in moderation.CreateMeasureNoteInput) (moderation.GovernanceNote, error) {
	m.note, m.calls = in, m.calls+1
	return moderation.GovernanceNote{ID: uuid.NewV7(), AdminID: in.AdminID, Body: in.Body, CreatedAt: governanceNow}, nil
}

func (m *governanceModule) Measure(context.Context, ids.MeasureID) (moderation.Measure, error) {
	return m.measure, nil
}

func (m *governanceModule) GetMatchReview(context.Context, ids.MatchReviewID) (moderation.MatchReview, error) {
	return m.matchReview, nil
}

func (m *governanceModule) ResolveMatchReview(_ context.Context, in moderation.ResolveMatchReviewInput) (moderation.ResolveMatchReviewResult, error) {
	m.resolveMatch, m.calls = in, m.calls+1
	return m.resolveMatchResult, nil
}

func (m *governanceModule) CurrentMeasure(context.Context, ids.MeasureID) (moderation.Measure, error) {
	return m.measure, nil
}

func (m *governanceModule) MeasureNotes(_ context.Context, in moderation.MeasureNoteListInput) (moderation.NotePage, error) {
	m.noteList = in
	return m.notePage, nil
}

func (m *governanceModule) AdminMeasures(_ context.Context, in moderation.AdminMeasureListInput) (moderation.MeasurePage, error) {
	m.measureList = in
	return moderation.MeasurePage{}, nil
}

func (m *governanceModule) UpdateMeasure(_ context.Context, in moderation.UpdateMeasureInput) (moderation.Measure, error) {
	m.update, m.calls = in, m.calls+1
	return m.measure, nil
}

func (m *governanceModule) EndMeasure(_ context.Context, in moderation.EndMeasureInput) (moderation.Measure, error) {
	m.end, m.calls = in, m.calls+1
	return m.measure, nil
}

func (m *governanceModule) RevokeMeasure(_ context.Context, in moderation.RevokeMeasureInput) (moderation.Measure, error) {
	m.revoke, m.calls = in, m.calls+1
	return m.measure, nil
}

func (m *governanceModule) ScheduleMeasureReview(_ context.Context, in moderation.ScheduleReviewInput) (moderation.Measure, error) {
	m.review, m.calls = in, m.calls+1
	return m.measure, nil
}

func (m *governanceModule) MarkLinkedAccountReviewed(_ context.Context, in moderation.MarkLinkedAccountReviewedInput) error {
	m.linkedReviewed, m.calls = in, m.calls+1
	return m.linkedReviewedErr
}

func (m *governanceModule) DecideAppeal(_ context.Context, in moderation.DecideAppealInput) (moderation.DecideAppealResult, error) {
	m.decide, m.calls = in, m.calls+1
	return moderation.DecideAppealResult{Measure: m.measure}, nil
}

func (m *governanceModule) DecideRemediation(_ context.Context, in moderation.DecideRemediationInput) (moderation.Measure, error) {
	m.remediate, m.calls = in, m.calls+1
	return m.measure, nil
}

func (m *governanceModule) Violation(context.Context, uuid.UUID) (moderation.Violation, error) {
	return m.violation, nil
}

func (m *governanceModule) AdminViolations(_ context.Context, in moderation.ViolationListInput) (moderation.ViolationPage, error) {
	m.violList = in
	return moderation.ViolationPage{}, nil
}

type fakeRequest struct {
	connect.AnyRequest
	procedure string
	msg       proto.Message
}

func (r fakeRequest) Spec() connect.Spec { return connect.Spec{Procedure: r.procedure} }

func (r fakeRequest) Any() any {
	if r.msg == nil {
		return nil
	}
	return r.msg
}

func (r fakeRequest) Header() http.Header { return http.Header{} }

func reportErrFields(t *testing.T, err error) []string {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatalf("不是 connect 錯誤：%v", err)
	}
	var out []string
	for _, d := range ce.Details() {
		v, e := d.Value()
		if e != nil {
			t.Fatal(e)
		}
		if br, ok := v.(*errdetails.BadRequest); ok {
			for _, fv := range br.GetFieldViolations() {
				out = append(out, fv.GetField())
			}
		}
	}
	return out
}

func wantInvalidArgument(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("要被拒絕")
	}
	for _, prefix := range []string{"invalid_argument", "invalid_input", "version_conflict"} {
		if strings.HasPrefix(err.Error(), prefix) {
			return
		}
	}
	t.Fatalf("err=%v，要被當成 client 的錯拒絕", err)
}

func leaksSecretAsset(text string) bool {
	for _, id := range secretAssets {
		if strings.Contains(text, id.String()) {
			return true
		}
	}
	return false
}
