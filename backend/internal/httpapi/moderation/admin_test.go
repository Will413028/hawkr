package moderation

import (
	"context"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/adminauth"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1/moderationv1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeCases struct {
	accountID ids.AccountID
	page      moderation.CasePage
	detail    moderation.CaseDetail
	err       error
	gotFilter moderation.CaseFilter
	gotAfter  *moderation.CaseCursor
	gotSize   int32
	gotID     ids.CaseID
	decided   []moderation.DecideInput
	calls     map[string]int
	entries   moderation.ReportEntryPage
	kinds     []moderation.MeasureKind
	reports   moderation.CaseReportPage
	reportsIn []moderation.CaseReportListInput
}

func (f *fakeCases) CaseReports(_ context.Context, in moderation.CaseReportListInput) (moderation.CaseReportPage, error) {
	f.called("CaseReports")
	f.reportsIn = append(f.reportsIn, in)
	return f.reports, f.err
}

func (f *fakeCases) ReportEntries(context.Context, moderation.ReportEntryFilter, *moderation.ReportCursor, int32) (moderation.ReportEntryPage, error) {
	f.called("ReportEntries")
	return f.entries, f.err
}

func (f *fakeCases) CreatableMeasureKinds(context.Context, moderation.Case) ([]moderation.MeasureKind, error) {
	return f.kinds, nil
}

func (f *fakeCases) ActiveTakedownOfContent(context.Context, contentkind.ContentRef) (*ids.MeasureID, error) {
	return nil, nil
}

func (f *fakeCases) LiveBuyerAccountID(context.Context, ids.BuyerID) (ids.AccountID, error) {
	f.called("LiveBuyerAccountID")
	return f.accountID, nil
}

func (f *fakeCases) called(method string) {
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[method]++
}

func (f *fakeCases) Cases(_ context.Context, fl moderation.CaseFilter, after *moderation.CaseCursor, size int32) (moderation.CasePage, error) {
	f.called("Cases")
	f.gotFilter, f.gotAfter, f.gotSize = fl, after, size
	return f.page, f.err
}

func (f *fakeCases) Case(_ context.Context, id ids.CaseID) (moderation.CaseDetail, error) {
	f.called("Case")
	f.gotID = id
	return f.detail, f.err
}

func (f *fakeCases) DecideCase(_ context.Context, in moderation.DecideInput) (moderation.CaseDetail, error) {
	f.called("DecideCase")
	f.decided = append(f.decided, in)
	return f.detail, f.err
}

