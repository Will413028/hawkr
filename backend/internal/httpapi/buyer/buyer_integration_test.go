//go:build integration

package buyer_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	httpbuyer "github.com/Will413028/hawkr/backend/internal/httpapi/buyer"
	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/buyer/v1alpha1"
	adminconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/buyer/v1alpha1/buyerv1alpha1connect"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1alpha1"
	buyerconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1alpha1/buyerv1alpha1connect"
	catalogpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	identitypb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/identity/v1alpha1"
	identityconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/identity/v1alpha1/identityv1alpha1connect"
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
	"github.com/Will413028/hawkr/backend/internal/modules/media"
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
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/jobsfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

var (
	product9  = uuid.MustParse("0190a000-0000-7000-8000-000000000009")
	product10 = uuid.MustParse("0190a000-0000-7000-8000-000000000010")
	product11 = uuid.MustParse("0190a000-0000-7000-8000-000000000011")
)

type source struct {
	products  map[uuid.UUID]httpbuyer.ProductInfo
	skus      map[uuid.UUID]httpbuyer.RestockSku
	stores    map[int64]seller.StoreCard
	owners    map[int64]int64
	summaries []httpbuyer.MerchantSummary
	storesErr error
}

func (s *source) Cards(_ context.Context, _ []uuid.UUID, _ bool) (map[uuid.UUID]httpbuyer.ProductInfo, error) {
	return s.products, nil
}

func (s *source) RestockSku(_ context.Context, skuID uuid.UUID) (httpbuyer.RestockSku, bool, error) {
	sku, ok := s.skus[skuID]
	return sku, ok, nil
}

func openCard(id int64, name string) seller.StoreCard {
	return seller.StoreCard{StoreID: id, StoreCode: 2600000000 + id, Name: &name, Status: seller.CardOpen}
}

type storeSource struct{ *source }

func (s storeSource) StoreCards(_ context.Context, ids []int64) ([]seller.StoreCard, error) {
	var out []seller.StoreCard
	for _, id := range ids {
		if c, ok := s.stores[id]; ok {
			out = append(out, c)
		}
	}
	return out, s.storesErr
}

func (s storeSource) StoreCurrency(context.Context, int64) (string, error) {
	return "TWD", nil
}

func (s storeSource) PublicStores(_ context.Context, ids []int64) ([]seller.Store, error) {
	var out []seller.Store
	for _, id := range ids {
		if owner, ok := s.owners[id]; ok {
			out = append(out, seller.Store{StoreID: id, AccountID: owner})
		}
	}
	return out, nil
}

func (s *source) MerchantSummary(context.Context, int64) ([]httpbuyer.MerchantSummary, error) {
	return s.summaries, nil
}
func (*source) SpendingRecords(context.Context, int64, int64, *httpbuyer.SpendingPosition, int) (httpbuyer.SpendingPage, error) {
	return httpbuyer.SpendingPage{}, nil
}
func (*source) OpenOrders(context.Context, int64) (bool, error) { return false, nil }
func (s *source) HasUnsettledOrders(ctx context.Context, buyerID, _ int64) (bool, error) {
	return s.OpenOrders(ctx, buyerID)
}
func (*source) ListPaidStoreOrderIDs(context.Context, int64, uuid.UUID, int) ([]uuid.UUID, error) {
	return nil, nil
}

func (*source) CancelTerminatedStoreOrder(context.Context, int64, uuid.UUID) error {
	return nil
}
func (*source) VIPStatuses(context.Context, int64, []int64) (map[int64]bool, error) {
	return map[int64]bool{}, nil
}

type fixture struct {
	app        buyerconnect.BuyerAppServiceClient
	admin      adminconnect.BuyerAdminServiceClient
	identity   identityconnect.IdentityAppServiceClient
	base       string
	http       *http.Client
	buyerToken string
	adminToken string
	db         *db.DB
	module     *buyer.Module
	id         *identity.Module
	dev        *identity.DevAuth
	accountID  int64
	buyerID    int64
	source     *source
	stores     *switchStores
	seller     *seller.Module
}

type switchStores struct{ current httpbuyer.Stores }

func (s *switchStores) StoreCards(ctx context.Context, ids []int64) ([]seller.StoreCard, error) {
	return s.current.StoreCards(ctx, ids)
}

func (s *switchStores) PublicStores(ctx context.Context, ids []int64) ([]seller.Store, error) {
	return s.current.PublicStores(ctx, ids)
}

