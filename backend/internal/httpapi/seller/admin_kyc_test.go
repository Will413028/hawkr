package seller

import (
	"context"
	"encoding/json"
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

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1alpha1/sellerv1alpha1connect"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type adminKYCModule struct {
	AdminModule
	reads      int
	requery    model.RequeryKYCRegistrationInput
	requeried  model.RegistrationCheck
	auditIn    model.KYCAuditListInput
	accessPage model.KYCDocumentAccessPage
	list       model.KYCListInput
	listPage   model.KYCPage
	got        model.KYCAdminApplication
	approve    model.ApproveKYCInput
	reject     model.RejectKYCInput
	approveErr error
	calls      int
}

func (m *adminKYCModule) AdminKYCApplications(_ context.Context, in model.KYCListInput) (model.KYCPage, error) {
	m.list = in
	return m.listPage, nil
}

func (m *adminKYCModule) AdminKYCApplication(context.Context, uuid.UUID) (model.KYCAdminApplication, error) {
	m.reads++
	return m.got, nil
}

func (m *adminKYCModule) ListKYCDocumentAccesses(_ context.Context, in model.KYCAuditListInput) (model.KYCDocumentAccessPage, error) {
	m.auditIn = in
	return m.accessPage, nil
}

func (m *adminKYCModule) ApproveKYC(_ context.Context, in model.ApproveKYCInput) (model.KYCAdminApplication, error) {
	m.approve, m.calls = in, m.calls+1
	return m.got, m.approveErr
}

func (m *adminKYCModule) RejectKYC(_ context.Context, in model.RejectKYCInput) (model.KYCAdminApplication, error) {
	m.reject, m.calls = in, m.calls+1
	return m.got, nil
}

func (m *adminKYCModule) RequeryKYCRegistration(_ context.Context, in model.RequeryKYCRegistrationInput) (model.RegistrationCheck, error) {
	m.requery, m.calls = in, m.calls+1
	return m.requeried, nil
}

const (
	companyAssetID   = "asset-company-doc"
	companyObjectKey = "secure/7111/secret-object-key"
)

func adminApplication() model.KYCAdminApplication {
	now := time.Date(2026, 10, 1, 4, 0, 0, 0, time.UTC)
	admin := idfixture.Admin(9)
	return model.KYCAdminApplication{
		KYCApplication: model.KYCApplication{
			ID: uuid.NewV7(), StoreID: idfixture.Store(11), AccountID: idfixture.Account(7), Status: model.KYCStatusSubmitted, Version: 3, SellerType: model.KYCCompany,
			CompanyName: ptr("範例小農有限公司"), TaxID: ptr("12345678"),
			Documents:   []model.KYCDocument{{Position: 0, AssetID: companyAssetID, ObjectKey: companyObjectKey}, {Position: 1, AssetID: "asset-company-doc-2", ObjectKey: "secure/7111/second"}},
			SubmittedAt: &now, CreatedAt: now, UpdatedAt: now,
		},
		Reviews: []model.KYCReview{{ID: uuid.NewV7(), Action: model.ReviewApprove, ReviewerAdminID: &admin, Reason: ptr("資料齊全"), DecidedAt: now}, {ID: uuid.NewV7(), Action: model.ReviewSubmit, DecidedAt: now}},
	}
}

func TestGetKYCApplicationReturnsDocumentViewURIsAndAssetIDs(t *testing.T) {
	m := &adminKYCModule{got: adminApplication()}
	resp, err := newTestAdmin(m).GetKYCApplication(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.GetKYCApplicationRequest{Id: m.got.ID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := protojson.Marshal(resp.Msg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), companyObjectKey) || strings.Contains(string(raw), "secure/") {
		t.Fatalf("回應不能含 object key：%s", raw)
	}
	if m.calls != 0 {
		t.Fatalf("讀取不能寫入：calls=%d", m.calls)
	}
	a := resp.Msg.GetApplication()
	appID := m.got.ID
	wantFirst := "/api/files/admin/seller/kyc_applications/" + appID.String() + "/documents/0"
	wantSecond := "/api/files/admin/seller/kyc_applications/" + appID.String() + "/documents/1"
	docs := a.GetDocuments()
	if len(docs) != 2 || docs[0].GetViewUri() != wantFirst || docs[1].GetViewUri() != wantSecond || docs[0].GetAssetId() != companyAssetID ||
		docs[0].GetField() != pb.KYCField_KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS || docs[1].GetPosition() != 1 ||
		a.GetEtag() != "3.0" || a.GetStoreId() != idfixture.Store(11).String() || a.GetAccountId() != idfixture.Account(7).String() {
		t.Fatalf("application=%+v", a)
	}
	if len(a.GetReviews()) != 2 || a.GetReviews()[0].GetReviewerAdminId() != idfixture.Admin(9).String() || a.GetReviews()[0].GetAction() != adminpb.KYCReviewAction_KYC_REVIEW_ACTION_APPROVE || a.GetReviews()[1].GetReviewerAdminId() != "" {
		t.Fatalf("reviews=%+v", a.GetReviews())
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, wantSecond, nil)
	mux := http.NewServeMux()
	var parsed model.ReadKYCDocumentInput
	mux.HandleFunc(DocumentRoute, func(_ http.ResponseWriter, r *http.Request) { parsed, _ = documentRequest(r) })
	mux.ServeHTTP(httptest.NewRecorder(), req)
	if parsed.ApplicationID != appID || parsed.Position != 1 {
		t.Fatalf("parsed=%+v", parsed)
	}
	for _, name := range []string{"id_card_no", "id_card_no_masked", "rep_id_card_no", "rep_id_card_no_masked", "bank_account", "bank_account_masked", "bank_code", "bank_name", "real_name", "birth_date", "english_name", "download_uri", "object_key", "shares_bank_account_with_sanctioned_account"} {
		for _, d := range []protoreflect.MessageDescriptor{(&adminpb.KYCApplication{}).ProtoReflect().Descriptor(), (&adminpb.KYCDocument{}).ProtoReflect().Descriptor(), (&adminpb.KYCReview{}).ProtoReflect().Descriptor(), (&adminpb.IndividualKYC{}).ProtoReflect().Descriptor(), (&adminpb.BusinessKYC{}).ProtoReflect().Descriptor(), (&adminpb.KYCApplicationSummary{}).ProtoReflect().Descriptor()} {
			if d.Fields().ByName(protoreflect.Name(name)) != nil {
				t.Fatalf("%s 不該有欄位 %s", d.FullName(), name)
			}
		}
	}
	if _, err := newTestAdmin(m).GetKYCApplication(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.GetKYCApplicationRequest{Id: "not-a-uuid"})); err == nil {
		t.Fatal("bad id")
	}
}

