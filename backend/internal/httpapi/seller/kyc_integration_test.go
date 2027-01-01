//go:build integration

package seller_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	adminmoderationconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1/moderationv1alpha1connect"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1alpha1"
	adminsellerconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1alpha1/sellerv1alpha1connect"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	sellerconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpsellerpkg "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

const testTaxID = "33330333"

var draftPaths = []string{"individual", "product_type", "website_url"}

func (f *fixture) documentTokens(t *testing.T, names ...string) []string {
	t.Helper()
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = f.document(t, f.accountID, name).Token
	}
	return out
}

func completeDraft() *pb.SaveKYCDraftRequest {
	return &pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{
			Subject:     &pb.KYCApplication_Individual{Individual: &pb.IndividualKYC{}},
			ProductType: "蔬果", WebsiteUrl: "https://farm.example.com",
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: draftPaths},
	}
}

func companyDraftRequest(taxID string) *pb.SaveKYCDraftRequest {
	return &pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{
			Subject:     &pb.KYCApplication_Business{Business: &pb.BusinessKYC{CompanyName: "範例小農有限公司", TaxId: taxID}},
			ProductType: "蔬果",
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"business.company_name", "business.tax_id", "product_type"}},
	}
}

func saveDraft(t *testing.T, c sellerconnect.SellerAppServiceClient, req *pb.SaveKYCDraftRequest) *pb.KYCApplication {
	t.Helper()
	resp, err := c.SaveKYCDraft(context.Background(), connect.NewRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	return resp.Msg.GetApplication()
}

func detailTypes(t *testing.T, err error) []string {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatalf("not a connect error: %v", err)
	}
	var out []string
	for _, d := range ce.Details() {
		out = append(out, d.Type())
	}
	return out
}

func hasRetryInfo(t *testing.T, err error) bool {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) {
		return false
	}
	for _, d := range ce.Details() {
		v, e := d.Value()
		if e != nil {
			t.Fatal(e)
		}
		if info, ok := v.(*errdetails.RetryInfo); ok && info.GetRetryDelay().AsDuration() > 0 {
			return true
		}
	}
	return false
}

func TestKYCDraftSubmitAndCancel(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.applyComplete(t, f.app)
	_, err := f.app.GetMyKYC(ctx, connect.NewRequest(&pb.GetMyKYCRequest{}))
	wantCode(t, err, connect.CodeNotFound, "")

	created := saveDraft(t, f.app, completeDraft())
	if created.GetId() == "" || created.GetStatus() != pb.KYCStatus_KYC_STATUS_DRAFT || created.GetEtag() == "" || created.GetIndividual() == nil ||
		created.GetProductType() != "蔬果" || created.GetWebsiteUrl() != "https://farm.example.com" {
		t.Fatalf("created=%v", created)
	}
	got, err := f.app.GetMyKYC(ctx, connect.NewRequest(&pb.GetMyKYCRequest{}))
	if err != nil || got.Msg.GetApplication().GetId() != created.GetId() || got.Msg.GetApplication().GetEtag() != created.GetEtag() {
		t.Fatalf("got=%v err=%v", got, err)
	}

	_, err = f.app.SaveKYCDraft(ctx, connect.NewRequest(completeDraft()))
	wantCode(t, err, connect.CodeAlreadyExists, "VERSION_CONFLICT")

	updated := saveDraft(t, f.app, &pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{Etag: created.GetEtag(), ProductType: "水果", WebsiteUrl: "https://不在-mask.example.com"},
		UpdateMask:  &fieldmaskpb.FieldMask{Paths: []string{"product_type"}},
	})
	if updated.GetProductType() != "水果" || updated.GetWebsiteUrl() != "https://farm.example.com" || updated.GetEtag() == created.GetEtag() {
		t.Fatalf("updated=%v", updated)
	}
	cleared := saveDraft(t, f.app, &pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{Etag: updated.GetEtag()}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"website_url"}},
	})
	if cleared.GetWebsiteUrl() != "" || cleared.GetProductType() != "水果" {
		t.Fatalf("cleared=%v", cleared)
	}
	_, err = f.app.SaveKYCDraft(ctx, connect.NewRequest(&pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{Etag: created.GetEtag(), ProductType: "過期的"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"product_type"}},
	}))
	wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")

	_, err = f.app.SaveKYCDraft(ctx, connect.NewRequest(&pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{Etag: cleared.GetEtag(), WebsiteUrl: "ftp://x", ProductType: "不該寫入"},
		UpdateMask:  &fieldmaskpb.FieldMask{Paths: []string{"website_url", "product_type"}},
	}))
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "application.website_url" {
		t.Fatalf("field=%q", field)
	}
	if got, _ := f.app.GetMyKYC(ctx, connect.NewRequest(&pb.GetMyKYCRequest{})); got.Msg.GetApplication().GetProductType() != "水果" {
		t.Fatalf("不合法的請求留下了部分寫入：%v", got)
	}

	restored := cleared
	submitted, err := f.app.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{Etag: restored.GetEtag(), AcceptedAgreements: kycAgreementsPB()}))
	if err != nil || submitted.Msg.GetApplication().GetStatus() != pb.KYCStatus_KYC_STATUS_SUBMITTED || submitted.Msg.GetApplication().GetSubmitTime() == nil {
		t.Fatalf("submitted=%v err=%v", submitted, err)
	}
	_, err = f.app.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{}))
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "etag" {
		t.Fatalf("field=%q", field)
	}

	cancelled, err := f.app.CancelKYC(ctx, connect.NewRequest(&pb.CancelKYCRequest{Etag: submitted.Msg.GetApplication().GetEtag(), Reason: "改天再填"}))
	if err != nil || cancelled.Msg.GetApplication().GetStatus() != pb.KYCStatus_KYC_STATUS_CANCELLED {
		t.Fatalf("cancelled=%v err=%v", cancelled, err)
	}
	_, err = f.app.GetMyKYC(ctx, connect.NewRequest(&pb.GetMyKYCRequest{}))
	wantCode(t, err, connect.CodeNotFound, "")
}

