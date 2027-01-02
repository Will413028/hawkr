package seller

import (
	"uuid"

	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"
	moneypb "google.golang.org/genproto/googleapis/type/money"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	modshipping "github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type idCall struct {
	storeID ids.StoreID
	id      uuid.UUID
	version int64
}

type fakeShippingProfileModule struct {
	Module
	Shipping
	profiles []modshipping.ShippingProfile
	usage    map[ids.ShippingProfileID]int64
	saved    modshipping.ShippingProfileInput
	saves    int
	creates  int
	deleted  idCall
	options  []modshipping.ShippingOption
	optionIn modshipping.ShippingOptionInput
	optDel   idCall
}

func (f *fakeShippingProfileModule) ShippingOptions(context.Context, ids.StoreID) ([]modshipping.ShippingOption, error) {
	return f.options, nil
}

func (f *fakeShippingProfileModule) CreateShippingOption(_ context.Context, in modshipping.ShippingOptionInput) (modshipping.ShippingOption, error) {
	f.optionIn = in
	return modshipping.ShippingOption{ID: optionOID(5), StoreID: in.StoreID, Name: in.Name, Version: 1}, nil
}

func (f *fakeShippingProfileModule) UpdateShippingOption(_ context.Context, in modshipping.ShippingOptionInput) (modshipping.ShippingOption, error) {
	f.optionIn = in
	return modshipping.ShippingOption{ID: in.OptionID, StoreID: in.StoreID, Name: in.Name, Version: in.ExpectedVersion + 1, ZoneCount: 2}, nil
}

func (f *fakeShippingProfileModule) DeleteShippingOption(_ context.Context, storeID ids.StoreID, id ids.ShippingOptionID, version int64) error {
	f.optDel = idCall{storeID, id.UUID(), version}
	return nil
}

func (f *fakeShippingProfileModule) ShippingProfiles(context.Context, ids.StoreID) ([]modshipping.ShippingProfile, error) {
	return f.profiles, nil
}

func (f *fakeShippingProfileModule) ShippingProfile(_ context.Context, _ ids.StoreID, id ids.ShippingProfileID) (modshipping.ShippingProfile, error) {
	for _, p := range f.profiles {
		if p.ID == id {
			return p, nil
		}
	}
	return modshipping.ShippingProfile{}, apperr.DeveloperOnly(apperr.KindNotFound, "missing")
}

func (f *fakeShippingProfileModule) ShippingProfileUsage(context.Context, ids.StoreID) (map[ids.ShippingProfileID]int64, error) {
	return f.usage, nil
}

func (f *fakeShippingProfileModule) CreateShippingProfile(ctx context.Context, in modshipping.ShippingProfileInput) (modshipping.ShippingProfile, error) {
	f.creates++
	return f.UpdateShippingProfile(ctx, in)
}

func (f *fakeShippingProfileModule) UpdateShippingProfile(_ context.Context, in modshipping.ShippingProfileInput) (modshipping.ShippingProfile, error) {
	f.saved = in
	f.saves++
	at := time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC)
	return modshipping.ShippingProfile{Profile: modshipping.Profile{ID: profileOID(9), StoreID: in.StoreID, Name: in.Name, IsDefault: in.IsDefault, HandlingDays: in.HandlingDays, Version: in.ExpectedVersion + 1, Zones: in.Zones}, CreatedAt: at, UpdatedAt: at}, nil
}

func (f *fakeShippingProfileModule) DeleteShippingProfile(_ context.Context, storeID ids.StoreID, id ids.ShippingProfileID, version int64) error {
	f.deleted = idCall{storeID, id.UUID(), version}
	return nil
}

func profileApp(t *testing.T, m Module) *App {
	t.Helper()
	app := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	if counts, ok := m.(ProfileProductCounts); ok {
		app.counts = counts
	}
	return app
}

func twd(units int64) *moneypb.Money { return &moneypb.Money{CurrencyCode: "TWD", Units: units} }