func TestApproveKYCUsesTheCallingAdminTheETagAndTheComment(t *testing.T) {
	m := &adminKYCModule{got: adminApplication()}
	h := newTestAdmin(m)
	id := m.got.ID.String()
	if _, err := h.ApproveKYC(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.ApproveKYCRequest{Id: id, Etag: "3.0", Comment: "資料齊全"})); err != nil {
		t.Fatal(err)
	}
	if m.approve.AdminID != idfixture.Admin(42) || m.approve.ExpectedVersion != 3 || m.approve.Comment != "資料齊全" || m.approve.ApplicationID != m.got.ID {
		t.Fatalf("approve=%+v", m.approve)
	}
	if m.reads != 0 {
		t.Fatalf("handler 不該事後重讀：%d", m.reads)
	}
	m.calls = 0
	for name, req := range map[string]*adminpb.ApproveKYCRequest{
		"no etag": {Id: id}, "bad etag": {Id: id, Etag: "x"}, "zero etag": {Id: id, Etag: "0.0"}, "bare version": {Id: id, Etag: "3"}, "no seq": {Id: id, Etag: "3."}, "no version": {Id: id, Etag: ".1"}, "negative seq": {Id: id, Etag: "3.-1"}, "extra part": {Id: id, Etag: "3.1.1"}, "leading zero": {Id: id, Etag: "03.1"}, "plus sign": {Id: id, Etag: "+3.1"}, "bad id": {Id: "x", Etag: "3.0"}, "no id": {Etag: "3.0"},
	} {
		_, err := h.ApproveKYC(adminCtx(idfixture.Admin(42)), connect.NewRequest(req))
		wantInvalidArgument(t, err)
		if m.calls != 0 {
			t.Fatalf("%s：模組不該被呼叫", name)
		}
	}
	if _, err := h.ApproveKYC(context.Background(), connect.NewRequest(&adminpb.ApproveKYCRequest{Id: id, Etag: "3.0"})); !errors.Is(err, rpc.ErrNoPrincipal) {
		t.Fatalf("no principal: %v", err)
	}
	customer := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
	if _, err := h.ApproveKYC(customer, connect.NewRequest(&adminpb.ApproveKYCRequest{Id: id, Etag: "3.0"})); err == nil || !strings.Contains(err.Error(), "an administrator is required") {
		t.Fatalf("customer: %v", err)
	}
	m.approveErr = apperr.DeveloperOnly(apperr.KindInvalidInput, "comment is too long").On("Comment")
	_, err := h.ApproveKYC(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.ApproveKYCRequest{Id: id, Etag: "3.0", Comment: "x"}))
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != "Comment" {
		t.Fatalf("err=%v", err)
	}
}

