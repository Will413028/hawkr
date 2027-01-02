package buyer

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1"
	catalogpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func usd(minor int64) *moneypb.Money {
	m, err := money.ToProto("USD", minor)
	if err != nil {
		panic(err)
	}
	return m
}

type fakeModule struct {
	Module
	profile model.Profile
}

func (f fakeModule) Profile(context.Context, ids.AccountID) (model.Profile, error) {
	return f.profile, nil
}
func (f fakeModule) CurrentBuyerID(context.Context, ids.AccountID) (ids.BuyerID, error) {
	return f.profile.BuyerID, nil
}
func (f fakeModule) UpdateProfile(context.Context, model.UpdateProfileInput) (model.Profile, error) {
	return f.profile, nil
}

type lookupModule struct {
	Module
	calls *int
	id    uuid.UUID
	err   error
}

func (m lookupModule) CurrentBuyerID(_ context.Context, accountID ids.AccountID) (ids.BuyerID, error) {
	*m.calls++
	if accountID != idfixture.Account(1) {
		return ids.BuyerID{}, errors.New("wrong account")
	}
	return ids.From[ids.BuyerID](m.id), m.err
}

type profileModule struct {
	Module
	calls *int
	err   error
}

func (m profileModule) Profile(_ context.Context, accountID ids.AccountID) (model.Profile, error) {
	*m.calls++
	if accountID != idfixture.Account(1) {
		return model.Profile{}, errors.New("wrong account")
	}
	return model.Profile{BuyerID: idfixture.Buyer(5007), AccountID: idfixture.Account(1), DisplayName: "買家甲", Version: 3}, m.err
}

func (m profileModule) CurrentBuyerID(context.Context, ids.AccountID) (ids.BuyerID, error) {
	*m.calls += 100
	return ids.BuyerID{}, errors.New("GetProfile 不該另外查 buyer_id")
}

func TestGetProfileReadsOnceWithCallerErrorSemantics(t *testing.T) {
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
	calls := 0
	h := mustApp(t, profileModule{calls: &calls}, rpc.Images{}, Ports{})
	resp, err := h.GetProfile(declared(ctx, "GetProfile"), connect.NewRequest(&pb.GetProfileRequest{}))
	if err != nil || calls != 1 || resp.Msg.GetProfile().GetId() != idfixture.Buyer(5007).String() {
		t.Fatalf("resp=%v err=%v lookups=%d", resp, err, calls)
	}
	calls = 0
	h = mustApp(t, profileModule{calls: &calls, err: apperr.DeveloperOnly(apperr.KindNotFound, "buyer profile not found")}, rpc.Images{}, Ports{})
	var ae *apperr.Error
	if _, err := h.GetProfile(declared(ctx, "GetProfile"), connect.NewRequest(&pb.GetProfileRequest{})); calls != 1 || apperr.KindOf(err) != apperr.KindInternal || errors.As(err, &ae) {
		t.Fatalf("err=%v lookups=%d", err, calls)
	}
}