func (s *switchStores) StoreCurrency(ctx context.Context, id int64) (string, error) {
	return s.current.StoreCurrency(ctx, id)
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
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrate.Module{Name: "identity", Dir: identity.Migrations()}, migrate.Module{Name: "buyer", Dir: buyer.Migrations()}, migrate.Module{Name: "seller", Dir: seller.Migrations()}, migrate.Module{Name: "offboarding", Dir: offboarding.Migrations()}, migrate.Module{Name: "delegation", Dir: delegation.Migrations()}, migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()}))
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
	id := identity.New(identity.Deps{Jobs: jobsfixture.Discard{}, DB: d, Events: bus, Providers: identity.Providers{Admin: dev.Admins()}, Now: time.Now, Logger: log})
	adminToken, err := dev.AdminToken("dev_admin_connect")
	if err != nil {
		t.Fatal(err)
	}
	characterize.GrantAdminOwner(t, id, adminToken)
	if _, err := d.Pool().Exec(ctx, `ALTER TABLE buyer.buyers ALTER COLUMN buyer_id RESTART WITH 5000`); err != nil {
		t.Fatal(err)
	}
	m := buyer.New(buyer.Deps{DB: d, Events: bus, SKUs: foundSKUs{}, Now: time.Now, Logger: log})
	events.Subscribe(bus, m.OnAccountCreated)
	_, buyerToken, err := id.DevNewSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	authenticated, err := id.Authenticate(ctx, buyerToken)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := m.Profile(ctx, authenticated.Principal.ID)
	if err != nil {
		t.Fatal(err)
	}
	stores := &switchStores{}
	s := &source{products: map[uuid.UUID]httpbuyer.ProductInfo{}, skus: map[uuid.UUID]httpbuyer.RestockSku{}, stores: map[int64]seller.StoreCard{}, owners: map[int64]int64{}}
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	kycMAC := sealtest.MAC(t)
	sellerModule := seller.New(seller.Deps{Parties: partyfixture.DB(d), KYCMAC: kycMAC, DB: d, Events: bus, Jobs: queue, Identity: id, Media: media.NewFake(), ProductStores: noProducts{}, ProfileProducts: noProducts{}, Registry: noRegistry{}, Now: time.Now, Logger: log, Payment: payment.New(payment.Deps{Parties: partyfixture.DB(d), DB: d, Audit: adminaudit.New(d, time.Now), Events: bus, Jobs: queue, Now: time.Now, Logger: log})})
	h, err := httpapi.NewHandler(httpapi.Deps{Idempotency: &idempotency.Store{}, Procurement: &procurement.Module{}, Catalog: &catalogmod.Module{}, ImageAI: &imageai.Module{}, Social: &social.Module{}, Ready: d.Ping, Buyer: m, Seller: sellerModule, Stats: characterize.Stats(t), WebOrigin: characterize.WebOrigin(t), ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardOrders: noDashboardOrders{}, Discovery: &discovery.Module{}, ReviewQueue: &reviewqueue.Module{}, Review: &review.Module{}, Assistant: &assistant.Module{}, CRM: &crm.Module{}, Coupon: &coupon.Module{}, Cart: &cart.Module{}, Ordering: &ordering.Module{}, IM: &im.Module{}, BizCalendar: &bizcalendar.Store{}, Payment: &payment.Module{}, Moderation: &moderation.Module{}, Notification: &notification.Module{}, BuyerPorts: httpbuyer.Ports{Products: s, Skus: s, Stores: stores, Orders: s, CRM: s}, Deletion: offboarding.New(offboarding.Deps{DB: d, Buyer: m, Seller: sellerModule, Identity: id, Orders: s, Ordering: s, Events: bus, Jobs: queue, Now: time.Now}), Identity: id, Delegation: delegation.New(delegation.Deps{Parties: partyfixture.DB(d), Events: events.NewBus(), NewID: uuid.NewV7, DB: d, Identity: id, Seller: sellerModule, Social: &social.Module{}, Now: time.Now, Logger: log}), Images: images, Logger: log})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	stores.current = storeSource{s}
	f := &fixture{stores: stores, seller: sellerModule, base: server.URL, http: server.Client(), buyerToken: buyerToken, adminToken: adminToken, db: d, module: m, id: id, dev: dev, accountID: authenticated.Principal.ID, buyerID: profile.BuyerID, source: s}
	f.app = buyerconnect.NewBuyerAppServiceClient(f.http, f.base, clientOptions(buyerToken)...)
	f.admin = adminconnect.NewBuyerAdminServiceClient(f.http, f.base, clientOptions(adminToken)...)
	f.identity = identityconnect.NewIdentityAppServiceClient(f.http, f.base, clientOptions(buyerToken)...)
	return f
}