func TestRejectKYCMapsIssuesAndNeverPassesAnUnspecifiedOne(t *testing.T) {
	m := &adminKYCModule{got: adminApplication()}
	h := newTestAdmin(m)
	id := m.got.ID.String()
	defer func() {
		if m.reads != 0 {
			t.Errorf("handler 不該事後重讀：%d", m.reads)
		}
	}()
	if _, err := h.RejectKYC(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.RejectKYCRequest{
		Id: id, Etag: "3.0", Reason: "存摺不清楚", InternalNote: "疑似翻拍",
		Issues: []*pb.KYCIssue{
			{Field: pb.KYCField_KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS, DocumentAssetId: "asset-bank", Code: pb.KYCIssueCode_KYC_ISSUE_CODE_UNREADABLE, Message: "反光"},
			{Field: pb.KYCField_KYC_FIELD_BUSINESS_TAX_ID, Code: pb.KYCIssueCode_KYC_ISSUE_CODE_MISMATCH, Message: "與登記不符"},
		},
	})); err != nil {
		t.Fatal(err)
	}
	want := []model.KYCIssue{
		{Field: "business.company_documents", DocumentAssetID: "asset-bank", Code: model.IssueUnreadable, Message: "反光"},
		{Field: "business.tax_id", Code: model.IssueMismatch, Message: "與登記不符"},
	}
	if m.reject.AdminID != idfixture.Admin(42) || m.reject.ExpectedVersion != 3 || m.reject.Reason != "存摺不清楚" || m.reject.InternalNote != "疑似翻拍" || !slices.Equal(m.reject.Issues, want) {
		t.Fatalf("reject=%+v", m.reject)
	}
	m.calls = 0
	valid := &pb.KYCIssue{Field: pb.KYCField_KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS, Code: pb.KYCIssueCode_KYC_ISSUE_CODE_OTHER, Message: "x"}
	for name, c := range map[string]struct {
		issues []*pb.KYCIssue
		path   string
	}{
		"unspecified field":          {[]*pb.KYCIssue{{Code: pb.KYCIssueCode_KYC_ISSUE_CODE_OTHER, Message: "x"}}, "issues[0].field"},
		"unspecified field after ok": {[]*pb.KYCIssue{valid, {Field: pb.KYCField_KYC_FIELD_UNSPECIFIED, Code: pb.KYCIssueCode_KYC_ISSUE_CODE_OTHER, Message: "x"}}, "issues[1].field"},
		"unknown field number":       {[]*pb.KYCIssue{{Field: pb.KYCField(999), Code: pb.KYCIssueCode_KYC_ISSUE_CODE_OTHER, Message: "x"}}, "issues[0].field"},
		"unspecified code":           {[]*pb.KYCIssue{{Field: pb.KYCField_KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS, Message: "x"}}, "issues[0].code"},
		"unknown code number":        {[]*pb.KYCIssue{{Field: pb.KYCField_KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS, Code: pb.KYCIssueCode(99), Message: "x"}}, "issues[0].code"},
	} {
		_, err := h.RejectKYC(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.RejectKYCRequest{Id: id, Etag: "3.0", Reason: "x", Issues: c.issues}))
		wantInvalidArgument(t, err)
		var ae *apperr.Error
		if !errors.As(err, &ae) || len(ae.FieldViolations()) != 1 {
			t.Fatalf("%s：err=%v", name, err)
		}
		if m.calls != 0 {
			t.Fatalf("%s：模組不該被呼叫", name)
		}
	}
	_, err := h.RejectKYC(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.RejectKYCRequest{Id: id, Reason: "x"}))
	wantInvalidArgument(t, err)
}

func TestRejectKYCPathsExistInTheRequest(t *testing.T) {
	if missing := rpc.CheckFieldPaths((&adminpb.RejectKYCRequest{}).ProtoReflect().Descriptor(), rejectKYCPaths); len(missing) > 0 {
		t.Fatalf("rejectKYCPaths 在請求裡不存在：%v", missing)
	}
}

func TestAdminKYCCarriesIssuesAndInternalNote(t *testing.T) {
	a := adminApplication()
	note := "疑似翻拍"
	a.Documents = []model.KYCDocument{{AssetID: "asset-bank"}}
	a.OutstandingIssues = []model.KYCIssue{{Field: "business.company_documents", DocumentAssetID: "asset-bank", Code: model.IssueUnreadable, Message: "反光"}}
	a.Reviews = []model.KYCReview{{
		ID: uuid.MustParse("0192f1c0-0000-7000-8000-0000000000aa"), Action: model.ReviewReject, Reason: &note, InternalNote: &note,
		Issues: []model.KYCIssue{{Field: "business.company_documents", DocumentAssetID: "asset-bank", Code: model.IssueUnreadable, Message: "反光"}},
	}}
	out := toAdminKYC(a)
	want := &pb.KYCIssue{Field: pb.KYCField_KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS, DocumentAssetId: "asset-bank", Code: pb.KYCIssueCode_KYC_ISSUE_CODE_UNREADABLE, Message: "反光"}
	if got := out.GetOutstandingIssues(); len(got) != 1 || !proto.Equal(got[0], want) {
		t.Fatalf("outstanding_issues=%v", got)
	}
	review := out.GetReviews()[0]
	if review.GetInternalNote() != note || len(review.GetIssues()) != 1 || !proto.Equal(review.GetIssues()[0], want) {
		t.Fatalf("review=%v", review)
	}
}

func TestKYCFieldEnumMatchesTheModuleNames(t *testing.T) {
	for _, name := range model.KYCFieldNames() {
		if got, ok := kycFieldNames[kycFieldPB(name)]; !ok || got != name {
			t.Errorf("%s ↔ %v", name, kycFieldPB(name))
		}
	}
	values := pb.KYCField(0).Descriptor().Values()
	for i := range values.Len() {
		if n := pb.KYCField(values.Get(i).Number()); n != pb.KYCField_KYC_FIELD_UNSPECIFIED {
			if _, ok := kycFieldNames[n]; !ok {
				t.Errorf("%v 不是模組的欄位", n)
			}
		}
	}
}

func TestAdminKYCEnumsMatchTheModule(t *testing.T) {
	if got := rpc.EnumMismatches[adminpb.KYCSellerType](model.KYCSellerTypeValues()); len(got) != 0 {
		t.Fatalf("KYCSellerType：%v", got)
	}
	if got := kycFieldPB(model.CompanyDocumentsField); got == pb.KYCField_KYC_FIELD_UNSPECIFIED || kycFieldNames[got] != model.CompanyDocumentsField {
		t.Fatalf("文件類的欄位：%v", got)
	}
	if got := rpc.EnumMismatches[adminpb.KYCReviewAction](model.ReviewActionValues()); len(got) != 0 {
		t.Fatalf("KYCReviewAction：%v", got)
	}
	if got := rpc.EnumMismatches[pb.KYCIssueCode](model.KYCIssueCodeValues()); len(got) != 0 {
		t.Fatalf("KYCIssueCode：%v", got)
	}
}