func TestCallerResolvesBuyerIDOnlyForAccounts(t *testing.T) {
	account := func(roles ...identity.Role) context.Context {
		return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1), Roles: roles})
	}
	admin := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(1)})
	for _, tc := range []struct {
		name      string
		ctx       context.Context
		id        uuid.UUID
		err       error
		wantCalls int
		wantID    ids.BuyerID
		wantErr   bool
		wantKind  apperr.Kind
		wantCode  connect.Code
	}{
		{name: "帳號", ctx: account(), id: idfixture.Buyer(5007).UUID(), wantCalls: 1, wantID: idfixture.Buyer(5007)},
		{name: "賣家也是買家", ctx: account(identity.RoleSeller), id: idfixture.Buyer(5007).UUID(), wantCalls: 1, wantID: idfixture.Buyer(5007)},
		{name: "管理員", ctx: admin, wantCode: connect.CodePermissionDenied},
		{name: "未登入", ctx: context.Background(), wantErr: true, wantKind: apperr.KindInternal},
		{name: "存活的帳號沒有買家", ctx: account(), err: apperr.DeveloperOnly(apperr.KindNotFound, "buyer profile not found"), wantCalls: 1, wantErr: true, wantKind: apperr.KindInternal},
		{name: "查詢失敗", ctx: account(), err: apperr.DeveloperOnly(apperr.KindUnavailable, "temporarily unavailable"), wantCalls: 1, wantErr: true, wantKind: apperr.KindUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			h := mustApp(t, lookupModule{calls: &calls, id: tc.id, err: tc.err}, rpc.Images{}, Ports{})
			got, err := h.callers.Buyer(declared(tc.ctx, "ListAddresses"))
			if calls != tc.wantCalls {
				t.Fatalf("lookups=%d want %d", calls, tc.wantCalls)
			}
			switch {
			case tc.wantCode != 0:
				if err == nil || !strings.HasPrefix(err.Error(), tc.wantCode.String()+": ") {
					t.Fatalf("err=%v want %v", err, tc.wantCode)
				}
			case tc.wantErr:
				var ae *apperr.Error
				if err == nil || apperr.KindOf(err) != tc.wantKind || (tc.wantKind == apperr.KindInternal && errors.As(err, &ae)) {
					t.Fatalf("err=%v want kind %v", err, tc.wantKind)
				}
			default:
				if err != nil || got != tc.wantID {
					t.Fatalf("caller=%s err=%v", got, err)
				}
			}
		})
	}
}

type fakeRestocks struct {
	Restocks
	subscribed map[ids.ProductID]bool
}

func (f fakeRestocks) BatchCheckRestock(context.Context, ids.BuyerID, []ids.ProductID) (map[ids.ProductID]bool, error) {
	return f.subscribed, nil
}

type fakeProducts struct {
	cards map[ids.ProductID]ProductInfo
}

func (f fakeProducts) Cards(context.Context, []ids.ProductID, bool) (map[ids.ProductID]ProductInfo, error) {
	return f.cards, nil
}

type fakeStores struct {
	cards       []seller.StoreCard
	public      map[ids.StoreID]seller.Store
	currencyErr error
}

func (f fakeStores) StoreCurrency(context.Context, ids.StoreID) (string, error) {
	if f.currencyErr != nil {
		return "", f.currencyErr
	}
	return "USD", nil
}

func (f fakeStores) StoreCards(context.Context, []ids.StoreID) ([]seller.StoreCard, error) {
	return f.cards, nil
}

