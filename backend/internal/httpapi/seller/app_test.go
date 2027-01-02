package seller

import (
	"context"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeModule struct {
	Module
	Shipping
	Sanctions
	update     model.UpdateProfileInput
	updates    int
	actor      *delegatedactor.Actor
	updated    model.Store
	apply      model.ApplyInput
	applyErr   error
	completed  bool
	opening    model.StoreOpening
	openingErr error
	openingFor ids.AccountID
}

func (f *fakeModule) StoreOpening(_ context.Context, accountID ids.AccountID) (model.StoreOpening, error) {
	f.openingFor = accountID
	return f.opening, f.openingErr
}

func (f *fakeModule) Apply(_ context.Context, in model.ApplyInput) (model.Store, error) {
	f.apply = in
	return f.updated, f.applyErr
}

func (f *fakeModule) CompleteOnboarding(_ context.Context, storeID ids.StoreID, version int64) (model.Store, error) {
	f.update = model.UpdateProfileInput{StoreID: storeID, ExpectedVersion: version}
	f.completed = true
	return f.updated, nil
}

func (f *fakeModule) UpdateProfile(_ context.Context, in model.UpdateProfileInput, actor *delegatedactor.Actor) (model.Store, error) {
	f.update = in
	f.updates++
	f.actor = actor
	return f.updated, nil
}

func (f *fakeModule) ShippingFeeConfigured(context.Context, ids.StoreID) (bool, error) {
	return false, nil
}

func ctxWithStore(s model.Store) context.Context {
	return context.WithValue(context.Background(), storeKey{}, s)
}

func currentStore() model.Store {
	text := func(s string) *string { return &s }
	return model.Store{
		Profile: model.Profile{
			StoreName: "範例小農", Description: text("介紹"),
			Address: &postaladdr.Address{RegionCode: "TW", PostalCode: "100", AdministrativeArea: "63000", Locality: "63000050"},
		},
		StoreID: idfixture.Store(11), StoreCode: 2600000001, AccountID: idfixture.Account(7), Currency: "TWD", Version: 3, Status: model.Active, Sanctions: model.NoSanctions(),
		Conditions: model.Conditions{Derived: true, Active: true, NotClosing: true, StoreName: true, Address: true},
	}
}

func TestUpdateMyStoreAppliesTheMask(t *testing.T) {
	m := &fakeModule{updated: currentStore()}
	h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	req := connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store:      &pb.Store{StoreName: "新店名", Description: "不該套用", Etag: "3"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"store_name"}},
	})
	if _, err := h.UpdateMyStore(ctxWithStore(currentStore()), req); err != nil {
		t.Fatal(err)
	}
	in := m.update
	if in.StoreID != idfixture.Store(11) || in.ExpectedVersion != 3 || in.StoreName == nil || *in.StoreName != "新店名" || in.Description != nil || in.Address != nil {
		t.Fatalf("input=%+v", in)
	}

	req = connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store:      &pb.Store{Etag: "3"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"address"}},
	})
	if _, err := h.UpdateMyStore(ctxWithStore(currentStore()), req); err != nil {
		t.Fatal(err)
	}
	if in = m.update; in.Address == nil || !reflect.DeepEqual(*in.Address, postaladdr.Address{}) {
		t.Fatalf("clearing address failed: %+v", in)
	}

	req = connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store: &pb.Store{
			Address: &commonpb.PostalAddress{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050"},
			Etag:    "3",
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"address"}},
	})
	if _, err := h.UpdateMyStore(ctxWithStore(currentStore()), req); err != nil {
		t.Fatal(err)
	}
	if in = m.update; in.Address == nil || !reflect.DeepEqual(*in.Address, postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050"}) {
		t.Fatalf("town only address failed: %+v", in)
	}
}

func TestGetMyStoreReturnsTheStoreCurrency(t *testing.T) {
	h := mustApp(t, &fakeModule{}, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	resp, err := h.GetMyStore(ctxWithStore(currentStore()), connect.NewRequest(&pb.GetMyStoreRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.Msg.GetStore().GetCurrencyCode(); got != "TWD" {
		t.Fatalf("currency_code = %q", got)
	}
}

func TestOnboardingIsOnlyCompletedByItsOwnMethod(t *testing.T) {
	m := &fakeModule{updated: currentStore()}
	h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	if _, err := h.UpdateMyStore(ctxWithStore(currentStore()), connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store: &pb.Store{OnboardingCompleted: true, Etag: "3"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"onboarding_completed"}},
	})); err != nil || m.completed {
		t.Fatalf("err=%v input=%+v", err, m.update)
	}
	if _, err := h.CompleteMyStoreOnboarding(ctxWithStore(currentStore()), connect.NewRequest(&pb.CompleteMyStoreOnboardingRequest{Etag: "3"})); err != nil {
		t.Fatal(err)
	}
	if in := m.update; !m.completed || in.StoreID != idfixture.Store(11) || in.ExpectedVersion != 3 || in.StoreName != nil || in.LogoToken != "" {
		t.Fatalf("input=%+v", in)
	}
	if _, err := h.CompleteMyStoreOnboarding(ctxWithStore(currentStore()), connect.NewRequest(&pb.CompleteMyStoreOnboardingRequest{})); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("missing etag err=%v", err)
	}
}

