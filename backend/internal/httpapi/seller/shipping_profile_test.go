package seller

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"
	moneypb "google.golang.org/genproto/googleapis/type/money"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/shipzone"
)

type fakeShippingProfileModule struct {
	Module
	profiles []model.ShippingProfile
	usage    map[int64]int64
	saved    model.ShippingProfileInput
	saves    int
	creates  int
	deleted  [3]int64
}

func (f *fakeShippingProfileModule) ShippingProfiles(context.Context, int64) ([]model.ShippingProfile, error) {
	return f.profiles, nil
}

func (f *fakeShippingProfileModule) ShippingProfile(_ context.Context, _, id int64) (model.ShippingProfile, error) {
	for _, p := range f.profiles {
		if p.ID == id {
			return p, nil
		}
	}
	return model.ShippingProfile{}, apperr.NotFound("missing")
}

func (f *fakeShippingProfileModule) ShippingProfileUsage(context.Context, int64) (map[int64]int64, error) {
	return f.usage, nil
}

func (f *fakeShippingProfileModule) CreateShippingProfile(ctx context.Context, in model.ShippingProfileInput) (model.ShippingProfile, error) {
	f.creates++
	return f.UpdateShippingProfile(ctx, in)
}

func (f *fakeShippingProfileModule) UpdateShippingProfile(_ context.Context, in model.ShippingProfileInput) (model.ShippingProfile, error) {
	f.saved = in
	f.saves++
	at := time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC)
	return model.ShippingProfile{Profile: shipzone.Profile{ID: 9, StoreID: in.StoreID, Name: in.Name, IsDefault: in.IsDefault, Version: in.ExpectedVersion + 1, Zones: in.Zones}, CreatedAt: at, UpdatedAt: at}, nil
}

func (f *fakeShippingProfileModule) DeleteShippingProfile(_ context.Context, storeID, id, version int64) error {
	f.deleted = [3]int64{storeID, id, version}
	return nil
}

func profileApp(t *testing.T, m Module) *App {
	t.Helper()
	return mustApp(t, m, nil, rpc.Images{}, Dashboard{}, testStats(fakeFollowerCounts{}, fakeRatings{}))
}

func twd(units int64) *moneypb.Money { return &moneypb.Money{CurrencyCode: "TWD", Units: units} }

func validProfileMsg() *pb.ShippingProfile {
	return &pb.ShippingProfile{
		Name: "一般", IsDefault: true,
		Zones: []*pb.ShippingZone{{
			Name: "台灣", HandlingDays: 2, TransitDaysMin: 1, TransitDaysMax: 3,
			Members: []*pb.ShippingZoneMember{{RegionCode: "TW"}, {RegionCode: "TW", AdministrativeArea: "10016"}},
			Rate: &pb.ShippingRate{
				Kind: pb.ShippingRateKind_SHIPPING_RATE_KIND_PER_ITEM, Amount: twd(60),
				AdditionalItemAmount: twd(20), FreeShippingThreshold: twd(500),
			},
		}},
	}
}

func TestShippingProfileMethodsDeclareTheirCapabilities(t *testing.T) {
	for proc, want := range map[string]model.Capability{
		sellerv1alpha1connect.SellerAppServiceCreateMyShippingProfileProcedure:   model.CapStorefrontWrite,
		sellerv1alpha1connect.SellerAppServiceUpdateMyShippingProfileProcedure:   model.CapStorefrontWrite,
		sellerv1alpha1connect.SellerAppServiceDeleteMyShippingProfileProcedure:   model.CapStorefrontWrite,
		sellerv1alpha1connect.SellerAppServiceListMyShippingProfilesProcedure:    model.CapAccountSelfRead,
		sellerv1alpha1connect.SellerAppServiceGetMyShippingProfileProcedure:      model.CapAccountSelfRead,
		sellerv1alpha1connect.SellerAppServiceListShippingZoneTemplatesProcedure: model.CapAccountSelfRead,
	} {
		if got := declarations[proc]; got.capability != want || got.exemptReason != "" {
			t.Errorf("%s 的宣告 = %+v", proc, got)
		}
	}
}

