package moderation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1/moderationv1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestMatchReviewHandlersMapReviewAndResolveFields(t *testing.T) {
	id, eventID, sourceID, entryID, contentID := ids.New[ids.MatchReviewID](uuid.NewV7), ids.New[ids.MatchEventID](uuid.NewV7), ids.New[ids.MeasureID](uuid.NewV7), ids.New[ids.MeasureID](uuid.NewV7), uuid.NewV7()
	opened := governanceNow
	review := moderation.MatchReview{
		ID: id, MatchEventID: eventID, Version: 3, Status: moderation.MatchReviewOpen, StoreID: idfixture.Store(42), StoreName: "店家",
		AccountID: idfixture.Account(51), SourceMeasureID: sourceID, EntryMeasureID: entryID, EntryContentKind: contentkind.Product,
		EntryContentID: uuid.NewV7(), ContentKind: contentkind.Post, ContentID: contentID, OpenedAt: opened,
		DueAt: opened.Add(48 * time.Hour), CreatedAt: opened, UpdatedAt: opened, CanResolve: true,
	}
	gm := &governanceModule{matchReview: review, resolveMatchResult: moderation.ResolveMatchReviewResult{Review: review}}
	h := &Admin{sanctions: gm}
	got, err := h.GetMatchReview(context.Background(), connect.NewRequest(&adminpb.GetMatchReviewRequest{Id: id.String()}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Msg.GetReview().GetId() != id.String() || got.Msg.GetReview().GetEtag() != rpc.Etag(3) ||
		got.Msg.GetReview().GetEntryMeasureId() != entryID.String() || got.Msg.GetReview().GetContentId() != contentID.String() ||
		!got.Msg.GetReview().GetCanResolve() {
		t.Fatalf("GetMatchReview = %v", got.Msg.GetReview())
	}

	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(77)})
	resolved, err := h.ResolveMatchReview(ctx, connect.NewRequest(&adminpb.ResolveMatchReviewRequest{
		Id: id.String(), Etag: rpc.Etag(8), Decision: adminpb.MatchReviewDecision_MATCH_REVIEW_DECISION_CONFIRM,
		Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, Severity: modsharedpb.ViolationSeverity_VIOLATION_SEVERITY_HIGH,
		Statement: "理由", Note: "內部註記",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if gm.resolveMatch.Actor.AdminID != idfixture.Admin(77) || gm.resolveMatch.ReviewID != id || gm.resolveMatch.ExpectedVersion != 8 ||
		gm.resolveMatch.Decision != moderation.MatchReviewConfirm || gm.resolveMatch.Category != policy.Spam ||
		gm.resolveMatch.Severity != moderation.SeverityHigh || gm.resolveMatch.Statement != "理由" || gm.resolveMatch.Note != "內部註記" {
		t.Fatalf("ResolveMatchReview input = %+v", gm.resolveMatch)
	}
	if resolved.Msg.GetReview().GetId() != id.String() {
		t.Fatalf("ResolveMatchReview response = %v", resolved.Msg)
	}
}

func TestCreateMeasureRejectsBadRequestsBeforeTheModule(t *testing.T) {
	m := &governanceModule{measure: riskMeasureFixture()}
	h := newTestAdmin(t, m)
	risk := &adminpb.CreateMeasureRequest_Suspension{Suspension: &adminpb.SuspensionInput{Basis: &adminpb.SuspensionInput_Risk{Risk: &adminpb.RiskBasis{Ground: modsharedpb.RiskGround_RISK_GROUND_FRAUD}}}}
	for name, req := range map[string]*adminpb.CreateMeasureRequest{
		"request_id 不是 UUID": {RequestId: "x", Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Measure: risk},
		"request_id 不是 v4":   {RequestId: uuid.NewV7().String(), Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Measure: risk},
		"沒有指定措施種類":           {Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}},
		"停權沒有依據":             {Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Measure: &adminpb.CreateMeasureRequest_Suspension{Suspension: &adminpb.SuspensionInput{}}},
		"store_id":           {Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: uuid.Nil().String()}, Measure: risk},
		"引用的認定不是 UUID": {Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Measure: &adminpb.CreateMeasureRequest_Warning{Warning: &adminpb.WarningInput{
			Violation: &adminpb.ViolationBasis{CitedFindingIds: []string{"x"}}}}},
		"下架的內容 ID 不是 UUID": {Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Measure: &adminpb.CreateMeasureRequest_ContentTakedown{ContentTakedown: &adminpb.ContentTakedownInput{
			Contents: takedownInputs(&modsharedpb.ContentRef{Kind: commonpb.SubjectKind_SUBJECT_KIND_POST, Id: "x"})}}},
	} {
		_, err := h.CreateMeasure(adminCtx(idfixture.Admin(1)), connect.NewRequest(req))
		if err == nil {
			t.Errorf("%s：要被拒絕", name)
			continue
		}
		wantInvalidArgument(t, err)
	}
	if m.calls != 0 {
		t.Fatal("被拒絕的請求不能呼叫模組")
	}
}

func TestMeasureCommandsRequireAnEtag(t *testing.T) {
	measure := riskMeasureFixture()
	m := &governanceModule{measure: measure}
	h := newTestAdmin(t, m)
	ctx := adminCtx(idfixture.Admin(42))
	id := measure.ID.String()
	_, err := h.RevokeMeasure(ctx, connect.NewRequest(&adminpb.RevokeMeasureRequest{Id: id, Reason: adminpb.AdminRevokeReason_ADMIN_REVOKE_REASON_OTHER}))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Errorf("revoke err=%v", err)
	}
	_, err = h.EndMeasure(ctx, connect.NewRequest(&adminpb.EndMeasureRequest{Id: id}))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Errorf("end err=%v", err)
	}
	_, err = h.ScheduleMeasureReview(ctx, connect.NewRequest(&adminpb.ScheduleMeasureReviewRequest{Id: id, ReviewBy: timestamppb.New(governanceNow), Note: "x"}))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Errorf("review err=%v", err)
	}
	if m.calls != 0 {
		t.Fatal("沒有 etag 的指令不能呼叫模組")
	}
}