func TestListKYCApplicationsMapsFiltersAndBindsThePageTokenToThem(t *testing.T) {
	next := &model.KYCCursor{SubmittedAt: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), ApplicationID: uuid.NewV7()}
	row := adminApplication().KYCApplication
	row.StoreName = ptr("範例小農")
	m := &adminKYCModule{listPage: model.KYCPage{Items: []model.KYCApplication{row}, Next: next}}
	h := newTestAdmin(m)
	if _, err := h.ListKYCApplications(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListKYCApplicationsRequest{})); err != nil {
		t.Fatal(err)
	}
	if m.list.Status != nil || m.list.Query != "" || m.list.After != nil {
		t.Fatalf("UNSPECIFIED 不是篩選值：%+v", m.list)
	}
	first, err := h.ListKYCApplications(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListKYCApplicationsRequest{
		Status: pb.KYCStatus_KYC_STATUS_SUBMITTED, Query: "範例", PageSize: 1,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if m.list.Status == nil || *m.list.Status != model.KYCStatusSubmitted || m.list.Query != "範例" || m.list.PageSize != 1 {
		t.Fatalf("list=%+v", m.list)
	}
	token := first.Msg.GetNextPageToken()
	if token == "" || len(first.Msg.GetApplications()) != 1 || first.Msg.GetApplications()[0].GetSellerType() != adminpb.KYCSellerType_KYC_SELLER_TYPE_COMPANY ||
		first.Msg.GetApplications()[0].GetStoreName() != "範例小農" {
		t.Fatalf("response=%+v", first.Msg)
	}
	if _, err := h.ListKYCApplications(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListKYCApplicationsRequest{Status: pb.KYCStatus_KYC_STATUS_SUBMITTED, Query: "範例", PageToken: token})); err != nil {
		t.Fatal(err)
	}
	if m.list.After == nil || *m.list.After != *next {
		t.Fatalf("after=%+v", m.list.After)
	}
	for name, req := range map[string]*adminpb.ListKYCApplicationsRequest{
		"other query": {Status: pb.KYCStatus_KYC_STATUS_SUBMITTED, Query: "別的", PageToken: token}, "other status": {Status: pb.KYCStatus_KYC_STATUS_APPROVED, Query: "範例", PageToken: token},
		"no status": {Query: "範例", PageToken: token},
	} {
		_, err := h.ListKYCApplications(adminCtx(idfixture.Admin(1)), connect.NewRequest(req))
		if err == nil {
			t.Fatalf("%s：token 不該跨篩選使用", name)
		}
		wantInvalidArgument(t, err)
	}
	scope := sellerv1alpha1connect.SellerAdminServiceListKYCApplicationsProcedure + "\x00" + pb.KYCStatus_KYC_STATUS_UNSPECIFIED.String() + "\x00"
	_, err = h.ListKYCApplications(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListKYCApplicationsRequest{PageToken: rpc.TokenFor(scope, &model.KYCCursor{})}))
	wantInvalidArgument(t, err)
}

func TestAdminKYCMessagesCarryNoInputOnlyFields(t *testing.T) {
	for _, m := range []proto.Message{&adminpb.KYCApplication{}, &adminpb.KYCApplicationSummary{}} {
		var out map[string]any
		raw, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(m)
		if err != nil || json.Unmarshal(raw, &out) != nil {
			t.Fatal(err)
		}
	}
}

type docModule struct {
	in      model.ReadKYCDocumentInput
	content model.FileContent
	err     error
	calls   int
}

func (d *docModule) ReadKYCDocument(_ context.Context, in model.ReadKYCDocumentInput) (model.FileContent, error) {
	d.in, d.calls = in, d.calls+1
	return d.content, d.err
}

func serveDocument(t *testing.T, m *docModule, ctx context.Context, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(DocumentRoute, NewAdminDocuments(m, slog.New(slog.DiscardHandler)))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
	return rec
}