func validProfileMsg() *pb.ShippingProfile {
	return &pb.ShippingProfile{
		Name: "一般", IsDefault: true, HandlingDays: 2,
		Zones: []*pb.ShippingZone{{
			Name:    "台灣",
			Members: []*pb.ShippingZoneMember{{RegionCode: "TW"}, {RegionCode: "TW", AdministrativeArea: "10016"}},
			Rates: []*pb.ShippingRate{
				{
					OptionId: oid(4).String(), Kind: pb.ShippingRateKind_SHIPPING_RATE_KIND_PER_ITEM, Amount: twd(60),
					AdditionalItemAmount: twd(20), FreeShippingThreshold: twd(500), TransitDaysMin: 1, TransitDaysMax: 3,
				},
				{OptionId: oid(6).String(), Kind: pb.ShippingRateKind_SHIPPING_RATE_KIND_FLAT, Amount: twd(150), TransitDaysMin: 1, TransitDaysMax: 1},
			},
		}},
	}
}

func TestShippingProfileMethodsDeclareTheirCapabilities(t *testing.T) {
	for proc, want := range map[string]model.Capability{
		sellerv1connect.SellerAppServiceCreateMyShippingProfileProcedure:   model.CapStorefrontWrite,
		sellerv1connect.SellerAppServiceUpdateMyShippingProfileProcedure:   model.CapStorefrontWrite,
		sellerv1connect.SellerAppServiceDeleteMyShippingProfileProcedure:   model.CapStorefrontWrite,
		sellerv1connect.SellerAppServiceListMyShippingProfilesProcedure:    model.CapAccountSelfRead,
		sellerv1connect.SellerAppServiceGetMyShippingProfileProcedure:      model.CapAccountSelfRead,
		sellerv1connect.SellerAppServiceListShippingZoneTemplatesProcedure: model.CapAccountSelfRead,
		sellerv1connect.SellerAppServiceListMyShippingOptionsProcedure:     model.CapAccountSelfRead,
		sellerv1connect.SellerAppServiceCreateMyShippingOptionProcedure:    model.CapStorefrontWrite,
		sellerv1connect.SellerAppServiceUpdateMyShippingOptionProcedure:    model.CapStorefrontWrite,
		sellerv1connect.SellerAppServiceDeleteMyShippingOptionProcedure:    model.CapStorefrontWrite,
	} {
		if got := declarations[proc]; got.Capability != want || got.Exemption != "" {
			t.Errorf("%s 的宣告 = %+v", proc, got)
		}
	}
}

func TestUpdateMyShippingProfileMapsMoneyZonesAndTheActingStore(t *testing.T) {
	m := &fakeShippingProfileModule{}
	h := profileApp(t, m)
	msg := validProfileMsg()
	msg.ProfileId, msg.Etag = oid(9).String(), "4"
	resp, err := h.UpdateMyShippingProfile(ctxWithStore(currentStore()), connect.NewRequest(&pb.UpdateMyShippingProfileRequest{Profile: msg}))
	if err != nil {
		t.Fatal(err)
	}
	in := m.saved
	if in.StoreID != idfixture.Store(11) || in.ProfileID != profileOID(9) || in.ExpectedVersion != 4 || in.Name != "一般" || !in.IsDefault || in.HandlingDays != 2 || len(in.Zones) != 1 {
		t.Fatalf("saved = %+v", in)
	}
	z := in.Zones[0]
	if len(z.Members) != 2 || z.Members[1].AdministrativeArea != "10016" || len(z.Rates) != 2 {
		t.Fatalf("zone = %+v", z)
	}
	r := z.Rates[0]
	if r.OptionID != optionOID(4) || r.Kind != modshipping.RatePerItem || r.Currency != "TWD" || r.Amount != 60 || r.AdditionalItemAmount != 20 || r.FreeShippingThreshold == nil || *r.FreeShippingThreshold != 500 || r.TransitDaysMin != 1 || r.TransitDaysMax != 3 {
		t.Fatalf("rate = %+v", r)
	}
	if second := z.Rates[1]; second.OptionID != optionOID(6) || second.Amount != 150 || second.TransitDaysMax != 1 {
		t.Fatalf("second rate = %+v", second)
	}
	out := resp.Msg.GetProfile()
	if out.GetProfileId() != oid(9).String() || out.GetEtag() != "5" || out.GetHandlingDays() != 2 || out.GetZones()[0].GetRates()[0].GetOptionId() != oid(4).String() ||
		out.GetZones()[0].GetRates()[0].GetFreeShippingThreshold().GetUnits() != 500 || out.GetZones()[0].GetRates()[0].GetAdditionalItemAmount().GetUnits() != 20 {
		t.Fatalf("response = %+v", out)
	}
}