func TestUpdateMeasureAppliesTheMaskAndSendsOnlyAChangedEndTime(t *testing.T) {
	measure := riskMeasureFixture()
	m := &governanceModule{measure: measure}
	h := newTestAdmin(t, m)
	update := func(v *adminpb.Measure, paths ...string) error {
		_, err := h.UpdateMeasure(adminCtx(idfixture.Admin(9)), connect.NewRequest(&adminpb.UpdateMeasureRequest{Measure: v, UpdateMask: &fieldmaskpb.FieldMask{Paths: paths}}))
		return err
	}
	id := measure.ID.String()
	if err := update(&adminpb.Measure{Id: id, Etag: "3", Statement: "新的理由", State: modsharedpb.MeasureState_MEASURE_STATE_REVOKED}, "statement", "state"); err != nil {
		t.Fatal(err)
	}
	if u := m.update; u.AdminID != idfixture.Admin(9) || u.ExpectedVersion != 3 || *u.Statement != "新的理由" || u.ChangeEndsAt || u.EndsAt != nil {
		t.Fatalf("update=%+v", u)
	}
	later := measure.EndsAt.Add(24 * time.Hour)
	if err := update(&adminpb.Measure{Id: id, Etag: "3", EndTime: timestamppb.New(later)}, "end_time"); err != nil {
		t.Fatal(err)
	}
	if !m.update.ChangeEndsAt || m.update.EndsAt == nil || !m.update.EndsAt.Equal(later) {
		t.Fatalf("end time=%+v", m.update)
	}
	if err := update(&adminpb.Measure{Id: id, Etag: "3"}, "end_time"); err != nil {
		t.Fatal(err)
	}
	if !m.update.ChangeEndsAt || m.update.EndsAt != nil {
		t.Fatalf("mask 列了 end_time 卻沒有值是清除：%+v", m.update)
	}
	calls := m.calls
	wantInvalidArgument(t, update(&adminpb.Measure{Id: id, Statement: "x"}, "statement"))
	wantInvalidArgument(t, update(&adminpb.Measure{Id: id, Etag: "3"}, "unknown_field"))
	wantInvalidArgument(t, update(&adminpb.Measure{Id: id, Etag: "3"}, "description"))
	if m.calls != calls {
		t.Fatal("被拒絕的修改不能呼叫模組")
	}
}

func TestCreateMeasureNoteUsesTheCallingAdmin(t *testing.T) {
	measure := riskMeasureFixture()
	m := &governanceModule{measure: measure}
	h := newTestAdmin(t, m)
	got, err := h.CreateMeasureNote(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.CreateMeasureNoteRequest{
		MeasureId: measure.ID.String(), Note: &adminpb.GovernanceNote{Body: "補充", CreatedByAdminId: idfixture.Admin(1).String()},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if m.note.MeasureID != measure.ID || m.note.AdminID != idfixture.Admin(42) || m.note.Body != "補充" || got.Msg.GetNote().GetCreatedByAdminId() != idfixture.Admin(42).String() || got.Msg.GetNote().GetBody() != "補充" {
		t.Fatalf("note=%+v got=%v", m.note, got.Msg)
	}
}

func TestListMeasureNotesPagesTheSubCollectionPerMeasure(t *testing.T) {
	measure := riskMeasureFixture()
	cursor := &moderation.NoteCursor{CreatedAt: governanceNow, ID: uuid.NewV7()}
	m := &governanceModule{measure: measure, notePage: moderation.NotePage{
		Items: []moderation.GovernanceNote{{ID: uuid.NewV7(), AdminID: idfixture.Admin(7), Body: "內部", CreatedAt: governanceNow}}, Next: cursor,
	}}
	h := newTestAdmin(t, m)
	req := &adminpb.ListMeasureNotesRequest{MeasureId: measure.ID.String(), PageSize: 1}
	got, err := h.ListMeasureNotes(adminCtx(idfixture.Admin(1)), connect.NewRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	if n := got.Msg.GetNotes(); len(n) != 1 || n[0].GetBody() != "內部" || n[0].GetCreatedByAdminId() != idfixture.Admin(7).String() || m.noteList.MeasureID != measure.ID || m.noteList.PageSize != 1 {
		t.Fatalf("notes=%v in=%+v", got.Msg.GetNotes(), m.noteList)
	}
	req.PageToken = got.Msg.GetNextPageToken()
	if _, err := h.ListMeasureNotes(adminCtx(idfixture.Admin(1)), connect.NewRequest(req)); err != nil || m.noteList.After == nil || *m.noteList.After != *cursor {
		t.Fatalf("after=%+v err=%v", m.noteList.After, err)
	}
	req.MeasureId = uuid.NewV7().String()
	_, err = h.ListMeasureNotes(adminCtx(idfixture.Admin(1)), connect.NewRequest(req))
	wantInvalidArgument(t, err)
}

func TestListMeasuresMapsFiltersAndBindsThePageToken(t *testing.T) {
	m := &governanceModule{}
	h := newTestAdmin(t, m)
	if _, err := h.ListMeasures(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListMeasuresRequest{})); err != nil {
		t.Fatal(err)
	}
	if in := m.measureList; in.State != nil || in.Basis != nil || in.RequestState != nil || in.RequestKind != nil || in.ReviewDue || !in.StoreID.IsZero() || in.AccountID != idfixture.Account(0) {
		t.Fatalf("UNSPECIFIED 不是篩選值：%+v", in)
	}
	if _, err := h.ListMeasures(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListMeasuresRequest{
		StoreId: idfixture.Store(12).String(), AccountId: idfixture.Account(3).String(), State: modsharedpb.MeasureState_MEASURE_STATE_ACTIVE, Basis: modsharedpb.MeasureBasis_MEASURE_BASIS_RISK,
		RequestState: modsharedpb.MeasureRequestState_MEASURE_REQUEST_STATE_PENDING, RequestKind: modsharedpb.MeasureRequestKind_MEASURE_REQUEST_KIND_REMEDIATION, ReviewDue: true,
	})); err != nil {
		t.Fatal(err)
	}
	if in := m.measureList; in.StoreID != idfixture.Store(12) || in.AccountID != idfixture.Account(3) || *in.State != moderation.StateActive || *in.Basis != moderation.BasisRisk || *in.RequestState != moderation.RequestPending ||
		*in.RequestKind != moderation.RequestKindRemediation || !in.ReviewDue {
		t.Fatalf("in=%+v", in)
	}
	scope := rpc.FilterScope(moderationv1connect.ModerationAdminServiceListMeasuresProcedure, "", "", modsharedpb.MeasureState_MEASURE_STATE_UNSPECIFIED.String(),
		modsharedpb.MeasureBasis_MEASURE_BASIS_UNSPECIFIED.String(), modsharedpb.MeasureRequestState_MEASURE_REQUEST_STATE_UNSPECIFIED.String(),
		modsharedpb.MeasureRequestKind_MEASURE_REQUEST_KIND_UNSPECIFIED.String(), "false", "", "", "ACTOR_KIND_UNSPECIFIED")
	token := rpc.TokenFor(scope, &moderation.MeasureCursor{SortAt: governanceNow, ID: ids.New[ids.MeasureID](uuid.NewV7)})
	if _, err := h.ListMeasures(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListMeasuresRequest{PageToken: token})); err != nil || m.measureList.After == nil {
		t.Fatalf("after=%+v err=%v", m.measureList.After, err)
	}
	_, err := h.ListMeasures(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListMeasuresRequest{PageToken: token, ReviewDue: true}))
	wantInvalidArgument(t, err)
	_, err = h.ListMeasures(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListMeasuresRequest{PageToken: token, State: modsharedpb.MeasureState_MEASURE_STATE_ENDED}))
	wantInvalidArgument(t, err)
	_, err = h.ListMeasures(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListMeasuresRequest{PageToken: token, RequestState: modsharedpb.MeasureRequestState_MEASURE_REQUEST_STATE_PENDING}))
	wantInvalidArgument(t, err)
	_, err = h.ListMeasures(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListMeasuresRequest{PageToken: token, RequestKind: modsharedpb.MeasureRequestKind_MEASURE_REQUEST_KIND_APPEAL}))
	wantInvalidArgument(t, err)
}

