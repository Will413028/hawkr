package moderation

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/reflect/protoreflect"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1/moderationv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	sellermod "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeReports struct {
	in       []moderation.SubmitInput
	result   moderation.SubmitResult
	page     moderation.ReportPage
	err      error
	gotBuyer ids.BuyerID
	gotSize  int32
	gotAfter *moderation.ReportCursor
	gotStore ids.StoreID
	open     bool
	mine     moderation.MyReport
	mineErr  error
}

type fakeStores struct{ current *sellermod.Store }

func (f *fakeStores) CurrentStore(context.Context, ids.AccountID) (sellermod.Store, error) {
	if f.current == nil {
		return sellermod.Store{}, apperr.DeveloperOnly(apperr.KindNotFound, "no store")
	}
	return *f.current, nil
}

func (*fakeStores) ActingStore(context.Context, ids.AccountID, sellermod.Capability) (sellermod.Store, error) {
	return sellermod.Store{}, errors.New("this package resolves the current store, not an acting one")
}

func (f *fakeReports) MyReport(_ context.Context, b ids.BuyerID, _ ids.ReportID) (moderation.MyReport, error) {
	f.gotBuyer = b
	return f.mine, f.mineErr
}

type fakeLimiter struct {
	got  []rpc.Limit
	deny bool
}

func (f *fakeLimiter) Allow(limits ...rpc.Limit) (bool, time.Duration) {
	f.got = append(f.got, limits...)
	return !f.deny, time.Minute
}

func (f *fakeReports) MyStoreReports(_ context.Context, storeID ids.StoreID, after *moderation.ReportCursor, size int32) (moderation.ReportPage, error) {
	f.gotStore, f.gotSize, f.gotAfter = storeID, size, after
	return f.page, f.err
}

func (f *fakeReports) CountsTowardReportLimit(context.Context, moderation.SubmitInput) (bool, error) {
	return f.open, f.err
}

func (f *fakeReports) SubmitReport(_ context.Context, in moderation.SubmitInput) (moderation.SubmitResult, error) {
	f.in = append(f.in, in)
	return f.result, f.err
}

func (f *fakeReports) MyReports(_ context.Context, b ids.BuyerID, after *moderation.ReportCursor, size int32) (moderation.ReportPage, error) {
	f.gotBuyer, f.gotSize, f.gotAfter = b, size, after
	return f.page, f.err
}

type fakeBuyers struct{ missing bool }

func (f fakeBuyers) CurrentBuyerID(context.Context, ids.AccountID) (ids.BuyerID, error) {
	if f.missing {
		return ids.BuyerID{}, apperr.DeveloperOnly(apperr.KindNotFound, "no buyer identity")
	}
	return idfixture.Buyer(7), nil
}

type fakeMessages struct {
	parties map[uuid.UUID]im.ConversationParties
	err     error
}

func (f fakeMessages) MessageParties(_ context.Context, id uuid.UUID) (im.ConversationParties, error) {
	if f.err != nil {
		return im.ConversationParties{}, f.err
	}
	p, ok := f.parties[id]
	if !ok {
		return im.ConversationParties{}, apperr.DeveloperOnly(apperr.KindNotFound, "message not found")
	}
	return p, nil
}

type env struct {
	r       *fakeReports
	client  moderationv1connect.ModerationAppServiceClient
	url     string
	logs    *bytes.Buffer
	limiter *fakeLimiter
}

func newEnv(t *testing.T, r *fakeReports) *env {
	t.Helper()
	return newEnvWith(t, r, &fakeStores{})
}

type identities struct {
	buyers       fakeBuyers
	messages     fakeMessages
	enforcements Enforcements
	hidden       HiddenOwners
}

func newEnvWith(t *testing.T, reports Reports, stores rpc.CallerStores) *env {
	t.Helper()
	return newEnvIdentities(t, reports, stores, identities{})
}