func newAdminEnv(t *testing.T, f *fakeCases, ownerSets ...EvidenceOwners) moderationv1connect.ModerationAdminServiceClient {
	t.Helper()
	owners := EvidenceOwners{}
	if len(ownerSets) > 0 {
		owners = ownerSets[0]
	}
	path, handler := moderationv1connect.NewModerationAdminServiceHandler(&Admin{cases: f, owners: owners}, connect.WithInterceptors(rpc.NewInterceptor(slog.New(slog.DiscardHandler))))
	mux := http.NewServeMux()
	mux.Handle(path, http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		req = req.WithContext(rpc.WithPrincipal(req.Context(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(42)}))
		handler.ServeHTTP(rw, req)
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return moderationv1connect.NewModerationAdminServiceClient(srv.Client(), srv.URL)
}

func TestListCasesPassesFiltersAndMapsTheCasesAndTheNextToken(t *testing.T) {
	open := time.Date(2026, 11, 1, 3, 0, 0, 0, time.UTC)
	closed := open.Add(time.Hour)
	id1, id2 := ids.New[ids.CaseID](uuid.New), ids.New[ids.CaseID](uuid.New)
	dec := moderation.DecisionViolation
	admin, store := idfixture.Admin(9), idfixture.Store(12)
	f := &fakeCases{page: moderation.CasePage{
		Cases: []moderation.Case{
			{ID: id1, Target: moderation.Target{Kind: moderation.TargetBuyer, BuyerID: idfixture.Buyer(5)}, Version: 3, OpenedAt: open, ReportCount: 7},
			{ID: id2, Target: moderation.Target{Kind: moderation.TargetComment, ContentID: uuid.New()}, Version: 2, OpenedAt: open, Decision: &dec, DecisionNote: "已處理", DecidedByAdmin: &admin, ClosedAt: &closed, ReportCount: 2, SubjectStoreID: store, DueAt: open},
		},
		Next: &moderation.CaseCursor{At: open, ID: id2},
	}}
	c := newAdminEnv(t, f)
	res, err := c.ListCases(t.Context(), connect.NewRequest(&adminpb.ListCasesRequest{
		PageSize: 2, State: adminpb.CaseState_CASE_STATE_OPEN, TargetKinds: []commonpb.SubjectKind{commonpb.SubjectKind_SUBJECT_KIND_COMMENT}, StoreId: idfixture.Store(12).String(), AwaitingSeller: true, Order: adminpb.CaseOrder_CASE_ORDER_DUE_TIME,
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := moderation.CaseFilter{State: moderation.CaseOpen, TargetKinds: []moderation.TargetKind{moderation.TargetComment}, StoreID: idfixture.Store(12), AwaitingSeller: true, Order: moderation.CaseOrderDueTime}
	if !reflect.DeepEqual(f.gotFilter, want) || f.gotSize != 2 || f.gotAfter != nil {
		t.Fatalf("傳給模組的篩選：%+v size=%d after=%v", f.gotFilter, f.gotSize, f.gotAfter)
	}
	got := res.Msg.GetCases()
	if len(got) != 2 {
		t.Fatalf("cases = %d", len(got))
	}
	if got[0].GetState() != adminpb.CaseState_CASE_STATE_OPEN || got[0].GetTarget().GetId() != idfixture.Buyer(5).String() || got[0].GetEtag() != "3" ||
		got[0].GetDecision() != adminpb.CaseDecision_CASE_DECISION_UNSPECIFIED || got[0].ResolveTime != nil || got[0].GetDecidedBy() != "" ||
		got[0].GetReportCount() != 7 || got[0].DecisionNote != nil || got[0].StoreId != nil {
		t.Fatalf("進行中的案件：%+v", got[0])
	}
	if got[1].GetState() != adminpb.CaseState_CASE_STATE_CLOSED || got[1].GetDecision() != adminpb.CaseDecision_CASE_DECISION_VIOLATION ||
		got[1].GetDecisionNote() != "已處理" ||
		got[1].GetDecidedBy() != idfixture.Admin(9).String() || !got[1].GetResolveTime().AsTime().Equal(closed) ||
		got[1].GetReportCount() != 2 || got[1].GetStoreId() != idfixture.Store(12).String() {
		t.Fatalf("已結案的案件：%+v", got[1])
	}
	if res.Msg.GetNextPageToken() == "" {
		t.Fatal("有下一頁要給 token")
	}

	if _, err := c.ListCases(t.Context(), connect.NewRequest(&adminpb.ListCasesRequest{
		State: adminpb.CaseState_CASE_STATE_OPEN, TargetKinds: []commonpb.SubjectKind{commonpb.SubjectKind_SUBJECT_KIND_COMMENT}, StoreId: idfixture.Store(12).String(), AwaitingSeller: true,
		Order: adminpb.CaseOrder_CASE_ORDER_DUE_TIME, PageToken: res.Msg.GetNextPageToken(),
	})); err != nil {
		t.Fatal(err)
	}
	if f.gotAfter == nil || f.gotAfter.ID != id2 || !f.gotAfter.At.Equal(open) {
		t.Fatalf("游標 = %+v", f.gotAfter)
	}
	_, err = c.ListCases(t.Context(), connect.NewRequest(&adminpb.ListCasesRequest{State: adminpb.CaseState_CASE_STATE_CLOSED, PageToken: res.Msg.GetNextPageToken()}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("換篩選沿用 token：%v", err)
	}
}

func TestListCasesWithoutFiltersAsksForNoFilter(t *testing.T) {
	f := &fakeCases{}
	c := newAdminEnv(t, f)
	if _, err := c.ListCases(t.Context(), connect.NewRequest(&adminpb.ListCasesRequest{})); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.gotFilter, moderation.CaseFilter{}) {
		t.Fatalf("UNSPECIFIED 要是不篩：%+v", f.gotFilter)
	}
}

func TestListCasesInvalidFilterErrorPointsAtTheRequestField(t *testing.T) {
	f := &fakeCases{err: apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid state").On("State")}
	c := newAdminEnv(t, f)
	_, err := c.ListCases(t.Context(), connect.NewRequest(&adminpb.ListCasesRequest{State: adminpb.CaseState(99)}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("err = %v", err)
	}
	if f.gotFilter.State != "99" {
		t.Fatalf("不認得的列舉值要原樣（十進位字串）交給模組回報：%q", f.gotFilter.State)
	}
}

func TestGetCaseReturnsTheCaseWithItsReports(t *testing.T) {
	caseID, reportID := ids.New[ids.CaseID](uuid.New), ids.New[ids.ReportID](uuid.New)
	at := time.Date(2026, 11, 1, 3, 0, 0, 0, time.UTC)
	f := &fakeCases{detail: moderation.CaseDetail{
		Case: moderation.Case{ID: caseID, Target: moderation.Target{Kind: moderation.TargetPost, ContentID: uuid.New()}, Version: 4, OpenedAt: at, ReportCount: 1, SubjectBuyerID: idfixture.Buyer(12)},
	}, kinds: []moderation.MeasureKind{moderation.MeasureWarning}, reports: moderation.CaseReportPage{
		Items: []moderation.Report{{
			ID: reportID, CaseID: caseID, ReporterBuyerID: idfixture.Buyer(11), CreatedAt: at, Outcome: moderation.OutcomeNone,
			Submissions: []moderation.Submission{{Category: moderationCategory(), Description: "廣告", CreatedAt: at}},
		}},
		Next: &moderation.ReportCursor{CreatedAt: at, ID: reportID},
	}}
	c := newAdminEnv(t, f)
	res, err := c.GetCase(t.Context(), connect.NewRequest(&adminpb.GetCaseRequest{Id: caseID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Msg.GetCanCreateMeasure() || len(res.Msg.GetCreatableMeasureKinds()) != 1 {
		t.Fatalf("可建立的措施種類：%+v", res.Msg)
	}
	listed, err := c.ListCaseReports(t.Context(), connect.NewRequest(&adminpb.ListCaseReportsRequest{CaseId: caseID.String(), PageSize: 1}))
	if err != nil {
		t.Fatal(err)
	}
	r := listed.Msg.GetReports()
	if f.reportsIn[0].CaseID != caseID || f.reportsIn[0].PageSize != 1 || f.reportsIn[0].After != nil || listed.Msg.GetNextPageToken() == "" {
		t.Fatalf("分頁參數：%+v token=%q", f.reportsIn[0], listed.Msg.GetNextPageToken())
	}
	if _, err := c.ListCaseReports(t.Context(), connect.NewRequest(&adminpb.ListCaseReportsRequest{CaseId: caseID.String(), PageToken: listed.Msg.GetNextPageToken()})); err != nil || f.reportsIn[1].After == nil || f.reportsIn[1].After.ID != reportID {
		t.Fatalf("游標：%v %+v", err, f.reportsIn)
	}
	_, err = c.ListCaseReports(t.Context(), connect.NewRequest(&adminpb.ListCaseReportsRequest{CaseId: uuid.New().String(), PageToken: listed.Msg.GetNextPageToken()}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("換案件沿用 token：%v", err)
	}
	if f.gotID != caseID || res.Msg.GetCase().GetId() != caseID.String() || len(r) != 1 || r[0].GetReporterBuyerId() != idfixture.Buyer(11).String() || r[0].GetSubmissions()[0].GetDescription() != "廣告" ||
		r[0].Outcome != nil || r[0].GetId() != reportID.String() ||
		res.Msg.GetCase().GetReportCount() != 1 || res.Msg.GetCase().GetStoreId() != "" || res.Msg.GetCase().GetBuyerId() != idfixture.Buyer(12).String() {
		t.Fatalf("response = %+v", res.Msg)
	}
	_, err = c.GetCase(t.Context(), connect.NewRequest(&adminpb.GetCaseRequest{Id: "not-a-uuid"}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("壞的 ID：%v", err)
	}
}

func TestGetCaseNotFoundIsNotFound(t *testing.T) {
	c := newAdminEnv(t, &fakeCases{err: apperr.DeveloperOnly(apperr.KindNotFound, "case not found")})
	_, err := c.GetCase(t.Context(), connect.NewRequest(&adminpb.GetCaseRequest{Id: uuid.New().String()}))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("err = %v", err)
	}
}

func TestDecideCaseSendsTheAdminProcedureAndTheFieldsToTheModule(t *testing.T) {
	caseID := ids.New[ids.CaseID](uuid.New)
	ends := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	base := moderation.DecideInput{
		CaseID: caseID, Version: 4, Actor: adminaudit.Actor{AdminID: idfixture.Admin(42), Action: moderationv1connect.ModerationAdminServiceDecideCaseProcedure},
		Decision: moderation.DecisionViolation, Note: "說明",
	}
	spam, high := commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, pb.ViolationSeverity_VIOLATION_SEVERITY_HIGH
	buyerAction := func(spec *adminpb.BuyerMeasureSpec) *adminpb.CaseMeasureAction {
		spec.Category, spec.Severity = spam, high
		return &adminpb.CaseMeasureAction{Reason: "廣告", Target: &adminpb.CaseMeasureAction_Buyer{Buyer: spec}}
	}
	for name, c := range map[string]struct {
		build func(*adminpb.DecideCaseRequest)
		want  func(*moderation.DecideInput)
	}{
		"沒有處置": {func(*adminpb.DecideCaseRequest) {}, func(*moderation.DecideInput) {}},
		"警告": {func(r *adminpb.DecideCaseRequest) {
			r.Measure = buyerAction(&adminpb.BuyerMeasureSpec{Kind: &adminpb.BuyerMeasureSpec_Warning{Warning: &adminpb.BuyerWarningSpec{}}})
		}, func(in *moderation.DecideInput) { in.Action = moderation.ActionWarn }},
		"限制到指定日": {func(r *adminpb.DecideCaseRequest) {
			r.Measure = buyerAction(&adminpb.BuyerMeasureSpec{Kind: &adminpb.BuyerMeasureSpec_Restriction{Restriction: &adminpb.BuyerPeriod{Period: &adminpb.BuyerPeriod_EndTime{EndTime: timestamppb.New(ends)}}}})
		}, func(in *moderation.DecideInput) { in.Action, in.EndsAt = moderation.ActionRestrict, &ends }},
		"停權直到解除": {func(r *adminpb.DecideCaseRequest) {
			r.Measure = buyerAction(&adminpb.BuyerMeasureSpec{Kind: &adminpb.BuyerMeasureSpec_Suspension{Suspension: &adminpb.BuyerPeriod{Period: &adminpb.BuyerPeriod_UntilLifted{UntilLifted: true}}}})
		}, func(in *moderation.DecideInput) { in.Action, in.UntilLifted = moderation.ActionBan, true }},
		"下架": {func(r *adminpb.DecideCaseRequest) {
			r.Measure = &adminpb.CaseMeasureAction{Reason: "廣告", Target: &adminpb.CaseMeasureAction_ContentTakedown{
				ContentTakedown: &adminpb.CaseTakedownSpec{Category: spam, Severity: high},
			}}
		}, func(in *moderation.DecideInput) { in.Action = moderation.ActionTakedown }},
		"下架買家內容": {func(r *adminpb.DecideCaseRequest) {
			r.Measure = &adminpb.CaseMeasureAction{Reason: "廣告", Target: &adminpb.CaseMeasureAction_BuyerContentTakedown{
				BuyerContentTakedown: &adminpb.CaseBuyerTakedownSpec{Category: spam, Severity: high},
			}}
		}, func(in *moderation.DecideInput) { in.Action = moderation.ActionBuyerTakedown }},
	} {
		f := &fakeCases{detail: moderation.CaseDetail{Case: moderation.Case{ID: caseID, Version: 5, OpenedAt: time.Now()}}}
		req := &adminpb.DecideCaseRequest{Id: caseID.String(), Etag: "4", Decision: adminpb.CaseDecision_CASE_DECISION_VIOLATION, Note: "說明"}
		c.build(req)
		if _, err := newAdminEnv(t, f).DecideCase(t.Context(), connect.NewRequest(req)); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		want := base
		if req.Measure != nil {
			want.Category, want.Severity, want.Text = moderationCategory(), "HIGH", "廣告"
		}
		c.want(&want)
		if len(f.decided) != 1 {
			t.Fatalf("%s：decided = %+v", name, f.decided)
		}
		got := f.decided[0]
		sameEnd := (got.EndsAt == nil) == (want.EndsAt == nil) && (got.EndsAt == nil || got.EndsAt.Equal(*want.EndsAt))
		got.EndsAt, want.EndsAt = nil, nil
		if got != want || !sameEnd {
			t.Errorf("%s：decided = %+v\nwant %+v", name, got, want)
		}
	}
}

func TestDecideCaseFieldPathsExistInTheRequest(t *testing.T) {
	for name, paths := range map[string]rpc.FieldPaths{
		"decide": decidePaths, "warning": decideWarningPaths, "restriction": decideRestrictionPaths,
		"suspension": decideSuspensionPaths, "takedown": decideTakedownPaths,
	} {
		if missing := rpc.CheckFieldPaths((&adminpb.DecideCaseRequest{}).ProtoReflect().Descriptor(), paths); len(missing) > 0 {
			t.Errorf("%s：不存在的路徑 %v", name, missing)
		}
	}
}

func TestGetCaseMapsTheFindingsAndMeasures(t *testing.T) {
	caseID, findingID, measureID := ids.New[ids.CaseID](uuid.NewV7), uuid.NewV7(), ids.New[ids.MeasureID](uuid.NewV7)
	at := time.Date(2026, 11, 21, 1, 2, 3, 0, time.UTC)
	f := &fakeCases{detail: moderation.CaseDetail{
		Case:     moderation.Case{ID: caseID, Target: moderation.Target{Kind: moderation.TargetBuyer, BuyerID: idfixture.Buyer(5)}, Version: 1, OpenedAt: at},
		Findings: []moderation.CaseFinding{{ID: findingID, Category: moderationCategory(), Severity: "HIGH", Enforced: true, CreatedAt: at}},
		Measures: []moderation.CaseMeasure{{MeasureID: measureID, Relation: moderation.RelationLinked, Kind: "WARNING", State: "ISSUED", BuyerID: idfixture.Buyer(5)}},
	}}
	res, err := newAdminEnv(t, f).GetCase(t.Context(), connect.NewRequest(&adminpb.GetCaseRequest{Id: caseID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	findings, measures := res.Msg.GetFindings(), res.Msg.GetMeasures()
	if len(findings) != 1 || findings[0].GetId() != findingID.String() || findings[0].GetStatus() != adminpb.ViolationStatus_VIOLATION_STATUS_ENFORCED || findings[0].MeasureId != nil {
		t.Errorf("findings = %+v", findings)
	}
	if len(measures) != 1 || measures[0].GetRelation() != adminpb.CaseMeasureRelation_CASE_MEASURE_RELATION_LINKED ||
		measures[0].GetKind() != adminpb.MeasureKind_MEASURE_KIND_WARNING || measures[0].GetState() != pb.MeasureState_MEASURE_STATE_ISSUED ||
		measures[0].GetBuyerId() != idfixture.Buyer(5).String() {
		t.Errorf("measures = %+v", measures)
	}
}

func TestDecideCaseRequiresTheEtagAndAValidID(t *testing.T) {
	f := &fakeCases{}
	c := newAdminEnv(t, f)
	for name, req := range map[string]*adminpb.DecideCaseRequest{
		"沒有 etag": {Id: uuid.New().String(), Decision: adminpb.CaseDecision_CASE_DECISION_NO_VIOLATION},
		"壞的 ID":   {Id: "x", Etag: "1", Decision: adminpb.CaseDecision_CASE_DECISION_NO_VIOLATION},
	} {
		_, err := c.DecideCase(t.Context(), connect.NewRequest(req))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：err = %v", name, err)
		}
	}
	if len(f.decided) != 0 {
		t.Fatalf("格式錯誤不該到模組：%+v", f.decided)
	}
}

func TestDecideCaseVersionConflictIsAborted(t *testing.T) {
	c := newAdminEnv(t, &fakeCases{err: apperr.DeveloperOnly(apperr.KindVersionConflict, "the case was closed")})
	_, err := c.DecideCase(t.Context(), connect.NewRequest(&adminpb.DecideCaseRequest{
		Id: uuid.New().String(), Etag: "1", Decision: adminpb.CaseDecision_CASE_DECISION_NO_VIOLATION,
	}))
	if connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("err = %v", err)
	}
}

func TestDecideCaseModuleFieldErrorsPointAtTheRequestFields(t *testing.T) {
	c := newAdminEnv(t, &fakeCases{err: apperr.DeveloperOnly(apperr.KindInvalidInput, "reason is required").On("Text")})
	_, err := c.DecideCase(t.Context(), connect.NewRequest(&adminpb.DecideCaseRequest{
		Id: uuid.New().String(), Etag: "1", Decision: adminpb.CaseDecision_CASE_DECISION_VIOLATION,
	}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("err = %v", err)
	}
}

func TestAdminHandlerWithoutAnAdminPrincipalDoesNotReachTheModule(t *testing.T) {
	f := &fakeCases{}
	h := &Admin{cases: f}
	_, err := h.DecideCase(t.Context(), connect.NewRequest(&adminpb.DecideCaseRequest{Id: uuid.New().String(), Etag: "1"}))
	if err == nil || len(f.decided) != 0 {
		t.Fatalf("沒有管理員要失敗且不到模組：err=%v decided=%d", err, len(f.decided))
	}
}

func moderationCategory() policy.Category { return policy.Spam }

func newGuardedEnv(t *testing.T, f *fakeCases) moderationv1connect.ModerationAdminServiceClient {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	path, handler := moderationv1connect.NewModerationAdminServiceHandler(&Admin{cases: f}, connect.WithInterceptors(rpc.NewInterceptor(log), adminauth.NewInterceptor(log)))
	mux := http.NewServeMux()
	mux.Handle(path, http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		p := identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(42)}
		if req.Header.Get("X-Test-Role") != "" {
			p.AdminRoles = []adminperm.Role{adminperm.Role(req.Header.Get("X-Test-Role"))}
		}
		handler.ServeHTTP(rw, req.WithContext(rpc.WithPrincipal(req.Context(), p)))
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return moderationv1connect.NewModerationAdminServiceClient(srv.Client(), srv.URL)
}

func TestEveryMethodRequiresItsPermission(t *testing.T) {
	f := &fakeCases{}
	c := newGuardedEnv(t, f)
	id := uuid.New().String()
	calls := map[string]func(role string) error{
		"ListCases": func(role string) error {
			_, err := c.ListCases(t.Context(), withRole(&adminpb.ListCasesRequest{}, role))
			return err
		},
		"GetCase": func(role string) error {
			_, err := c.GetCase(t.Context(), withRole(&adminpb.GetCaseRequest{Id: id}, role))
			return err
		},
		"ListCaseReports": func(role string) error {
			_, err := c.ListCaseReports(t.Context(), withRole(&adminpb.ListCaseReportsRequest{CaseId: id}, role))
			return err
		},
		"DecideCase": func(role string) error {
			_, err := c.DecideCase(t.Context(), withRole(&adminpb.DecideCaseRequest{Id: id, Etag: "1", Decision: adminpb.CaseDecision_CASE_DECISION_NO_VIOLATION}, role))
			return err
		},
	}
	methods := adminpb.File_hawkr_admin_moderation_v1_moderation_proto.Services().ByName("ModerationAdminService").Methods()
	denied := maps.Clone(calls)
	for i := range methods.Len() {
		name := string(methods.Get(i).Name())
		if _, ok := denied[name]; !ok {
			denied[name] = func(role string) error { return callWithEmptyRequest(t.Context(), c, name, role) }
		}
	}
	if len(calls) != 4 || len(denied) != 41 || methods.Len() != len(denied) {
		t.Fatalf("ModerationAdminService 有 %d 支方法，案件 %d 支、合計涵蓋 %d 支", methods.Len(), len(calls), len(denied))
	}
	for name, call := range denied {
		if err := call(""); connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s 沒有角色：err = %v，預期 PERMISSION_DENIED", name, err)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("被拒絕的請求不該到模組（每個方法 0 次呼叫）：%v", f.calls)
	}
	for name, call := range calls {
		if err := call(string(adminperm.RoleOwner)); err != nil {
			t.Errorf("%s OWNER：err = %v", name, err)
		}
	}
	if f.calls["Cases"] != 1 || f.calls["Case"] != 1 || f.calls["DecideCase"] != 1 {
		t.Fatalf("OWNER 通過後每個方法恰好到模組一次：%v", f.calls)
	}
}

func callWithEmptyRequest(ctx context.Context, c moderationv1connect.ModerationAdminServiceClient, method, role string) error {
	m := reflect.ValueOf(c).MethodByName(method)
	req := reflect.New(m.Type().In(1).Elem())
	msg := req.Elem().FieldByName("Msg")
	msg.Set(reflect.New(msg.Type().Elem()))
	req.MethodByName("Header").Call(nil)[0].Interface().(http.Header).Set("X-Test-Role", role)
	err, _ := m.Call([]reflect.Value{reflect.ValueOf(ctx), req})[1].Interface().(error)
	return err
}

func withRole[T any](msg *T, role string) *connect.Request[T] {
	req := connect.NewRequest(msg)
	req.Header().Set("X-Test-Role", role)
	return req
}

type socialEvidenceFake map[uuid.UUID]social.EvidenceSnapshot

func (f socialEvidenceFake) EvidenceSnapshotsByIDs(_ context.Context, ids []uuid.UUID) ([]social.EvidenceSnapshot, error) {
	if row, ok := f[ids[0]]; ok {
		return []social.EvidenceSnapshot{row}, nil
	}
	return nil, nil
}

type buyerEvidenceFake map[uuid.UUID]buyer.EvidenceSnapshot

func (f buyerEvidenceFake) EvidenceSnapshotsByIDs(_ context.Context, ids []uuid.UUID) ([]buyer.EvidenceSnapshot, error) {
	if row, ok := f[ids[0]]; ok {
		return []buyer.EvidenceSnapshot{row}, nil
	}
	return nil, nil
}

type reviewEvidenceFake map[uuid.UUID]review.EvidenceSnapshot

func (f reviewEvidenceFake) EvidenceSnapshotsByIDs(_ context.Context, ids []uuid.UUID) ([]review.EvidenceSnapshot, error) {
	if row, ok := f[ids[0]]; ok {
		return []review.EvidenceSnapshot{row}, nil
	}
	return nil, nil
}

type imEvidenceFake map[uuid.UUID]im.EvidenceSnapshot

func (f imEvidenceFake) EvidenceSnapshotsByIDs(_ context.Context, ids []uuid.UUID) ([]im.EvidenceSnapshot, error) {
	if row, ok := f[ids[0]]; ok {
		return []im.EvidenceSnapshot{row}, nil
	}
	return nil, nil
}

type countedSocialEvidence struct {
	row   social.EvidenceSnapshot
	calls int
	ids   [][]uuid.UUID
}

func (f *countedSocialEvidence) EvidenceSnapshotsByIDs(_ context.Context, ids []uuid.UUID) ([]social.EvidenceSnapshot, error) {
	f.calls++
	f.ids = append(f.ids, append([]uuid.UUID(nil), ids...))
	if slices.Contains(ids, f.row.ID) {
		return []social.EvidenceSnapshot{f.row}, nil
	}
	return nil, nil
}

func TestGetCaseReadsTheReferencedOwnerSnapshot(t *testing.T) {
	at := time.Date(2026, 11, 21, 1, 2, 3, 0, time.UTC)
	id := uuid.NewV7()
	for name, tc := range map[string]struct {
		owner   moderation.CaseSnapshot
		readers EvidenceOwners
		check   func(*adminpb.ReportedContentSnapshot) bool
	}{
		"社群": {
			owner:   moderation.CaseSnapshot{OwnerKind: "SOCIAL", SnapshotID: id},
			readers: EvidenceOwners{Social: socialEvidenceFake{id: {ID: id, Kind: "COMMENT", AuthorKind: "STORE", AuthorID: idfixture.Store(7).UUID(), StoreID: idfixture.Store(7), Content: social.EvidenceContent{Body: "本文", AuthoredAt: at, Images: []social.EvidenceImage{{SecureAssetID: ids.New[ids.AssetID](uuid.NewV7)}}}}}},
			check: func(s *adminpb.ReportedContentSnapshot) bool {
				return s.GetSocial().GetAuthorId() == idfixture.Store(7).String() && s.GetSocial().GetBody() == "本文" && len(s.GetSocial().GetImages()) == 1
			},
		},
		"買家": {
			owner:   moderation.CaseSnapshot{OwnerKind: "BUYER", SnapshotID: id},
			readers: EvidenceOwners{Buyer: buyerEvidenceFake{id: {ID: id, Content: buyer.EvidenceContent{DisplayName: "小明", Avatar: &buyer.EvidenceAvatar{SecureAssetID: ids.New[ids.AssetID](uuid.NewV7)}}}}},
			check: func(s *adminpb.ReportedContentSnapshot) bool {
				return s.GetBuyer().GetDisplayName() == "小明" && s.GetBuyer().GetAvatar().GetViewUri() != ""
			},
		},
		"評價": {
			owner:   moderation.CaseSnapshot{OwnerKind: "REVIEW", SnapshotID: id},
			readers: EvidenceOwners{Review: reviewEvidenceFake{id: {ID: id, Kind: "REVIEW", AuthorID: idfixture.Buyer(9).UUID(), StoreID: idfixture.Store(4), Content: review.EvidenceContent{Rating: 2, Body: "差", ReplyBody: "抱歉", AuthoredAt: at}}}},
			check: func(s *adminpb.ReportedContentSnapshot) bool {
				return s.GetReview().GetAuthorId() == idfixture.Buyer(9).String() && s.GetReview().GetStoreId() == idfixture.Store(4).String() && s.GetReview().GetRating() == 2 && s.GetReview().GetReplyBody() == "抱歉"
			},
		},
		"評價回覆": {
			owner:   moderation.CaseSnapshot{OwnerKind: "REVIEW", SnapshotID: id},
			readers: EvidenceOwners{Review: reviewEvidenceFake{id: {ID: id, Kind: "REVIEW_REPLY", ContentID: uuid.NewV7(), StoreID: idfixture.Store(4), Content: review.EvidenceContent{Body: "回覆", AuthoredAt: at}}}},
			check: func(s *adminpb.ReportedContentSnapshot) bool {
				return s.GetReviewReply().GetStoreId() == idfixture.Store(4).String() && s.GetReviewReply().GetBody() == "回覆"
			},
		},
		"聊天": {
			owner:   moderation.CaseSnapshot{OwnerKind: "IM", SnapshotID: id},
			readers: EvidenceOwners{IM: imEvidenceFake{id: {ID: id, StoreID: idfixture.Store(4), AuthorKind: "STORE", AuthorID: idfixture.Store(4).UUID(), Content: im.EvidenceContent{Body: "訊息", ConversationID: uuid.NewV7(), Seq: 6, Context: []im.EvidenceContext{{Seq: 5, SenderKind: "BUYER", SenderID: idfixture.Buyer(9).UUID(), Type: "TEXT", Hidden: true, SentAt: at}}}}}},
			check: func(s *adminpb.ReportedContentSnapshot) bool {
				x := s.GetChat()
				return x.GetSeq() == 6 && len(x.GetContext()) == 1 && x.GetContext()[0].GetHidden() && x.GetContext()[0].GetSenderId() == idfixture.Buyer(9).String()
			},
		},
	} {
		f := &fakeCases{detail: moderation.CaseDetail{Case: moderation.Case{ID: ids.New[ids.CaseID](uuid.NewV7), Version: 1, OpenedAt: at}, Snapshots: []moderation.CaseSnapshot{tc.owner}}}
		c := newAdminEnv(t, f, tc.readers)
		resp, err := c.GetCase(t.Context(), connect.NewRequest(&adminpb.GetCaseRequest{Id: uuid.NewV7().String()}))
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if len(resp.Msg.GetSnapshots()) != 1 || resp.Msg.GetSnapshots()[0].GetId() != id.String() || !tc.check(resp.Msg.GetSnapshots()[0]) {
			t.Errorf("%s：%+v", name, resp.Msg.GetSnapshots())
		}
	}
	f := &fakeCases{detail: moderation.CaseDetail{Case: moderation.Case{ID: ids.New[ids.CaseID](uuid.NewV7), Version: 1, OpenedAt: at}}}
	resp, err := newAdminEnv(t, f).GetCase(t.Context(), connect.NewRequest(&adminpb.GetCaseRequest{Id: uuid.NewV7().String()}))
	if err != nil || len(resp.Msg.GetSnapshots()) != 0 {
		t.Fatalf("沒有報告參照不設內容：%v %+v", err, resp.Msg.GetSnapshots())
	}
}

func TestGetCaseReadsEachOwnerOnceForItsSnapshots(t *testing.T) {
	id, other, caseID := uuid.NewV7(), uuid.NewV7(), ids.New[ids.CaseID](uuid.NewV7)
	reader := &countedSocialEvidence{row: social.EvidenceSnapshot{ID: id, Kind: "COMMENT", AuthorKind: "BUYER", AuthorID: idfixture.Buyer(8).UUID()}}
	f := &fakeCases{detail: moderation.CaseDetail{
		Case:      moderation.Case{ID: caseID, Version: 1, OpenedAt: time.Now()},
		Snapshots: []moderation.CaseSnapshot{{OwnerKind: "SOCIAL", SnapshotID: id, ReporterStoreID: idfixture.Store(7), Seq: 1}, {OwnerKind: "SOCIAL", SnapshotID: other, ReporterBuyerID: idfixture.Buyer(5)}},
	}}
	resp, err := newAdminEnv(t, f, EvidenceOwners{Social: reader}).GetCase(t.Context(), connect.NewRequest(&adminpb.GetCaseRequest{Id: caseID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	if reader.calls != 1 || len(reader.ids) != 1 || !slices.Equal(reader.ids[0], []uuid.UUID{id, other}) {
		t.Fatalf("GetCase must query each owner once: calls=%d ids=%v", reader.calls, reader.ids)
	}
	if len(resp.Msg.GetSnapshots()) != 1 || resp.Msg.GetSnapshots()[0].GetSocial().GetAuthorId() != idfixture.Buyer(8).String() ||
		resp.Msg.GetSnapshots()[0].GetLatestSubmission().GetReporterStoreId() != idfixture.Store(7).String() || resp.Msg.GetSnapshots()[0].GetLatestSubmission().GetRef().GetSeq() != 1 {
		t.Fatalf("GetCase must still return the requested snapshot: %+v", resp.Msg.GetSnapshots())
	}
}

func TestGetCaseOmitsMismatchedOwnerSnapshot(t *testing.T) {
	expectedID, returnedID := uuid.NewV7(), uuid.NewV7()
	f := &fakeCases{detail: moderation.CaseDetail{
		Case:      moderation.Case{ID: ids.New[ids.CaseID](uuid.NewV7), Version: 1, OpenedAt: time.Now()},
		Snapshots: []moderation.CaseSnapshot{{OwnerKind: "SOCIAL", SnapshotID: expectedID}},
	}}
	owners := EvidenceOwners{Social: socialEvidenceFake{expectedID: {ID: returnedID, Kind: "COMMENT", AuthorKind: "STORE", AuthorID: idfixture.Store(8).UUID(), StoreID: idfixture.Store(8)}}}
	resp, err := newAdminEnv(t, f, owners).GetCase(t.Context(), connect.NewRequest(&adminpb.GetCaseRequest{Id: f.detail.Case.ID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Msg.GetSnapshots()) != 0 {
		t.Fatalf("mismatched or missing owner snapshot must not produce partial content: %+v", resp.Msg)
	}
}

func TestReportsPBCarriesTheReporterKind(t *testing.T) {
	got := reportsPB(moderation.Case{}, []moderation.Report{
		{ID: ids.New[ids.ReportID](uuid.NewV7), ReporterBuyerID: idfixture.Buyer(5)},
		{ID: ids.New[ids.ReportID](uuid.NewV7), ReporterStoreID: idfixture.Store(7)},
	})
	if got[0].GetReporterBuyerId() != idfixture.Buyer(5).String() || got[0].GetReporterStoreId() != "" {
		t.Errorf("買家檢舉人：%+v", got[0])
	}
	if got[1].GetReporterStoreId() != idfixture.Store(7).String() || got[1].GetReporterBuyerId() != "" {
		t.Errorf("店家檢舉人：%+v", got[1])
	}
}

func TestEveryCaseReturningRPCCarriesTheCaseSubject(t *testing.T) {
	caseID := ids.New[ids.CaseID](uuid.NewV7)
	value := moderation.Case{ID: caseID, Version: 1, OpenedAt: time.Now(), SubjectStoreID: idfixture.Store(7)}
	c := newAdminEnv(t, &fakeCases{detail: moderation.CaseDetail{Case: value}, page: moderation.CasePage{Cases: []moderation.Case{value}}})
	get, err := c.GetCase(t.Context(), connect.NewRequest(&adminpb.GetCaseRequest{Id: caseID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	list, err := c.ListCases(t.Context(), connect.NewRequest(&adminpb.ListCasesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	decided, err := c.DecideCase(t.Context(), connect.NewRequest(&adminpb.DecideCaseRequest{Id: caseID.String(), Etag: "1", Decision: adminpb.CaseDecision_CASE_DECISION_NO_VIOLATION}))
	if err != nil {
		t.Fatal(err)
	}
	for method, got := range map[string]*adminpb.Case{"GetCase": get.Msg.GetCase(), "ListCases": list.Msg.GetCases()[0], "DecideCase": decided.Msg.GetCase()} {
		if got.GetStoreId() != idfixture.Store(7).String() || got.BuyerId != nil {
			t.Errorf("%s：%+v", method, got)
		}
	}
}

func TestReportsPBCarriesEverySubmissionWithItsAttachments(t *testing.T) {
	at := time.Date(2026, 11, 1, 3, 0, 0, 0, time.UTC)
	reportID := ids.New[ids.ReportID](uuid.NewV7)
	closed := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	got := reportsPB(moderation.Case{ClosedAt: &closed}, []moderation.Report{{ID: reportID, ReporterBuyerID: idfixture.Buyer(5), Mark: moderation.MarkDuplicate, MarkedAt: &at, MarkedByAdmin: idfixture.Admin(3), Submissions: []moderation.Submission{
		{Seq: 0, Category: policy.Spam, Description: "第一次", CreatedAt: at},
		{Seq: 1, Category: policy.Harassment, Description: "後來補的", CreatedAt: at.Add(time.Hour), Files: []moderation.SubmissionFile{{Position: 0, Cleared: true}, {Position: 1}}},
	}}})
	r := got[0]
	s := r.GetSubmissions()
	if len(s) != 2 || s[1].GetDescription() != "後來補的" || s[1].GetCategory() != commonpb.PolicyCategory_POLICY_CATEGORY_HARASSMENT || !s[1].GetCreateTime().AsTime().Equal(at.Add(time.Hour)) {
		t.Fatalf("submissions = %+v", s)
	}
	want := "/api/files/admin/moderation/reports/" + reportID.String() + "/submissions/1/evidence/1"
	if s[1].GetClearedEvidenceCount() != 1 || len(s[1].GetEvidence()) != 1 || s[1].GetEvidence()[0].GetViewUri() != want {
		t.Fatalf("附件：%+v", s[1])
	}
	if r.GetMark() != adminpb.ReportMark_REPORT_MARK_DUPLICATE || r.GetMarkedByAdminId() != idfixture.Admin(3).String() || !r.GetMarkTime().AsTime().Equal(at) || r.GetCanMark() {
		t.Fatalf("標記：%+v", r)
	}
}