func TestUpdateMyShippingProfileMapsMoneyZonesAndTheActingStore(t *testing.T) {
	m := &fakeShippingProfileModule{}
	h := profileApp(t, m)
	msg := validProfileMsg()
	msg.ProfileId, msg.Etag = "9", "4"
	resp, err := h.UpdateMyShippingProfile(ctxWithStore(currentStore()), connect.NewRequest(&pb.UpdateMyShippingProfileRequest{Profile: msg}))
	if err != nil {
		t.Fatal(err)
	}
	in := m.saved
	if in.StoreID != 11 || in.ProfileID != 9 || in.ExpectedVersion != 4 || in.Name != "一般" || !in.IsDefault || len(in.Zones) != 1 {
		t.Fatalf("saved = %+v", in)
	}
	z := in.Zones[0]
	if z.HandlingDays != 2 || z.TransitDaysMax != 3 || len(z.Members) != 2 || z.Members[1].AdministrativeArea != "10016" {
		t.Fatalf("zone = %+v", z)
	}
	r := z.Rate
	if r.Kind != shipzone.RatePerItem || r.Currency != "TWD" || r.Amount != 60 || r.AdditionalItemAmount != 20 || r.FreeShippingThreshold == nil || *r.FreeShippingThreshold != 500 {
		t.Fatalf("rate = %+v", r)
	}
	out := resp.Msg.GetProfile()
	if out.GetProfileId() != "9" || out.GetEtag() != "5" || out.GetZones()[0].GetRate().GetFreeShippingThreshold().GetUnits() != 500 || out.GetZones()[0].GetRate().GetAdditionalItemAmount().GetUnits() != 20 {
		t.Fatalf("response = %+v", out)
	}
}

func updatableProfileMsg() *pb.ShippingProfile {
	msg := validProfileMsg()
	msg.ProfileId, msg.Etag = "9", "4"
	return msg
}

func TestUpdateMyShippingProfileRejectsBadInputBeforeTheModule(t *testing.T) {
	m := &fakeShippingProfileModule{}
	h := profileApp(t, m)
	mixed := updatableProfileMsg()
	mixed.Zones[0].Rate.FreeShippingThreshold = &moneypb.Money{CurrencyCode: "USD", Units: 5}
	fractional := updatableProfileMsg()
	fractional.Zones[0].Rate.Amount = &moneypb.Money{CurrencyCode: "TWD", Units: 1, Nanos: 500_000_000}
	noRate := updatableProfileMsg()
	noRate.Zones[0].Rate = nil
	badID := updatableProfileMsg()
	badID.ProfileId = "abc"
	noID := updatableProfileMsg()
	noID.ProfileId = ""
	badEtag := updatableProfileMsg()
	badEtag.Etag = "x"
	noEtag := updatableProfileMsg()
	noEtag.Etag = ""
	for name, c := range map[string]struct {
		profile *pb.ShippingProfile
		kind    apperr.Kind
	}{
		"沒有 profile": {nil, apperr.KindInvalidInput},
		"幣別不一致":      {mixed, apperr.KindInvalidInput},
		"小數超過最小單位":   {fractional, apperr.KindInvalidInput},
		"沒有費率":       {noRate, apperr.KindInvalidInput},
		"壞的 ID":      {badID, apperr.KindInvalidInput},
		"沒有 ID":      {noID, apperr.KindInvalidInput},
		"壞的 etag":    {badEtag, apperr.KindVersionConflict},
		"沒有 etag":    {noEtag, apperr.KindInvalidInput},
	} {
		_, err := h.UpdateMyShippingProfile(ctxWithStore(currentStore()), connect.NewRequest(&pb.UpdateMyShippingProfileRequest{Profile: c.profile}))
		if apperr.KindOf(err) != c.kind {
			t.Errorf("%s：err=%v", name, err)
		}
	}
	if m.saves != 0 {
		t.Fatalf("不合法的請求送到了模組：%d", m.saves)
	}
}

func TestCreateMyShippingProfileIgnoresIdentityAndEtagAndUsesTheCreatePath(t *testing.T) {
	m := &fakeShippingProfileModule{}
	h := profileApp(t, m)
	msg := validProfileMsg()
	msg.ProfileId, msg.Etag = "9", "4"
	if _, err := h.CreateMyShippingProfile(ctxWithStore(currentStore()), connect.NewRequest(&pb.CreateMyShippingProfileRequest{Profile: msg})); err != nil {
		t.Fatal(err)
	}
	if m.creates != 1 || m.saved.ProfileID != 0 || m.saved.ExpectedVersion != 0 || m.saved.StoreID != 11 {
		t.Fatalf("creates=%d saved=%+v", m.creates, m.saved)
	}
}