func newEnvIdentities(t *testing.T, reports Reports, stores rpc.CallerStores, ids identities) *env {
	t.Helper()
	r, _ := reports.(*fakeReports)
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	limiter := &fakeLimiter{}
	app, err := NewApp(reports, rpc.NewCaller(ids.buyers, stores), ids.messages, ids.enforcements, ids.hidden, limiter, log)
	if err != nil {
		t.Fatal(err)
	}
	path, handler := moderationv1connect.NewModerationAppServiceHandler(app, connect.WithInterceptors(rpc.NewAccessInterceptor(testAccess), rpc.NewInterceptor(log)))
	mux := http.NewServeMux()
	mux.Handle(path, http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		switch {
		case req.Header.Get("X-Test-Account") != "":
			req = req.WithContext(rpc.WithPrincipal(req.Context(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(7)}))
		case req.Header.Get("X-Test-Admin") != "":
			req = req.WithContext(rpc.WithPrincipal(req.Context(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(7)}))
		}
		handler.ServeHTTP(rw, req)
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &env{r: r, limiter: limiter, logs: logs, url: srv.URL, client: moderationv1connect.NewModerationAppServiceClient(srv.Client(), srv.URL)}
}

func signedIn[T any](msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	req.Header().Set("X-Test-Account", "1")
	return req
}

func TestModerationAppRequiresALogin(t *testing.T) {
	e := newEnv(t, &fakeReports{})
	methods := pb.File_hawkr_moderation_v1_moderation_proto.Services().ByName("ModerationAppService").Methods()
	if methods.Len() != 8 {
		t.Fatalf("ModerationAppService 有 %d 支方法，預期 8", methods.Len())
	}
	for i := range methods.Len() {
		name := string(methods.Get(i).Name())
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, e.url+"/hawkr.moderation.v1.ModerationAppService/"+name, strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s 未登入回 %d，預期 401", name, resp.StatusCode)
		}
	}
	if len(e.r.in) != 0 || !e.r.gotBuyer.IsZero() {
		t.Fatalf("未登入不該到模組：%v", e.r.in)
	}
}

func TestOnlyABuyerAccountCanCall(t *testing.T) {
	e := newEnv(t, &fakeReports{})
	req := connect.NewRequest(&pb.ListMyReportsRequest{})
	req.Header().Set("X-Test-Admin", "1")
	if _, err := e.client.ListMyReports(context.Background(), req); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("非買家身分：%v", err)
	}
}