func TestKYCFollowsTheDeclaredCapabilities(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, err := f.other.GetMyKYC(ctx, connect.NewRequest(&pb.GetMyKYCRequest{}))
	wantCode(t, err, connect.CodeNotFound, "")
	_, err = f.other.SaveKYCDraft(ctx, connect.NewRequest(completeDraft()))
	wantCode(t, err, connect.CodeNotFound, "")
	_, err = f.other.LookupBusinessRegistration(ctx, connect.NewRequest(&pb.LookupBusinessRegistrationRequest{TaxId: "33330333"}))
	wantCode(t, err, connect.CodeNotFound, "")

	f.applyComplete(t, f.app)
	draft := saveDraft(t, f.app, completeDraft())
	f.suspendStore(t, f.storeID(t))
	if _, err := f.app.GetMyKYC(ctx, connect.NewRequest(&pb.GetMyKYCRequest{})); err != nil {
		t.Fatal(err)
	}
	_, err = f.app.SaveKYCDraft(ctx, connect.NewRequest(&pb.SaveKYCDraftRequest{Application: &pb.KYCApplication{Etag: draft.GetEtag(), ProductType: "x"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"product_type"}}}))
	wantCode(t, err, connect.CodePermissionDenied, "SELLER_SUSPENDED")
	_, err = f.app.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{Etag: draft.GetEtag(), AcceptedAgreements: kycAgreementsPB()}))
	wantCode(t, err, connect.CodePermissionDenied, "SELLER_SUSPENDED")
	_, err = f.app.CancelKYC(ctx, connect.NewRequest(&pb.CancelKYCRequest{Etag: draft.GetEtag()}))
	wantCode(t, err, connect.CodePermissionDenied, "SELLER_SUSPENDED")
	_, err = f.app.LookupBusinessRegistration(ctx, connect.NewRequest(&pb.LookupBusinessRegistrationRequest{TaxId: "33330333"}))
	wantCode(t, err, connect.CodePermissionDenied, "SELLER_SUSPENDED")
}

func TestSubmitKYCIdentityConflictIsGeneric(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.applyComplete(t, f.other)
	theirs := saveDraft(t, f.other, companyDraftRequest(testTaxID))
	if _, err := f.other.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{Etag: theirs.GetEtag(), AcceptedAgreements: kycAgreementsPB()})); err != nil {
		t.Fatal(err)
	}
	theirStore, err := f.module.CurrentStore(ctx, f.otherID)
	if err != nil {
		t.Fatal(err)
	}
	f.suspendStore(t, theirStore.StoreID)

	f.applyComplete(t, f.app)
	mine := saveDraft(t, f.app, companyDraftRequest(testTaxID))
	_, err = f.app.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{Etag: mine.GetEtag(), AcceptedAgreements: kycAgreementsPB()}))
	wantCode(t, err, connect.CodeFailedPrecondition, "")
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatal(err)
	}
	if got := detailTypes(t, err); len(got) != 1 || got[0] != "google.rpc.LocalizedMessage" {
		t.Fatalf("details=%v", got)
	}
	if errsentence.Of(ce) != "無法通過認證，請聯絡客服" {
		t.Fatalf("message=%q sentence=%q", ce.Message(), errsentence.Of(ce))
	}
	for _, leak := range []string{testTaxID, "身分證", "統編", "停權", strconv.FormatInt(f.otherID, 10)} {
		if strings.Contains(ce.Error(), leak) || strings.Contains(errsentence.Of(ce), leak) {
			t.Fatalf("錯誤洩漏了 %q：%v", leak, ce)
		}
	}
	if got, _ := f.app.GetMyKYC(ctx, connect.NewRequest(&pb.GetMyKYCRequest{})); got.Msg.GetApplication().GetStatus() != pb.KYCStatus_KYC_STATUS_DRAFT {
		t.Fatalf("身分比對失敗的申請不該被送出：%v", got)
	}
}

func TestSubmitKYCAgreementErrorsReachTheClient(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.applyComplete(t, f.app)
	draft := saveDraft(t, f.app, completeDraft())
	outdated := kycAgreementsPB()
	outdated[0].Version = "2026-01-01"
	_, err := f.app.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{Etag: draft.GetEtag(), AcceptedAgreements: outdated}))
	wantCode(t, err, connect.CodeFailedPrecondition, "AGREEMENT_OUTDATED")
	for name, in := range map[string][]*pb.AgreementAcceptance{"沒有": nil, "開店的種類": pbAcceptances(seller.CurrentApplyAcceptances())} {
		_, err = f.app.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{Etag: draft.GetEtag(), AcceptedAgreements: in}))
		if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "accepted_agreements" {
			t.Fatalf("%s：field=%q", name, field)
		}
	}
	submitted, err := f.app.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{Etag: draft.GetEtag(), AcceptedAgreements: kycAgreementsPB()}))
	if err != nil || submitted.Msg.GetApplication().GetStatus() != pb.KYCStatus_KYC_STATUS_SUBMITTED {
		t.Fatalf("submitted=%v err=%v", submitted, err)
	}
}