type noRegistry struct{}

func (noRegistry) Lookup(context.Context, string) (gcis.Registration, bool, error) {
	return gcis.Registration{}, false, nil
}

type noProducts struct{}

func (noProducts) ProfileUsage(context.Context, int64) (map[int64]int64, error) {
	return map[int64]int64{}, nil
}

func (noProducts) StoreIDs(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error) {
	return nil, nil
}

func (f *fixture) rows(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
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

func address(name string) *pb.Address {
	return &pb.Address{
		ReceiverName: name, ReceiverPhone: "0912345678",
		PostalAddress: &commonpb.PostalAddress{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", AddressLines: []string{"一號"}},
	}
}

func TestConnectAuthorization(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	noLogin := buyerconnect.NewBuyerAppServiceClient(f.http, f.base)
	_, err := noLogin.GetProfile(ctx, connect.NewRequest(&pb.GetProfileRequest{}))
	wantCode(t, err, connect.CodeUnauthenticated, "")
	adminAsBuyer := buyerconnect.NewBuyerAppServiceClient(f.http, f.base, clientOptions(f.adminToken)...)
	_, err = adminAsBuyer.GetProfile(ctx, connect.NewRequest(&pb.GetProfileRequest{}))
	wantCode(t, err, connect.CodePermissionDenied, "")
	accountAsAdmin := adminconnect.NewBuyerAdminServiceClient(f.http, f.base, clientOptions(f.buyerToken)...)
	_, err = accountAsAdmin.GetBuyerStats(ctx, connect.NewRequest(&adminpb.GetBuyerStatsRequest{}))
	wantCode(t, err, connect.CodePermissionDenied, "")
	_, bareToken, err := f.id.DevNewSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	auth, err := f.id.Authenticate(ctx, bareToken)
	if err != nil {
		t.Fatal(err)
	}
	noBuyerID, err := f.module.CurrentBuyerID(ctx, auth.Principal.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.module.CloseForDeletion(ctx, noBuyerID); err != nil {
		t.Fatal(err)
	}
	noBuyer := buyerconnect.NewBuyerAppServiceClient(f.http, f.base, clientOptions(bareToken)...)
	_, err = noBuyer.GetProfile(ctx, connect.NewRequest(&pb.GetProfileRequest{}))
	wantCode(t, err, connect.CodeInternal, "")
}

func TestConnectAddressCap(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	for range buyer.MaxAddresses {
		if _, err := f.app.CreateAddress(ctx, connect.NewRequest(&pb.CreateAddressRequest{Address: address("收件人")})); err != nil {
			t.Fatal(err)
		}
	}
	_, err := f.app.CreateAddress(ctx, connect.NewRequest(&pb.CreateAddressRequest{Address: address("收件人")}))
	wantCode(t, err, connect.CodeFailedPrecondition, "")
	var ce *connect.Error
	localized := ""
	if errors.As(err, &ce) {
		for _, detail := range ce.Details() {
			if v, e := detail.Value(); e == nil {
				if m, ok := v.(*errdetails.LocalizedMessage); ok {
					localized = m.GetMessage()
				}
			}
		}
	}
	if !strings.Contains(localized, "最多 20 筆") {
		t.Fatalf("localized=%q", localized)
	}
	list, err := f.app.ListAddresses(ctx, connect.NewRequest(&pb.ListAddressesRequest{}))
	if err != nil || len(list.Msg.GetAddresses()) != buyer.MaxAddresses || list.Msg.GetNextPageToken() != "" {
		t.Fatalf("list=%d next=%q err=%v", len(list.Msg.GetAddresses()), list.Msg.GetNextPageToken(), err)
	}
	if regions := list.Msg.GetEnabledRegionCodes(); !slices.Equal(regions, []string{"TW"}) {
		t.Fatalf("enabled regions = %v", regions)
	}
}

func TestConnectVersionConflicts(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	profile, err := f.app.GetProfile(ctx, connect.NewRequest(&pb.GetProfileRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	old := profile.Msg.GetProfile().GetEtag()
	_, err = f.app.UpdateProfile(ctx, connect.NewRequest(&pb.UpdateProfileRequest{Profile: &pb.Profile{DisplayName: "新暱稱", Etag: old}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}}}))
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.app.UpdateProfile(ctx, connect.NewRequest(&pb.UpdateProfileRequest{Profile: &pb.Profile{DisplayName: "覆寫", Etag: old}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}}}))
	wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	profile, err = f.app.GetProfile(ctx, connect.NewRequest(&pb.GetProfileRequest{}))
	if err != nil || profile.Msg.GetProfile().GetDisplayName() != "新暱稱" {
		t.Fatalf("profile=%v err=%v", profile, err)
	}
	_, err = f.app.UpdateProfile(ctx, connect.NewRequest(&pb.UpdateProfileRequest{Profile: &pb.Profile{DisplayName: "缺版本"}}))
	wantCode(t, err, connect.CodeInvalidArgument, "")
	created, err := f.app.CreateAddress(ctx, connect.NewRequest(&pb.CreateAddressRequest{Address: address("原名")}))
	if err != nil {
		t.Fatal(err)
	}
	a := created.Msg.GetAddress()
	newAddress := proto.Clone(a).(*pb.Address)
	newAddress.ReceiverName = "新名"
	_, err = f.app.UpdateAddress(ctx, connect.NewRequest(&pb.UpdateAddressRequest{Address: newAddress, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"receiver_name"}}}))
	if err != nil {
		t.Fatal(err)
	}
	newAddress.ReceiverName = "覆寫"
	_, err = f.app.UpdateAddress(ctx, connect.NewRequest(&pb.UpdateAddressRequest{Address: newAddress, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"receiver_name"}}}))
	wantCode(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	stored, err := f.app.GetAddress(ctx, connect.NewRequest(&pb.GetAddressRequest{Id: a.GetId()}))
	if err != nil || stored.Msg.GetAddress().GetReceiverName() != "新名" {
		t.Fatalf("address=%v err=%v", stored, err)
	}
	newAddress.Etag = ""
	_, err = f.app.UpdateAddress(ctx, connect.NewRequest(&pb.UpdateAddressRequest{Address: newAddress}))
	wantCode(t, err, connect.CodeInvalidArgument, "")
}