func TestSubmitReportSendsTheCallersBuyerAndRequestIDAndReturnsNoCaseID(t *testing.T) {
	at := time.Date(2026, 11, 1, 3, 4, 5, 0, time.UTC)
	reportID, caseID := ids.New[ids.ReportID](uuid.New), ids.New[ids.CaseID](uuid.New)
	r := &fakeReports{result: moderation.SubmitResult{Report: moderation.Report{ID: reportID, CaseID: caseID, CreatedAt: at}, Case: moderation.Case{ID: caseID}, Created: true}}
	e := newEnv(t, r)
	commentID, rid := uuid.New(), uuid.New()
	resp, err := e.client.SubmitReport(context.Background(), signedIn(&pb.SubmitReportRequest{
		Target:      &pb.ReportTarget{Kind: commonpb.SubjectKind_SUBJECT_KIND_COMMENT, Id: commentID.String()},
		Category:    commonpb.PolicyCategory_POLICY_CATEGORY_SPAM,
		Description: "廣告",
		RequestId:   rid.String(),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.in) != 1 {
		t.Fatalf("模組呼叫 %d 次", len(r.in))
	}
	in := r.in[0]
	if in.ReporterBuyerID != idfixture.Buyer(7) || in.Target != (moderation.Target{Kind: moderation.TargetComment, ContentID: commentID}) || in.Category != policy.Spam || in.Description != "廣告" || in.RequestID == nil || *in.RequestID != rid {
		t.Fatalf("送給模組的輸入：%+v", in)
	}
	if resp.Msg.GetReportId() != reportID.String() || !resp.Msg.GetCreateTime().AsTime().Equal(at) {
		t.Fatalf("回應：%v", resp.Msg)
	}
	if strings.Contains(resp.Msg.String(), caseID.String()) {
		t.Fatalf("回應不能露案件 ID：%v", resp.Msg)
	}
	if n := pb.File_hawkr_moderation_v1_moderation_proto.Messages().ByName("SubmitReportResponse").Fields().Len(); n != 3 {
		t.Fatalf("SubmitReportResponse 有 %d 個欄位，預期只有 report_id、create_time 與 supplemented", n)
	}
}

func TestSubmitReportLimitsOnlyWhatTheModuleCounts(t *testing.T) {
	req := func() *connect.Request[pb.SubmitReportRequest] {
		return signedIn(&pb.SubmitReportRequest{
			Target:   &pb.ReportTarget{Kind: commonpb.SubjectKind_SUBJECT_KIND_COMMENT, Id: uuid.New().String()},
			Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, RequestId: uuid.New().String(),
		})
	}
	first := &fakeReports{}
	e := newEnv(t, first)
	if resp, err := e.client.SubmitReport(context.Background(), req()); err != nil || resp.Msg.GetSupplemented() || len(e.limiter.got) != 0 {
		t.Fatalf("模組說不計的送出不走短時限流：%v %v %d", err, resp, len(e.limiter.got))
	}

	again := &fakeReports{open: true, result: moderation.SubmitResult{Supplemented: true}}
	e = newEnv(t, again)
	if resp, err := e.client.SubmitReport(context.Background(), req()); err != nil || !resp.Msg.GetSupplemented() || len(e.limiter.got) != len(reportQuotas) {
		t.Fatalf("補充走短時限流：%v %v %d", err, resp, len(e.limiter.got))
	}
	e.limiter.deny = true
	if _, err := e.client.SubmitReport(context.Background(), req()); connect.CodeOf(err) != connect.CodeResourceExhausted || len(again.in) != 1 {
		t.Fatalf("超過短時限流不呼叫模組：%v %d", err, len(again.in))
	}
}

func TestSubmitReportBuyerTargetUsesTheIntegerID(t *testing.T) {
	r := &fakeReports{}
	e := newEnv(t, r)
	_, err := e.client.SubmitReport(context.Background(), signedIn(&pb.SubmitReportRequest{
		Target:   &pb.ReportTarget{Kind: commonpb.SubjectKind_SUBJECT_KIND_BUYER, Id: idfixture.Buyer(42).String()},
		Category: commonpb.PolicyCategory_POLICY_CATEGORY_HARASSMENT,
	}))
	if err != nil || len(r.in) != 1 || r.in[0].Target != (moderation.Target{Kind: moderation.TargetBuyer, BuyerID: idfixture.Buyer(42)}) || r.in[0].RequestID != nil {
		t.Fatalf("買家對象：%v %+v", err, r.in)
	}
}

func TestSubmitReportRejectsMalformedTargetsAndRequestIDsBeforeTheModule(t *testing.T) {
	r := &fakeReports{}
	e := newEnv(t, r)
	good := &pb.ReportTarget{Kind: commonpb.SubjectKind_SUBJECT_KIND_POST, Id: uuid.New().String()}
	for name, req := range map[string]*pb.SubmitReportRequest{
		"沒有種類":                 {Target: &pb.ReportTarget{Id: uuid.New().String()}, Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM},
		"內容 ID 不是 UUID":        {Target: &pb.ReportTarget{Kind: commonpb.SubjectKind_SUBJECT_KIND_POST, Id: "123"}, Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM},
		"買家 ID 不是整數":           {Target: &pb.ReportTarget{Kind: commonpb.SubjectKind_SUBJECT_KIND_BUYER, Id: "x"}, Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM},
		"request_id 不是 UUIDv4": {Target: good, Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, RequestId: "not-a-uuid"},
	} {
		if _, err := e.client.SubmitReport(context.Background(), signedIn(req)); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：%v", name, err)
		}
	}
	if len(r.in) != 0 {
		t.Fatalf("格式錯誤不該到模組：%v", r.in)
	}
}

func TestListMyReportsMapsItemsAndPages(t *testing.T) {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	closed := at.Add(time.Hour)
	id1, id2, target := ids.From[ids.ReportID](uuid.UUID{1}), ids.From[ids.ReportID](uuid.UUID{2}), uuid.UUID{3}
	r := &fakeReports{page: moderation.ReportPage{
		Items: []moderation.ReportItem{
			{Report: moderation.Report{ID: id1, Category: policy.Spam, Description: "廣告", CreatedAt: at, Outcome: moderation.OutcomeViolation}, Target: moderation.Target{Kind: moderation.TargetPost, ContentID: target}, ClosedAt: &closed},
			{Report: moderation.Report{ID: id2, Category: policy.Harassment, CreatedAt: at.Add(-time.Minute), Outcome: moderation.OutcomeNone}, Target: moderation.Target{Kind: moderation.TargetBuyer, BuyerID: idfixture.Buyer(9)}},
		},
		Next: &moderation.ReportCursor{CreatedAt: at.Add(-time.Minute), ID: id2},
	}}
	e := newEnv(t, r)
	resp, err := e.client.ListMyReports(context.Background(), signedIn(&pb.ListMyReportsRequest{PageSize: 5}))
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Msg.GetReports()
	if len(got) != 2 {
		t.Fatalf("回 %d 筆", len(got))
	}
	a, b := got[0], got[1]
	if a.GetId() != id1.String() || a.GetTarget().GetKind() != commonpb.SubjectKind_SUBJECT_KIND_POST || a.GetTarget().GetId() != target.String() ||
		a.GetCategory() != commonpb.PolicyCategory_POLICY_CATEGORY_SPAM || a.GetDescription() != "廣告" || a.GetOutcome() != pb.ReportOutcome_REPORT_OUTCOME_VIOLATION ||
		!a.GetCreateTime().AsTime().Equal(at) || !a.GetResolveTime().AsTime().Equal(closed) {
		t.Fatalf("第一筆：%v", a)
	}
	if b.GetTarget().GetKind() != commonpb.SubjectKind_SUBJECT_KIND_BUYER || b.GetTarget().GetId() != idfixture.Buyer(9).String() || b.Outcome != nil || b.ResolveTime != nil {
		t.Fatalf("第二筆：%v", b)
	}
	if r.gotBuyer != idfixture.Buyer(7) || r.gotSize != 5 || resp.Msg.GetNextPageToken() == "" {
		t.Fatalf("要以呼叫者的買家身分讀、帶頁大小與下一頁 token：%s %d %q", r.gotBuyer, r.gotSize, resp.Msg.GetNextPageToken())
	}
	if _, err := e.client.ListMyReports(context.Background(), signedIn(&pb.ListMyReportsRequest{PageToken: resp.Msg.GetNextPageToken()})); err != nil || r.gotAfter == nil || r.gotAfter.ID != id2 {
		t.Fatalf("游標：%v %+v", err, r.gotAfter)
	}
	if _, err := e.client.ListMyReports(context.Background(), signedIn(&pb.ListMyReportsRequest{PageToken: "garbage"})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("壞 token：%v", err)
	}
}

func TestListMyReportsPointsAtPageSizeWhenTheModuleRejectsIt(t *testing.T) {
	_, pageSizeErr := pagination.PageSize(-1, 20, 100)
	r := &fakeReports{err: pageSizeErr}
	e := newEnv(t, r)
	_, err := e.client.ListMyReports(context.Background(), signedIn(&pb.ListMyReportsRequest{PageSize: -1}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("code = %v，err = %v", connect.CodeOf(err), err)
	}
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatalf("不是 connect 錯誤：%v", err)
	}
	var fields []string
	for _, d := range ce.Details() {
		v, e := d.Value()
		if e != nil {
			t.Fatal(e)
		}
		if br, ok := v.(*errdetails.BadRequest); ok {
			for _, fv := range br.GetFieldViolations() {
				fields = append(fields, fv.GetField())
			}
		}
	}
	if len(fields) != 1 || fields[0] != "page_size" {
		t.Fatalf("BadRequest 的欄位 = %v，預期 [page_size]", fields)
	}
	if strings.Contains(e.logs.String(), "level=ERROR") {
		t.Fatalf("欄位已附給 client，不該有 ERROR log：%s", e.logs.String())
	}
}

func TestReviewAndChatMessageTargetsAreContentIDs(t *testing.T) {
	id := uuid.New()
	for kind, want := range map[commonpb.SubjectKind]moderation.TargetKind{
		commonpb.SubjectKind_SUBJECT_KIND_REVIEW:       moderation.TargetReview,
		commonpb.SubjectKind_SUBJECT_KIND_CHAT_MESSAGE: moderation.TargetChatMessage,
		commonpb.SubjectKind_SUBJECT_KIND_REVIEW_REPLY: moderation.TargetReviewReply,
	} {
		got, err := target(&pb.ReportTarget{Kind: kind, Id: id.String()})
		if err != nil || got.Kind != want || got.ContentID != id || !got.BuyerID.IsZero() {
			t.Errorf("%v：%+v %v", kind, got, err)
		}
		if back := targetPB(got); back.GetKind() != kind || back.GetId() != id.String() {
			t.Errorf("%v：轉回契約 %+v", kind, back)
		}
	}
}

func TestSubmitReportCountsTheAccountQuotasOfSubmitReport(t *testing.T) {
	r := &fakeReports{open: true}
	e := newEnv(t, r)
	_, err := e.client.SubmitReport(context.Background(), signedIn(&pb.SubmitReportRequest{
		Target:   &pb.ReportTarget{Kind: commonpb.SubjectKind_SUBJECT_KIND_STORE, Id: idfixture.Store(12).String()},
		Category: commonpb.PolicyCategory_POLICY_CATEGORY_FRAUD, Description: "x", OrderNo: "A1", EvidenceStagedTokens: []string{"t1"}, RequestId: uuid.New().String(),
	}))
	if err != nil {
		t.Fatal(err)
	}
	in := r.in[0]
	if in.Target != (moderation.Target{Kind: moderation.TargetStore, StoreID: idfixture.Store(12)}) || in.OrderNo != "A1" || !slices.Equal(in.EvidenceTokens, []string{"t1"}) || in.ReporterBuyerID != idfixture.Buyer(7) {
		t.Fatalf("送給模組的輸入：%+v", in)
	}
	want := []rpc.Limit{{Quota: 5, Window: 10 * time.Minute}, {Quota: 10, Window: time.Hour}}
	for i, l := range e.limiter.got {
		if l.Quota != want[i].Quota || l.Window != want[i].Window || !strings.HasSuffix(l.Key, "|"+idfixture.Account(7).String()) {
			t.Fatalf("第 %d 個額度：%+v", i, l)
		}
	}
	if len(e.limiter.got) != len(want) {
		t.Fatalf("額度個數 %d", len(e.limiter.got))
	}
}

func TestSubmitReportProductTargetStaysAProduct(t *testing.T) {
	r := &fakeReports{}
	e := newEnv(t, r)
	id := uuid.New()
	if _, err := e.client.SubmitReport(context.Background(), signedIn(&pb.SubmitReportRequest{
		Target:   &pb.ReportTarget{Kind: commonpb.SubjectKind_SUBJECT_KIND_PRODUCT, Id: id.String()},
		Category: commonpb.PolicyCategory_POLICY_CATEGORY_FRAUD, Description: "x", RequestId: uuid.New().String(),
	})); err != nil || r.in[0].Target != (moderation.Target{Kind: moderation.TargetProduct, ContentID: id}) {
		t.Fatalf("商品對象：%v %+v", err, r.in)
	}
}

func TestSubmitReportPointsAtTheRejectedEvidenceToken(t *testing.T) {
	r := &fakeReports{err: apperr.DeveloperOnly(apperr.KindInvalidInput, "image unusable").On("EvidenceTokens[1]")}
	e := newEnv(t, r)
	_, err := e.client.SubmitReport(context.Background(), signedIn(&pb.SubmitReportRequest{
		Target:   &pb.ReportTarget{Kind: commonpb.SubjectKind_SUBJECT_KIND_STORE, Id: idfixture.Store(12).String()},
		Category: commonpb.PolicyCategory_POLICY_CATEGORY_FRAUD, Description: "x", EvidenceStagedTokens: []string{"ok", "expired"}, RequestId: uuid.New().String(),
	}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("code = %v", connect.CodeOf(err))
	}
	if got := violatedFields(t, err); !slices.Equal(got, []string{"evidence_staged_tokens[1]"}) {
		t.Fatalf("fields = %v", got)
	}
}

func TestReportPathsExistInTheRequests(t *testing.T) {
	for name, req := range map[string]interface{ ProtoReflect() protoreflect.Message }{
		"submit": &pb.SubmitReportRequest{}, "supplement": &pb.AddReportSupplementRequest{},
	} {
		paths := rpc.FieldPaths{}
		for k, v := range submitPaths {
			if name == "submit" || (k != "Target" && k != "OrderNo") {
				paths[k] = v
			}
		}
		if missing := rpc.CheckFieldPaths(req.ProtoReflect().Descriptor(), paths); len(missing) > 0 {
			t.Errorf("%s：不存在的路徑 %v", name, missing)
		}
	}
}

func violatedFields(t *testing.T, err error) []string {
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

func TestAddReportSupplementSendsTheReportsTargetAndCountsTheQuota(t *testing.T) {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	reportID, product := ids.From[ids.ReportID](uuid.UUID{1}), uuid.UUID{2}
	r := &fakeReports{open: true, mine: moderation.MyReport{
		CanSupplement: true, EvidenceCounts: map[int32]int32{1: 2},
		Item: moderation.ReportItem{
			Target: moderation.Target{Kind: moderation.TargetProduct, ContentID: product},
			Report: moderation.Report{ID: reportID, CreatedAt: at, Submissions: []moderation.Submission{{Seq: 0, Category: policy.Fraud, CreatedAt: at}, {Seq: 1, Category: policy.Spam, Description: "補充", OrderNo: "A1", CreatedAt: at}}},
		},
	}}
	e := newEnv(t, r)
	rid := uuid.New()
	req := &pb.AddReportSupplementRequest{ReportId: reportID.String(), Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, Description: "補充", EvidenceStagedTokens: []string{"t"}, RequestId: rid.String()}
	resp, err := e.client.AddReportSupplement(context.Background(), signedIn(req))
	if err != nil {
		t.Fatal(err)
	}
	in := r.in[0]
	if in.ReportID == nil || *in.ReportID != reportID || in.Target.ContentID != product || in.Target.Kind != moderation.TargetProduct || in.ReporterBuyerID != idfixture.Buyer(7) || in.Category != policy.Spam || *in.RequestID != rid {
		t.Fatalf("送給模組的輸入：%+v", in)
	}
	got := resp.Msg.GetSubmissions()
	if len(got) != 2 || got[1].GetEvidenceCount() != 2 || got[1].GetOrderNo() != "A1" || !resp.Msg.GetCanSupplement() || resp.Msg.GetSupplementMax() != moderation.MaxSupplements {
		t.Fatalf("回應：%v", resp.Msg)
	}
	if len(e.limiter.got) != len(reportQuotas) || !strings.HasSuffix(e.limiter.got[0].Key, "|"+idfixture.Account(7).String()) {
		t.Fatalf("額度：%+v", e.limiter.got)
	}
	e.limiter.deny = true
	if _, err := e.client.AddReportSupplement(context.Background(), signedIn(req)); connect.CodeOf(err) != connect.CodeResourceExhausted || len(r.in) != 1 {
		t.Fatalf("超過短時限流不呼叫模組：%v %d", err, len(r.in))
	}
}

func TestSubmitReportAndAddReportSupplementShareOneQuota(t *testing.T) {
	reportID, product := ids.New[ids.ReportID](uuid.New), uuid.New()
	r := &fakeReports{open: true}
	r.mine.Item.Report.ID, r.mine.Item.Target = reportID, moderation.Target{Kind: moderation.TargetProduct, ContentID: product}
	e := newEnv(t, r)
	keys := func() []string {
		out := make([]string, len(e.limiter.got))
		for i, l := range e.limiter.got {
			out[i] = l.Key
		}
		return out
	}
	if _, err := e.client.SubmitReport(context.Background(), signedIn(&pb.SubmitReportRequest{
		Target:   &pb.ReportTarget{Kind: commonpb.SubjectKind_SUBJECT_KIND_PRODUCT, Id: product.String()},
		Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, Description: "補充", RequestId: uuid.New().String(),
	})); err != nil {
		t.Fatal(err)
	}
	submitted := keys()
	if _, err := e.client.AddReportSupplement(context.Background(), signedIn(&pb.AddReportSupplementRequest{
		ReportId: reportID.String(), Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, Description: "補充", RequestId: uuid.New().String(),
	})); err != nil {
		t.Fatal(err)
	}
	if len(submitted) != len(reportQuotas) || !slices.Equal(submitted, keys()[len(submitted):]) {
		t.Fatalf("兩個入口的額度鍵：%v %v", submitted, keys())
	}
}

func TestOthersReportsAreNotFoundForGetAndSupplement(t *testing.T) {
	r := &fakeReports{mineErr: apperr.DeveloperOnly(apperr.KindNotFound, "no report")}
	e := newEnv(t, r)
	id := uuid.New().String()
	if _, err := e.client.GetMyReport(context.Background(), signedIn(&pb.GetMyReportRequest{ReportId: id})); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("GetMyReport：%v", err)
	}
	if _, err := e.client.AddReportSupplement(context.Background(), signedIn(&pb.AddReportSupplementRequest{ReportId: id, RequestId: uuid.New().String()})); connect.CodeOf(err) != connect.CodeNotFound || len(r.in) != 0 {
		t.Fatalf("AddReportSupplement：%v %d", err, len(r.in))
	}
}

func TestMyReportResponsesCarryWhetherItCanBeSupplemented(t *testing.T) {
	for _, can := range []bool{true, false} {
		r := &fakeReports{mine: moderation.MyReport{CanSupplement: can, Item: moderation.ReportItem{Target: moderation.Target{Kind: moderation.TargetPost, ContentID: uuid.UUID{2}}}}}
		e := newEnv(t, r)
		id := uuid.UUID{1}.String()
		got, err := e.client.GetMyReport(context.Background(), signedIn(&pb.GetMyReportRequest{ReportId: id}))
		if err != nil || got.Msg.GetCanSupplement() != can || got.Msg.GetSupplementMax() != moderation.MaxSupplements {
			t.Fatalf("GetMyReport %v：%v %v", can, got, err)
		}
		added, err := e.client.AddReportSupplement(context.Background(), signedIn(&pb.AddReportSupplementRequest{ReportId: id, Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, RequestId: uuid.New().String()}))
		if err != nil || added.Msg.GetCanSupplement() != can || added.Msg.GetSupplementMax() != moderation.MaxSupplements {
			t.Fatalf("AddReportSupplement %v：%v %v", can, added, err)
		}
	}
}