func TestSubmitKYCIsRateLimitedPerAccount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.applyComplete(t, f.app)
	draft := saveDraft(t, f.app, completeDraft())
	stale := &pb.SubmitKYCRequest{Etag: "99", AcceptedAgreements: kycAgreementsPB()}
	for i := range 5 {
		_, err := f.app.SubmitKYC(ctx, connect.NewRequest(stale))
		wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")
		if i == 4 {
			break
		}
	}
	_, err := f.app.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{Etag: draft.GetEtag(), AcceptedAgreements: kycAgreementsPB()}))
	wantCode(t, err, connect.CodeResourceExhausted, "")
	if !hasRetryInfo(t, err) {
		t.Fatalf("沒有 RetryInfo：%v", err)
	}
	if got, _ := f.app.GetMyKYC(ctx, connect.NewRequest(&pb.GetMyKYCRequest{})); got.Msg.GetApplication().GetStatus() != pb.KYCStatus_KYC_STATUS_DRAFT {
		t.Fatalf("超過額度的請求不該到達模組：%v", got)
	}
	f.applyComplete(t, f.other)
	theirs := saveDraft(t, f.other, completeDraft())
	if _, err := f.other.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{Etag: theirs.GetEtag(), AcceptedAgreements: kycAgreementsPB()})); err != nil {
		t.Fatalf("別的帳號被限流：%v", err)
	}
}

func TestLookupBusinessRegistration(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.applyComplete(t, f.app)
	lookup := func() (*pb.LookupBusinessRegistrationResponse, error) {
		resp, err := f.app.LookupBusinessRegistration(ctx, connect.NewRequest(&pb.LookupBusinessRegistrationRequest{TaxId: "33330333"}))
		if err != nil {
			return nil, err
		}
		return resp.Msg, nil
	}
	f.registry.Found(gcis.Registration{
		TaxID: "33330333", Name: "某某有限公司", Address: "臺北市中正區重慶南路一段1號", OrganizationType: "有限公司",
		SetupDate: time.Date(1987, 2, 21, 0, 0, 0, 0, time.UTC),
	})
	resp, err := lookup()
	if err != nil || resp.GetRegistration().GetName() != "某某有限公司" || resp.GetRegistration().GetPostalAddress().GetLocality() != "63000050" || resp.GetRegistration().GetSetupDate().GetYear() != 1987 {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
	f.registry.NotFound()
	if resp, err := lookup(); err != nil || resp.GetRegistration() != nil {
		t.Fatalf("查無：resp=%v err=%v", resp, err)
	}
	f.registry.Down()
	_, err = lookup()
	wantCode(t, err, connect.CodeUnavailable, "")
	f.registry.NotFound()
	callsBefore := f.registry.Calls()
	for _, bad := range []string{"abc", "12345678"} {
		_, err = f.app.LookupBusinessRegistration(ctx, connect.NewRequest(&pb.LookupBusinessRegistrationRequest{TaxId: bad}))
		if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "tax_id" {
			t.Fatalf("field=%q", field)
		}
	}
	if f.registry.Calls() != callsBefore {
		t.Fatalf("格式或檢查碼不合的統編查了資料來源：%d 次", f.registry.Calls()-callsBefore)
	}
	for range 5 {
		if _, err := lookup(); err != nil {
			t.Fatal(err)
		}
	}
	_, err = lookup()
	wantCode(t, err, connect.CodeResourceExhausted, "")
	if !hasRetryInfo(t, err) {
		t.Fatalf("沒有 RetryInfo：%v", err)
	}
}

func TestApprovedKYCCannotBeResubmittedAndStoreContactUpdate(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.applyComplete(t, f.app)
	draft := saveDraft(t, f.app, completeDraft())
	submitted, err := f.app.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{Etag: draft.GetEtag(), AcceptedAgreements: kycAgreementsPB()}))
	if err != nil {
		t.Fatal(err)
	}
	version, err := strconv.ParseInt(submitted.Msg.GetApplication().GetEtag(), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.module.ApproveKYC(ctx, seller.ApproveKYCInput{
		ApplicationID: uuid.MustParse(submitted.Msg.GetApplication().GetId()), ExpectedVersion: version, AdminID: idfixture.Admin(9),
	}); err != nil {
		t.Fatal(err)
	}

	got, err := f.app.GetMyKYC(ctx, connect.NewRequest(&pb.GetMyKYCRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Msg.GetApplication().GetStatus() != pb.KYCStatus_KYC_STATUS_APPROVED {
		t.Fatalf("status=%v", got.Msg.GetApplication().GetStatus())
	}
	approvedEtag := got.Msg.GetApplication().GetEtag()
	_, err = f.app.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{Etag: approvedEtag, AcceptedAgreements: kycAgreementsPB()}))
	wantCode(t, err, connect.CodeFailedPrecondition, "")
	_, err = f.app.SaveKYCDraft(ctx, connect.NewRequest(&pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{Etag: approvedEtag, ProductType: "水果"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"product_type"}},
	}))
	wantCode(t, err, connect.CodeFailedPrecondition, "")
	if again, err := f.app.GetMyKYC(ctx, connect.NewRequest(&pb.GetMyKYCRequest{})); err != nil || again.Msg.GetApplication().GetStatus() != pb.KYCStatus_KYC_STATUS_APPROVED ||
		again.Msg.GetApplication().GetEtag() != approvedEtag {
		t.Fatalf("被擋下的寫入不該改動申請：%v err=%v", again, err)
	}

	store := f.get(t).GetStore()
	updated, err := f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store:      &pb.Store{Etag: store.GetEtag(), ContactName: "新的聯絡人", ContactPhone: "0223456789"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"contact_name", "contact_phone"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	after := updated.Msg.GetStore()
	if after.GetContactName() != "新的聯絡人" || after.GetContactPhone() != "0223456789" || after.GetContactMobile() != "0912345678" ||
		after.GetSupportEmail() != "owner@example.com" || after.GetEtag() == store.GetEtag() {
		t.Fatalf("after=%v", after)
	}
	_, err = f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store: &pb.Store{Etag: store.GetEtag(), ContactName: "過期的"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"contact_name"}},
	}))
	wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	for field, in := range map[string]*pb.Store{
		"store.contact_mobile": {ContactMobile: "123"}, "store.support_email": {SupportEmail: "not-an-email"},
		"store.contact_name": {ContactName: strings.Repeat("字", 51)},
	} {
		in.Etag = after.GetEtag()
		path := strings.TrimPrefix(field, "store.")
		_, err = f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(), Store: in, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{path}}}))
		if got := wantCode(t, err, connect.CodeInvalidArgument, ""); got != field {
			t.Fatalf("%s：field=%q", field, got)
		}
	}

	_, err = f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store: &pb.Store{Etag: after.GetEtag()}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"support_email"}},
	}))
	if got := wantCode(t, err, connect.CodeInvalidArgument, ""); got != "store.support_email" {
		t.Fatalf("清客服信箱：field=%q", got)
	}
	cleared, err := f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store: &pb.Store{Etag: after.GetEtag()}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"contact_name", "contact_mobile"}},
	}))
	if err != nil {
		t.Fatalf("已核准時清聯絡人姓名與手機：%v", err)
	}
	if c := cleared.Msg.GetStore(); c.GetContactName() != "" || c.GetContactMobile() != "" || c.GetSupportEmail() != "owner@example.com" {
		t.Fatalf("cleared=%v", c)
	}

	f.suspendStore(t, f.storeID(t))
	if _, err := f.app.GetMyKYC(ctx, connect.NewRequest(&pb.GetMyKYCRequest{})); err != nil {
		t.Fatalf("停權時讀自己的申請：%v", err)
	}
	_, err = f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store: &pb.Store{Etag: cleared.Msg.GetStore().GetEtag(), ContactName: "停權中"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"contact_name"}},
	}))
	wantCode(t, err, connect.CodePermissionDenied, "SELLER_SUSPENDED")
}