func TestUpdateMyStoreSendsTheStagedTokensListedInTheMask(t *testing.T) {
	m := &fakeModule{updated: currentStore()}
	h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	store := &pb.Store{Etag: "3", LogoStagedToken: "logo-token", CoverStagedToken: "cover-token"}
	if _, err := h.UpdateMyStore(ctxWithStore(currentStore()), connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store: store, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"logo_staged_token"}},
	})); err != nil {
		t.Fatal(err)
	}
	if in := m.update; in.LogoToken != "logo-token" || in.CoverToken != "" || in.UploaderID != idfixture.Account(7) {
		t.Fatalf("input=%+v", in)
	}
	if _, err := h.UpdateMyStore(ctxWithStore(currentStore()), connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store: store, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"store_name"}},
	})); err != nil {
		t.Fatal(err)
	}
	if in := m.update; in.LogoToken != "" || in.CoverToken != "" {
		t.Fatalf("tokens outside the mask were sent: %+v", in)
	}
}

func TestFieldPathsPointAtRequestFields(t *testing.T) {
	for name, c := range map[string]struct {
		paths rpc.FieldPaths
		req   interface {
			ProtoReflect() protoreflect.Message
		}
	}{"update": {updatePaths, &pb.UpdateMyStoreRequest{}}, "apply": {applyPaths, &pb.ApplyStoreRequest{}}} {
		if missing := rpc.CheckFieldPaths(c.req.ProtoReflect().Descriptor(), c.paths); len(missing) > 0 {
			t.Errorf("%s：不存在的路徑 %v", name, missing)
		}
	}
	for _, field := range []string{"LogoToken", "CoverToken"} {
		if _, ok := updatePaths[field]; !ok {
			t.Errorf("%s 沒有對應到請求的欄位", field)
		}
	}
}

func TestApplyStoreSendsExactlyTheFieldsTheModuleAccepts(t *testing.T) {
	m := &fakeModule{updated: currentStore()}
	h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	req := connect.NewRequest(&pb.ApplyStoreRequest{
		StoreName: "新店", Description: "介紹", ContactPhone: "0912345678",
		Address: &commonpb.PostalAddress{
			RegionCode: "TW", PostalCode: "999", AdministrativeArea: "63000", Locality: "63000050", AddressLines: []string{"一號"},
		},
		Prize: "金牌",
		AcceptedAgreements: []*pb.AgreementAcceptance{
			{Kind: pb.AgreementKind_AGREEMENT_KIND_SELLER_TERMS, Version: "2026-10-15"},
		},
	})
	req.Header().Set("User-Agent", "hk-test/1.0")
	if _, err := h.ApplyStore(declared(rpc.WithClientIP(accountContext(idfixture.Account(7)), "203.0.113.9"), "ApplyStore"), req); err != nil {
		t.Fatal(err)
	}
	want := model.ApplyInput{
		AccountID: idfixture.Account(7), StoreName: "新店", Description: "介紹", ContactPhone: "0912345678", Address: &postaladdr.Address{RegionCode: "TW", PostalCode: "999", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"一號"}}, Prize: "金牌",
		AcceptedAgreements: []model.AgreementAcceptance{{Kind: model.AgreementSellerTerms, Version: "2026-10-15"}},
		ClientIP:           "203.0.113.9", UserAgent: "hk-test/1.0",
	}
	if !reflect.DeepEqual(m.apply, want) {
		t.Fatalf("input=%+v", m.apply)
	}
	fields := (&pb.ApplyStoreRequest{}).ProtoReflect().Descriptor().Fields()
	inputFields := reflect.TypeFor[model.ApplyInput]().NumField() - 3
	if fields.Len() != inputFields {
		t.Fatalf("ApplyStoreRequest 有 %d 個欄位，ApplyInput 接受 %d 個", fields.Len(), inputFields)
	}
}