func TestDocumentEndpointAuthorizesAdminsAndMapsErrorsWithoutLeaking(t *testing.T) {
	app := uuid.NewV7().String()
	path := "/api/files/admin/seller/kyc_applications/" + app + "/documents/0"
	customer := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(5)})
	for name, c := range map[string]struct {
		ctx  context.Context
		want int
	}{"visitor": {context.Background(), 401}, "customer": {customer, 403}} {
		m := &docModule{}
		rec := serveDocument(t, m, c.ctx, path)
		if rec.Code != c.want || m.calls != 0 || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("%s：code=%d calls=%d", name, rec.Code, m.calls)
		}
	}
	m := &docModule{content: model.FileContent{Body: io.NopCloser(strings.NewReader("IMG")), ContentType: "image/png"}}
	rec := serveDocument(t, m, adminCtx(idfixture.Admin(42)), path)
	if rec.Code != 200 || rec.Body.String() != "IMG" || m.in.AdminID != idfixture.Admin(42) || m.in.Position != 0 || m.in.ApplicationID.String() != app {
		t.Fatalf("code=%d in=%+v", rec.Code, m.in)
	}
	for k, v := range map[string]string{
		"Content-Type": "image/png", "Cache-Control": "private, no-store", "Content-Disposition": "inline", "X-Content-Type-Options": "nosniff",
	} {
		if rec.Header().Get(k) != v {
			t.Fatalf("%s = %q，要 %q", k, rec.Header().Get(k), v)
		}
	}
	for name, c := range map[string]struct {
		err  error
		want int
	}{
		"forbidden": {apperr.DeveloperOnly(apperr.KindPermissionDenied, "no permission to read this document"), 403}, "purged": {apperr.DeveloperOnly(apperr.KindNotFound, "document not found"), 404},
		"media down": {errors.New("secret internal detail"), 500}, "unavailable": {apperr.DeveloperOnly(apperr.KindUnavailable, "x"), 503},
	} {
		rec := serveDocument(t, &docModule{err: c.err}, adminCtx(idfixture.Admin(42)), path)
		if rec.Code != c.want || strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "授權") || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("%s：code=%d body=%q", name, rec.Code, rec.Body.String())
		}
	}
	for _, bad := range []string{"/documents/x", "/documents/-1", "/documents/id_card_front/0"} {
		m := &docModule{}
		if rec := serveDocument(t, m, adminCtx(idfixture.Admin(42)), "/api/files/admin/seller/kyc_applications/"+app+bad); rec.Code != 404 || m.calls != 0 {
			t.Fatalf("%s：code=%d calls=%d", bad, rec.Code, m.calls)
		}
	}
	if rec := serveDocument(t, &docModule{}, adminCtx(idfixture.Admin(42)), "/api/files/admin/seller/kyc_applications/not-a-uuid/documents/0"); rec.Code != 404 {
		t.Fatalf("bad application id: %d", rec.Code)
	}
}

func TestDocumentEndpointNeverServesActiveContentTypes(t *testing.T) {
	path := "/api/files/admin/seller/kyc_applications/" + uuid.NewV7().String() + "/documents/0"
	for ct, want := range map[string]string{
		"image/jpeg": "image/jpeg", "IMAGE/PNG; charset=x": "image/png", "application/pdf": "application/pdf",
		"text/html": "application/octet-stream", "image/svg+xml": "application/octet-stream", "": "application/octet-stream",
	} {
		rec := serveDocument(t, &docModule{content: model.FileContent{Body: io.NopCloser(strings.NewReader("x")), ContentType: ct}}, adminCtx(idfixture.Admin(1)), path)
		if got := rec.Header().Get("Content-Type"); got != want {
			t.Errorf("%q → %q，要 %q", ct, got, want)
		}
	}
}

func TestDocumentAccessListPagesWithAToken(t *testing.T) {
	now := time.Date(2026, 10, 1, 4, 0, 0, 0, time.UTC)
	cursor := &model.KYCAuditCursor{At: now, ID: uuid.NewV7()}
	m := &adminKYCModule{
		accessPage: model.KYCDocumentAccessPage{Items: []model.KYCDocumentAccess{{ID: uuid.NewV7(), AdminID: idfixture.Admin(9), Position: 1, AssetID: "asset-2", AccessedAt: now}}, Next: cursor},
	}
	h := newTestAdmin(m)
	app, other := uuid.NewV7(), uuid.NewV7()
	accesses, err := h.ListKYCDocumentAccesses(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListKYCDocumentAccessesRequest{Id: app.String(), PageSize: 1}))
	if err != nil {
		t.Fatal(err)
	}
	if a := accesses.Msg.GetDocumentAccesses()[0]; a.GetField() != pb.KYCField_KYC_FIELD_BUSINESS_COMPANY_DOCUMENTS || a.GetAdminId() != idfixture.Admin(9).String() || a.GetPosition() != 1 || a.GetAssetId() != "asset-2" ||
		m.auditIn.ApplicationID != app || m.auditIn.PageSize != 1 {
		t.Fatalf("access=%+v in=%+v", a, m.auditIn)
	}
	token := accesses.Msg.GetNextPageToken()
	if _, err := h.ListKYCDocumentAccesses(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListKYCDocumentAccessesRequest{Id: app.String(), PageToken: token})); err != nil || m.auditIn.After == nil || *m.auditIn.After != *cursor {
		t.Fatalf("after=%+v err=%v", m.auditIn.After, err)
	}
	_, err = h.ListKYCDocumentAccesses(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListKYCDocumentAccessesRequest{Id: other.String(), PageToken: token}))
	wantInvalidArgument(t, err)
	scope := auditScope(sellerv1alpha1connect.SellerAdminServiceListKYCDocumentAccessesProcedure, app)
	_, err = h.ListKYCDocumentAccesses(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListKYCDocumentAccessesRequest{Id: app.String(), PageToken: rpc.TokenFor(scope, &model.KYCAuditCursor{})}))
	wantInvalidArgument(t, err)
	_, err = h.ListKYCDocumentAccesses(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListKYCDocumentAccessesRequest{Id: "x"}))
	wantInvalidArgument(t, err)
}