func (f *fixture) suspendStore(t *testing.T, storeID int64) moderation.Measure {
	t.Helper()
	review := time.Now().Add(7 * 24 * time.Hour)
	res, err := f.moderation.CreateMeasure(context.Background(), moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(1), StoreID: storeID, Kind: moderation.MeasureSuspension, Statement: "疑似詐欺", Note: "內部紀錄", ReviewBy: &review,
		Risk: &moderation.RiskBasis{Ground: seller.RiskFraud},
	})
	if err != nil {
		t.Fatal(err)
	}
	return res.Measure
}

func (f *fixture) createMeasure(t *testing.T, kind moderation.MeasureKind) string {
	t.Helper()
	in := moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(1), StoreID: f.storeID(t), Kind: kind, Statement: "商品說明不實", Note: "內部紀錄",
		Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.MisleadingInfo, Severity: moderation.SeverityLow}},
	}
	if kind == moderation.MeasureSuspension {
		ends := time.Now().Add(7 * 24 * time.Hour)
		in.EndsAt = &ends
	}
	res, err := f.moderation.CreateMeasure(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return res.Measure.ID.String()
}

func TestAnAccountWithNoOpenStoreCanListGetAndAppealItsOwnMeasures(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.applyComplete(t, f.app)
	id := f.createMeasure(t, moderation.MeasureWarning)
	storeID := f.storeID(t)
	if _, err := f.app.CloseMyStore(ctx, connect.NewRequest(&pb.CloseMyStoreRequest{})); err != nil {
		t.Fatal(err)
	}
	if err := sellerfixture.Finish(ctx, f.db, f.module, storeID); err != nil {
		t.Fatal(err)
	}
	if f.isSeller(t) {
		t.Fatal("前提：關店後帳號不該還是賣家")
	}
	_, err := f.app.GetMyStore(ctx, connect.NewRequest(&pb.GetMyStoreRequest{}))
	wantCode(t, err, connect.CodeNotFound, "")

	list, err := f.app.ListMyMeasures(ctx, connect.NewRequest(&pb.ListMyMeasuresRequest{}))
	if err != nil || len(list.Msg.GetMeasures()) != 1 || list.Msg.GetMeasures()[0].GetId() != id || list.Msg.GetMeasures()[0].GetStatement() != "商品說明不實" ||
		list.Msg.GetMeasures()[0].GetState() != modsharedpb.MeasureState_MEASURE_STATE_ISSUED || !list.Msg.GetMeasures()[0].GetCanAppeal() {
		t.Fatalf("list=%v err=%v", list, err)
	}
	got, err := f.app.GetMyMeasure(ctx, connect.NewRequest(&pb.GetMyMeasureRequest{MeasureId: id}))
	if err != nil || len(got.Msg.GetMeasure().GetRequests()) != 0 || got.Msg.GetMeasure().GetState() != modsharedpb.MeasureState_MEASURE_STATE_ISSUED {
		t.Fatalf("got=%v err=%v", got, err)
	}

	otherList, err := f.other.ListMyMeasures(ctx, connect.NewRequest(&pb.ListMyMeasuresRequest{}))
	if err != nil || len(otherList.Msg.GetMeasures()) != 0 {
		t.Fatalf("別的帳號看到了措施：%v err=%v", otherList, err)
	}
	_, theirRead := f.other.GetMyMeasure(ctx, connect.NewRequest(&pb.GetMyMeasureRequest{MeasureId: id}))
	wantCode(t, theirRead, connect.CodeNotFound, "")
	_, theirAppeal := f.other.SubmitAppeal(ctx, connect.NewRequest(&pb.SubmitAppealRequest{MeasureId: id, Etag: got.Msg.GetMeasure().GetEtag(), Reason: "借來的申訴"}))
	wantCode(t, theirAppeal, connect.CodeNotFound, "")
	_, missing := f.other.GetMyMeasure(ctx, connect.NewRequest(&pb.GetMyMeasureRequest{MeasureId: uuid.NewV7().String()}))
	wantCode(t, missing, connect.CodeNotFound, "")
	var theirs, absent *connect.Error
	if !errors.As(theirRead, &theirs) || !errors.As(missing, &absent) || theirs.Message() != absent.Message() || errsentence.Of(theirs) != errsentence.Of(absent) || len(theirs.Details()) != len(absent.Details()) {
		t.Fatalf("別人的措施與不存在的措施回應不同：%v / %v", theirRead, missing)
	}

	_, err = f.app.SubmitAppeal(ctx, connect.NewRequest(&pb.SubmitAppealRequest{MeasureId: id, Etag: got.Msg.GetMeasure().GetEtag(), Reason: "x", EvidenceStagedTokens: []string{f.document(t, f.accountID, "evidence").Token, f.uploads.Expired(t, media.Uploader{AccountID: f.accountID}, "expired-1").Token}}))
	wantCode(t, err, connect.CodeInvalidArgument, "")
	if fields := badRequestFields(t, err); !slices.Equal(fields, []string{"evidence_staged_tokens[1]"}) {
		t.Fatalf("fields=%v", fields)
	}
	_, err = f.app.SubmitAppeal(ctx, connect.NewRequest(&pb.SubmitAppealRequest{MeasureId: id, Etag: got.Msg.GetMeasure().GetEtag(), Reason: "x", EvidenceStagedTokens: f.documentTokens(t, "1", "2", "3", "4", "5", "6")}))
	if fields := badRequestFields(t, err); !slices.Equal(fields, []string{"evidence_staged_tokens"}) {
		t.Fatalf("fields=%v", fields)
	}
	appealed, err := f.app.SubmitAppeal(ctx, connect.NewRequest(&pb.SubmitAppealRequest{MeasureId: id, Etag: got.Msg.GetMeasure().GetEtag(), Reason: "我已經下架該商品", EvidenceStagedTokens: []string{f.document(t, f.accountID, "evidence").Token}}))
	if err != nil {
		t.Fatal(err)
	}
	a := appealed.Msg.GetMeasure().GetRequests()[0]
	if a.GetKind() != modsharedpb.MeasureRequestKind_MEASURE_REQUEST_KIND_APPEAL || a.GetState() != modsharedpb.MeasureRequestState_MEASURE_REQUEST_STATE_PENDING || a.GetReason() != "我已經下架該商品" || a.GetSubmitTime() == nil || appealed.Msg.GetMeasure().GetCanAppeal() {
		t.Fatalf("appeal=%v", a)
	}
	_, err = f.app.SubmitAppeal(ctx, connect.NewRequest(&pb.SubmitAppealRequest{MeasureId: id, Etag: appealed.Msg.GetMeasure().GetEtag(), Reason: "再申訴一次"}))
	wantCode(t, err, connect.CodeFailedPrecondition, "")
	_, err = f.app.SubmitAppeal(ctx, connect.NewRequest(&pb.SubmitAppealRequest{MeasureId: id, Etag: appealed.Msg.GetMeasure().GetEtag(), Reason: ""}))
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "reason" && field != "" {
		t.Fatalf("field=%q", field)
	}
}