func TestMeasureFieldPathsExistInTheRequests(t *testing.T) {
	for name, c := range map[string]struct {
		paths rpc.FieldPaths
		req   interface{ ProtoReflect() protoreflect.Message }
	}{
		"createWarning":     {createWarningPaths, &adminpb.CreateMeasureRequest{}},
		"createSuspension":  {createSuspensionPaths, &adminpb.CreateMeasureRequest{}},
		"createTermination": {createTerminationPaths, &adminpb.CreateMeasureRequest{}},
		"createTakedown":    {createTakedownPaths, &adminpb.CreateMeasureRequest{}},
		"note":              {createMeasureNotePaths, &adminpb.CreateMeasureNoteRequest{}},
		"update":            {updateMeasurePaths, &adminpb.UpdateMeasureRequest{}},
		"end":               {endMeasurePaths, &adminpb.EndMeasureRequest{}},
		"revoke":            {revokeMeasurePaths, &adminpb.RevokeMeasureRequest{}},
		"review":            {scheduleReviewPaths, &adminpb.ScheduleMeasureReviewRequest{}},
		"decide":            {decideAppealPaths, &adminpb.DecideAppealRequest{}},
		"remed":             {decideRemediationPaths, &adminpb.DecideRemediationRequest{}},
		"match review":      {resolveMatchReviewPaths, &adminpb.ResolveMatchReviewRequest{}},
		"list":              {listMeasuresPaths, &adminpb.ListMeasuresRequest{}},
		"listV":             {listViolationsPaths, &adminpb.ListViolationsRequest{}},
	} {
		if missing := rpc.CheckFieldPaths(c.req.ProtoReflect().Descriptor(), c.paths); len(missing) > 0 {
			t.Errorf("%s：不存在的路徑 %v", name, missing)
		}
	}
}