func TestConnectAddressOwnershipAndPaging(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var rows []*pb.Address
	for _, name := range []string{"王小明甲", "王小明乙", "王小明丙"} {
		resp, err := f.app.CreateAddress(ctx, connect.NewRequest(&pb.CreateAddressRequest{Address: address(name)}))
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, resp.Msg.GetAddress())
	}
	var got []string
	var token string
	for range rows {
		resp, err := f.app.ListAddresses(ctx, connect.NewRequest(&pb.ListAddressesRequest{PageSize: 1, PageToken: token}))
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.Msg.GetAddresses()) != 1 {
			t.Fatalf("page=%v", resp.Msg)
		}
		got = append(got, resp.Msg.GetAddresses()[0].GetId())
		token = resp.Msg.GetNextPageToken()
		if len(got) == 1 {
			if got[0] != rows[0].GetId() || !resp.Msg.GetAddresses()[0].GetDefaultAddress() {
				t.Fatalf("default first: %v", resp.Msg)
			}
			_, err := f.app.ListFavorites(ctx, connect.NewRequest(&pb.ListFavoritesRequest{PageToken: token}))
			wantCode(t, err, connect.CodeInvalidArgument, "")
		}
	}
	if token != "" || len(map[string]bool{got[0]: true, got[1]: true, got[2]: true}) != 3 {
		t.Fatalf("paging=%v token=%q", got, token)
	}
	_, otherToken, err := f.id.DevNewSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	auth, err := f.id.Authenticate(ctx, otherToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.module.CurrentBuyerID(ctx, auth.Principal.ID); err != nil {
		t.Fatalf("another account has no buyer: %v", err)
	}
	other := buyerconnect.NewBuyerAppServiceClient(f.http, f.base, clientOptions(otherToken)...)
	_, err = other.ListAddresses(ctx, connect.NewRequest(&pb.ListAddressesRequest{PageToken: tokenForDifferentCaller(t, f, ctx)}))
	wantCode(t, err, connect.CodeInvalidArgument, "")
	for _, action := range []func(string) error{
		func(id string) error {
			_, err := other.GetAddress(ctx, connect.NewRequest(&pb.GetAddressRequest{Id: id}))
			return err
		},
		func(id string) error {
			a := address("竄改")
			a.Id, a.Etag = id, rows[0].GetEtag()
			_, err := other.UpdateAddress(ctx, connect.NewRequest(&pb.UpdateAddressRequest{Address: a}))
			return err
		},
		func(id string) error {
			_, err := other.DeleteAddress(ctx, connect.NewRequest(&pb.DeleteAddressRequest{Id: id}))
			return err
		},
	} {
		owned := action(rows[0].GetId())
		missing := action("999999999")
		wantCode(t, owned, connect.CodeNotFound, "")
		wantCode(t, missing, connect.CodeNotFound, "")
		if owned.Error() != missing.Error() {
			t.Fatalf("ownership leaked: owned=%v missing=%v", owned, missing)
		}
	}
}