func TestDocumentEndpointClassifiesMediaFailures(t *testing.T) {
	path := "/api/files/admin/seller/kyc_applications/" + uuid.NewV7().String() + "/documents/0"
	for name, c := range map[string]struct {
		err        error
		code       int
		retryAfter bool
		level      string
	}{
		"missing in media": {fmt.Errorf("x：%w", model.ErrFileMissing), 404, false, "ERROR"},
		"not secure":       {fmt.Errorf("x：%w", media.ErrNotSecure), 404, false, "ERROR"},
		"plain not found":  {apperr.DeveloperOnly(apperr.KindNotFound, "document not found"), 404, false, ""},
		"forbidden":        {apperr.DeveloperOnly(apperr.KindPermissionDenied, "x"), 403, false, ""},
	} {
		var logs strings.Builder
		mux := http.NewServeMux()
		mux.Handle(DocumentRoute, NewAdminDocuments(&docModule{err: c.err}, slog.New(slog.NewTextHandler(&logs, nil))))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(adminCtx(idfixture.Admin(42)), http.MethodGet, path, nil))
		if rec.Code != c.code || (rec.Header().Get("Retry-After") != "") != c.retryAfter {
			t.Fatalf("%s：code=%d retry-after=%q", name, rec.Code, rec.Header().Get("Retry-After"))
		}
		if c.level == "" && logs.Len() != 0 || c.level != "" && !strings.Contains(logs.String(), "level="+c.level) {
			t.Fatalf("%s：log=%q，要 %q", name, logs.String(), c.level)
		}
	}
}

func TestAdminEtagCarriesTheVersionAndTheDisplayedCheckSeq(t *testing.T) {
	m := &adminKYCModule{got: adminApplication()}
	h := newTestAdmin(m)
	id := m.got.ID.String()
	if _, err := h.ApproveKYC(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.ApproveKYCRequest{Id: id, Etag: "3.2"})); err != nil {
		t.Fatal(err)
	}
	if m.approve.ExpectedVersion != 3 || m.approve.ExpectedCheckSeq != 2 {
		t.Fatalf("approve=%+v", m.approve)
	}
	if _, err := h.RejectKYC(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.RejectKYCRequest{Id: id, Etag: "7.11", Reason: "x"})); err != nil {
		t.Fatal(err)
	}
	if m.reject.ExpectedVersion != 7 || m.reject.ExpectedCheckSeq != 11 {
		t.Fatalf("reject=%+v", m.reject)
	}
	for _, etag := range []string{"x", "3", "3.", "3.1.1"} {
		_, err := h.RejectKYC(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.RejectKYCRequest{Id: id, Etag: etag, Reason: "x"}))
		wantInvalidArgument(t, err)
	}
	m.got.RegistrationCheck = &model.RegistrationCheck{Seq: 4, Outcome: model.RegistrationNotFound}
	resp, err := h.GetKYCApplication(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.GetKYCApplicationRequest{Id: id}))
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.Msg.GetApplication().GetEtag(); got != "3.4" {
		t.Fatalf("etag=%q", got)
	}
}