func updatableProfileMsg() *pb.ShippingProfile {
	msg := validProfileMsg()
	msg.ProfileId, msg.Etag = oid(9).String(), "4"
	return msg
}

func TestUpdateMyShippingProfileRejectsBadInputBeforeTheModule(t *testing.T) {
	m := &fakeShippingProfileModule{}
	h := profileApp(t, m)
	mixed := updatableProfileMsg()
	mixed.Zones[0].Rates[0].FreeShippingThreshold = &moneypb.Money{CurrencyCode: "USD", Units: 5}
	fractional := updatableProfileMsg()
	fractional.Zones[0].Rates[0].Amount = &moneypb.Money{CurrencyCode: "TWD", Units: 1, Nanos: 500_000_000}
	noRate := updatableProfileMsg()
	noRate.Zones[0].Rates[0].Amount = nil
	badOption := updatableProfileMsg()
	badOption.Zones[0].Rates[0].OptionId = "x"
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
		"沒有費率金額":     {noRate, apperr.KindInvalidInput},
		"壞的選項 ID":    {badOption, apperr.KindInvalidInput},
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
	msg.ProfileId, msg.Etag = oid(9).String(), "4"
	if _, err := h.CreateMyShippingProfile(ctxWithStore(currentStore()), connect.NewRequest(&pb.CreateMyShippingProfileRequest{Profile: msg})); err != nil {
		t.Fatal(err)
	}
	if m.creates != 1 || !m.saved.ProfileID.IsZero() || m.saved.ExpectedVersion != 0 || m.saved.StoreID != idfixture.Store(11) {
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
	rate := modshipping.Rate{OptionID: optionOID(4), Kind: modshipping.RateFlat, Currency: "TWD", Amount: 300, TransitDaysMin: 1, TransitDaysMax: 2}
	m := &fakeShippingProfileModule{
		profiles: []modshipping.ShippingProfile{
			{Profile: modshipping.Profile{ID: profileOID(1), Name: "預設", IsDefault: true, Version: 2, Zones: []modshipping.Zone{{Name: "台灣", Rates: []modshipping.Rate{rate}}}}, CreatedAt: at, UpdatedAt: at},
			{Profile: modshipping.Profile{ID: profileOID(2), Name: "大件", Version: 1, Zones: []modshipping.Zone{{Name: "台灣", Rates: []modshipping.Rate{rate}}}}, CreatedAt: at, UpdatedAt: at},
		},
		usage: map[ids.ShippingProfileID]int64{profileOID(2): 3},
	}
	resp, err := profileApp(t, m).ListMyShippingProfiles(ctxWithStore(currentStore()), connect.NewRequest(&pb.ListMyShippingProfilesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Msg.GetProfiles()
	if len(got) != 2 || got[0].GetProductCount() != 0 || got[1].GetProductCount() != 3 || got[1].GetEtag() != "1" || got[1].GetZones()[0].GetRates()[0].GetAmount().GetUnits() != 300 {
		t.Fatalf("profiles = %+v", got)
	}
	if got[1].GetZones()[0].GetRates()[0].GetAdditionalItemAmount() != nil {
		t.Fatal("固定運費不帶每多一件的金額")
	}
}

func TestDeleteMyShippingProfileSendsTheStoreAndVersion(t *testing.T) {
	m := &fakeShippingProfileModule{}
	_, err := profileApp(t, m).DeleteMyShippingProfile(ctxWithStore(currentStore()), connect.NewRequest(&pb.DeleteMyShippingProfileRequest{ProfileId: oid(7).String(), Etag: "3"}))
	if err != nil || m.deleted != (idCall{idfixture.Store(11), oid(7), 3}) {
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
	if err != nil || len(resp.Msg.GetTemplates()) != 1 || resp.Msg.GetTemplates()[0].GetKey() != modshipping.TemplateTaiwanOffshoreIslands || len(resp.Msg.GetTemplates()[0].GetMembers()) != 6 {
		t.Fatalf("templates = %+v err=%v", resp, err)
	}
	if regions := resp.Msg.GetEnabledRegionCodes(); !slices.Equal(regions, []string{"TW"}) {
		t.Fatalf("enabled regions = %v", regions)
	}
}

func TestShippingOptionPathsPointAtRequestFields(t *testing.T) {
	if missing := rpc.CheckFieldPaths((&pb.UpdateMyShippingOptionRequest{}).ProtoReflect().Descriptor(), shippingOptionPaths); len(missing) > 0 {
		t.Fatalf("不存在的路徑 %v", missing)
	}
}

func TestShippingOptionHandlersMapIdentityEtagAndTheActingStore(t *testing.T) {
	m := &fakeShippingProfileModule{options: []modshipping.ShippingOption{{ID: optionOID(4), StoreID: idfixture.Store(11), Name: "標準運費", Version: 3, ZoneCount: 2}}}
	h := profileApp(t, m)
	ctx := ctxWithStore(currentStore())
	list, err := h.ListMyShippingOptions(ctx, connect.NewRequest(&pb.ListMyShippingOptionsRequest{}))
	if err != nil || len(list.Msg.GetOptions()) != 1 {
		t.Fatalf("list = %+v err=%v", list, err)
	}
	if o := list.Msg.GetOptions()[0]; o.GetOptionId() != oid(4).String() || o.GetEtag() != "3" || o.GetZoneCount() != 2 || o.GetName() != "標準運費" {
		t.Fatalf("option = %+v", o)
	}
	created, err := h.CreateMyShippingOption(ctx, connect.NewRequest(&pb.CreateMyShippingOptionRequest{Option: &pb.ShippingOption{OptionId: oid(9).String(), Etag: "8", Name: "快遞"}}))
	if err != nil || m.optionIn != (modshipping.ShippingOptionInput{StoreID: idfixture.Store(11), Name: "快遞"}) || created.Msg.GetOption().GetOptionId() != oid(5).String() {
		t.Fatalf("create in=%+v err=%v", m.optionIn, err)
	}
	updated, err := h.UpdateMyShippingOption(ctx, connect.NewRequest(&pb.UpdateMyShippingOptionRequest{Option: &pb.ShippingOption{OptionId: oid(4).String(), Etag: "3", Name: "改名"}}))
	if err != nil || m.optionIn != (modshipping.ShippingOptionInput{StoreID: idfixture.Store(11), OptionID: optionOID(4), ExpectedVersion: 3, Name: "改名"}) || updated.Msg.GetOption().GetEtag() != "4" {
		t.Fatalf("update in=%+v err=%v", m.optionIn, err)
	}
	if _, err := h.DeleteMyShippingOption(ctx, connect.NewRequest(&pb.DeleteMyShippingOptionRequest{OptionId: oid(4).String(), Etag: "3"})); err != nil || m.optDel != (idCall{idfixture.Store(11), oid(4), 3}) {
		t.Fatalf("delete = %v err=%v", m.optDel, err)
	}
}

func TestShippingOptionHandlersRejectBadInputBeforeTheModule(t *testing.T) {
	m := &fakeShippingProfileModule{}
	h := profileApp(t, m)
	ctx := ctxWithStore(currentStore())
	for name, msg := range map[string]*pb.ShippingOption{
		"沒有 option": nil,
		"沒有 ID":     {Etag: "3", Name: "a"},
		"壞的 ID":     {OptionId: "x", Etag: "3", Name: "a"},
		"沒有 etag":   {OptionId: oid(4).String(), Name: "a"},
	} {
		if _, err := h.UpdateMyShippingOption(ctx, connect.NewRequest(&pb.UpdateMyShippingOptionRequest{Option: msg})); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：err=%v", name, err)
		}
	}
	if _, err := h.DeleteMyShippingOption(ctx, connect.NewRequest(&pb.DeleteMyShippingOptionRequest{OptionId: oid(4).String(), Etag: "x"})); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Errorf("壞的 etag：%v", err)
	}
	if m.optionIn != (modshipping.ShippingOptionInput{}) || m.optDel != (idCall{}) {
		t.Fatalf("不合法的請求送到了模組：%+v %v", m.optionIn, m.optDel)
	}
}

func optionOID(n int) ids.ShippingOptionID { return ids.From[ids.ShippingOptionID](oid(n)) }

func profileOID(n int) ids.ShippingProfileID { return ids.From[ids.ShippingProfileID](oid(n)) }

func oid(n int) uuid.UUID { return uuid.UUID{6: 0x70, 8: 0x80, 15: byte(n)} }