func TestASuspendedSellerCanStillAppeal(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	created := f.apply(t)
	id := f.createMeasure(t, moderation.MeasureSuspension)
	_, err := f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store: &pb.Store{StoreName: "x", Etag: created.GetEtag()}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"store_name"}},
	}))
	wantCode(t, err, connect.CodePermissionDenied, "SELLER_SUSPENDED")
	store, err := f.app.GetMyStore(ctx, connect.NewRequest(&pb.GetMyStoreRequest{}))
	if err != nil || !store.Msg.GetSuspended() {
		t.Fatalf("suspended=%v err=%v", store.Msg.GetSuspended(), err)
	}
	active, err := f.app.ListMyMeasures(ctx, connect.NewRequest(&pb.ListMyMeasuresRequest{State: modsharedpb.MeasureState_MEASURE_STATE_ACTIVE}))
	if err != nil || len(active.Msg.GetMeasures()) != 1 || active.Msg.GetMeasures()[0].GetId() != id || active.Msg.GetMeasures()[0].GetPeriod().GetEndTime() == nil {
		t.Fatalf("active=%v err=%v", active, err)
	}
	got, err := f.app.GetMyMeasure(ctx, connect.NewRequest(&pb.GetMyMeasureRequest{MeasureId: id}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.SubmitAppeal(ctx, connect.NewRequest(&pb.SubmitAppealRequest{MeasureId: id, Etag: got.Msg.GetMeasure().GetEtag(), Reason: "誤判"})); err != nil {
		t.Fatal(err)
	}
}

func TestAppealAndGovernanceCommandsCarryTheMeasureEtag(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.applyComplete(t, f.app)
	id := f.createMeasure(t, moderation.MeasureSuspension)
	measureID, err := uuid.Parse(id)
	if err != nil {
		t.Fatal(err)
	}
	read := func() *pb.Measure {
		t.Helper()
		got, err := f.app.GetMyMeasure(ctx, connect.NewRequest(&pb.GetMyMeasureRequest{MeasureId: id}))
		if err != nil {
			t.Fatal(err)
		}
		return got.Msg.GetMeasure()
	}
	submit := func(etag string) (*connect.Response[pb.SubmitAppealResponse], error) {
		return f.app.SubmitAppeal(ctx, connect.NewRequest(&pb.SubmitAppealRequest{MeasureId: id, Etag: etag, Reason: "誤判"}))
	}
	first := read()
	if first.GetEtag() == "" {
		t.Fatal("賣家看到的措施沒有 etag")
	}

	_, err = submit("")
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "etag" {
		t.Fatalf("field=%q", field)
	}

	statement := "管理員改過的理由"
	admin0, err := f.moderation.Measure(ctx, measureID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.moderation.UpdateMeasure(ctx, moderation.UpdateMeasureInput{Action: "test", MeasureID: measureID, AdminID: idfixture.Admin(1), ExpectedVersion: admin0.Version, Statement: &statement}); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.GetEtag() == first.GetEtag() || got.GetStatement() != statement {
		t.Fatalf("修改之後 etag 必須變：%v", got)
	}
	_, err = submit(first.GetEtag())
	wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	if len(read().GetRequests()) != 0 {
		t.Fatal("過時的 etag 不能寫入申訴")
	}

	current := read().GetEtag()
	appealed, err := submit(current)
	if err != nil {
		t.Fatal(err)
	}
	_, err = submit(current)
	wantCode(t, err, connect.CodeFailedPrecondition, "")
	if read().GetEtag() != appealed.Msg.GetMeasure().GetEtag() {
		t.Fatal("申訴重送不能寫入")
	}

	characterize.GrantAdminOwner(t, f.id, f.adminTok)
	gov := adminmoderationconnect.NewModerationAdminServiceClient(f.http, f.base, clientOptions(f.adminTok)...)
	decide := func(etag string) (*connect.Response[modpb.DecideAppealResponse], error) {
		return gov.DecideAppeal(ctx, connect.NewRequest(&modpb.DecideAppealRequest{
			RequestId: appealed.Msg.GetMeasure().GetRequests()[0].GetId(), Etag: etag, Decision: modsharedpb.MeasureRequestState_MEASURE_REQUEST_STATE_REJECTED, Reason: "證據不足",
		}))
	}
	_, err = decide("")
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "etag" {
		t.Fatalf("field=%q", field)
	}
	stored, err := f.moderation.Measure(ctx, measureID)
	if err != nil {
		t.Fatal(err)
	}
	staleAdmin := rpc.Etag(stored.Version)
	shorter := stored.EndsAt.Add(-24 * time.Hour)
	if _, err := f.moderation.UpdateMeasure(ctx, moderation.UpdateMeasureInput{Action: "test", MeasureID: measureID, AdminID: idfixture.Admin(1), ExpectedVersion: stored.Version, ChangeEndsAt: true, EndsAt: &shorter}); err != nil {
		t.Fatal(err)
	}
	_, err = decide(staleAdmin)
	wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	fresh := rpc.Etag(stored.Version + 1)
	decided, err := decide(fresh)
	if err != nil {
		t.Fatal(err)
	}
	_, err = decide(fresh)
	wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	if got := read(); got.GetRequests()[0].GetState() != modsharedpb.MeasureRequestState_MEASURE_REQUEST_STATE_REJECTED {
		t.Fatalf("read=%v", got)
	}
	afterDecide := decided.Msg.GetMeasure().GetEtag()

	revoke := func(etag string) (*connect.Response[modpb.RevokeMeasureResponse], error) {
		return gov.RevokeMeasure(ctx, connect.NewRequest(&modpb.RevokeMeasureRequest{
			Id: id, Etag: etag, Reason: modpb.AdminRevokeReason_ADMIN_REVOKE_REASON_ADMIN_CORRECTION,
		}))
	}
	_, err = revoke("")
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "etag" {
		t.Fatalf("field=%q", field)
	}
	_, err = revoke(fresh)
	wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	revoked, err := revoke(afterDecide)
	if err != nil {
		t.Fatal(err)
	}
	_, err = revoke(afterDecide)
	wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	if read().GetState() != modsharedpb.MeasureState_MEASURE_STATE_REVOKED || revoked.Msg.GetMeasure().GetState() != modsharedpb.MeasureState_MEASURE_STATE_REVOKED {
		t.Fatal("撤銷重送不能寫入")
	}
}

func badRequestFields(t *testing.T, err error) []string {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatalf("not a connect error: %v", err)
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
	slices.Sort(out)
	return out
}

func TestSubmitKYCReportsEveryMissingItemAsAFieldViolation(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.apply(t)
	individual := saveDraft(t, f.app, &pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{Subject: &pb.KYCApplication_Individual{Individual: &pb.IndividualKYC{}}},
		UpdateMask:  &fieldmaskpb.FieldMask{Paths: []string{"individual"}},
	})
	_, err := f.app.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{Etag: individual.GetEtag(), AcceptedAgreements: kycAgreementsPB()}))
	wantStore := []string{"store.support_email"}
	wantCode(t, err, connect.CodeFailedPrecondition, "")
	if got := badRequestFields(t, err); len(got) != 0 {
		t.Fatalf("店家資料缺項不該帶欄位違規：%v", got)
	}
	if got := missingPaths(individual); len(got) != 0 {
		t.Fatalf("個人賣家的 missing_fields=%v，預期空", got)
	}
	if got := missingStorePaths(individual); !slices.Equal(got, wantStore) {
		t.Fatalf("missing_store_fields 與送出的結果不一致：got=%v want=%v", got, wantStore)
	}
	if mine, err := f.app.GetMyKYC(ctx, connect.NewRequest(&pb.GetMyKYCRequest{})); err != nil || len(missingPaths(mine.Msg.GetApplication())) != 0 ||
		!slices.Equal(missingStorePaths(mine.Msg.GetApplication()), wantStore) {
		t.Fatalf("GetMyKYC：err=%v mine=%v", err, mine)
	}
	filled := f.fillContact(t, f.app)
	if got := missingStorePaths(saveDraft(t, f.app, &pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{Etag: individual.GetEtag()}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"product_type"}},
	})); len(got) != 0 || filled.GetContactName() == "" {
		t.Fatalf("補齊聯絡資料之後 missing_store_fields=%v store=%v", got, filled)
	}

	f.applyComplete(t, f.other)
	company := saveDraft(t, f.other, &pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{Subject: &pb.KYCApplication_Business{Business: &pb.BusinessKYC{}}},
		UpdateMask:  &fieldmaskpb.FieldMask{Paths: []string{"business"}},
	})
	_, err = f.other.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{Etag: company.GetEtag(), AcceptedAgreements: kycAgreementsPB()}))
	wantCode(t, err, connect.CodeInvalidArgument, "")
	got := badRequestFields(t, err)
	for _, field := range []string{"business.company_name", "business.tax_id"} {
		if !slices.Contains(got, field) {
			t.Fatalf("企業賣家缺少的欄位沒有 %s：%v", field, got)
		}
	}
	for _, absent := range []string{"individual.id_card_no", "business.rep_id_card_no", "real_name", "bank_account", "id_card_front", "bank_book"} {
		if slices.Contains(got, absent) {
			t.Fatalf("送出不再要求 %s：%v", absent, got)
		}
	}
	if !slices.Equal(missingPaths(company), got) {
		t.Fatalf("企業賣家的 missing_fields 與送出的違規不一致：%v / %v", missingPaths(company), got)
	}
}