func TestConnectPartialUpdatesAndRequiredClears(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	created, err := f.app.CreateAddress(ctx, connect.NewRequest(&pb.CreateAddressRequest{Address: address("王小明甲")}))
	if err != nil {
		t.Fatal(err)
	}
	a := created.Msg.GetAddress()
	updated, err := f.app.UpdateAddress(ctx, connect.NewRequest(&pb.UpdateAddressRequest{
		Address: &pb.Address{
			Id: a.GetId(), Etag: a.GetEtag(),
			PostalAddress: &commonpb.PostalAddress{RegionCode: "TW", AdministrativeArea: "65000", Locality: "65000010", AddressLines: []string{"二號"}},
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"postal_address"}},
	}))
	if err != nil || updated.Msg.GetAddress().GetPostalAddress().GetLocality() != "65000010" || updated.Msg.GetAddress().GetReceiverName() != a.GetReceiverName() {
		t.Fatalf("partial address=%v err=%v", updated, err)
	}
	a = updated.Msg.GetAddress()
	_, err = f.app.UpdateAddress(ctx, connect.NewRequest(&pb.UpdateAddressRequest{
		Address:    &pb.Address{Id: a.GetId(), Etag: a.GetEtag()},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"postal_address"}},
	}))
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "address.postal_address" {
		t.Fatalf("clear postal_address field=%q", field)
	}
	profile, err := f.app.GetProfile(ctx, connect.NewRequest(&pb.GetProfileRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	changed, err := f.app.UpdateProfile(ctx, connect.NewRequest(&pb.UpdateProfileRequest{
		Profile:    &pb.Profile{Etag: profile.Msg.GetProfile().GetEtag(), Phone: "0912345678"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"phone"}},
	}))
	if err != nil || changed.Msg.GetProfile().GetPhone() != "0912345678" || changed.Msg.GetProfile().GetDisplayName() != profile.Msg.GetProfile().GetDisplayName() {
		t.Fatalf("partial profile=%v err=%v", changed, err)
	}
	_, err = f.app.UpdateProfile(ctx, connect.NewRequest(&pb.UpdateProfileRequest{
		Profile:    &pb.Profile{Etag: changed.Msg.GetProfile().GetEtag()},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}},
	}))
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "profile.display_name" {
		t.Fatalf("clear display_name field=%q", field)
	}
}

func TestConnectDeletedStoreCardsAndUnfollow(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.source.stores[3], f.source.owners[3] = openCard(3, "店家"), 999
	f.source.products[product9] = httpbuyer.ProductInfo{ID: product9, StoreID: 3, Name: "蘋果", MinPrice: 10, MaxPrice: 10, Currency: "TWD", Availability: catalogmod.AvailabilityInStock, Visible: true}
	if _, err := f.app.FollowStore(ctx, connect.NewRequest(&pb.FollowStoreRequest{StoreId: "3"})); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.AddFavorite(ctx, connect.NewRequest(&pb.AddFavoriteRequest{ProductId: product9.String()})); err != nil {
		t.Fatal(err)
	}
	f.source.summaries = []httpbuyer.MerchantSummary{{StoreID: 3, Spent: 100}}
	delete(f.source.stores, 3)
	follows, err := f.app.ListFollows(ctx, connect.NewRequest(&pb.ListFollowsRequest{}))
	if err != nil || len(follows.Msg.GetFollows()) != 1 || follows.Msg.GetFollows()[0].GetStore() != nil || follows.Msg.GetFollows()[0].GetStoreId() != "3" {
		t.Fatalf("follows=%v err=%v", follows, err)
	}
	members, err := f.app.ListMemberCards(ctx, connect.NewRequest(&pb.ListMemberCardsRequest{}))
	if err != nil || len(members.Msg.GetMemberCards()) != 1 || members.Msg.GetMemberCards()[0].GetStore() != nil || members.Msg.GetMemberCards()[0].GetStoreId() != "3" {
		t.Fatalf("members=%v err=%v", members, err)
	}
	favorites, err := f.app.ListFavorites(ctx, connect.NewRequest(&pb.ListFavoritesRequest{}))
	if err != nil || len(favorites.Msg.GetFavorites()) != 1 || favorites.Msg.GetFavorites()[0].GetProduct().GetStore() != nil || favorites.Msg.GetFavorites()[0].GetProduct().GetStoreId() != "3" || favorites.Msg.GetFavorites()[0].GetProduct().GetAvailability() != catalogpb.ProductAvailability_PRODUCT_AVAILABILITY_IN_STOCK {
		t.Fatalf("favorites=%v err=%v", favorites, err)
	}
	if _, err := f.app.UnfollowStore(ctx, connect.NewRequest(&pb.UnfollowStoreRequest{StoreId: "3"})); err != nil {
		t.Fatal(err)
	}
	f.source.storesErr = errors.New("seller unavailable")
	_, err = f.app.ListFavorites(ctx, connect.NewRequest(&pb.ListFavoritesRequest{}))
	wantCode(t, err, connect.CodeUnavailable, "")
}