func (f fakeStores) PublicStores(_ context.Context, ids []ids.StoreID) ([]seller.Store, error) {
	var out []seller.Store
	for _, id := range ids {
		if s, ok := f.public[id]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}

func TestProductCardsRestockSubscribed(t *testing.T) {
	images, err := rpc.NewImages("http://localhost:8787")
	if err != nil {
		t.Fatal(err)
	}
	h := mustApp(t, fakeModule{}, images, Ports{
		Restocks: fakeRestocks{subscribed: map[ids.ProductID]bool{product9: true}},
		Products: fakeProducts{cards: map[ids.ProductID]ProductInfo{product9: {ID: product9, Name: "蘋果", StoreID: idfixture.Store(3), MinPrice: 20, MaxPrice: 30, Currency: "USD", Availability: catalog.AvailabilityInStock, Visible: true, ImageKey: "products/apple"}}},
		Stores:   fakeStores{cards: []seller.StoreCard{openStoreCard(idfixture.Store(3), "店家", "stores/logo")}},
	}, testStats(&countedRatings{}))
	cards, err := h.productCards(context.Background(), idfixture.Buyer(1), []model.ProductItem{{ID: product9, Time: time.Now()}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if !cards[product9].RestockSubscribed || cards[product9].Availability != catalogpb.ProductAvailability_PRODUCT_AVAILABILITY_IN_STOCK || cards[product9].Store == nil || cards[product9].Image == nil {
		t.Fatalf("card=%+v", cards[product9])
	}
	if got := cards[product9]; !proto.Equal(got.GetMinPrice(), usd(20)) || !proto.Equal(got.GetMaxPrice(), usd(30)) {
		t.Fatalf("min=%v max=%v", got.GetMinPrice(), got.GetMaxPrice())
	}
}

func TestProductCardsOfAProductTheBuyerCannotViewCarryOnlyTheIDAndVisible(t *testing.T) {
	images, err := rpc.NewImages("http://localhost:8787")
	if err != nil {
		t.Fatal(err)
	}
	h := mustApp(t, fakeModule{}, images, Ports{
		Restocks: fakeRestocks{subscribed: map[ids.ProductID]bool{product9: true}},
		Products: fakeProducts{cards: map[ids.ProductID]ProductInfo{product9: {ID: product9, Name: "被下架的商品", StoreID: idfixture.Store(3), MinPrice: 20, MaxPrice: 30, Currency: "USD", Availability: catalog.AvailabilityInStock, ImageKey: "products/apple"}}},
		Stores:   fakeStores{cards: []seller.StoreCard{openStoreCard(idfixture.Store(3), "店家", "stores/logo")}},
	}, testStats(&countedRatings{}))
	cards, err := h.productCards(context.Background(), idfixture.Buyer(1), []model.ProductItem{{ID: product9, Time: time.Now()}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(cards[product9], &pb.ProductCard{Id: product9.String()}) {
		t.Fatalf("card=%+v，不可瀏覽的商品只能有 id", cards[product9])
	}
}

func TestEnumMappings(t *testing.T) {
	if _, err := genderModel(pb.Gender_GENDER_UNSPECIFIED); !isInvalidArgument(err) {
		t.Fatalf("UNSPECIFIED must be invalid_argument, got %v", err)
	}
	for _, tc := range []struct {
		goValue model.Gender
		wire    pb.Gender
	}{{model.Male, pb.Gender_GENDER_MALE}, {model.Female, pb.Gender_GENDER_FEMALE}, {model.Other, pb.Gender_GENDER_OTHER}} {
		if genderPB(tc.goValue) != tc.wire {
			t.Fatal(tc)
		}
		back, err := genderModel(tc.wire)
		if err != nil || back != tc.goValue {
			t.Fatalf("gender roundtrip %v: %v", tc, err)
		}
	}
	if statusPB(model.Active) != pb.BuyerStatus_BUYER_STATUS_ACTIVE || statusPB(model.PendingDeletion) != pb.BuyerStatus_BUYER_STATUS_PENDING_DELETION {
		t.Fatal("status mapping")
	}
}

func TestBuyerServiceRequiredRequests(t *testing.T) {
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
	h := mustApp(t, fakeModule{profile: model.Profile{BuyerID: idfixture.Buyer(7), AccountID: idfixture.Account(1), Version: 1}}, rpc.Images{}, Ports{})
	for _, call := range []func() error{
		func() error {
			_, err := h.GetAddress(declared(ctx, "GetAddress"), connect.NewRequest(&pb.GetAddressRequest{}))
			return err
		},
		func() error {
			_, err := h.CreateAddress(declared(ctx, "CreateAddress"), connect.NewRequest(&pb.CreateAddressRequest{}))
			return err
		},
		func() error {
			_, err := h.UpdateProfile(declared(ctx, "UpdateProfile"), connect.NewRequest(&pb.UpdateProfileRequest{}))
			return err
		},
		func() error {
			_, err := h.UpdateProfile(declared(ctx, "UpdateProfile"), connect.NewRequest(&pb.UpdateProfileRequest{
				Profile:    &pb.Profile{Etag: rpc.Etag(1)},
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"avatar_staged_token"}},
			}))
			return err
		},
		func() error {
			_, err := h.AddFavorite(declared(ctx, "AddFavorite"), connect.NewRequest(&pb.AddFavoriteRequest{}))
			return err
		},
		func() error {
			_, err := h.FollowStore(declared(ctx, "FollowStore"), connect.NewRequest(&pb.FollowStoreRequest{}))
			return err
		},
	} {
		if err := call(); err == nil {
			t.Fatal("required field accepted")
		}
	}
}

func TestUpdateProfileAvatarTokenInMaskValidation(t *testing.T) {
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
	h := mustApp(t, fakeModule{profile: model.Profile{BuyerID: idfixture.Buyer(7), AccountID: idfixture.Account(1), Version: 1}}, rpc.Images{}, Ports{})
	_, err := h.UpdateProfile(declared(ctx, "UpdateProfile"), connect.NewRequest(&pb.UpdateProfileRequest{
		Profile: &pb.Profile{
			Etag:              rpc.Etag(1),
			AvatarStagedToken: "   ",
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"avatar_staged_token"}},
	}))
	if err == nil {
		t.Fatal("expected error when avatar_staged_token is in mask but token is empty")
	}
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("err kind = %v, want KindInvalidInput", apperr.KindOf(err))
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) || len(ae.FieldViolations()) == 0 || ae.FieldViolations()[0].Field != "profile.avatar_staged_token" {
		t.Fatalf("expected violation on profile.avatar_staged_token, got %v", err)
	}
}

type updateRecorderModule struct {
	fakeModule
	recorded model.UpdateProfileInput
	calls    int
}

func (m *updateRecorderModule) UpdateProfile(_ context.Context, in model.UpdateProfileInput) (model.Profile, error) {
	m.recorded = in
	m.calls++
	return m.profile, nil
}

func TestUpdateProfileWildcardMaskWithoutAvatarToken(t *testing.T) {
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
	m := &updateRecorderModule{fakeModule: fakeModule{profile: model.Profile{BuyerID: idfixture.Buyer(7), AccountID: idfixture.Account(1), Version: 1}}}
	h := mustApp(t, m, rpc.Images{}, Ports{})
	_, err := h.UpdateProfile(declared(ctx, "UpdateProfile"), connect.NewRequest(&pb.UpdateProfileRequest{
		Profile: &pb.Profile{
			DisplayName: "新暱稱",
			Etag:        rpc.Etag(1),
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"*"}},
	}))
	if err != nil {
		t.Fatalf("wildcard mask failed: %v", err)
	}
	if m.recorded.AvatarStagedToken != nil {
		t.Fatalf("expected AvatarStagedToken to be nil under wildcard mask without token, got %q", *m.recorded.AvatarStagedToken)
	}
	if m.recorded.DisplayName == nil || *m.recorded.DisplayName != "新暱稱" {
		t.Fatalf("expected DisplayName '新暱稱', got %v", m.recorded.DisplayName)
	}
}