func missingStorePaths(a *pb.KYCApplication) []string {
	var out []string
	for _, f := range a.GetMissingStoreFields() {
		out = append(out, "store."+strings.ToLower(strings.TrimPrefix(pb.StoreField_name[int32(f)], "STORE_FIELD_")))
	}
	slices.Sort(out)
	return out
}

func missingPaths(a *pb.KYCApplication) []string {
	var out []string
	for _, f := range a.GetMissingFields() {
		name := strings.ToLower(strings.TrimPrefix(pb.KYCField_name[int32(f)], "KYC_FIELD_"))
		for _, branch := range []string{"individual_", "business_"} {
			if strings.HasPrefix(name, branch) {
				name = strings.TrimSuffix(branch, "_") + "." + strings.TrimPrefix(name, branch)
			}
		}
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

func TestKYCDocumentsAreStateOverConnect(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.applyComplete(t, f.app)
	req := companyDraftRequest(testTaxID)
	req.Application.GetBusiness().CompanyDocuments = []*pb.KYCDocument{{StagedToken: f.document(t, f.accountID, "co1").Token}, {StagedToken: f.document(t, f.accountID, "co2").Token}}
	req.UpdateMask.Paths = append(req.UpdateMask.Paths, "business.company_documents")
	created := saveDraft(t, f.app, req)
	docs := created.GetBusiness().GetCompanyDocuments()
	if len(docs) != 2 || docs[0].GetAssetId() != f.document(t, f.accountID, "co1").AssetID.String() || docs[1].GetAssetId() != f.document(t, f.accountID, "co2").AssetID.String() {
		t.Fatalf("created documents=%v", docs)
	}
	next := saveDraft(t, f.app, &pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{
			Etag: created.GetEtag(),
			Subject: &pb.KYCApplication_Business{Business: &pb.BusinessKYC{
				CompanyDocuments: []*pb.KYCDocument{{StagedToken: f.document(t, f.accountID, "co3").Token}, {AssetId: docs[1].GetAssetId()}},
			}},
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"business.company_documents"}},
	})
	got := next.GetBusiness().GetCompanyDocuments()
	if len(got) != 2 || got[0].GetAssetId() != f.document(t, f.accountID, "co3").AssetID.String() || got[1].GetAssetId() != docs[1].GetAssetId() || got[0].GetStagedToken() != "" {
		t.Fatalf("documents=%v", got)
	}
	if got[0].GetDownloadUri() != "/api/files/seller/kyc/0" {
		t.Fatalf("download uri=%q", got[0].GetDownloadUri())
	}
	_, err := f.app.SaveKYCDraft(ctx, connect.NewRequest(&pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{Etag: next.GetEtag(), Subject: &pb.KYCApplication_Business{Business: &pb.BusinessKYC{CompanyDocuments: []*pb.KYCDocument{{AssetId: "asset-of-someone-else"}}}}},
		UpdateMask:  &fieldmaskpb.FieldMask{Paths: []string{"business.company_documents"}},
	}))
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "application.business.company_documents[0]" {
		t.Fatalf("field=%q", field)
	}
}