func TestGetKYCApplicationShowsTheRegistrationCheck(t *testing.T) {
	m := &adminKYCModule{got: adminApplication()}
	queried := time.Date(2026, 10, 7, 3, 0, 0, 0, time.UTC)
	requested := queried.Add(time.Hour)
	deadline := requested.Add(100 * time.Minute)
	m.got.PendingRegistrationCheck = &model.RegistrationCheck{Seq: 3, Outcome: model.RegistrationPending, RequestedAt: requested, Deadline: &deadline}
	m.got.RegistrationCheck = &model.RegistrationCheck{
		Seq: 2, Outcome: model.RegistrationFound, QueriedAt: &queried,
		Registration: &model.Registration{
			TaxID: "33330333", Name: "某某有限公司", Address: "臺北市中正區某路1號", Postal: &postaladdr.Address{RegionCode: "TW", PostalCode: "100", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"某路1號"}},
			SetupDate: time.Date(2015, 3, 4, 0, 0, 0, 0, time.UTC), OrganizationType: "有限公司", Status: model.RegistrationStatusTerminated, StatusText: "廢止",
			SuspendedFrom: time.Date(1993, 11, 1, 0, 0, 0, 0, time.UTC), SuspendedUntil: time.Date(1994, 3, 31, 0, 0, 0, 0, time.UTC),
		},
		MismatchedFields:   []string{"business.company_name"},
		UnverifiableFields: []string{"business.company_register_date", "business.company_address"},
	}
	m.got.Reviews[0].RegistrationCheckSeq, m.got.Reviews[0].RegistrationCheckQueriedAt = 1, &queried
	resp, err := newTestAdmin(m).GetKYCApplication(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.GetKYCApplicationRequest{Id: m.got.ID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	a := resp.Msg.GetApplication()
	c := a.GetRegistrationCheck()
	r := c.GetRegistration()
	if p := a.GetPendingRegistrationCheck(); p.GetSeq() != 3 || p.GetOutcome() != adminpb.KYCRegistrationOutcome_KYC_REGISTRATION_OUTCOME_UNSPECIFIED ||
		!p.GetRequestTime().AsTime().Equal(requested) || !p.GetDeadlineTime().AsTime().Equal(deadline) || p.GetRegistration() != nil {
		t.Fatalf("pending=%+v", p)
	}
	if c.GetDeadlineTime() != nil {
		t.Fatalf("已完成的查詢不帶期限：%+v", c)
	}
	if c.GetSeq() != 2 || c.GetOutcome() != adminpb.KYCRegistrationOutcome_KYC_REGISTRATION_OUTCOME_FOUND ||
		!c.GetQueryTime().AsTime().Equal(queried) || r.GetTaxId() != "33330333" || r.GetName() != "某某有限公司" || r.GetAddress() != "臺北市中正區某路1號" ||
		r.GetPostalAddress().GetRegionCode() != "TW" || r.GetPostalAddress().GetPostalCode() != "100" || r.GetPostalAddress().GetAdministrativeArea() != "63000" ||
		r.GetPostalAddress().GetLocality() != "63000050" || !slices.Equal(r.GetPostalAddress().GetAddressLines(), []string{"某路1號"}) ||
		r.GetSetupDate().GetYear() != 2015 || r.GetSetupDate().GetMonth() != 3 || r.GetSetupDate().GetDay() != 4 ||
		r.GetOrganizationType() != "有限公司" || r.GetStatus() != adminpb.KYCRegistrationStatus_KYC_REGISTRATION_STATUS_TERMINATED || r.GetStatusText() != "廢止" ||
		r.GetSuspendStartDate().GetYear() != 1993 || r.GetSuspendEndDate().GetDay() != 31 {
		t.Fatalf("check=%+v", c)
	}
	if len(c.GetMismatchedFields()) != 1 || c.GetMismatchedFields()[0] != pb.KYCField_KYC_FIELD_BUSINESS_COMPANY_NAME ||
		len(c.GetUnverifiableFields()) != 2 || c.GetUnverifiableFields()[1] != pb.KYCField_KYC_FIELD_BUSINESS_COMPANY_ADDRESS {
		t.Fatalf("fields=%v %v", c.GetMismatchedFields(), c.GetUnverifiableFields())
	}
	if a.GetReviews()[0].GetRegistrationCheckSeq() != 1 || !a.GetReviews()[0].GetRegistrationCheckQueryTime().AsTime().Equal(queried) ||
		a.GetReviews()[1].GetRegistrationCheckSeq() != 0 || a.GetReviews()[1].GetRegistrationCheckQueryTime() != nil {
		t.Fatalf("reviews=%+v", a.GetReviews())
	}
	m.got.RegistrationCheck.Registration.Postal = nil
	resp, err = newTestAdmin(m).GetKYCApplication(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.GetKYCApplicationRequest{Id: m.got.ID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.Msg.GetApplication().GetRegistrationCheck().GetRegistration(); got.GetPostalAddress() != nil || got.GetAddress() == "" {
		t.Fatalf("registration=%+v", got)
	}
	m.got.RegistrationCheck = &model.RegistrationCheck{Seq: 3, Outcome: model.RegistrationUnavailable, QueriedAt: &queried}
	resp, _ = newTestAdmin(m).GetKYCApplication(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.GetKYCApplicationRequest{Id: m.got.ID.String()}))
	if c := resp.Msg.GetApplication().GetRegistrationCheck(); c.GetRegistration() != nil || c.GetOutcome() != adminpb.KYCRegistrationOutcome_KYC_REGISTRATION_OUTCOME_UNAVAILABLE {
		t.Fatalf("check=%+v", c)
	}
	m.got.RegistrationCheck, m.got.PendingRegistrationCheck = nil, nil
	resp, _ = newTestAdmin(m).GetKYCApplication(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.GetKYCApplicationRequest{Id: m.got.ID.String()}))
	if resp.Msg.GetApplication().GetRegistrationCheck() != nil || resp.Msg.GetApplication().GetPendingRegistrationCheck() != nil {
		t.Fatalf("application=%+v", resp.Msg.GetApplication())
	}
}

func TestRequeryKYCRegistrationUsesTheCallingAdmin(t *testing.T) {
	m := &adminKYCModule{got: adminApplication()}
	h := newTestAdmin(m)
	requested := time.Date(2026, 10, 12, 1, 0, 0, 0, time.UTC)
	deadline := requested.Add(100 * time.Minute)
	m.requeried = model.RegistrationCheck{Seq: 4, Outcome: model.RegistrationPending, RequestedAt: requested, Deadline: &deadline}
	resp, err := h.RequeryKYCRegistration(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.RequeryKYCRegistrationRequest{Id: m.got.ID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	if m.requery.AdminID != idfixture.Admin(42) || m.requery.ApplicationID != m.got.ID {
		t.Fatalf("requery=%+v", m.requery)
	}
	if c := resp.Msg.GetRegistrationCheck(); c.GetSeq() != 4 || !c.GetRequestTime().AsTime().Equal(requested) || !c.GetDeadlineTime().AsTime().Equal(deadline) {
		t.Fatalf("response=%+v", c)
	}
	m.calls = 0
	_, err = h.RequeryKYCRegistration(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.RequeryKYCRegistrationRequest{Id: "x"}))
	wantInvalidArgument(t, err)
	if _, err := h.RequeryKYCRegistration(context.Background(), connect.NewRequest(&adminpb.RequeryKYCRegistrationRequest{Id: m.got.ID.String()})); !errors.Is(err, rpc.ErrNoPrincipal) {
		t.Fatalf("no principal: %v", err)
	}
	if m.calls != 0 {
		t.Fatal("模組不該被呼叫")
	}
}

func TestRegistrationEnumsMatchTheContract(t *testing.T) {
	displayed := slices.DeleteFunc(model.RegistrationOutcomeValues(), func(o model.RegistrationOutcome) bool {
		return o == model.RegistrationCancelled || o == model.RegistrationPending
	})
	for name, mismatches := range map[string][]string{
		"KYCRegistrationOutcome": rpc.EnumMismatches[adminpb.KYCRegistrationOutcome](displayed),
		"KYCRegistrationStatus":  rpc.EnumMismatches[adminpb.KYCRegistrationStatus](model.RegistrationStatusValues()),
	} {
		if len(mismatches) != 0 {
			t.Errorf("%s：%v", name, mismatches)
		}
	}
}

func TestGetKYCApplicationCarriesServerComputedRules(t *testing.T) {
	m := &adminKYCModule{got: adminApplication()}
	queried := time.Date(2026, 10, 7, 3, 0, 0, 0, time.UTC)
	m.got.IssuableFields = model.IssuableFields(model.KYCCompany)
	m.got.RegistrationCheck = &model.RegistrationCheck{
		Seq: 1, Outcome: model.RegistrationFound, QueriedAt: &queried,
		Registration: &model.Registration{
			TaxID: "33330333", Name: "某某有限公司", Address: "臺北市中正區某路1號", Status: model.RegistrationStatusActive, StatusText: "核准設立",
			SuspendedFrom: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), SuspendedUntil: time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC),
		},
	}
	resp, err := newTestAdmin(m).GetKYCApplication(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.GetKYCApplicationRequest{Id: m.got.ID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	a := resp.Msg.GetApplication()
	var got []string
	for _, f := range a.GetIssuableFields() {
		got = append(got, f.String())
	}
	if len(got) != len(model.IssuableFields(model.KYCCompany)) || got[0] != "KYC_FIELD_PRODUCT_TYPE" {
		t.Fatalf("issuable_fields=%v", got)
	}
	for _, f := range a.GetIssuableFields() {
		if f == pb.KYCField_KYC_FIELD_UNSPECIFIED {
			t.Fatalf("企業申請的欄位不該有 %v", f)
		}
	}
	if !a.GetRegistrationCheck().GetRegistration().GetSuspendedAtQuery() {
		t.Fatal("查詢當天（台北 10/7）在停業期間內")
	}
	later := time.Date(2026, 11, 7, 3, 0, 0, 0, time.UTC)
	m.got.RegistrationCheck.QueriedAt = &later
	resp, _ = newTestAdmin(m).GetKYCApplication(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.GetKYCApplicationRequest{Id: m.got.ID.String()}))
	if resp.Msg.GetApplication().GetRegistrationCheck().GetRegistration().GetSuspendedAtQuery() {
		t.Fatal("期間結束之後的查詢不在停業期間內")
	}
}

func TestGetKYCApplicationCarriesTheActionAvailabilities(t *testing.T) {
	m := &adminKYCModule{got: adminApplication()}
	h := newTestAdmin(m)
	read := func() *adminpb.KYCApplication {
		t.Helper()
		resp, err := h.GetKYCApplication(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.GetKYCApplicationRequest{Id: m.got.ID.String()}))
		if err != nil {
			t.Fatal(err)
		}
		return resp.Msg.GetApplication()
	}
	a := read()
	if !a.GetCanApprove() || !a.GetCanReject() || !a.GetCanRequeryRegistration() || len(a.GetApproveUnavailabilities()) != 0 {
		t.Fatalf("沒有原因就是可以：%v", a)
	}
	m.got.ApproveUnavailable = []model.StoreActionUnavailableReason{model.StoreReasonStoreClosed}
	m.got.RejectUnavailable = []model.StoreActionUnavailableReason{model.StoreReasonStoreClosed}
	m.got.RequeryUnavailable = []model.StoreActionUnavailableReason{model.StoreReasonKYCNotBusiness, model.StoreReasonStoreClosed}
	a = read()
	closed := "店家已關閉，這份商家認證申請暫停審核，店家恢復營業後才能審核或重新查詢。"
	if a.GetCanApprove() || a.GetCanReject() || a.GetCanRequeryRegistration() ||
		len(a.GetApproveUnavailabilities()) != 1 || a.GetApproveUnavailabilities()[0].GetReason() != adminpb.StoreActionUnavailableReason_STORE_ACTION_UNAVAILABLE_REASON_STORE_CLOSED ||
		a.GetApproveUnavailabilities()[0].GetMessage().GetMessage() != closed || a.GetRejectUnavailabilities()[0].GetMessage().GetMessage() != closed ||
		len(a.GetRequeryRegistrationUnavailabilities()) != 2 || a.GetRequeryRegistrationUnavailabilities()[0].GetMessage().GetMessage() != "只有公司型的申請有登記資料可以查詢。" ||
		a.GetRequeryRegistrationUnavailabilities()[1].GetMessage().GetMessage() != closed {
		t.Fatalf("approve=%v reject=%v requery=%v", a.GetApproveUnavailabilities(), a.GetRejectUnavailabilities(), a.GetRequeryRegistrationUnavailabilities())
	}
	m.got.ApproveUnavailable = []model.StoreActionUnavailableReason{model.StoreReasonAccountSuspended}
	m.got.RejectUnavailable = nil
	a = read()
	if a.GetCanApprove() || !a.GetCanReject() || a.GetApproveUnavailabilities()[0].GetMessage().GetMessage() != "帳號停權中，停權解除之後才能核准商家認證。" {
		t.Fatalf("approve=%v reject=%v", a.GetApproveUnavailabilities(), a.GetRejectUnavailabilities())
	}
}
