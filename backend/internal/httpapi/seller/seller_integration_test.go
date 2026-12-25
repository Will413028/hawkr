//go:build integration

package seller_test

import (
	"context"
	"errors"
	"github.com/Will413028/hawkr/backend/internal/httpapi/catalog/catalogtest"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	sellerconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	catalogmod "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type noClosingOrders struct{}

func (noClosingOrders) CountUnsettledOrders(context.Context, int64, int64) (int32, error) {
	return 0, nil
}

type noDashboardOrders struct{}

func (noDashboardOrders) SalesStats(context.Context, int64, []httpseller.SalesWindow) ([]httpseller.SalesStats, error) {
	return nil, errors.New("not used")
}

func (noDashboardOrders) StatusCounts(context.Context, int64) (httpseller.OrderStatusCounts, error) {
	return httpseller.OrderStatusCounts{}, errors.New("not used")
}

type noProducts struct{}

func (noProducts) StoreIDs(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error) {
	return nil, nil
}

type fixture struct {
	app        sellerconnect.SellerAppServiceClient
	other      sellerconnect.SellerAppServiceClient
	public     sellerconnect.SellerPublicServiceClient
	signedIn   sellerconnect.SellerPublicServiceClient
	http       *http.Client
	base       string
	module     *seller.Module
	id         *identity.Module
	dbCount    func(t *testing.T, query string) int64
	dbText     func(t *testing.T, query string) string
	inTx       func(context.Context, func(context.Context) error) error
	accountID  int64
	db         *db.DB
	adminTok   string
	registry   *fakeRegistry
	otherID    int64
	delegation *delegation.Module
	media      *stagedMedia
}

func clientOptions(token string) []connect.ClientOption {
	auth := connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			if token != "" {
				req.Header().Set("Authorization", "Bearer "+token)
			}
			return next(ctx, req)
		}
	})
	return []connect.ClientOption{connect.WithInterceptors(auth)}
}