func TestSaveKYCDraftWildcardMaskOverConnect(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.applyComplete(t, f.app)
	req := completeDraft()
	req.UpdateMask = &fieldmaskpb.FieldMask{Paths: []string{"*"}}
	if got := saveDraft(t, f.app, req); got.GetIndividual() == nil || got.GetBusiness() != nil || got.GetProductType() != "蔬果" {
		t.Fatalf("個人賣家：%v", got)
	}
	f.applyComplete(t, f.other)
	company := saveDraft(t, f.other, &pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{
			ProductType: "蔬果",
			Subject: &pb.KYCApplication_Business{Business: &pb.BusinessKYC{
				CompanyName: "範例小農有限公司", TaxId: testTaxID, CompanyDocuments: []*pb.KYCDocument{{StagedToken: f.document(t, f.otherID, "co1").Token}},
			}},
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"*"}},
	})
	if company.GetBusiness().GetCompanyName() != "範例小農有限公司" || company.GetIndividual() != nil || len(company.GetBusiness().GetCompanyDocuments()) != 1 {
		t.Fatalf("企業賣家：%v", company)
	}
}

func TestDeclaredCapabilitiesMatchWhatTheModuleEnforces(t *testing.T) {
	t.Parallel()
	procedures := []string{
		sellerconnect.SellerAppServiceSaveKYCDraftProcedure, sellerconnect.SellerAppServiceGetMyKYCProcedure,
		sellerconnect.SellerAppServiceSubmitKYCProcedure, sellerconnect.SellerAppServiceCancelKYCProcedure,
	}
	for _, state := range []string{"active", "suspended", "pending deletion"} {
		t.Run(state, func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			f.applyComplete(t, f.app)
			draft := saveDraft(t, f.app, completeDraft())
			switch state {
			case "suspended":
				f.suspendStore(t, f.storeID(t))
			case "pending deletion":
				storeID := f.storeID(t)
				if err := f.inTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, storeID) }); err != nil {
					t.Fatal(err)
				}
			}
			current, err := f.module.CurrentStore(ctx, f.accountID)
			if err != nil {
				t.Fatal(err)
			}
			calls := map[string]func() error{
				sellerconnect.SellerAppServiceSaveKYCDraftProcedure: func() error {
					_, err := f.app.SaveKYCDraft(ctx, connect.NewRequest(&pb.SaveKYCDraftRequest{Application: &pb.KYCApplication{Etag: draft.GetEtag(), ProductType: "改"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"product_type"}}}))
					return err
				},
				sellerconnect.SellerAppServiceGetMyKYCProcedure: func() error {
					_, err := f.app.GetMyKYC(ctx, connect.NewRequest(&pb.GetMyKYCRequest{}))
					return err
				},
				sellerconnect.SellerAppServiceSubmitKYCProcedure: func() error {
					_, err := f.app.SubmitKYC(ctx, connect.NewRequest(&pb.SubmitKYCRequest{Etag: "99", AcceptedAgreements: kycAgreementsPB()}))
					return err
				},
				sellerconnect.SellerAppServiceCancelKYCProcedure: func() error {
					_, err := f.app.CancelKYC(ctx, connect.NewRequest(&pb.CancelKYCRequest{Etag: "99"}))
					return err
				},
			}
			for _, procedure := range procedures {
				capability, ok := httpsellerpkg.DeclaredCapability(procedure)
				if !ok {
					t.Fatalf("%s 沒有宣告能力", procedure)
				}
				err := calls[procedure]()
				denied := connect.CodeOf(err) == connect.CodePermissionDenied || (connect.CodeOf(err) == connect.CodeFailedPrecondition && errorReason(err) == "SELLER_REQUIREMENT_MISSING")
				if allowed := current.Can(capability); allowed && denied {
					t.Errorf("%s：宣告的能力 %s 在 %s 的狀態允許，卻被拒絕：%v", procedure, capability, state, err)
				} else if !allowed && !denied {
					t.Errorf("%s：宣告的能力 %s 在 %s 的狀態不允許，卻沒有被拒絕：%v", procedure, capability, state, err)
				}
			}
		})
	}
}