func TestApplyStoreForwardsUnrecognizedAgreementKindsAsInvalid(t *testing.T) {
	m := &fakeModule{updated: currentStore()}
	h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	_, err := h.ApplyStore(declared(accountContext(idfixture.Account(7)), "ApplyStore"), connect.NewRequest(&pb.ApplyStoreRequest{
		StoreName: "新店",
		AcceptedAgreements: []*pb.AgreementAcceptance{
			{Kind: pb.AgreementKind_AGREEMENT_KIND_UNSPECIFIED, Version: "2026-10-07"},
			{Kind: pb.AgreementKind(99), Version: "2026-10-07"},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	got := m.apply.AcceptedAgreements
	if len(got) != 2 || got[0].Kind != "" || got[1].Kind != "99" {
		t.Fatalf("AcceptedAgreements=%+v", got)
	}
	for _, a := range got {
		if slices.Contains(model.AgreementKinds(), a.Kind) {
			t.Fatalf("無效的種類被當成有效：%+v", a)
		}
	}
}

func TestApplyStoreErrorsAndMissingPrincipal(t *testing.T) {
	m := &fakeModule{applyErr: apperr.DeveloperOnly(apperr.KindInvalidInput, "store name is required").On("StoreName")}
	h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	_, err := h.ApplyStore(declared(accountContext(idfixture.Account(7)), "ApplyStore"), connect.NewRequest(&pb.ApplyStoreRequest{}))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("err=%v", err)
	}
	if _, err := h.ApplyStore(declared(context.Background(), "ApplyStore"), connect.NewRequest(&pb.ApplyStoreRequest{StoreName: "x"})); apperr.KindOf(err) != apperr.KindInternal {
		t.Fatalf("err=%v", err)
	}
}

func TestGetMyStoreListsEveryCapabilityStatusInProtoNumberOrder(t *testing.T) {
	m := &fakeModule{}
	h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	resp, err := h.GetMyStore(ctxWithStore(currentStore()), connect.NewRequest(&pb.GetMyStoreRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	caps := resp.Msg.GetCapabilities()
	if len(caps) != len(model.AllCapabilities()) {
		t.Fatalf("capabilities=%v", caps)
	}
	for i, st := range caps {
		if want := capabilityPB(model.AllCapabilities()[i]); st.GetCapability() != want {
			t.Fatalf("position %d is %v, want %v", i, st.GetCapability(), want)
		}
		if st.GetActive() != (len(st.GetMissing()) == 0) || !slices.IsSorted(st.GetMissing()) {
			t.Fatalf("status %v is inconsistent", st)
		}
	}
	byCapability := func(c pb.SellerCapability) *pb.CapabilityStatus { return CapabilityStatusOf(t, caps, c) }
	if st := byCapability(pb.SellerCapability_SELLER_CAPABILITY_STOREFRONT_WRITE); !st.GetActive() {
		t.Fatalf("storefront write=%v", st)
	}
	wantListing := []pb.SellerRequirement{pb.SellerRequirement_SELLER_REQUIREMENT_ONBOARDING_COMPLETE, pb.SellerRequirement_SELLER_REQUIREMENT_LOGO}
	if st := byCapability(pb.SellerCapability_SELLER_CAPABILITY_PUBLIC_LISTING); st.GetActive() || !slices.Equal(st.GetMissing(), wantListing) {
		t.Fatalf("public listing=%v", st)
	}
}

type fakeFollowers struct {
	input    buyer.SubscribersInput
	page     buyer.SubscriberPage
	displays []buyer.Display
}

func (f *fakeFollowers) Subscribers(_ context.Context, in buyer.SubscribersInput) (buyer.SubscriberPage, error) {
	f.input = in
	return f.page, nil
}

func (f *fakeFollowers) BatchDisplay(context.Context, []ids.BuyerID) ([]buyer.Display, error) {
	return f.displays, nil
}

func TestListMyFollowersPagesTheActingStoresFollowers(t *testing.T) {
	at := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	name := "小明"
	f := &fakeFollowers{
		page:     buyer.SubscriberPage{Items: []buyer.Subscriber{{BuyerID: idfixture.Buyer(5), Time: at}, {BuyerID: idfixture.Buyer(4), Time: at}}, Next: &buyer.Cursor{ID: idfixture.Buyer(4).UUID(), Time: at}},
		displays: []buyer.Display{{BuyerID: idfixture.Buyer(5), DisplayName: &name}, {BuyerID: idfixture.Buyer(4), Deleted: true}},
	}
	h := mustApp(t, &fakeModule{}, f, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	resp, err := h.ListMyFollowers(ctxWithStore(currentStore()), connect.NewRequest(&pb.ListMyFollowersRequest{PageSize: 2}))
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Msg
	if f.input.StoreID != idfixture.Store(11) || f.input.PageSize != 2 || f.input.After != nil || len(got.GetFollowers()) != 2 ||
		got.GetFollowers()[0].GetBuyer().GetDisplayName() != "小明" || !got.GetFollowers()[1].GetBuyer().GetDeleted() || got.GetNextPageToken() == "" {
		t.Fatalf("input=%+v resp=%v", f.input, got)
	}
	if _, err := h.ListMyFollowers(ctxWithStore(currentStore()), connect.NewRequest(&pb.ListMyFollowersRequest{PageToken: got.GetNextPageToken()})); err != nil || f.input.After == nil || f.input.After.ID != idfixture.Buyer(4).UUID() {
		t.Fatalf("err=%v input=%+v", err, f.input)
	}
	other := currentStore()
	other.StoreID = idfixture.Store(12)
	if _, err := h.ListMyFollowers(ctxWithStore(other), connect.NewRequest(&pb.ListMyFollowersRequest{PageToken: got.GetNextPageToken()})); err == nil {
		t.Fatalf("token from another store accepted: %v", err)
	}
}

func TestUpdateMyStoreRequiresTheStoreAndTheEtag(t *testing.T) {
	h := mustApp(t, &fakeModule{}, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	for name, store := range map[string]*pb.Store{"沒有 store": nil, "沒有 etag": {StoreName: "x"}} {
		_, err := h.UpdateMyStore(ctxWithStore(currentStore()), connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(), Store: store}))
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：err=%v", name, err)
		}
	}
}

func TestHandlersWithoutAnActingStoreFailClosed(t *testing.T) {
	h := mustApp(t, &fakeModule{}, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	_, err := h.GetMyStore(context.Background(), connect.NewRequest(&pb.GetMyStoreRequest{}))
	if apperr.KindOf(err) != apperr.KindInternal {
		t.Fatalf("err=%v", err)
	}
	if _, err := h.CloseMyStore(context.Background(), connect.NewRequest(&pb.CloseMyStoreRequest{})); apperr.KindOf(err) != apperr.KindInternal {
		t.Fatalf("err=%v", err)
	}
}

func TestUpdateMyStoreRejectsAnEmptyStagedTokenInTheMask(t *testing.T) {
	for _, path := range []string{"logo_staged_token", "cover_staged_token"} {
		m := &fakeModule{updated: currentStore()}
		h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
		_, err := h.UpdateMyStore(ctxWithStore(currentStore()), connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
			Store: &pb.Store{Etag: "3"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{path}},
		}))
		if apperr.KindOf(err) != apperr.KindInvalidInput || (m.update != model.UpdateProfileInput{}) || !strings.Contains(err.Error(), path) {
			t.Fatalf("%s: err=%v update=%+v", path, err, m.update)
		}
	}
}

func TestListMyFollowersRejectsAvatarsThatAreNotObjectKeys(t *testing.T) {
	at := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	name, avatar := "小明", "https://cdn.example.com/a.png"
	f := &fakeFollowers{
		page:     buyer.SubscriberPage{Items: []buyer.Subscriber{{BuyerID: idfixture.Buyer(5), Time: at}}},
		displays: []buyer.Display{{BuyerID: idfixture.Buyer(5), DisplayName: &name, Avatar: &avatar}},
	}
	h := mustApp(t, &fakeModule{}, f, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	_, err := h.ListMyFollowers(ctxWithStore(currentStore()), connect.NewRequest(&pb.ListMyFollowersRequest{}))
	if apperr.KindOf(err) != apperr.KindUnavailable {
		t.Fatalf("err=%v", err)
	}
}

func TestListMyFollowersRejectsAMalformedCursor(t *testing.T) {
	f := &fakeFollowers{}
	h := mustApp(t, &fakeModule{}, f, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	scope := rpc.PageScope(sellerv1connect.SellerAppServiceListMyFollowersProcedure, idfixture.Store(11))
	token := rpc.TokenFor(scope, buyer.Cursor{})
	_, err := h.ListMyFollowers(ctxWithStore(currentStore()), connect.NewRequest(&pb.ListMyFollowersRequest{PageToken: token}))
	if err == nil || !strings.HasPrefix(err.Error(), "invalid_argument") || !f.input.StoreID.IsZero() {
		t.Fatalf("err=%v", err)
	}
}

func TestUpdateMyStoreRejectsTheRemovedFoodBusinessPath(t *testing.T) {
	m := &fakeModule{updated: currentStore()}
	h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	_, err := h.UpdateMyStore(ctxWithStore(currentStore()), connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: uuid.New().String(),
		Store:      &pb.Store{Etag: "3"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"food_business"}},
	}))
	if err == nil || !strings.HasPrefix(err.Error(), "invalid_argument") || !m.update.StoreID.IsZero() {
		t.Fatalf("err=%v update=%+v", err, m.update)
	}
}

func TestGetMyStoreSuspendedAgreesWithTheNotSuspendedRequirement(t *testing.T) {
	for _, suspended := range []bool{false, true} {
		st := currentStore()
		st.Sanctions = sanctionsOf(suspended)
		m := &fakeModule{}
		h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
		resp, err := h.GetMyStore(ctxWithStore(st), connect.NewRequest(&pb.GetMyStoreRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		missing := false
		for _, c := range resp.Msg.GetCapabilities() {
			if slices.Contains(c.GetMissing(), pb.SellerRequirement_SELLER_REQUIREMENT_NOT_SUSPENDED) {
				missing = true
			}
		}
		if resp.Msg.GetSuspended() != suspended || missing != suspended {
			t.Fatalf("Store.Suspended=%v：suspended=%v，能力缺 NOT_SUSPENDED=%v", suspended, resp.Msg.GetSuspended(), missing)
		}
	}
}

func sanctionsOf(suspended bool) *model.Sanctions {
	if !suspended {
		return model.NoSanctions()
	}
	return model.SanctionedBy(model.EffectiveRestriction{Kind: model.RestrictionSuspended, SourceID: ids.New[ids.MeasureID](uuid.NewV7), Basis: moderation.BasisViolation})
}

func TestGetMyStoreOpeningMapsTheModuleAnswer(t *testing.T) {
	var unavailable []model.OpeningUnavailability
	for _, b := range []model.OpeningBlocker{model.OpeningTerminated, model.OpeningSuspended, model.OpeningAccountDeleting, model.OpeningBuyerRestricted, model.OpeningStoreExists} {
		unavailable = append(unavailable, model.OpeningUnavailability{Blocker: b, Message: b.Text(uitext.ZhTW)})
	}
	m := &fakeModule{opening: model.StoreOpening{Unavailable: unavailable}}
	h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	got, err := h.GetMyStoreOpening(declared(accountContext(idfixture.Account(7)), "GetMyStoreOpening"), connect.NewRequest(&pb.GetMyStoreOpeningRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	want := []pb.StoreOpeningUnavailableReason{
		pb.StoreOpeningUnavailableReason_STORE_OPENING_UNAVAILABLE_REASON_TERMINATED, pb.StoreOpeningUnavailableReason_STORE_OPENING_UNAVAILABLE_REASON_SUSPENDED,
		pb.StoreOpeningUnavailableReason_STORE_OPENING_UNAVAILABLE_REASON_ACCOUNT_DELETING, pb.StoreOpeningUnavailableReason_STORE_OPENING_UNAVAILABLE_REASON_BUYER_RESTRICTED,
		pb.StoreOpeningUnavailableReason_STORE_OPENING_UNAVAILABLE_REASON_STORE_EXISTS,
	}
	if m.openingFor != idfixture.Account(7) || got.Msg.GetCanApplyStore() || len(got.Msg.GetUnavailabilities()) != len(want) {
		t.Fatalf("for=%s got=%v", m.openingFor, got.Msg)
	}
	for i, u := range got.Msg.GetUnavailabilities() {
		if u.GetReason() != want[i] || u.GetMessage().GetLocale() != "zh-TW" || u.GetMessage().GetMessage() != unavailable[i].Blocker.Text(uitext.ZhTW).String() || u.GetMessage().GetMessage() == "" {
			t.Fatalf("unavailabilities[%d]=%v", i, u)
		}
	}
	m.opening = model.StoreOpening{CanApply: true}
	got, err = h.GetMyStoreOpening(declared(accountContext(idfixture.Account(7)), "GetMyStoreOpening"), connect.NewRequest(&pb.GetMyStoreOpeningRequest{}))
	if err != nil || !got.Msg.GetCanApplyStore() || len(got.Msg.GetUnavailabilities()) != 0 {
		t.Fatalf("可以開店：%v %v", got, err)
	}
	if _, err := h.GetMyStoreOpening(declared(context.Background(), "GetMyStoreOpening"), connect.NewRequest(&pb.GetMyStoreOpeningRequest{})); apperr.KindOf(err) != apperr.KindInternal {
		t.Fatalf("沒有呼叫者：%v", err)
	}
	if got := rpc.EnumMismatches[pb.StoreOpeningUnavailableReason](model.OpeningBlockerValues()); len(got) != 0 {
		t.Fatalf("StoreOpeningUnavailableReason：%v", got)
	}
}