func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrate.Module{Name: "identity", Dir: identity.Migrations()}, migrate.Module{Name: "media", Dir: media.Migrations()}, migrate.Module{Name: "buyer", Dir: buyer.Migrations()}, migrate.Module{Name: "seller", Dir: seller.Migrations()}, migrate.Module{Name: "payment", Dir: payment.Migrations()}, migrate.Module{Name: "delegation", Dir: delegation.Migrations()}, migrate.Module{Name: "idempotency", Dir: idempotency.Migrations()}, migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()}, migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()}, migrate.Module{Name: "catalog", Dir: catalogmod.Migrations()}))
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	dev, err := identity.NewDevAuth(nil)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	bus := events.NewBus()
	id := identity.New(identity.Deps{DB: d, Events: bus, Providers: identity.Providers{Admin: dev.Admins()}, Now: time.Now, Logger: log})
	sellerAccount, sellerToken, err := id.DevNewSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	otherAccount, otherToken, err := id.DevNewSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, account := range []int64{sellerAccount, otherAccount} {
		if _, err := id.SetSelfEnteredEmail(ctx, account, "seller@example.com"); err != nil {
			t.Fatal(err)
		}
	}
	adminToken, err := dev.AdminToken("dev_admin_connect")
	if err != nil {
		t.Fatal(err)
	}
	authenticated, err := id.Authenticate(ctx, sellerToken)
	if err != nil {
		t.Fatal(err)
	}
	otherAuthenticated, err := id.Authenticate(ctx, otherToken)
	if err != nil {
		t.Fatal(err)
	}
	registry := &fakeRegistry{}
	kycMAC := sealtest.MAC(t)
	payments := sellerfixture.PaymentWithQueue(payment.Deps{DB: d, Audit: adminaudit.New(d, time.Now), Events: bus, Now: time.Now, Logger: log}, queue)
	staged := newStagedMedia()
	m := sellerfixture.SellerWithFakes(seller.Deps{DB: d, Events: bus, Identity: id, KYCMAC: kycMAC, ProductStores: noProducts{}, Now: time.Now, Logger: log, Payment: payments}, sellerfixture.SellerFakes{Jobs: queue, Media: staged, Registry: registry})
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	buyers := buyer.New(buyer.Deps{DB: d, Events: bus, Now: time.Now, Logger: log})
	delegations := delegation.New(delegation.Deps{StoreAccounts: partyfixture.DB(d).Stores, DB: d, Events: bus, Identity: id, Seller: m, Social: &social.Module{}, NewID: uuid.NewV7, Now: time.Now, Logger: log})
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, delegations.OnStoreProfileUpdated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, delegations.OnStoreProfileUpdateRepeated)
	h, err := httpapi.NewHandler(httpapi.Deps{Idempotency: idempotency.NewStore(idempotency.Deps{DB: d, Now: time.Now}), Procurement: &procurement.Module{}, Catalog: catalogtest.NewWithDB(t, d).Module, ImageAI: &imageai.Module{}, Assistant: &assistant.Module{}, Social: &social.Module{},
		Ready: d.Ping, Identity: id, Seller: m, Buyer: buyers, Images: images, Logger: log,
		Deletion: &offboarding.Module{}, Delegation: delegations, Stats: characterize.Stats(t), WebOrigin: characterize.WebOrigin(t), ClosingOrders: noClosingOrders{}, DashboardOrders: noDashboardOrders{}, DashboardBudget: time.Minute, Discovery: &discovery.Module{}, ReviewQueue: &reviewqueue.Module{}, Review: &review.Module{}, CRM: &crm.Module{}, Coupon: &coupon.Module{}, Cart: &cart.Module{}, Ordering: &ordering.Module{}, IM: &im.Module{}, BizCalendar: &bizcalendar.Store{}, Payment: payments, Moderation: &moderation.Module{}, Notification: &notification.Module{},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	return &fixture{
		app:      sellerconnect.NewSellerAppServiceClient(server.Client(), server.URL, clientOptions(sellerToken)...),
		other:    sellerconnect.NewSellerAppServiceClient(server.Client(), server.URL, clientOptions(otherToken)...),
		public:   sellerconnect.NewSellerPublicServiceClient(server.Client(), server.URL, connect.WithHTTPGet()),
		signedIn: sellerconnect.NewSellerPublicServiceClient(server.Client(), server.URL, append(clientOptions(sellerToken), connect.WithHTTPGet())...),
		http:     server.Client(), base: server.URL, module: m, id: id, accountID: authenticated.Principal.ID, db: d, adminTok: adminToken,
		registry: registry, otherID: otherAuthenticated.Principal.ID, delegation: delegations, media: staged,
		inTx: d.InTx,
		dbText: func(t *testing.T, query string) string {
			t.Helper()
			var v string
			if err := d.Conn(ctx).QueryRow(ctx, query).Scan(&v); err != nil {
				t.Fatal(err)
			}
			return v
		},
		dbCount: func(t *testing.T, query string) int64 {
			t.Helper()
			var n int64
			if err := d.Conn(ctx).QueryRow(ctx, query).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		},
	}
}

func wantCode(t *testing.T, err error, code connect.Code, reason string) string {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != code {
		t.Fatalf("err=%v want=%v", err, code)
	}
	gotReason, field := "", ""
	for _, detail := range ce.Details() {
		value, e := detail.Value()
		if e != nil {
			t.Fatal(e)
		}
		switch d := value.(type) {
		case *errdetails.ErrorInfo:
			gotReason = d.GetReason()
		case *errdetails.BadRequest:
			if len(d.GetFieldViolations()) > 0 {
				field = d.GetFieldViolations()[0].GetField()
			}
		}
	}
	if gotReason != reason {
		t.Fatalf("reason=%q want=%q", gotReason, reason)
	}
	return field
}

func errorReason(err error) string {
	var ce *connect.Error
	if !errors.As(err, &ce) {
		return ""
	}
	for _, detail := range ce.Details() {
		if value, e := detail.Value(); e == nil {
			if info, ok := value.(*errdetails.ErrorInfo); ok {
				return info.GetReason()
			}
		}
	}
	return ""
}

func errorMetadata(t *testing.T, err error, key string) string {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatalf("not a connect error: %v", err)
	}
	for _, detail := range ce.Details() {
		value, e := detail.Value()
		if e != nil {
			t.Fatal(e)
		}
		if info, ok := value.(*errdetails.ErrorInfo); ok {
			return info.GetMetadata()[key]
		}
	}
	return ""
}

func capabilityStatus(t *testing.T, resp *pb.GetMyStoreResponse, c pb.SellerCapability) *pb.CapabilityStatus {
	t.Helper()
	return httpseller.CapabilityStatusOf(t, resp.GetCapabilities(), c)
}