func TestToProfileGenderIsSetOnlyWhenStored(t *testing.T) {
	h := mustApp(t, fakeModule{}, rpc.Images{}, Ports{})
	if got := h.toProfile(model.Profile{BuyerID: idfixture.Buyer(7)}); got.Gender != nil {
		t.Fatalf("no stored gender must leave the field unset, got %v", got.Gender)
	}
	female := model.Female
	got := h.toProfile(model.Profile{BuyerID: idfixture.Buyer(7), Gender: &female})
	if got.Gender == nil || *got.Gender != pb.Gender_GENDER_FEMALE {
		t.Fatalf("stored FEMALE must read back as FEMALE, got %v", got.Gender)
	}
}

func TestUpdateProfileGender(t *testing.T) {
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
	other := pb.Gender_GENDER_OTHER
	unspecified := pb.Gender_GENDER_UNSPECIFIED
	run := func(msg *pb.Profile, paths []string) (*updateRecorderModule, error) {
		m := &updateRecorderModule{fakeModule: fakeModule{profile: model.Profile{BuyerID: idfixture.Buyer(7), AccountID: idfixture.Account(1), Version: 1}}}
		h := mustApp(t, m, rpc.Images{}, Ports{})
		msg.Etag = rpc.Etag(1)
		req := &pb.UpdateProfileRequest{Profile: msg}
		if paths != nil {
			req.UpdateMask = &fieldmaskpb.FieldMask{Paths: paths}
		}
		_, err := h.UpdateProfile(declared(ctx, "UpdateProfile"), connect.NewRequest(req))
		return m, err
	}
	t.Run("mask gender with a value converts it", func(t *testing.T) {
		m, err := run(&pb.Profile{Gender: &other}, []string{"gender"})
		if err != nil || m.recorded.Gender == nil || *m.recorded.Gender != model.Other {
			t.Fatalf("err=%v gender=%v", err, m.recorded.Gender)
		}
	})
	t.Run("mask gender without a value clears", func(t *testing.T) {
		m, err := run(&pb.Profile{DisplayName: "x"}, []string{"gender"})
		if err != nil || m.recorded.Gender == nil || *m.recorded.Gender != "" {
			t.Fatalf("err=%v gender=%v", err, m.recorded.Gender)
		}
	})
	t.Run("mask gender with UNSPECIFIED is rejected before the module", func(t *testing.T) {
		m, err := run(&pb.Profile{Gender: &unspecified}, []string{"gender"})
		if !isInvalidArgument(err) || m.calls != 0 {
			t.Fatalf("err=%v calls=%d", err, m.calls)
		}
	})
	t.Run("no mask with UNSPECIFIED is rejected", func(t *testing.T) {
		m, err := run(&pb.Profile{Gender: &unspecified}, nil)
		if !isInvalidArgument(err) || m.calls != 0 {
			t.Fatalf("err=%v calls=%d", err, m.calls)
		}
	})
	t.Run("no mask and no gender leaves gender alone", func(t *testing.T) {
		m, err := run(&pb.Profile{DisplayName: "新暱稱"}, nil)
		if err != nil || m.recorded.Gender != nil {
			t.Fatalf("err=%v gender=%v", err, m.recorded.Gender)
		}
	})
}