func TestCreateMeasureMapsTheTerminationInput(t *testing.T) {
	m := &governanceModule{measure: terminationFixture(model.GroundNotice, moderation.BasisContract)}
	h := newTestAdmin(t, m)
	source := ids.New[ids.MeasureID](uuid.NewV7)
	cited := uuid.NewV7()
	_, err := h.CreateMeasure(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.CreateMeasureRequest{
		Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Statement: "s", Note: "n",
		Measure: &adminpb.CreateMeasureRequest_Termination{Termination: &adminpb.TerminationInput{
			Ground: modsharedpb.TerminationGround_TERMINATION_GROUND_LINKED_ACCOUNT, SourceMeasureId: source.String(),
		}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c := m.create; c.Kind != moderation.MeasureTermination || c.Termination == nil || c.Termination.Ground != model.GroundLinkedAccount ||
		c.Termination.SourceMeasureID == nil || *c.Termination.SourceMeasureID != source || c.Termination.Violation != nil || c.Violation != nil || c.Risk != nil {
		t.Fatalf("create=%+v", c)
	}
	_, err = h.CreateMeasure(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.CreateMeasureRequest{
		Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Statement: "s", Note: "n",
		Measure: &adminpb.CreateMeasureRequest_Termination{Termination: &adminpb.TerminationInput{
			Ground:    modsharedpb.TerminationGround_TERMINATION_GROUND_MATERIAL_BREACH,
			Violation: &adminpb.ViolationBasis{CitedFindingIds: []string{cited.String()}},
		}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c := m.create; c.Termination == nil || c.Termination.Ground != model.GroundMaterialBreach || c.Termination.Violation == nil ||
		len(c.Termination.Violation.CitedFindingIDs) != 1 || c.Termination.Violation.CitedFindingIDs[0] != cited {
		t.Fatalf("create=%+v", c)
	}
	_, err = h.CreateMeasure(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.CreateMeasureRequest{
		Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Statement: "s", Note: "n",
		Measure: &adminpb.CreateMeasureRequest_Termination{Termination: &adminpb.TerminationInput{
			Ground: modsharedpb.TerminationGround_TERMINATION_GROUND_LINKED_ACCOUNT, SourceMeasureId: "not-a-uuid",
		}},
	}))
	wantInvalidArgument(t, err)
}

func TestCreateMeasureKindIsTheInputThatIsSet(t *testing.T) {
	violation := &adminpb.ViolationBasis{CitedFindingIds: []string{uuid.NewV7().String()}}
	risk := &adminpb.SuspensionInput_Risk{Risk: &adminpb.RiskBasis{Ground: modsharedpb.RiskGround_RISK_GROUND_FRAUD}}
	ends := timestamppb.New(governanceNow.Add(time.Hour))
	for name, tc := range map[string]struct {
		input    *adminpb.CreateMeasureRequest
		kind     moderation.MeasureKind
		violated bool
		risk     bool
		termin   bool
		endsAt   bool
	}{
		"警告": {&adminpb.CreateMeasureRequest{Measure: &adminpb.CreateMeasureRequest_Warning{Warning: &adminpb.WarningInput{Violation: violation}}}, moderation.MeasureWarning, true, false, false, false},
		"依據認定的停權": {&adminpb.CreateMeasureRequest{Measure: &adminpb.CreateMeasureRequest_Suspension{Suspension: &adminpb.SuspensionInput{
			Basis: &adminpb.SuspensionInput_Violation{Violation: violation}, EndTime: ends}}}, moderation.MeasureSuspension, true, false, false, true},
		"依據風險的停權": {&adminpb.CreateMeasureRequest{Measure: &adminpb.CreateMeasureRequest_Suspension{Suspension: &adminpb.SuspensionInput{Basis: risk, ReviewBy: ends}}},
			moderation.MeasureSuspension, false, true, false, false},
		"終止合作": {&adminpb.CreateMeasureRequest{Measure: &adminpb.CreateMeasureRequest_Termination{Termination: &adminpb.TerminationInput{
			Ground: modsharedpb.TerminationGround_TERMINATION_GROUND_NOTICE}}}, moderation.MeasureTermination, false, false, true, false},
	} {
		m := &governanceModule{measure: riskMeasureFixture()}
		h := newTestAdmin(t, m)
		tc.input.Subject = &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}
		tc.input.Statement, tc.input.Note = "s", "n"
		if _, err := h.CreateMeasure(adminCtx(idfixture.Admin(42)), connect.NewRequest(tc.input)); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		c := m.create
		if c.Kind != tc.kind || (c.Violation != nil) != tc.violated || (c.Risk != nil) != tc.risk || (c.Termination != nil) != tc.termin || (c.EndsAt != nil) != tc.endsAt ||
			(c.ReviewBy != nil) != tc.risk {
			t.Errorf("%s：%+v", name, c)
		}
	}

	call := func(t *testing.T, req *adminpb.CreateMeasureRequest, moduleErr error) []string {
		t.Helper()
		m := &governanceModule{measure: riskMeasureFixture(), createErr: moduleErr}
		h := newTestAdmin(t, m)
		wrapped := rpc.NewInterceptor(slog.New(slog.DiscardHandler)).WrapUnary(func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
			return h.CreateMeasure(ctx, connect.NewRequest(req))
		})
		_, err := wrapped(adminCtx(idfixture.Admin(42)), fakeRequest{procedure: moderationv1connect.ModerationAdminServiceCreateMeasureProcedure})
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("code = %v：%v", connect.CodeOf(err), err)
		}
		return reportErrFields(t, err)
	}
	warning := &adminpb.CreateMeasureRequest{Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Measure: &adminpb.CreateMeasureRequest_Warning{Warning: &adminpb.WarningInput{Violation: violation}}}
	suspension := &adminpb.CreateMeasureRequest{Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Measure: &adminpb.CreateMeasureRequest_Suspension{Suspension: &adminpb.SuspensionInput{Basis: risk}}}
	violationSuspension := &adminpb.CreateMeasureRequest{Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Measure: &adminpb.CreateMeasureRequest_Suspension{Suspension: &adminpb.SuspensionInput{
		Basis: &adminpb.SuspensionInput_Violation{Violation: violation}}}}
	termination := &adminpb.CreateMeasureRequest{Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Measure: &adminpb.CreateMeasureRequest_Termination{Termination: &adminpb.TerminationInput{Ground: modsharedpb.TerminationGround_TERMINATION_GROUND_NOTICE}}}
	for name, tc := range map[string]struct {
		req   *adminpb.CreateMeasureRequest
		field string
		want  string
	}{
		"警告的依據":          {warning, "Violation", "warning.violation"},
		"警告引用的第二筆認定":     {warning, "Violation.CitedFindingIDs[1]", "warning.violation.cited_finding_ids[1]"},
		"停權依據認定的結束時間":    {violationSuspension, "EndsAt", "suspension.end_time"},
		"停權依據認定的新認定類別":   {violationSuspension, "Violation.Finding.Category", "suspension.violation.finding.category"},
		"停權依據風險的複審期限":    {suspension, "ReviewBy", "suspension.review_by"},
		"停權依據風險的類型":      {suspension, "Risk.Ground", "suspension.risk.ground"},
		"終止的事由":          {termination, "Termination.Ground", "termination.ground"},
		"終止引用的認定":        {termination, "Termination.Violation.CitedFindingIDs", "termination.violation.cited_finding_ids"},
		"終止的來源措施":        {termination, "Termination.SourceMeasureID", "termination.source_measure_id"},
		"給賣家的理由（每一種都一樣）": {termination, "Statement", "statement"},
	} {
		if got := call(t, tc.req, apperr.DeveloperOnly(apperr.KindInvalidInput, "x").On(tc.field)); !slices.Equal(got, []string{tc.want}) {
			t.Errorf("%s：%v，要 [%s]", name, got, tc.want)
		}
	}
}

func TestCreateContentTakedownMapsTheBranchAndTheTargets(t *testing.T) {
	measure := riskMeasureFixture()
	measure.Kind, measure.Basis, measure.RiskGround, measure.EndsAt, measure.ReviewBy, measure.State = moderation.MeasureContentTakedown, moderation.BasisViolation, nil, nil, nil, moderation.StateIssued
	measure.Requests = nil
	measure.Contents = []moderation.MeasureContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}}, {ContentRef: contentkind.ContentRef{Kind: contentkind.ForumEntry, ID: uuid.NewV7()}}}
	m := &governanceModule{measure: measure}
	post, forum := uuid.NewV7(), uuid.NewV7()
	h := newTestAdmin(t, m)
	got, err := h.CreateMeasure(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.CreateMeasureRequest{
		Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Statement: "s", Note: "d",
		Measure: &adminpb.CreateMeasureRequest_ContentTakedown{ContentTakedown: &adminpb.ContentTakedownInput{
			Contents: takedownInputs(
				&modsharedpb.ContentRef{Kind: commonpb.SubjectKind_SUBJECT_KIND_POST, Id: post.String()},
				&modsharedpb.ContentRef{Kind: commonpb.SubjectKind_SUBJECT_KIND_FORUM_ENTRY, Id: forum.String()},
			),
			Violation: &adminpb.ViolationBasis{Finding: &adminpb.NewFinding{
				Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, Severity: modsharedpb.ViolationSeverity_VIOLATION_SEVERITY_LOW}},
		}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	c := m.create
	if c.Kind != moderation.MeasureContentTakedown || c.Takedown == nil || c.Termination != nil || c.Risk != nil || c.EndsAt != nil ||
		!reflect.DeepEqual(c.Takedown.Contents, []moderation.TakedownContent{
			{ContentRef: contentkind.ContentRef{Kind: contentkind.Post, ID: post}},
			{ContentRef: contentkind.ContentRef{Kind: contentkind.ForumEntry, ID: forum}},
		}) ||
		c.Violation == nil || c.Violation.Finding == nil || c.Violation.Finding.Category != policy.Spam {
		t.Fatalf("create=%+v takedown=%+v", c, c.Takedown)
	}
	out := got.Msg.GetMeasure()
	if out.GetKind() != adminpb.MeasureKind_MEASURE_KIND_CONTENT_TAKEDOWN || out.GetPeriod() != nil || len(out.GetContents()) != 2 ||
		out.GetContents()[1].GetKind() != commonpb.SubjectKind_SUBJECT_KIND_FORUM_ENTRY || out.GetContents()[1].GetId() != measure.Contents[1].ID.String() {
		t.Fatalf("measure=%v", out)
	}
	for _, end := range [][]*adminpb.MeasureActionUnavailability{out.GetExtendUnavailabilities(), out.GetShortenUnavailabilities(), out.GetEndUnavailabilities()} {
		if len(end) != 1 || end[0].GetReason() != adminpb.MeasureActionUnavailableReason_MEASURE_ACTION_UNAVAILABLE_REASON_CONTENT_TAKEDOWN_REVOKE_ONLY ||
			end[0].GetMessage().GetMessage() != "內容下架沒有結束時間，要讓內容恢復請撤銷措施，或接受賣家的申覆" {
			t.Fatalf("unavailabilities=%v", end)
		}
	}
	if out.GetCanEnd() || out.GetCanExtend() || out.GetCanShorten() || !out.GetCanRevoke() {
		t.Fatalf("can_*=%v", out)
	}
}

func TestCreateContentTakedownMapsTheOwnershipErrorToTheOffendingItem(t *testing.T) {
	own, bad := uuid.NewV7(), uuid.NewV7()
	req := &adminpb.CreateMeasureRequest{
		Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Statement: "s", Note: "d",
		Measure: &adminpb.CreateMeasureRequest_ContentTakedown{ContentTakedown: &adminpb.ContentTakedownInput{
			Contents: takedownInputs(
				&modsharedpb.ContentRef{Kind: commonpb.SubjectKind_SUBJECT_KIND_POST, Id: own.String()},
				&modsharedpb.ContentRef{Kind: commonpb.SubjectKind_SUBJECT_KIND_COMMENT, Id: bad.String()},
			),
			Violation: &adminpb.ViolationBasis{Finding: &adminpb.NewFinding{
				Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, Severity: modsharedpb.ViolationSeverity_VIOLATION_SEVERITY_LOW}},
		}},
	}
	m := &governanceModule{createErr: fmt.Errorf("events：處理 MeasureCreated：%w", &social.TakedownContentError{Kind: contentkind.Comment, ID: bad})}
	h := newTestAdmin(t, m)
	wrapped := rpc.NewInterceptor(slog.New(slog.DiscardHandler)).WrapUnary(func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
		return h.CreateMeasure(ctx, connect.NewRequest(req))
	})
	_, err := wrapped(adminCtx(idfixture.Admin(42)), fakeRequest{procedure: moderationv1connect.ModerationAdminServiceCreateMeasureProcedure})
	if got := reportErrFields(t, err); connect.CodeOf(err) != connect.CodeInvalidArgument || !slices.Equal(got, []string{"content_takedown.contents[1]"}) {
		t.Fatalf("err=%v fields=%v", err, got)
	}
}

func TestCreateProductTakedownMapsTheEvidenceErrorToTheOffendingItem(t *testing.T) {
	first, bad := uuid.NewV7(), uuid.NewV7()
	req := &adminpb.CreateMeasureRequest{
		Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Statement: "s", Note: "d",
		Measure: &adminpb.CreateMeasureRequest_ContentTakedown{ContentTakedown: &adminpb.ContentTakedownInput{
			Contents: takedownInputs(
				&modsharedpb.ContentRef{Kind: commonpb.SubjectKind_SUBJECT_KIND_PRODUCT, Id: first.String()},
				&modsharedpb.ContentRef{Kind: commonpb.SubjectKind_SUBJECT_KIND_PRODUCT, Id: bad.String()},
			),
			Violation: &adminpb.ViolationBasis{Finding: &adminpb.NewFinding{
				Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, Severity: modsharedpb.ViolationSeverity_VIOLATION_SEVERITY_LOW}},
		}},
	}
	m := &governanceModule{createErr: fmt.Errorf("events：處理 MeasureCreated：%w", &catalog.TakedownContentError{Kind: contentkind.Product, ID: bad})}
	h := newTestAdmin(t, m)
	wrapped := rpc.NewInterceptor(slog.New(slog.DiscardHandler)).WrapUnary(func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
		return h.CreateMeasure(ctx, connect.NewRequest(req))
	})
	_, err := wrapped(adminCtx(idfixture.Admin(42)), fakeRequest{procedure: moderationv1connect.ModerationAdminServiceCreateMeasureProcedure})
	if got := reportErrFields(t, err); connect.CodeOf(err) != connect.CodeInvalidArgument || !slices.Equal(got, []string{"content_takedown.contents[1]"}) {
		t.Fatalf("err=%v fields=%v", err, got)
	}
}