func validApply() *pb.ApplyStoreRequest {
	return &pb.ApplyStoreRequest{StoreName: "範例小農", ContactPhone: "0912345678", Address: &commonpb.PostalAddress{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", AddressLines: []string{"測試路一號"}}, AcceptedAgreements: pbAcceptances(seller.CurrentApplyAcceptances())}
}

func (f *fixture) apply(t *testing.T) *pb.Store {
	t.Helper()
	resp, err := f.app.ApplyStore(context.Background(), connect.NewRequest(validApply()))
	if err != nil {
		t.Fatal(err)
	}
	return resp.Msg.GetStore()
}

func (f *fixture) fillContact(t *testing.T, c sellerconnect.SellerAppServiceClient) *pb.Store {
	t.Helper()
	got, err := c.GetMyStore(context.Background(), connect.NewRequest(&pb.GetMyStoreRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.UpdateMyStore(context.Background(), connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store:      &pb.Store{Etag: got.Msg.GetStore().GetEtag(), ContactName: "王小明", ContactMobile: "0912345678", SupportEmail: "owner@example.com"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"contact_name", "contact_mobile", "support_email"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return resp.Msg.GetStore()
}

func (f *fixture) applyComplete(t *testing.T, c sellerconnect.SellerAppServiceClient) *pb.Store {
	t.Helper()
	if _, err := c.ApplyStore(context.Background(), connect.NewRequest(validApply())); err != nil {
		t.Fatal(err)
	}
	return f.fillContact(t, c)
}

func (f *fixture) get(t *testing.T) *pb.GetMyStoreResponse {
	t.Helper()
	resp, err := f.app.GetMyStore(context.Background(), connect.NewRequest(&pb.GetMyStoreRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	return resp.Msg
}

func (f *fixture) isSeller(t *testing.T) bool {
	t.Helper()
	a, err := f.id.Account(context.Background(), f.accountID)
	if err != nil {
		t.Fatal(err)
	}
	return slices.Contains(a.Roles, identity.RoleSeller)
}

func (f *fixture) storeID(t *testing.T) int64 {
	t.Helper()
	s, err := f.module.CurrentStore(context.Background(), f.accountID)
	if err != nil {
		t.Fatal(err)
	}
	return s.StoreID
}

func TestAuthorization(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	noLogin := sellerconnect.NewSellerAppServiceClient(f.http, f.base)
	_, err := noLogin.GetMyStore(ctx, connect.NewRequest(&pb.GetMyStoreRequest{}))
	wantCode(t, err, connect.CodeUnauthenticated, "")
	_, err = noLogin.ApplyStore(ctx, connect.NewRequest(validApply()))
	wantCode(t, err, connect.CodeUnauthenticated, "")
	admin := sellerconnect.NewSellerAppServiceClient(f.http, f.base, clientOptions(f.adminTok)...)
	_, err = admin.GetMyStore(ctx, connect.NewRequest(&pb.GetMyStoreRequest{}))
	wantCode(t, err, connect.CodePermissionDenied, "")
	_, err = admin.ApplyStore(ctx, connect.NewRequest(validApply()))
	wantCode(t, err, connect.CodePermissionDenied, "")
}

func TestApplyStoreThenGetMyStoreListsMissingExposure(t *testing.T) {
	t.Parallel()
	f := setup(t)
	if f.isSeller(t) {
		t.Fatal("fixture account is already a seller")
	}
	created := f.apply(t)
	if created.GetId() == "" || created.GetStoreName() != "範例小農" || created.GetStatus() != pb.StoreStatus_STORE_STATUS_ACTIVE || created.GetEtag() == "" || created.GetLogo() != nil {
		t.Fatalf("created=%v", created)
	}
	if !f.isSeller(t) {
		t.Fatal("SELLER not granted")
	}
	got := f.get(t)
	if got.GetStore().GetId() != created.GetId() || got.GetSuspended() {
		t.Fatalf("got=%v", got)
	}
	want := []pb.SellerRequirement{pb.SellerRequirement_SELLER_REQUIREMENT_ONBOARDING_COMPLETE, pb.SellerRequirement_SELLER_REQUIREMENT_LOGO}
	if listing := capabilityStatus(t, got, pb.SellerCapability_SELLER_CAPABILITY_PUBLIC_LISTING); listing.GetActive() || !slices.Equal(listing.GetMissing(), want) {
		t.Fatalf("public listing=%v", listing)
	}
	if write := capabilityStatus(t, got, pb.SellerCapability_SELLER_CAPABILITY_STOREFRONT_WRITE); !write.GetActive() || len(write.GetMissing()) != 0 || len(got.GetCapabilities()) != len(seller.AllCapabilities()) {
		t.Fatalf("capabilities=%v", got.GetCapabilities())
	}
	_, err := f.app.ApplyStore(context.Background(), connect.NewRequest(validApply()))
	wantCode(t, err, connect.CodeAlreadyExists, "")
}

func TestApplyStoreWithAnInvalidLocalityCreatesNothing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	bad := validApply()
	bad.Address.Locality = "99999999"
	_, err := f.app.ApplyStore(ctx, connect.NewRequest(bad))
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "address.locality" {
		t.Fatalf("field=%q", field)
	}
	if n := f.dbCount(t, "SELECT count(*) FROM seller.stores"); n != 0 {
		t.Fatalf("stores=%d", n)
	}
	if f.isSeller(t) {
		t.Fatal("SELLER granted although the store was not created")
	}
	_, err = f.app.GetMyStore(ctx, connect.NewRequest(&pb.GetMyStoreRequest{}))
	wantCode(t, err, connect.CodeNotFound, "")
	_, err = f.app.ApplyStore(ctx, connect.NewRequest(&pb.ApplyStoreRequest{}))
	wantCode(t, err, connect.CodeInvalidArgument, "")
}

func TestApplyStoreAgreementErrorsReachTheClient(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	outdated := validApply()
	outdated.AcceptedAgreements[0].Version = "2026-01-01"
	_, err := f.app.ApplyStore(ctx, connect.NewRequest(outdated))
	wantCode(t, err, connect.CodeFailedPrecondition, "AGREEMENT_OUTDATED")
	wrongKind := validApply()
	wrongKind.AcceptedAgreements = pbAcceptances(seller.CurrentKYCAcceptances())
	_, err = f.app.ApplyStore(ctx, connect.NewRequest(wrongKind))
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "accepted_agreements" {
		t.Fatalf("field=%q", field)
	}
	unspecified := validApply()
	unspecified.AcceptedAgreements[0].Kind = pb.AgreementKind_AGREEMENT_KIND_UNSPECIFIED
	_, err = f.app.ApplyStore(ctx, connect.NewRequest(unspecified))
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "accepted_agreements" {
		t.Fatalf("field=%q", field)
	}
	if n := f.dbCount(t, "SELECT count(*) FROM seller.stores"); n != 0 {
		t.Fatalf("stores=%d", n)
	}
}

func TestWritesWithoutAStoreAreNotFound(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, err := f.other.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(), Store: &pb.Store{StoreName: "x", Etag: "1"}}))
	wantCode(t, err, connect.CodeNotFound, "")
	_, err = f.other.CloseMyStore(ctx, connect.NewRequest(&pb.CloseMyStoreRequest{}))
	wantCode(t, err, connect.CodeNotFound, "")
	_, err = f.other.ListMyFollowers(ctx, connect.NewRequest(&pb.ListMyFollowersRequest{}))
	wantCode(t, err, connect.CodeNotFound, "")
}

func TestUpdateMyStoreAppliesTheMaskAndOnboarding(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	created := f.apply(t)
	resp, err := f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store: &pb.Store{
			StoreName: "新店名", Description: "不在 mask 內",
			OnboardingCompleted: true,
			Etag:                created.GetEtag(),
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"store_name", "onboarding_completed"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	s := resp.Msg.GetStore()
	if s.GetStoreName() != "新店名" || s.GetDescription() != "" || s.GetEtag() == created.GetEtag() {
		t.Fatalf("store=%v", s)
	}
	if s.GetContactPhone() != "0912345678" || s.GetAddress().GetLocality() != "63000050" {
		t.Fatalf("欄位不在 mask 內卻被改掉：%v", s)
	}
	_, err = f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store:      &pb.Store{Etag: s.GetEtag()},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"food_business"}},
	}))
	wantCode(t, err, connect.CodeInvalidArgument, "")
	if s.GetOnboardingCompleted() {
		t.Fatalf("UpdateMyStore completed the onboarding: %v", s)
	}

	resp, err = f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store: &pb.Store{
			Address: &commonpb.PostalAddress{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050"},
			Etag:    s.GetEtag(),
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"address"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	s = resp.Msg.GetStore()
	if s.GetAddress() == nil || s.GetAddress().GetLocality() != "63000050" || s.GetAddress().GetPostalCode() != "100" || len(s.GetAddress().GetAddressLines()) != 0 {
		t.Fatalf("update address town only failed: %v", s)
	}

	resp, err = f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store:      &pb.Store{Etag: s.GetEtag()},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"address"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	s = resp.Msg.GetStore()
	if s.GetAddress() != nil {
		t.Fatalf("clearing address failed: %v", s)
	}
}

func TestCompleteMyStoreOnboardingIsIdempotent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	created := f.apply(t)
	first, err := f.app.CompleteMyStoreOnboarding(ctx, connect.NewRequest(&pb.CompleteMyStoreOnboardingRequest{Etag: created.GetEtag()}))
	if err != nil || !first.Msg.GetStore().GetOnboardingCompleted() || first.Msg.GetStore().GetEtag() == created.GetEtag() {
		t.Fatalf("first=%v err=%v", first, err)
	}
	again, err := f.app.CompleteMyStoreOnboarding(ctx, connect.NewRequest(&pb.CompleteMyStoreOnboardingRequest{Etag: first.Msg.GetStore().GetEtag()}))
	if err != nil || again.Msg.GetStore().GetEtag() != first.Msg.GetStore().GetEtag() {
		t.Fatalf("again=%v err=%v", again, err)
	}
	_, err = f.app.CompleteMyStoreOnboarding(ctx, connect.NewRequest(&pb.CompleteMyStoreOnboardingRequest{Etag: created.GetEtag()}))
	wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	_, err = f.app.CompleteMyStoreOnboarding(ctx, connect.NewRequest(&pb.CompleteMyStoreOnboardingRequest{}))
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "etag" {
		t.Fatalf("field=%q", field)
	}
}

func TestGetMyOnboardingShippingFeeTaskDoesNotChangeComplete(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.apply(t)
	first, err := f.app.GetMyOnboarding(ctx, connect.NewRequest(&pb.GetMyOnboardingRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	var shippingTask *pb.OnboardingTask
	for _, task := range first.Msg.GetTasks() {
		if task.GetId() == pb.OnboardingTaskId_ONBOARDING_TASK_ID_SHIPPING_FEE {
			shippingTask = task
		}
	}
	if shippingTask == nil || shippingTask.GetState() != pb.OnboardingTaskState_ONBOARDING_TASK_STATE_ACTION_REQUIRED || shippingTask.GetAction() != pb.OnboardingAction_ONBOARDING_ACTION_EDIT_SHIPPING_FEE || first.Msg.GetComplete() {
		t.Fatalf("before save: task=%+v complete=%v", shippingTask, first.Msg.GetComplete())
	}
	_, err = f.app.CreateMyShippingProfile(ctx, connect.NewRequest(&pb.CreateMyShippingProfileRequest{Profile: f.twShippingProfile(t, "一般", true, 60)}))
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.app.GetMyOnboarding(ctx, connect.NewRequest(&pb.GetMyOnboardingRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	shippingTask = nil
	for _, task := range second.Msg.GetTasks() {
		if task.GetId() == pb.OnboardingTaskId_ONBOARDING_TASK_ID_SHIPPING_FEE {
			shippingTask = task
		}
	}
	if shippingTask == nil || shippingTask.GetState() != pb.OnboardingTaskState_ONBOARDING_TASK_STATE_COMPLETED || shippingTask.GetAction() != pb.OnboardingAction_ONBOARDING_ACTION_NONE || second.Msg.GetComplete() != first.Msg.GetComplete() {
		t.Fatalf("after save: task=%+v complete=%v first_complete=%v", shippingTask, second.Msg.GetComplete(), first.Msg.GetComplete())
	}
}

func (f *fixture) standardOptionID(t *testing.T) string {
	t.Helper()
	list, err := f.app.ListMyShippingOptions(context.Background(), connect.NewRequest(&pb.ListMyShippingOptionsRequest{}))
	if err != nil || len(list.Msg.GetOptions()) == 0 {
		t.Fatalf("新店要有預設寄送選項：%+v %v", list, err)
	}
	return list.Msg.GetOptions()[0].GetOptionId()
}

func (f *fixture) twShippingProfile(t *testing.T, name string, isDefault bool, amount int64) *pb.ShippingProfile {
	t.Helper()
	return &pb.ShippingProfile{
		Name: name, IsDefault: isDefault, HandlingDays: 3,
		Zones: []*pb.ShippingZone{{
			Name:    "台灣",
			Members: []*pb.ShippingZoneMember{{RegionCode: "TW"}},
			Rates: []*pb.ShippingRate{{
				OptionId: f.standardOptionID(t), Kind: pb.ShippingRateKind_SHIPPING_RATE_KIND_FLAT,
				Amount: &moneypb.Money{CurrencyCode: "TWD", Units: amount}, TransitDaysMin: 1, TransitDaysMax: 3,
			}},
		}},
	}
}

func TestShippingProfilesRoundTripThroughTheAPI(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.apply(t)
	empty, err := f.app.ListMyShippingProfiles(ctx, connect.NewRequest(&pb.ListMyShippingProfilesRequest{}))
	if err != nil || len(empty.Msg.GetProfiles()) != 0 {
		t.Fatalf("尚未設定要回空清單：%+v %v", empty, err)
	}
	saved, err := f.app.CreateMyShippingProfile(ctx, connect.NewRequest(&pb.CreateMyShippingProfileRequest{Profile: f.twShippingProfile(t, "一般", true, 60)}))
	if err != nil {
		t.Fatal(err)
	}
	got := saved.Msg.GetProfile()
	if got.GetProfileId() == "" || got.GetEtag() != "1" || got.GetZones()[0].GetRates()[0].GetAmount().GetUnits() != 60 || got.GetZones()[0].GetRates()[0].GetAmount().GetCurrencyCode() != "TWD" {
		t.Fatalf("saved = %+v", got)
	}
	read, err := f.app.GetMyShippingProfile(ctx, connect.NewRequest(&pb.GetMyShippingProfileRequest{ProfileId: got.GetProfileId()}))
	if err != nil || read.Msg.GetProfile().GetName() != "一般" {
		t.Fatalf("read = %+v %v", read, err)
	}
	edit := f.twShippingProfile(t, "一般", true, 80)
	edit.ProfileId = got.GetProfileId()
	_, err = f.app.UpdateMyShippingProfile(ctx, connect.NewRequest(&pb.UpdateMyShippingProfileRequest{Profile: edit}))
	wantCode(t, err, connect.CodeInvalidArgument, "")
	edit.Etag = got.GetEtag()
	updated, err := f.app.UpdateMyShippingProfile(ctx, connect.NewRequest(&pb.UpdateMyShippingProfileRequest{Profile: edit}))
	if err != nil || updated.Msg.GetProfile().GetEtag() != "2" || updated.Msg.GetProfile().GetZones()[0].GetRates()[0].GetAmount().GetUnits() != 80 {
		t.Fatalf("updated = %+v %v", updated, err)
	}
	_, err = f.app.UpdateMyShippingProfile(ctx, connect.NewRequest(&pb.UpdateMyShippingProfileRequest{Profile: edit}))
	wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	overlap := f.twShippingProfile(t, "重疊", false, 60)
	overlap.Zones = append(overlap.Zones, &pb.ShippingZone{
		Name:    "離島",
		Members: []*pb.ShippingZoneMember{{RegionCode: "TW", AdministrativeArea: "10016"}},
		Rates:   []*pb.ShippingRate{{OptionId: f.standardOptionID(t), Kind: pb.ShippingRateKind_SHIPPING_RATE_KIND_FLAT, Amount: &moneypb.Money{CurrencyCode: "TWD", Units: 200}, TransitDaysMin: 1, TransitDaysMax: 3}},
	})
	_, err = f.app.CreateMyShippingProfile(ctx, connect.NewRequest(&pb.CreateMyShippingProfileRequest{Profile: overlap}))
	wantCode(t, err, connect.CodeInvalidArgument, "")
	option, err := f.app.CreateMyShippingOption(ctx, connect.NewRequest(&pb.CreateMyShippingOptionRequest{Option: &pb.ShippingOption{Name: "快遞"}}))
	if err != nil || option.Msg.GetOption().GetOptionId() == "" || option.Msg.GetOption().GetEtag() != "1" {
		t.Fatalf("option = %+v %v", option, err)
	}
	_, err = f.app.CreateMyShippingOption(ctx, connect.NewRequest(&pb.CreateMyShippingOptionRequest{Option: &pb.ShippingOption{Name: "快遞"}}))
	wantCode(t, err, connect.CodeAlreadyExists, "")
	renamed, err := f.app.UpdateMyShippingOption(ctx, connect.NewRequest(&pb.UpdateMyShippingOptionRequest{Option: &pb.ShippingOption{OptionId: option.Msg.GetOption().GetOptionId(), Etag: "1", Name: "隔日快遞"}}))
	if err != nil || renamed.Msg.GetOption().GetEtag() != "2" || renamed.Msg.GetOption().GetName() != "隔日快遞" {
		t.Fatalf("renamed = %+v %v", renamed, err)
	}
	_, err = f.app.UpdateMyShippingOption(ctx, connect.NewRequest(&pb.UpdateMyShippingOptionRequest{Option: &pb.ShippingOption{OptionId: option.Msg.GetOption().GetOptionId(), Etag: "1", Name: "過期"}}))
	wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	_, err = f.app.DeleteMyShippingOption(ctx, connect.NewRequest(&pb.DeleteMyShippingOptionRequest{OptionId: option.Msg.GetOption().GetOptionId(), Etag: "2"}))
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := f.app.ListShippingZoneTemplates(ctx, connect.NewRequest(&pb.ListShippingZoneTemplatesRequest{}))
	if err != nil || len(tpl.Msg.GetTemplates()) != 1 || len(tpl.Msg.GetTemplates()[0].GetMembers()) != 6 {
		t.Fatalf("templates = %+v %v", tpl, err)
	}
	if regions := tpl.Msg.GetEnabledRegionCodes(); !slices.Equal(regions, []string{"TW"}) {
		t.Fatalf("enabled regions = %v", regions)
	}
	storeID := f.storeID(t)
	if _, err := f.app.CloseMyStore(ctx, connect.NewRequest(&pb.CloseMyStoreRequest{})); err != nil {
		t.Fatal(err)
	}
	if err := sellerfixture.Finish(ctx, f.db, f.module, storeID); err != nil {
		t.Fatal(err)
	}
	_, err = f.app.ListMyShippingProfiles(ctx, connect.NewRequest(&pb.ListMyShippingProfilesRequest{}))
	wantCode(t, err, connect.CodeNotFound, "")
}

func TestUpdateMyStoreVersionConflictAndMissingEtag(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	created := f.apply(t)
	mask := &fieldmaskpb.FieldMask{Paths: []string{"store_name"}}
	if _, err := f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(), Store: &pb.Store{StoreName: "第一次", Etag: created.GetEtag()}, UpdateMask: mask})); err != nil {
		t.Fatal(err)
	}
	_, err := f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(), Store: &pb.Store{StoreName: "過期的", Etag: created.GetEtag()}, UpdateMask: mask}))
	wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	_, err = f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store: &pb.Store{StoreName: "過期的", LogoStagedToken: "t", Etag: created.GetEtag()}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"store_name", "logo_staged_token"}},
	}))
	wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	if got := f.get(t).GetStore(); got.GetLogo() != nil || got.GetStoreName() != "第一次" {
		t.Fatalf("conflicting update left a partial write: %v", got)
	}
	_, err = f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(), Store: &pb.Store{StoreName: "沒有 etag"}, UpdateMask: mask}))
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "store.etag" {
		t.Fatalf("field=%q", field)
	}
	if got := f.get(t).GetStore().GetStoreName(); got != "第一次" {
		t.Fatalf("store_name=%q", got)
	}
}