var product9 = ids.MustParse[ids.ProductID]("0190a000-0000-7000-8000-000000000009")

type visitCall struct {
	buyerID   ids.BuyerID
	productID ids.ProductID
}

type visitModule struct {
	fakeModule
	calls   *[]visitCall
	visitID uuid.UUID
}

func (m visitModule) CurrentBuyerID(context.Context, ids.AccountID) (ids.BuyerID, error) {
	return ids.From[ids.BuyerID](m.visitID), nil
}
func (m visitModule) RecordVisit(_ context.Context, buyerID ids.BuyerID, productID ids.ProductID) error {
	*m.calls = append(*m.calls, visitCall{buyerID, productID})
	return nil
}

type forbiddenProducts struct{ t *testing.T }

func (f forbiddenProducts) Cards(context.Context, []ids.ProductID, bool) (map[ids.ProductID]ProductInfo, error) {
	f.t.Error("RecordVisit must not call the product port")
	return nil, errors.New("product service down")
}

func TestRecordVisitDoesNotTouchTheProductPort(t *testing.T) {
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
	var calls []visitCall
	h := mustApp(t, visitModule{calls: &calls, visitID: idfixture.Buyer(5007).UUID()}, rpc.Images{}, Ports{Products: forbiddenProducts{t}})
	if _, err := h.RecordVisit(declared(ctx, "RecordVisit"), connect.NewRequest(&pb.RecordVisitRequest{ProductId: product9.String()})); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0] != (visitCall{idfixture.Buyer(5007), product9}) {
		t.Fatalf("RecordVisit calls=%v", calls)
	}
}

func openStoreCard(id ids.StoreID, name, logo string) seller.StoreCard {
	return seller.StoreCard{StoreID: id, StoreCode: idfixture.Number(id.UUID()) + 2600000000, Name: &name, LogoKey: &logo, Status: seller.CardOpen}
}

func isInvalidArgument(err error) bool {
	return err != nil && strings.HasPrefix(err.Error(), connect.CodeInvalidArgument.String()+":")
}

type addressPageModule struct {
	fakeModule
}

func (addressPageModule) PageAddresses(context.Context, model.AddressListInput) (model.AddressPage, error) {
	return model.AddressPage{}, nil
}

func TestListAddressesReturnsTheEnabledRegions(t *testing.T) {
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
	h := mustApp(t, addressPageModule{fakeModule{profile: model.Profile{BuyerID: idfixture.Buyer(5007)}}}, rpc.Images{}, Ports{})
	resp, err := h.ListAddresses(declared(ctx, "ListAddresses"), connect.NewRequest(&pb.ListAddressesRequest{}))
	if err != nil || !slices.Equal(resp.Msg.GetEnabledRegionCodes(), []string{"TW"}) {
		t.Fatalf("enabled regions = %v err=%v", resp.Msg.GetEnabledRegionCodes(), err)
	}
}