func TestCreateProductTakedownMapsUnavailableEvidenceImageToTheOffendingItem(t *testing.T) {
	first, bad := uuid.NewV7(), uuid.NewV7()
	req := &adminpb.CreateMeasureRequest{
		Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Statement: "s", Note: "d",
		Measure: &adminpb.CreateMeasureRequest_ContentTakedown{ContentTakedown: &adminpb.ContentTakedownInput{
			Contents: takedownInputs(
				&modsharedpb.ContentRef{Kind: commonpb.SubjectKind_SUBJECT_KIND_PRODUCT, Id: first.String()},
				&modsharedpb.ContentRef{Kind: commonpb.SubjectKind_SUBJECT_KIND_PRODUCT, Id: bad.String()},
			),
			Violation: &adminpb.ViolationBasis{Finding: &adminpb.NewFinding{
				Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, Severity: modsharedpb.ViolationSeverity_VIOLATION_SEVERITY_LOW}},
		}},
	}
	m := &governanceModule{createErr: fmt.Errorf("events：處理 MeasureCreated：%w", &catalog.EvidenceImageUnavailableError{ContentID: bad})}
	h := newTestAdmin(t, m)
	wrapped := rpc.NewInterceptor(slog.New(slog.DiscardHandler)).WrapUnary(func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
		return h.CreateMeasure(ctx, connect.NewRequest(req))
	})
	_, err := wrapped(adminCtx(idfixture.Admin(42)), fakeRequest{procedure: moderationv1connect.ModerationAdminServiceCreateMeasureProcedure})
	if got := reportErrFields(t, err); connect.CodeOf(err) != connect.CodeInvalidArgument || !slices.Equal(got, []string{"content_takedown.contents[1]"}) {
		t.Fatalf("err=%v fields=%v", err, got)
	}
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatalf("err=%v", err)
	}
	for _, detail := range ce.Details() {
		value, detailErr := detail.Value()
		if detailErr != nil {
			t.Fatal(detailErr)
		}
		if badRequest, ok := value.(*errdetails.BadRequest); ok && len(badRequest.GetFieldViolations()) == 1 {
			violation := badRequest.GetFieldViolations()[0]
			if got := violation.GetLocalizedMessage().GetMessage(); got != "商品圖片目前無法作為下架證據，請確認圖片仍可使用" {
				t.Fatalf("field message=%q", got)
			}
			if got, want := violation.GetDescription(), catalog.EvidenceImageUnavailableText(context.Background()).Key(); want == "" || got != want {
				t.Fatalf("description=%q，預期代號 %q", got, want)
			}
			return
		}
	}
	t.Fatal("missing BadRequest field violation")
}