func TestLogoAndCoverChangeThroughUpdateMyStoreTokens(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	created := f.apply(t)
	logo, err := f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store:      &pb.Store{LogoStagedToken: "logo-token", CoverStagedToken: "cover-token", Prize: "金牌", Etag: created.GetEtag()},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"logo_staged_token", "prize"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	s := logo.Msg.GetStore()
	if uri := s.GetLogo().GetUriTemplate(); !strings.HasPrefix(uri, "https://media.example.test/i/{preset}/") || !strings.HasSuffix(uri, "logo-token") || s.GetPrize() != "金牌" {
		t.Fatalf("store=%v", s)
	}
	if s.GetCoverImage() != nil {
		t.Fatalf("cover changed although it is not in the mask: %v", s)
	}
	cover, err := f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store: &pb.Store{CoverStagedToken: "cover-token", Etag: s.GetEtag()}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"cover_staged_token"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cover.Msg.GetStore().GetCoverImage() == nil || cover.Msg.GetStore().GetLogo() == nil || cover.Msg.GetStore().GetLogo().GetUriTemplate() != s.GetLogo().GetUriTemplate() {
		t.Fatalf("store=%v", cover.Msg.GetStore())
	}
	got := f.get(t)
	if listing := capabilityStatus(t, got, pb.SellerCapability_SELLER_CAPABILITY_PUBLIC_LISTING); !slices.Equal(listing.GetMissing(), []pb.SellerRequirement{pb.SellerRequirement_SELLER_REQUIREMENT_ONBOARDING_COMPLETE}) {
		t.Fatalf("missing=%v", listing.GetMissing())
	}
	_, err = f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store: &pb.Store{LogoStagedToken: "  ", Etag: cover.Msg.GetStore().GetEtag()}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"logo_staged_token"}},
	}))
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "store.logo_staged_token" {
		t.Fatalf("field=%q", field)
	}
}