func TestShippingProfilePathsPointAtRequestFields(t *testing.T) {
	if missing := rpc.CheckFieldPaths((&pb.UpdateMyShippingProfileRequest{}).ProtoReflect().Descriptor(), shippingProfilePaths); len(missing) > 0 {
		t.Fatalf("不存在的路徑 %v", missing)
	}
}

func TestListMyShippingProfilesCarriesProductCounts(t *testing.T) {
	at := time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC)
	rate := shipzone.Rate{Kind: shipzone.RateFlat, Currency: "TWD", Amount: 300}
	m := &fakeShippingProfileModule{
		profiles: []model.ShippingProfile{
			{Profile: shipzone.Profile{ID: 1, Name: "預設", IsDefault: true, Version: 2, Zones: []shipzone.Zone{{Name: "台灣", Rate: rate}}}, CreatedAt: at, UpdatedAt: at},
			{Profile: shipzone.Profile{ID: 2, Name: "大件", Version: 1, Zones: []shipzone.Zone{{Name: "台灣", Rate: rate}}}, CreatedAt: at, UpdatedAt: at},
		},
		usage: map[int64]int64{2: 3},
	}
	resp, err := profileApp(t, m).ListMyShippingProfiles(ctxWithStore(currentStore()), connect.NewRequest(&pb.ListMyShippingProfilesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Msg.GetProfiles()
	if len(got) != 2 || got[0].GetProductCount() != 0 || got[1].GetProductCount() != 3 || got[1].GetEtag() != "1" || got[1].GetZones()[0].GetRate().GetAmount().GetUnits() != 300 {
		t.Fatalf("profiles = %+v", got)
	}
	if got[1].GetZones()[0].GetRate().GetAdditionalItemAmount() != nil {
		t.Fatal("固定運費不帶每多一件的金額")
	}
}

func TestDeleteMyShippingProfileSendsTheStoreAndVersion(t *testing.T) {
	m := &fakeShippingProfileModule{}
	_, err := profileApp(t, m).DeleteMyShippingProfile(ctxWithStore(currentStore()), connect.NewRequest(&pb.DeleteMyShippingProfileRequest{ProfileId: "7", Etag: "3"}))
	if err != nil || m.deleted != [3]int64{11, 7, 3} {
		t.Fatalf("deleted = %v err=%v", m.deleted, err)
	}
}

func TestShippingProfileHandlersWithoutAnActingStoreFailClosed(t *testing.T) {
	m := &fakeShippingProfileModule{}
	h := profileApp(t, m)
	if _, err := h.ListMyShippingProfiles(context.Background(), connect.NewRequest(&pb.ListMyShippingProfilesRequest{})); apperr.KindOf(err) != apperr.KindInternal {
		t.Fatalf("list: %v", err)
	}
	if _, err := h.CreateMyShippingProfile(context.Background(), connect.NewRequest(&pb.CreateMyShippingProfileRequest{Profile: validProfileMsg()})); apperr.KindOf(err) != apperr.KindInternal || m.saves != 0 {
		t.Fatalf("create: %v saves=%d", err, m.saves)
	}
	if _, err := h.UpdateMyShippingProfile(context.Background(), connect.NewRequest(&pb.UpdateMyShippingProfileRequest{Profile: validProfileMsg()})); apperr.KindOf(err) != apperr.KindInternal || m.saves != 0 {
		t.Fatalf("update: %v saves=%d", err, m.saves)
	}
}

func TestListShippingZoneTemplatesReturnsTheOffshoreIslands(t *testing.T) {
	resp, err := profileApp(t, &fakeShippingProfileModule{}).ListShippingZoneTemplates(ctxWithStore(currentStore()), connect.NewRequest(&pb.ListShippingZoneTemplatesRequest{}))
	if err != nil || len(resp.Msg.GetTemplates()) != 1 || resp.Msg.GetTemplates()[0].GetKey() != shipzone.TemplateTaiwanOffshoreIslands || len(resp.Msg.GetTemplates()[0].GetMembers()) != 6 {
		t.Fatalf("templates = %+v err=%v", resp, err)
	}
}