func TestSaveKYCDraftSwitchesTheSellerTypeAndValidatesTheTaxID(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.applyComplete(t, f.app)
	created := saveDraft(t, f.app, completeDraft())
	if created.GetIndividual() == nil || created.GetBusiness() != nil {
		t.Fatalf("created=%v", created)
	}
	bad := &pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{Etag: created.GetEtag(), Subject: &pb.KYCApplication_Business{Business: &pb.BusinessKYC{CompanyName: "某某有限公司", TaxId: "12345678"}}},
		UpdateMask:  &fieldmaskpb.FieldMask{Paths: []string{"business.company_name", "business.tax_id"}},
	}
	_, err := f.app.SaveKYCDraft(ctx, connect.NewRequest(bad))
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "application.business.tax_id" {
		t.Fatalf("field=%q", field)
	}
	bad.Application.GetBusiness().TaxId = "33330333"
	switched := saveDraft(t, f.app, bad)
	if switched.GetIndividual() != nil || switched.GetBusiness().GetTaxId() != "33330333" || switched.GetBusiness().GetCompanyName() != "某某有限公司" {
		t.Fatalf("switched=%v", switched)
	}
	if switched.GetProductType() != "蔬果" || len(missingPaths(switched)) != 0 {
		t.Fatalf("switched=%v missing=%v", switched, missingPaths(switched))
	}
}

func kycAgreementsPB() []*pb.AgreementAcceptance {
	return pbAcceptances(seller.CurrentKYCAcceptances())
}

func pbAcceptances(in []seller.AgreementAcceptance) []*pb.AgreementAcceptance {
	out := make([]*pb.AgreementAcceptance, 0, len(in))
	for _, a := range in {
		out = append(out, &pb.AgreementAcceptance{Kind: rpc.EnumToProto[pb.AgreementKind](a.Kind), Version: a.Version})
	}
	return out
}

func TestSuspendedFlagCapabilityAndAdminListChangeTogetherOnEndAndRevoke(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.apply(t)
	storeID := f.storeID(t)
	characterize.GrantAdminOwner(t, f.id, f.adminTok)
	admin := adminsellerconnect.NewSellerAdminServiceClient(f.http, f.base, clientOptions(f.adminTok)...)
	observe := func() [4]bool {
		t.Helper()
		store := f.get(t)
		blocked := slices.Contains(capabilityStatus(t, store, pb.SellerCapability_SELLER_CAPABILITY_STOREFRONT_WRITE).GetMissing(), pb.SellerRequirement_SELLER_REQUIREMENT_NOT_SUSPENDED)
		yes := true
		filtered, err := admin.ListStores(ctx, connect.NewRequest(&adminpb.ListStoresRequest{Suspended: &yes, PageSize: 50}))
		if err != nil {
			t.Fatal(err)
		}
		inFilter, flagged := false, false
		for _, item := range filtered.Msg.GetStores() {
			if item.GetStore().GetId() == strconv.FormatInt(storeID, 10) {
				inFilter, flagged = true, item.GetSuspended()
			}
		}
		return [4]bool{store.GetSuspended(), blocked, inFilter, flagged}
	}
	if got := observe(); got != [4]bool{} {
		t.Fatalf("尚未停權：%v", got)
	}
	for name, release := range map[string]func(moderation.Measure){
		"end": func(m moderation.Measure) {
			if _, err := f.moderation.EndMeasure(ctx, moderation.EndMeasureInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(1), ExpectedVersion: m.Version}); err != nil {
				t.Fatal(err)
			}
		},
		"revoke": func(m moderation.Measure) {
			if _, err := f.moderation.RevokeMeasure(ctx, moderation.RevokeMeasureInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(1), ExpectedVersion: m.Version, Reason: moderation.RevokeAdminCorrection}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		m := f.suspendStore(t, storeID)
		if got := observe(); got != [4]bool{true, true, true, true} {
			t.Fatalf("%s：停權中 %v", name, got)
		}
		release(m)
		if got := observe(); got != [4]bool{} {
			t.Fatalf("%s：解除後 %v", name, got)
		}
	}
}