func TestSuspendedSellerCanReadAndCloseButNotWrite(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	created := f.apply(t)
	f.suspendStore(t, f.storeID(t))
	_, err := f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(), Store: &pb.Store{StoreName: "x", Etag: created.GetEtag()}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"store_name"}}}))
	wantCode(t, err, connect.CodePermissionDenied, "SELLER_SUSPENDED")
	_, err = f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(), Store: &pb.Store{LogoStagedToken: "t", Etag: created.GetEtag()}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"logo_staged_token"}}}))
	wantCode(t, err, connect.CodePermissionDenied, "SELLER_SUSPENDED")
	_, err = f.app.CompleteMyStoreOnboarding(ctx, connect.NewRequest(&pb.CompleteMyStoreOnboardingRequest{Etag: created.GetEtag()}))
	wantCode(t, err, connect.CodePermissionDenied, "SELLER_SUSPENDED")
	_, err = f.app.ListMyFollowers(ctx, connect.NewRequest(&pb.ListMyFollowersRequest{}))
	wantCode(t, err, connect.CodePermissionDenied, "SELLER_SUSPENDED")
	_, err = f.app.GetMyDashboard(ctx, connect.NewRequest(&pb.GetMyDashboardRequest{}))
	wantCode(t, err, connect.CodePermissionDenied, "SELLER_SUSPENDED")

	got := f.get(t)
	if !got.GetSuspended() {
		t.Fatalf("suspended=%v", got.GetSuspended())
	}
	suspendedWant := []pb.SellerRequirement{pb.SellerRequirement_SELLER_REQUIREMENT_NOT_SUSPENDED}
	if write := capabilityStatus(t, got, pb.SellerCapability_SELLER_CAPABILITY_STOREFRONT_WRITE); write.GetActive() || !slices.Equal(write.GetMissing(), suspendedWant) {
		t.Fatalf("storefront write=%v", write)
	}
	if closing := capabilityStatus(t, got, pb.SellerCapability_SELLER_CAPABILITY_ACCOUNT_CLOSE); !closing.GetActive() || len(closing.GetMissing()) != 0 {
		t.Fatalf("account close=%v", closing)
	}
	if listing := capabilityStatus(t, got, pb.SellerCapability_SELLER_CAPABILITY_PUBLIC_LISTING); !slices.Contains(listing.GetMissing(), pb.SellerRequirement_SELLER_REQUIREMENT_NOT_SUSPENDED) {
		t.Fatalf("public listing=%v", listing)
	}

	storeID := f.storeID(t)
	closing, err := f.app.CloseMyStore(ctx, connect.NewRequest(&pb.CloseMyStoreRequest{}))
	if err != nil || closing.Msg.GetStore().GetStatus() != pb.StoreStatus_STORE_STATUS_CLOSING {
		t.Fatalf("closing=%v err=%v", closing, err)
	}
	if err := sellerfixture.Finish(ctx, f.db, f.module, storeID); err != nil || f.isSeller(t) {
		t.Fatalf("finish: %v", err)
	}
	_, err = f.app.GetMyStore(ctx, connect.NewRequest(&pb.GetMyStoreRequest{}))
	wantCode(t, err, connect.CodeNotFound, "")
}