func tokenForDifferentCaller(t *testing.T, f *fixture, ctx context.Context) string {
	t.Helper()
	resp, err := f.app.ListAddresses(ctx, connect.NewRequest(&pb.ListAddressesRequest{PageSize: 1}))
	if err != nil {
		t.Fatal(err)
	}
	return resp.Msg.GetNextPageToken()
}

func TestConnectPendingAndProductCards(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.source.stores[3], f.source.owners[3] = openCard(3, "店家"), 999
	f.source.stores[4], f.source.owners[4] = openCard(4, "自己"), f.accountID
	f.source.products[product9] = httpbuyer.ProductInfo{ID: product9, StoreID: 3, Name: "蘋果", MinPrice: 10, MaxPrice: 10, Currency: "TWD", Availability: catalogmod.AvailabilityInStock, Visible: true}
	_, err := f.app.AddFavorite(ctx, connect.NewRequest(&pb.AddFavoriteRequest{ProductId: product9.String()}))
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.app.AddFavorite(ctx, connect.NewRequest(&pb.AddFavoriteRequest{ProductId: product10.String()}))
	if err != nil {
		t.Fatal(err)
	}
	sku9 := uuid.MustParse("0190a000-0000-7000-8000-0000000000a9")
	f.source.skus[sku9] = httpbuyer.RestockSku{ProductID: product9}
	_, err = f.app.SubscribeRestock(ctx, connect.NewRequest(&pb.SubscribeRestockRequest{ProductId: product9.String(), SkuId: sku9.String()}))
	if err != nil {
		t.Fatal(err)
	}
	favorites, err := f.app.ListFavorites(ctx, connect.NewRequest(&pb.ListFavoritesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if favorites.Msg.GetTotalSize() != 2 {
		t.Fatalf("total=%d", favorites.Msg.GetTotalSize())
	}
	for _, item := range favorites.Msg.GetFavorites() {
		switch item.GetProduct().GetId() {
		case product9.String():
			if !item.GetProduct().GetRestockSubscribed() {
				t.Fatal("restock missing")
			}
		case product10.String():
			if !item.GetProduct().GetDeleted() || !proto.Equal(item.GetProduct(), &pb.ProductCard{Id: product10.String(), Deleted: true}) {
				t.Fatalf("tombstone=%v", item.GetProduct())
			}
		default:
			t.Fatalf("unexpected product %v", item.GetProduct())
		}
	}
	_, err = f.app.FollowStore(ctx, connect.NewRequest(&pb.FollowStoreRequest{StoreId: "4"}))
	wantCode(t, err, connect.CodeInvalidArgument, "")
	_, err = f.app.FollowStore(ctx, connect.NewRequest(&pb.FollowStoreRequest{StoreId: "999"}))
	wantCode(t, err, connect.CodeNotFound, "")
	if err := f.module.BeginDeletion(ctx, f.buyerID); err != nil {
		t.Fatal(err)
	}
	_, err = f.app.AddFavorite(ctx, connect.NewRequest(&pb.AddFavoriteRequest{ProductId: product11.String()}))
	wantCode(t, err, connect.CodeFailedPrecondition, "")
	_, err = f.app.FollowStore(ctx, connect.NewRequest(&pb.FollowStoreRequest{StoreId: "3"}))
	wantCode(t, err, connect.CodeFailedPrecondition, "")
}

func TestConnectRestockSubscriptionIsPerSKUAndRejectedWhenInStock(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.source.stores[3] = openCard(3, "店家")
	f.source.products[product9] = httpbuyer.ProductInfo{ID: product9, StoreID: 3, Name: "蘋果", MinPrice: 10, MaxPrice: 10, Currency: "TWD", Visible: true}
	soldOut := uuid.MustParse("0190a000-0000-7000-8000-0000000000b1")
	inStock := uuid.MustParse("0190a000-0000-7000-8000-0000000000b2")
	otherProduct := uuid.MustParse("0190a000-0000-7000-8000-0000000000b3")
	discontinued := uuid.MustParse("0190a000-0000-7000-8000-0000000000b4")
	f.source.skus[soldOut] = httpbuyer.RestockSku{ProductID: product9, Availability: catalogmod.AvailabilityOutOfStock}
	f.source.skus[inStock] = httpbuyer.RestockSku{ProductID: product9, Availability: catalogmod.AvailabilityInStock}
	f.source.skus[discontinued] = httpbuyer.RestockSku{ProductID: product9, Availability: catalogmod.AvailabilityDiscontinued}
	f.source.skus[otherProduct] = httpbuyer.RestockSku{ProductID: product10}
	subscribe := func(productID, skuID uuid.UUID) error {
		_, err := f.app.SubscribeRestock(ctx, connect.NewRequest(&pb.SubscribeRestockRequest{ProductId: productID.String(), SkuId: skuID.String()}))
		return err
	}
	wantCode(t, subscribe(product9, inStock), connect.CodeFailedPrecondition, "RESTOCK_SKU_IN_STOCK")
	wantCode(t, subscribe(product9, discontinued), connect.CodeFailedPrecondition, "RESTOCK_PRODUCT_DISCONTINUED")
	wantCode(t, subscribe(product9, uuid.MustParse("0190a000-0000-7000-8000-0000000000ff")), connect.CodeNotFound, "")
	wantCode(t, subscribe(product9, otherProduct), connect.CodeNotFound, "")
	if n := f.rows(t, "SELECT count(*) FROM buyer.restock_subscriptions"); n != 0 {
		t.Fatalf("rejected subscriptions wrote %d rows", n)
	}
	for range 2 {
		if err := subscribe(product9, soldOut); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.rows(t, "SELECT count(*) FROM buyer.restock_subscriptions WHERE sku_id = $1 AND product_id = $2", soldOut, product9); n != 1 {
		t.Fatalf("subscription rows=%d, want 1", n)
	}
	list, err := f.app.ListRestockSubscriptions(ctx, connect.NewRequest(&pb.ListRestockSubscriptionsRequest{}))
	if err != nil || len(list.Msg.GetRestockSubscriptions()) != 1 || list.Msg.GetRestockSubscriptions()[0].GetSkuId() != soldOut.String() || list.Msg.GetRestockSubscriptions()[0].GetProduct().GetId() != product9.String() || !list.Msg.GetRestockSubscriptions()[0].GetProduct().GetRestockSubscribed() {
		t.Fatalf("list=%v err=%v", list, err)
	}
	if _, err := f.app.UnsubscribeRestock(ctx, connect.NewRequest(&pb.UnsubscribeRestockRequest{SkuId: soldOut.String()})); err != nil {
		t.Fatal(err)
	}
	if n := f.rows(t, "SELECT count(*) FROM buyer.restock_subscriptions"); n != 0 {
		t.Fatalf("unsubscribe left %d rows", n)
	}
}

func TestConnectDeleteAccount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	resp, err := f.identity.DeleteAccount(context.Background(), connect.NewRequest(&identitypb.DeleteAccountRequest{}))
	if err != nil || resp.Msg.GetState() != identitypb.DeleteAccountResponse_DELETION_STATE_DELETED {
		t.Fatalf("delete=%v err=%v", resp, err)
	}
	if account, err := f.id.Account(context.Background(), f.accountID); err != nil || !account.Deleted {
		t.Fatalf("account=%+v err=%v", account, err)
	}
	if ds, err := f.module.BatchDisplay(context.Background(), []int64{f.buyerID}); err != nil || len(ds) != 1 || !ds[0].Deleted {
		t.Fatalf("帳號刪了、買家沒關：display=%+v err=%v", ds, err)
	}
}

func requiredPaths(desc protoreflect.MessageDescriptor, prefix []protoreflect.Name) [][]protoreflect.Name {
	var out [][]protoreflect.Name
	for i := range desc.Fields().Len() {
		fd := desc.Fields().Get(i)
		if !rpc.HasBehavior(fd, annotations.FieldBehavior_REQUIRED) {
			continue
		}
		path := append(append([]protoreflect.Name(nil), prefix...), fd.Name())
		out = append(out, path)
		if fd.Kind() == protoreflect.MessageKind && !fd.IsList() && !fd.IsMap() {
			out = append(out, requiredPaths(fd.Message(), path)...)
		}
	}
	return out
}

func clearPath(msg protoreflect.Message, path []protoreflect.Name) {
	for _, name := range path[:len(path)-1] {
		msg = msg.Mutable(msg.Descriptor().Fields().ByName(name)).Message()
	}
	msg.Clear(msg.Descriptor().Fields().ByName(path[len(path)-1]))
}

func pathName(path []protoreflect.Name) string {
	result := ""
	for i, name := range path {
		if i > 0 {
			result += "."
		}
		result += string(name)
	}
	return result
}

func TestRequiredFieldsAreEnforced(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	created, err := f.app.CreateAddress(ctx, connect.NewRequest(&pb.CreateAddressRequest{Address: address("原名")}))
	if err != nil {
		t.Fatal(err)
	}
	profile, err := f.app.GetProfile(ctx, connect.NewRequest(&pb.GetProfileRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		valid func() proto.Message
		call  func(proto.Message) error
	}{
		{func() proto.Message { return &pb.CreateAddressRequest{Address: address("新名")} }, func(m proto.Message) error {
			_, e := f.app.CreateAddress(ctx, connect.NewRequest(m.(*pb.CreateAddressRequest)))
			return e
		}},
		{func() proto.Message {
			a := proto.Clone(created.Msg.GetAddress()).(*pb.Address)
			return &pb.UpdateAddressRequest{Address: a}
		}, func(m proto.Message) error {
			_, e := f.app.UpdateAddress(ctx, connect.NewRequest(m.(*pb.UpdateAddressRequest)))
			return e
		}},
		{func() proto.Message {
			return &pb.UpdateProfileRequest{Profile: &pb.Profile{DisplayName: "暱稱", Etag: profile.Msg.GetProfile().GetEtag()}}
		}, func(m proto.Message) error {
			_, e := f.app.UpdateProfile(ctx, connect.NewRequest(m.(*pb.UpdateProfileRequest)))
			return e
		}},
	}
	checked := 0
	for _, c := range cases {
		for _, path := range requiredPaths(c.valid().ProtoReflect().Descriptor(), nil) {
			name := pathName(path)
			t.Run(string(c.valid().ProtoReflect().Descriptor().Name())+"."+name, func(t *testing.T) {
				msg := c.valid()
				clearPath(msg.ProtoReflect(), path)
				if len(path) == 2 {
					switch request := msg.(type) {
					case *pb.UpdateAddressRequest:
						request.UpdateMask = &fieldmaskpb.FieldMask{Paths: []string{string(path[1])}}
					case *pb.UpdateProfileRequest:
						request.UpdateMask = &fieldmaskpb.FieldMask{Paths: []string{string(path[1])}}
					}
				}
				if got := wantCode(t, c.call(msg), connect.CodeInvalidArgument, ""); got != name {
					t.Fatalf("field=%q want=%q", got, name)
				}
			})
			checked++
		}
	}
	if checked != 12 {
		t.Fatalf("want exactly 12 required fields, got %d", checked)
	}
}

type noDashboardOrders struct{}

func (noDashboardOrders) SalesStats(context.Context, int64, []httpseller.SalesWindow) ([]httpseller.SalesStats, error) {
	return nil, errors.New("not used")
}

func (noDashboardOrders) StatusCounts(context.Context, int64) (httpseller.OrderStatusCounts, error) {
	return httpseller.OrderStatusCounts{}, errors.New("not used")
}

func TestFollowStoreRejectsAStoreThatIsNotPubliclyExposable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.stores.current = f.seller
	_, ownerToken, err := f.id.DevNewSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := f.id.Authenticate(ctx, ownerToken)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := f.seller.Apply(ctx, seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: owner.Principal.ID, StoreName: "還沒通過認證", ContactPhone: "0912345678", Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.app.FollowStore(ctx, connect.NewRequest(&pb.FollowStoreRequest{StoreId: strconv.FormatInt(opened.StoreID, 10)}))
	known := wantCode(t, err, connect.CodeNotFound, "")
	_, err = f.app.FollowStore(ctx, connect.NewRequest(&pb.FollowStoreRequest{StoreId: "999999"}))
	if unknown := wantCode(t, err, connect.CodeNotFound, ""); known != unknown {
		t.Fatalf("不公開（%q）與不存在（%q）不同", known, unknown)
	}
	follows, err := f.app.ListFollows(ctx, connect.NewRequest(&pb.ListFollowsRequest{}))
	if err != nil || len(follows.Msg.GetFollows()) != 0 {
		t.Fatalf("follows=%v err=%v", follows, err)
	}
}

type foundSKUs struct{}

func (foundSKUs) LockForSubscription(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}