func TestEvidenceImageUnavailableErrorsMapToTheOffendingContent(t *testing.T) {
	bad := uuid.NewV7()
	contents := []moderation.TakedownContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Kind(contentkind.ChatMessage), ID: bad}}, {ContentRef: contentkind.ContentRef{Kind: contentkind.Kind(contentkind.Post), ID: bad}}}
	for name, tc := range map[string]struct {
		cause error
		index string
	}{
		"social": {&social.EvidenceImageUnavailableError{ContentID: bad}, "Takedown.Contents[1]"},
		"im":     {&im.EvidenceImageUnavailableError{ContentID: bad}, "Takedown.Contents[0]"},
	} {
		t.Run(name, func(t *testing.T) {
			got, handled := evidenceImageUnavailableError(context.Background(), tc.cause, contents)
			var invalid *apperr.Error
			if !handled || !errors.As(got, &invalid) || invalid.Kind() != apperr.KindInvalidInput || len(invalid.FieldViolations()) != 1 || invalid.FieldViolations()[0].Field != tc.index {
				t.Fatalf("mapped error = %v, handled = %v", got, handled)
			}
		})
	}
}

func TestMarkLinkedAccountReviewedForwardsTheIdentifiers(t *testing.T) {
	measure := ids.New[ids.MeasureID](uuid.NewV7)
	m := &governanceModule{}
	h := newTestAdmin(t, m)
	if _, err := h.MarkLinkedAccountReviewed(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.MarkLinkedAccountReviewedRequest{MeasureId: measure.String(), AccountId: idfixture.Account(77).String()})); err != nil {
		t.Fatal(err)
	}
	if got := m.linkedReviewed; got.MeasureID != measure || got.AccountID != idfixture.Account(77) || got.AdminID != idfixture.Admin(42) {
		t.Fatalf("in=%+v", got)
	}
	m.calls = 0
	for name, req := range map[string]*adminpb.MarkLinkedAccountReviewedRequest{
		"措施 id 不是 UUID": {MeasureId: "x", AccountId: idfixture.Account(77).String()},
		"帳號 id 不是正整數":   {MeasureId: measure.String(), AccountId: "0"},
		"帳號 id 空的":      {MeasureId: measure.String()},
	} {
		if _, err := h.MarkLinkedAccountReviewed(adminCtx(idfixture.Admin(42)), connect.NewRequest(req)); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v", name, err)
		}
	}
	if m.calls != 0 {
		t.Errorf("格式錯誤仍呼叫模組 %d 次", m.calls)
	}
	m.linkedReviewedErr = apperr.DeveloperOnly(apperr.KindNotFound, "none")
	if _, err := h.MarkLinkedAccountReviewed(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.MarkLinkedAccountReviewedRequest{MeasureId: measure.String(), AccountId: idfixture.Account(77).String()})); apperr.KindOf(err) != apperr.KindNotFound {
		t.Errorf("NotFound 沒有原樣回傳：%v", err)
	}
}

func TestTakedownContentsChecksOwnerAndRejectsMissingOrForeign(t *testing.T) {
	id := uuid.NewV7()
	ref := []contentkind.ContentRef{{Kind: contentkind.Comment, ID: id}}
	for name, tc := range map[string]struct {
		owner social.ContentOwner
		ok    bool
	}{
		"有內容":    {social.ContentOwner{Exists: true, StoreID: idfixture.Store(12), Author: social.Actor{Kind: social.ActorStore, ID: idfixture.Store(12).UUID()}}, true},
		"不存在":    {social.ContentOwner{Exists: false, StoreID: idfixture.Store(12), Author: social.Actor{Kind: social.ActorStore, ID: idfixture.Store(12).UUID()}}, false},
		"別家店的內容": {social.ContentOwner{Exists: true, StoreID: idfixture.Store(99), Author: social.Actor{Kind: social.ActorStore, ID: idfixture.Store(99).UUID()}}, false},
	} {
		h := &Admin{contents: fixedOwner{tc.owner}}
		got, err := h.takedownContents(context.Background(), idfixture.Store(12), ref)
		if (err == nil) != tc.ok {
			t.Errorf("%s：err=%v", name, err)
			continue
		}
		if tc.ok && (len(got) != 1 || got[0].ContentRef != ref[0]) {
			t.Errorf("%s：%+v", name, got)
		}
	}
}