func TestDashboardKeepsTheSectionsWhoseSourcesWorkWhenOrdersAreDown(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.apply(t)
	resp, err := f.app.GetMyDashboard(ctx, connect.NewRequest(&pb.GetMyDashboardRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	d := resp.Msg.GetDashboard()
	if d.GetSales() != nil || d.GetOrderStatusCounts() != nil {
		t.Fatalf("訂單來源壞了，銷售與訂單狀態必須不設：%v", d)
	}
	if d.GetFollowers() == nil || d.GetFollowers().GetTotal() != 0 || d.GetFollowers().GetNewFollowers() == nil ||
		d.GetProductViews() == nil || d.GetProductViews().GetCurrent() != 0 || d.GetProductViews().GetPrevious() != 0 {
		t.Fatalf("單體自己的模組讀得到，必須有值（零是真的零）：%v", d)
	}
	first, last := d.GetCurrentPeriod().GetFirstDate(), d.GetCurrentPeriod().GetLastDate()
	span := time.Date(int(last.GetYear()), time.Month(last.GetMonth()), int(last.GetDay()), 0, 0, 0, 0, time.UTC).
		Sub(time.Date(int(first.GetYear()), time.Month(first.GetMonth()), int(first.GetDay()), 0, 0, 0, 0, time.UTC))
	if span != 6*24*time.Hour {
		t.Fatalf("current_period 必須含頭含尾共 7 天：%v 到 %v", first, last)
	}
}

func TestStoreWaitingForDeletionRejectsWritesButCanBeRead(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	created := f.apply(t)
	storeID := f.storeID(t)
	if err := f.inTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, storeID) }); err != nil {
		t.Fatal(err)
	}
	_, err := f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(), Store: &pb.Store{StoreName: "x", Etag: created.GetEtag()}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"store_name"}}}))
	wantCode(t, err, connect.CodeFailedPrecondition, "SELLER_REQUIREMENT_MISSING")
	if got := errorMetadata(t, err, "missingRequirements"); got != "NOT_CLOSING" {
		t.Fatalf("missingRequirements=%q，應為 NOT_CLOSING", got)
	}
	_, err = f.app.UpdateMyStore(ctx, connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(), Store: &pb.Store{LogoStagedToken: "t", Etag: created.GetEtag()}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"logo_staged_token"}}}))
	wantCode(t, err, connect.CodeFailedPrecondition, "SELLER_REQUIREMENT_MISSING")
	_, err = f.app.CloseMyStore(ctx, connect.NewRequest(&pb.CloseMyStoreRequest{}))
	wantCode(t, err, connect.CodeFailedPrecondition, "SELLER_REQUIREMENT_MISSING")
	got := f.get(t)
	pendingWant := []pb.SellerRequirement{pb.SellerRequirement_SELLER_REQUIREMENT_NOT_CLOSING}
	if got.GetStore().GetStatus() != pb.StoreStatus_STORE_STATUS_CLOSING || got.GetSuspended() ||
		capabilityStatus(t, got, pb.SellerCapability_SELLER_CAPABILITY_ACCOUNT_CLOSE).GetActive() ||
		!slices.Equal(capabilityStatus(t, got, pb.SellerCapability_SELLER_CAPABILITY_STOREFRONT_WRITE).GetMissing(), pendingWant) ||
		!slices.Contains(capabilityStatus(t, got, pb.SellerCapability_SELLER_CAPABILITY_PUBLIC_LISTING).GetMissing(), pb.SellerRequirement_SELLER_REQUIREMENT_NOT_CLOSING) {
		t.Fatalf("got=%v", got)
	}
}

func TestCloseMyStoreStopsOrdersAndLeavesTheStoreClosing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.apply(t)
	closing, err := f.app.CloseMyStore(ctx, connect.NewRequest(&pb.CloseMyStoreRequest{}))
	if err != nil || closing.Msg.GetStore().GetStatus() != pb.StoreStatus_STORE_STATUS_CLOSING {
		t.Fatalf("closing=%v err=%v", closing, err)
	}
	_, err = f.app.CloseMyStore(ctx, connect.NewRequest(&pb.CloseMyStoreRequest{}))
	wantCode(t, err, connect.CodeFailedPrecondition, "SELLER_REQUIREMENT_MISSING")
	if !f.isSeller(t) {
		t.Fatal("a closing store keeps its seller role")
	}
}

func TestGetMyStoreShowsAnEarlierStintMeasureAsEndedAfterReapply(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.apply(t)
	old, err := f.module.CurrentStore(ctx, f.accountID)
	if err != nil {
		t.Fatal(err)
	}
	record := f.suspendStore(t, old.StoreID)
	if _, err := sellerfixture.Close(ctx, f.db, f.module, f.accountID); err != nil {
		t.Fatal(err)
	}
	_, err = f.app.ApplyStore(ctx, connect.NewRequest(validApply()))
	wantCode(t, err, connect.CodeFailedPrecondition, "STORE_OPENING_SUSPENDED")
	if _, err := f.module.EndMeasure(ctx, seller.EndMeasureInput{MeasureID: record.ID, AdminID: 1, ExpectedVersion: record.Version}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.ApplyStore(ctx, connect.NewRequest(validApply())); err != nil {
		t.Fatal(err)
	}
	if f.storeID(t) == old.StoreID {
		t.Fatal("沒有新的 stint")
	}
	got := f.get(t)
	if got.GetSuspended() {
		t.Fatalf("suspended=%v", got.GetSuspended())
	}
	active, err := f.app.ListMyMeasures(ctx, connect.NewRequest(&pb.ListMyMeasuresRequest{State: pb.MeasureState_MEASURE_STATE_ACTIVE}))
	if err != nil || len(active.Msg.GetMeasures()) != 0 {
		t.Fatalf("active=%v err=%v", active, err)
	}
	ended, err := f.app.ListMyMeasures(ctx, connect.NewRequest(&pb.ListMyMeasuresRequest{State: pb.MeasureState_MEASURE_STATE_ENDED}))
	if err != nil || len(ended.Msg.GetMeasures()) != 1 || ended.Msg.GetMeasures()[0].GetId() != record.ID.String() || ended.Msg.GetMeasures()[0].GetState() != pb.MeasureState_MEASURE_STATE_ENDED {
		t.Fatalf("ended=%v err=%v", ended, err)
	}
}