func TestTakedownContentsValidatesShapeBeforeReadingSocial(t *testing.T) {
	id := uuid.NewV7()
	var many []contentkind.ContentRef
	for range moderation.MaxTakedownContents + 1 {
		many = append(many, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()})
	}
	for name, refs := range map[string][]contentkind.ContentRef{
		"重複": {{Kind: contentkind.Post, ID: id}, {Kind: contentkind.Post, ID: id}},
		"空":  nil,
		"過多": many,
	} {
		counting := &countingOwners{}
		h := &Admin{contents: counting}
		if _, err := h.takedownContents(context.Background(), idfixture.Store(12), refs); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v", name, err)
		}
		if counting.reads != 0 {
			t.Errorf("%s：壞請求讀了 social %d 次", name, counting.reads)
		}
	}
}

type countingOwners struct{ reads int }

func (c *countingOwners) ContentOwner(context.Context, social.Target) (social.ContentOwner, error) {
	c.reads++
	return social.ContentOwner{}, nil
}

type fixedOwner struct{ owner social.ContentOwner }

func (f fixedOwner) ContentOwner(context.Context, social.Target) (social.ContentOwner, error) {
	return f.owner, nil
}

func TestGovernanceResponsesCarryEvidenceOnlyAsViewURIs(t *testing.T) {
	measure := riskMeasureFixture()
	m := &governanceModule{measure: measure}
	h := newTestAdmin(t, m)
	v, err := h.GetMeasure(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.GetMeasureRequest{Id: measure.ID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	pm := v.Msg.GetMeasure()
	if e := pm.GetRequests()[0].GetEvidence(); len(e) != 1 || e[0].GetViewUri() != "/api/files/admin/moderation/measure_requests/"+measure.Requests[0].ID.String()+"/evidence/0" {
		t.Fatalf("appeal evidence=%v", e)
	}
	if !pm.GetEndTime().AsTime().Equal(*measure.EndsAt) || !pm.GetReviewBy().AsTime().Equal(*measure.ReviewBy) || pm.GetEtag() != "3" ||
		pm.GetState() != modsharedpb.MeasureState_MEASURE_STATE_ACTIVE || pm.GetRiskGround() != modsharedpb.RiskGround_RISK_GROUND_FRAUD {
		t.Fatalf("measure=%v", pm)
	}
	if pm.GetCurrentRevision() != 2 || len(pm.GetRevisions()) != 2 || pm.GetRevisions()[0].GetStatement() != "原本的理由" ||
		pm.GetRevisions()[0].GetEndTime() != nil || !pm.GetRevisions()[1].GetEndTime().AsTime().Equal(*measure.EndsAt) || pm.GetRevisions()[1].GetAuthor().GetAdminId() != idfixture.Admin(8).String() ||
		pm.GetRequests()[0].GetRevision() != 1 || pm.GetRequests()[0].GetKind() != modsharedpb.MeasureRequestKind_MEASURE_REQUEST_KIND_APPEAL || len(pm.GetFindings()) != 1 || pm.GetFindings()[0].GetOriginMeasureId() != measure.ID.String() {
		t.Fatalf("revisions=%v", pm)
	}
	for _, raw := range []string{protojson.Format(v.Msg)} {
		if leaksSecretAsset(raw) || strings.Contains(raw, "secure/governance") {
			t.Fatalf("回應不得帶佐證的 asset ID 或 object key：%s", raw)
		}
	}
}

func TestGovernanceCommandsUseTheCallingAdmin(t *testing.T) {
	measure := riskMeasureFixture()
	m := &governanceModule{measure: measure}
	h := newTestAdmin(t, m)
	ctx := adminCtx(idfixture.Admin(42))
	var err error
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ends := governanceNow.Add(48 * time.Hour)
	reqID := uuid.New()
	_, err = h.CreateMeasure(ctx, connect.NewRequest(&adminpb.CreateMeasureRequest{
		RequestId: reqID.String(), Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Statement: "s", Note: "d",
		Measure: &adminpb.CreateMeasureRequest_Suspension{Suspension: &adminpb.SuspensionInput{
			EndTime: timestamppb.New(ends),
			Basis: &adminpb.SuspensionInput_Violation{Violation: &adminpb.ViolationBasis{
				Finding:         &adminpb.NewFinding{Category: commonpb.PolicyCategory_POLICY_CATEGORY_FOOD_SAFETY, Severity: modsharedpb.ViolationSeverity_VIOLATION_SEVERITY_MEDIUM},
				CitedFindingIds: []string{measure.Findings[0].ID.String()},
			}},
		}},
	}))
	must(err)
	if c := m.create; c.AdminID != idfixture.Admin(42) || c.StoreID != idfixture.Store(12) || c.RequestID == nil || *c.RequestID != reqID || c.Kind != moderation.MeasureSuspension || c.Statement != "s" || c.Note != "d" ||
		c.EndsAt == nil || !c.EndsAt.Equal(ends) || c.ReviewBy != nil || c.Risk != nil || c.Violation == nil || c.Violation.Finding == nil ||
		c.Violation.Finding.Severity != moderation.SeverityMedium ||
		len(c.Violation.CitedFindingIDs) != 1 || c.Violation.CitedFindingIDs[0] != measure.Findings[0].ID {
		t.Fatalf("create=%+v", c)
	}
	review := governanceNow.Add(5 * 24 * time.Hour)
	_, err = h.CreateMeasure(ctx, connect.NewRequest(&adminpb.CreateMeasureRequest{
		Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Statement: "s", Note: "d",
		Measure: &adminpb.CreateMeasureRequest_Suspension{Suspension: &adminpb.SuspensionInput{
			ReviewBy: timestamppb.New(review),
			Basis:    &adminpb.SuspensionInput_Risk{Risk: &adminpb.RiskBasis{Ground: modsharedpb.RiskGround_RISK_GROUND_SECURITY}},
		}},
	}))
	must(err)
	if c := m.create; c.RequestID != nil || c.Risk == nil || c.Risk.Ground != model.RiskSecurity || c.Violation != nil || c.ReviewBy == nil || !c.ReviewBy.Equal(review) || c.EndsAt != nil {
		t.Fatalf("risk create=%+v", c)
	}
	_, err = h.RevokeMeasure(ctx, connect.NewRequest(&adminpb.RevokeMeasureRequest{Id: measure.ID.String(), Etag: "4", Reason: adminpb.AdminRevokeReason_ADMIN_REVOKE_REASON_EXTERNAL_DECISION, RevokeFindings: true}))
	must(err)
	_, err = h.EndMeasure(ctx, connect.NewRequest(&adminpb.EndMeasureRequest{Id: measure.ID.String(), Etag: "7"}))
	must(err)
	_, err = h.ScheduleMeasureReview(ctx, connect.NewRequest(&adminpb.ScheduleMeasureReviewRequest{Id: measure.ID.String(), Etag: "8", ReviewBy: timestamppb.New(review), Note: "再觀察"}))
	must(err)
	_, err = h.DecideAppeal(ctx, connect.NewRequest(&adminpb.DecideAppealRequest{RequestId: decideRequestID.String(), Etag: "5", Decision: modsharedpb.MeasureRequestState_MEASURE_REQUEST_STATE_REJECTED, Reason: "證據不足"}))
	must(err)
	if m.revoke.AdminID != idfixture.Admin(42) || m.revoke.ExpectedVersion != 4 || m.revoke.Reason != moderation.RevokeExternalDecision || !m.revoke.RevokeFindings ||
		m.end.AdminID != idfixture.Admin(42) || m.end.ExpectedVersion != 7 || m.review.AdminID != idfixture.Admin(42) || m.review.ExpectedVersion != 8 || m.review.Note != "再觀察" || !m.review.ReviewBy.Equal(review) ||
		m.decide.AdminID != idfixture.Admin(42) || m.decide.ExpectedVersion != 5 || m.decide.Outcome != moderation.RequestRejected || m.decide.Reason != "證據不足" || m.decide.RevokeFindings || m.decide.RequestID != decideRequestID {
		t.Fatalf("revoke=%+v end=%+v review=%+v decide=%+v", m.revoke, m.end, m.review, m.decide)
	}
	_, err = h.DecideAppeal(ctx, connect.NewRequest(&adminpb.DecideAppealRequest{RequestId: decideRequestID.String(), Etag: "6", Decision: modsharedpb.MeasureRequestState_MEASURE_REQUEST_STATE_ACCEPTED, Reason: "接受", RevokeFindings: true}))
	must(err)
	if m.decide.Outcome != moderation.RequestAccepted || m.decide.ExpectedVersion != 6 || !m.decide.RevokeFindings {
		t.Fatalf("decide=%+v", m.decide)
	}
	_, err = h.DecideRemediation(ctx, connect.NewRequest(&adminpb.DecideRemediationRequest{MeasureId: measure.ID.String(), Etag: "9", Decision: modsharedpb.MeasureRequestState_MEASURE_REQUEST_STATE_ACCEPTED, Reason: "已確認改善"}))
	must(err)
	if want := (moderation.DecideRemediationInput{MeasureID: measure.ID, AdminID: idfixture.Admin(42), ExpectedVersion: 9, Outcome: moderation.RequestAccepted, Reason: "已確認改善"}); m.remediate != want {
		t.Fatalf("remediate=%+v", m.remediate)
	}
	before := m.calls
	_, err = h.DecideRemediation(ctx, connect.NewRequest(&adminpb.DecideRemediationRequest{MeasureId: measure.ID.String(), Decision: modsharedpb.MeasureRequestState_MEASURE_REQUEST_STATE_REJECTED, Reason: "x"}))
	wantInvalidArgument(t, err)
	if m.calls != before {
		t.Fatal("沒有 etag 的裁定不能呼叫模組")
	}
}

func TestListViolationsForwardsItsFilters(t *testing.T) {
	m := &governanceModule{}
	h := newTestAdmin(t, m)
	if _, err := h.ListViolations(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListViolationsRequest{StoreId: idfixture.Store(12).String(), AccountId: idfixture.Account(3).String()})); err != nil ||
		m.violList.StoreID != idfixture.Store(12) || m.violList.AccountID != idfixture.Account(3) || m.violList.Status != nil {
		t.Fatalf("violations in=%+v err=%v", m.violList, err)
	}
}

func TestNewAdminRejectsMissingDeps(t *testing.T) {
	full := AdminDeps{Module: &moderation.Module{}, ContentOwners: &social.Module{}, Links: &measurepb.OwnerContents{}, Accounts: &identity.Module{}, Images: testImages(t)}
	for name, mutate := range map[string]func(*AdminDeps){
		"Module":        func(d *AdminDeps) { d.Module = nil },
		"ContentOwners": func(d *AdminDeps) { d.ContentOwners = nil },
		"Links":         func(d *AdminDeps) { d.Links = nil },
	} {
		d := full
		mutate(&d)
		if h, err := NewAdmin(d); err == nil || h != nil {
			t.Errorf("%s 為 nil 時應回錯誤：h=%v err=%v", name, h, err)
		}
	}
	if _, err := NewAdmin(full); err != nil {
		t.Fatal(err)
	}
}

var decideRequestID = ids.MustParse[ids.MeasureRequestID]("0190a000-0000-7000-8000-0000000000aa")

func TestDecideAppealRequiresTheRequestIDAndAnEtag(t *testing.T) {
	m := &governanceModule{}
	h := newTestAdmin(t, m)
	for name, req := range map[string]*adminpb.DecideAppealRequest{
		"沒有申覆 id": {Etag: "1", Decision: modsharedpb.MeasureRequestState_MEASURE_REQUEST_STATE_REJECTED, Reason: "x"},
		"沒有 etag": {RequestId: decideRequestID.String(), Decision: modsharedpb.MeasureRequestState_MEASURE_REQUEST_STATE_REJECTED, Reason: "x"},
	} {
		if _, err := h.DecideAppeal(adminCtx(idfixture.Admin(42)), connect.NewRequest(req)); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v", name, err)
		}
	}
	_, err := h.DecideAppeal(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.DecideAppealRequest{RequestId: decideRequestID.String(), Etag: "x", Decision: modsharedpb.MeasureRequestState_MEASURE_REQUEST_STATE_REJECTED, Reason: "x"}))
	if apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Errorf("看不懂的 etag：%v", err)
	}
	if m.calls != 0 {
		t.Fatalf("壞請求不能呼叫模組：%d", m.calls)
	}
}

func takedownInputs(refs ...*modsharedpb.ContentRef) []*adminpb.TakedownContentInput {
	out := make([]*adminpb.TakedownContentInput, len(refs))
	for i, ref := range refs {
		out[i] = &adminpb.TakedownContentInput{Content: ref}
	}
	return out
}

func testImages(t *testing.T) rpc.Images {
	t.Helper()
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	return images
}
