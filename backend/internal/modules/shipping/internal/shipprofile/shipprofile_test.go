package shipprofile

import (
	"context"
	"errors"
	"testing"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/zone"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func rate(option int, amount int64) zone.Rate {
	return zone.Rate{OptionID: optionOID(option), Kind: zone.RateFlat, Currency: "TWD", Amount: amount, TransitDaysMin: 1, TransitDaysMax: 3}
}

func zoneOf(name string, members ...zone.Member) zone.Zone {
	return zone.Zone{Name: name, Members: members, Rates: []zone.Rate{rate(1, 60)}}
}

func input(zones ...zone.Zone) model.ShippingProfileInput {
	return model.ShippingProfileInput{StoreID: idfixture.Store(1), Name: "一般", IsDefault: true, HandlingDays: 3, Zones: zones}
}

func fields(err error) map[string]bool {
	out := map[string]bool{}
	var e *apperr.Error
	errors.As(err, &e)
	if e == nil {
		return out
	}
	for _, v := range e.FieldViolations() {
		out[v.Field] = true
	}
	return out
}

func TestValidateAcceptsADisjointProfile(t *testing.T) {
	rest := zoneOf("其他")
	rest.IsRestOfWorld = true
	in := input(
		zoneOf("本島", zone.Member{RegionCode: "TW", AdministrativeArea: "63000"}),
		zoneOf("離島", zone.Member{RegionCode: "TW", AdministrativeArea: "10016"}),
		rest,
	)
	if err := Validate(context.Background(), "TWD", in); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejectsOverlappingMembersInOneProfile(t *testing.T) {
	in := input(
		zoneOf("台灣", zone.Member{RegionCode: "TW"}),
		zoneOf("離島", zone.Member{RegionCode: "TW", AdministrativeArea: "10016"}),
	)
	err := Validate(context.Background(), "TWD", in)
	if apperr.KindOf(err) != apperr.KindInvalidInput || !fields(err)["Zones[1].Members"] {
		t.Fatalf("err = %v, fields = %v", err, fields(err))
	}
}

func TestValidateRejectsOverlapInsideOneZone(t *testing.T) {
	in := input(zoneOf("台灣", zone.Member{RegionCode: "TW"}, zone.Member{RegionCode: "TW", AdministrativeArea: "10016"}))
	err := Validate(context.Background(), "TWD", in)
	if !fields(err)["Zones[0].Members"] {
		t.Fatalf("fields = %v", fields(err))
	}
}

func TestValidateChecksZonesAndRates(t *testing.T) {
	bad := zoneOf("", zone.Member{RegionCode: "tw"})
	bad.Rates = []zone.Rate{{OptionID: optionOID(1), Kind: "WEIGHT", Currency: "USD", Amount: -1, AdditionalItemAmount: 5, FreeShippingThreshold: i64(0), TransitDaysMin: 5, TransitDaysMax: 2}}
	in := input(bad)
	in.HandlingDays = 8
	err := Validate(context.Background(), "TWD", in)
	want := []string{
		"HandlingDays", "Zones[0].Name", "Zones[0].Members[0]",
		"Zones[0].Rates[0].TransitDays", "Zones[0].Rates[0].Kind", "Zones[0].Rates[0].Currency", "Zones[0].Rates[0].Amount", "Zones[0].Rates[0].FreeShippingThreshold",
	}
	got := fields(err)
	for _, f := range want {
		if !got[f] {
			t.Errorf("缺欄位錯誤 %s；實際 %v", f, got)
		}
	}
}

func TestValidateRuleBoundaries(t *testing.T) {
	ok := func(mutate func(*zone.Zone)) error {
		z := zoneOf("本島", zone.Member{RegionCode: "TW"})
		mutate(&z)
		return Validate(context.Background(), "TWD", input(z))
	}
	for name, c := range map[string]struct {
		mutate func(*zone.Zone)
		valid  bool
	}{
		"門檻 1":          {func(z *zone.Zone) { z.Rates[0].FreeShippingThreshold = i64(1) }, true},
		"零運費有門檻":        {func(z *zone.Zone) { z.Rates[0].Amount = 0; z.Rates[0].FreeShippingThreshold = i64(500) }, false},
		"零運費沒有門檻":       {func(z *zone.Zone) { z.Rates[0].Amount = 0 }, true},
		"固定運費不能設每多一件":   {func(z *zone.Zone) { z.Rates[0].AdditionalItemAmount = 5 }, false},
		"按件數可設每多一件":     {func(z *zone.Zone) { z.Rates[0].Kind = zone.RatePerItem; z.Rates[0].AdditionalItemAmount = 5 }, true},
		"運送天數 1 到 90":   {func(z *zone.Zone) { z.Rates[0].TransitDaysMax = 90 }, true},
		"運送天數上限 91":     {func(z *zone.Zone) { z.Rates[0].TransitDaysMax = 91 }, false},
		"一般區域沒有成員":      {func(z *zone.Zone) { z.Members = nil }, false},
		"locality 沒有縣市": {func(z *zone.Zone) { z.Members = []zone.Member{{RegionCode: "TW", Locality: "10014160"}} }, false},
		"其他地區帶成員":       {func(z *zone.Zone) { z.IsRestOfWorld = true }, false},
		"其他地區沒有成員":      {func(z *zone.Zone) { z.IsRestOfWorld = true; z.Members = nil }, true},
		"運費超過上限":        {func(z *zone.Zone) { z.Rates[0].Amount = model.MaxShippingAmount + 1 }, false},
		"運費剛好上限":        {func(z *zone.Zone) { z.Rates[0].Amount = model.MaxShippingAmount }, true},
		"區域沒有任何費率":      {func(z *zone.Zone) { z.Rates = nil }, false},
		"同一選項出現兩次":      {func(z *zone.Zone) { z.Rates = append(z.Rates, rate(1, 80)) }, false},
		"兩個不同選項":        {func(z *zone.Zone) { z.Rates = append(z.Rates, rate(2, 150)) }, true},
		"沒有選項代號":        {func(z *zone.Zone) { z.Rates[0].OptionID = ids.ShippingOptionID{} }, false},
		"一個區域 10 個選項":   {func(z *zone.Zone) { z.Rates = manyRates(model.MaxRatesPerZone) }, true},
		"一個區域 11 個選項":   {func(z *zone.Zone) { z.Rates = manyRates(model.MaxRatesPerZone + 1) }, false},
	} {
		if err := ok(c.mutate); (err == nil) != c.valid {
			t.Errorf("%s：err = %v，預期合法 = %v", name, err, c.valid)
		}
	}
}

func manyRates(n int) []zone.Rate {
	out := make([]zone.Rate, n)
	for i := range out {
		out[i] = rate(i+1, 60)
	}
	return out
}

func TestValidateHandlingDaysLiveOnTheProfile(t *testing.T) {
	for days, valid := range map[int32]bool{0: false, 1: true, 7: true, 8: false} {
		in := input(zoneOf("本島", zone.Member{RegionCode: "TW"}))
		in.HandlingDays = days
		if err := Validate(context.Background(), "TWD", in); (err == nil) != valid {
			t.Errorf("處理天數 %d：err = %v，預期合法 = %v", days, err, valid)
		}
	}
}

func TestValidateRequiresAZoneAndOneRestOfWorld(t *testing.T) {
	if err := Validate(context.Background(), "TWD", input()); !fields(err)["Zones"] {
		t.Fatalf("沒有區域：%v", err)
	}
	a, b := zoneOf("甲"), zoneOf("乙")
	a.IsRestOfWorld, b.IsRestOfWorld = true, true
	a.Members, b.Members = nil, nil
	if err := Validate(context.Background(), "TWD", input(a, b)); !fields(err)["Zones[1].IsRestOfWorld"] {
		t.Fatalf("兩個其他地區：%v", err)
	}
	long := input(zoneOf("本島", zone.Member{RegionCode: "TW"}))
	long.Name = ""
	if err := Validate(context.Background(), "TWD", long); !fields(err)["Name"] {
		t.Fatalf("名稱空白：%v", err)
	}
}

func i64(v int64) *int64 { return &v }

func profileOf(id int, zones ...zone.Zone) model.ShippingProfile {
	return model.ShippingProfile{Profile: zone.Profile{ID: profileOID(100 - id), Version: int64(id) + 10, Zones: zones}, Position: int32(id)}
}

func TestGroupLinesUsesTheDefaultProfileWhenAProductHasNone(t *testing.T) {
	big := profileOID(7)
	groups, err := groupLines(uitext.ZhTW, profileOID(3), map[ids.ShippingProfileID]bool{profileOID(3): true, profileOID(7): true}, []model.QuoteLine{
		{ProductID: ids.New[ids.ProductID](uuid.NewV7), Quantity: 2, Subtotal: 200},
		{ProductID: ids.New[ids.ProductID](uuid.NewV7), ShippingProfileID: &big, Quantity: 1, Subtotal: 900},
		{ProductID: ids.New[ids.ProductID](uuid.NewV7), Quantity: 1, Subtotal: 50},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 || groups[profileOID(3)] == nil || groups[profileOID(3)].quantity != 3 || groups[profileOID(3)].subtotal != 250 {
		t.Fatalf("預設檔：%+v", groups[profileOID(3)])
	}
	if groups[profileOID(7)] == nil || groups[profileOID(7)].quantity != 1 || groups[profileOID(7)].subtotal != 900 {
		t.Fatalf("指定檔：%+v", groups[profileOID(7)])
	}
}

func TestGroupLinesFallsBackToTheDefaultForAProfileThatNoLongerExists(t *testing.T) {
	gone := profileOID(9)
	groups, err := groupLines(uitext.ZhTW, profileOID(3), map[ids.ShippingProfileID]bool{profileOID(3): true}, []model.QuoteLine{
		{ProductID: ids.New[ids.ProductID](uuid.NewV7), ShippingProfileID: &gone, Quantity: 2, Subtotal: 200},
		{ProductID: ids.New[ids.ProductID](uuid.NewV7), Quantity: 1, Subtotal: 50},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[profileOID(3)] == nil || groups[profileOID(3)].quantity != 3 || groups[profileOID(3)].subtotal != 250 {
		t.Fatalf("groups = %+v", groups)
	}
}

func options(names ...string) []storedOption {
	out := make([]storedOption, len(names))
	for i, n := range names {
		out[i] = storedOption{ID: optionOID(i + 1), Name: n}
	}
	return out
}

func rateWith(option int, amount int64, transit int32) zone.Rate {
	r := rate(option, amount)
	r.TransitDaysMax = transit
	return r
}

func zoneWith(id int, rates ...zone.Rate) zone.Zone {
	return zone.Zone{ID: oid(id), Name: "本島", Members: []zone.Member{{RegionCode: "TW"}}, Rates: rates}
}

func profileWith(id, days int, z zone.Zone) model.ShippingProfile {
	p := profileOf(id, z)
	p.HandlingDays = int32(days)
	return p
}

func price(t *testing.T, opts []storedOption, profiles ...model.ShippingProfile) model.ShippingQuote {
	t.Helper()
	groups := map[ids.ShippingProfileID]*group{}
	for _, p := range profiles {
		groups[p.ID] = &group{1, 100}
	}
	got, err := priceProfiles(uitext.ZhTW, profiles, groups, postaladdr.Address{RegionCode: "TW"}, opts)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestPriceProfilesReturnsEveryOptionOfASingleProfile(t *testing.T) {
	a := profileWith(1, 2, zoneWith(11, rate(1, 60), rateWith(2, 150, 1)))
	got := price(t, options("標準運費", "快遞"), a)
	if len(got.Options) != 2 || got.Currency != "TWD" || got.HandlingDays != 2 {
		t.Fatalf("quote = %+v", got)
	}
	if o := got.Options[0]; o.Handle != oid(1).String() || o.Name != "標準運費" || o.Fee != 60 || o.Combined || o.Profiles[0].ProfileVersion != 11 || o.Profiles[0].TransitDaysMax != 3 {
		t.Fatalf("第一個：%+v", o)
	}
	if o := got.Options[1]; o.Handle != oid(2).String() || o.Name != "快遞" || o.Fee != 150 || o.Profiles[0].TransitDaysMax != 1 {
		t.Fatalf("第二個：%+v", o)
	}
}

func TestPriceProfilesMergesProfilesByOptionIDAndAddsTheFees(t *testing.T) {
	a := profileWith(1, 2, zoneWith(11, rate(1, 60), rate(2, 150)))
	b := profileWith(2, 5, zoneWith(21, rate(2, 400), rate(1, 300)))
	got := price(t, options("標準運費", "快遞"), b, a)
	if len(got.Options) != 2 || got.Options[0].Fee != 360 || got.Options[1].Fee != 550 {
		t.Fatalf("要依 option_id 相加：%+v", got.Options)
	}
	if first := got.Options[0].Profiles; len(first) != 2 || first[0].ProfileID != profileOID(99) || first[0].Fee != 60 || first[1].ProfileID != profileOID(98) || first[1].Fee != 300 {
		t.Fatalf("各設定檔的明細：%+v", first)
	}
}

func TestPriceProfilesListsOnlyTheOptionsEveryProfileOffers(t *testing.T) {
	a := profileWith(1, 2, zoneWith(11, rate(1, 60), rate(2, 150)))
	b := profileWith(2, 2, zoneWith(21, rate(2, 400), rate(3, 50)))
	got := price(t, options("標準運費", "快遞", "超商"), a, b)
	if len(got.Options) != 1 || got.Options[0].Handle != oid(2).String() || got.Options[0].Fee != 550 {
		t.Fatalf("只列共同選項：%+v", got.Options)
	}
}

func TestPriceProfilesSynthesizesACombinedOptionWhenNoOptionIsShared(t *testing.T) {
	a := profileWith(1, 2, zoneWith(11, rate(1, 60), rate(2, 150)))
	b := profileWith(2, 2, zoneWith(21, rate(3, 400), rate(4, 300)))
	got := price(t, options("標準運費", "快遞", "超商", "宅配"), a, b)
	if len(got.Options) != 1 {
		t.Fatalf("options = %+v", got.Options)
	}
	c := got.Options[0]
	if !c.Combined || c.Handle != model.CombinedOptionHandle || !c.OptionID.IsZero() || c.Fee != 360 || c.Name != "標準運費" {
		t.Fatalf("合成選項：%+v", c)
	}
	if len(c.Profiles) != 2 || c.Profiles[0].OptionID != optionOID(1) || c.Profiles[1].OptionID != optionOID(4) {
		t.Fatalf("各設定檔取最便宜的：%+v", c.Profiles)
	}
}

func TestPriceProfilesTakesTheLargestHandlingDays(t *testing.T) {
	a := profileWith(1, 2, zoneWith(11, rate(1, 60)))
	b := profileWith(2, 6, zoneWith(21, rate(1, 60)))
	c := profileWith(3, 4, zoneWith(31, rate(1, 60)))
	if got := price(t, options("標準運費"), a, b, c); got.HandlingDays != 6 {
		t.Fatalf("處理天數取最大：%d", got.HandlingDays)
	}
}

func TestPriceProfilesAppliesTheFreeShippingThresholdOfEachRate(t *testing.T) {
	free := rate(1, 60)
	free.FreeShippingThreshold = i64(100)
	a := profileWith(1, 2, zoneWith(11, free, rate(2, 150)))
	got := price(t, options("標準運費", "快遞"), a)
	if got.Options[0].Fee != 0 || got.Options[0].Profiles[0].FreeShippingRemaining == nil || got.Options[1].Fee != 150 || got.Options[1].Profiles[0].FreeShippingRemaining != nil {
		t.Fatalf("門檻只套用在自己的選項：%+v", got.Options)
	}
}

func TestPriceProfilesFailsWhenAnyProfileDoesNotServeTheDestination(t *testing.T) {
	a := profileOf(1, zone.Zone{ID: oid(11), Members: []zone.Member{{RegionCode: "TW"}}, Rates: []zone.Rate{rate(1, 60)}})
	b := profileOf(2, zone.Zone{ID: oid(21), Members: []zone.Member{{RegionCode: "JP"}}, Rates: []zone.Rate{rate(1, 60)}})
	_, err := priceProfiles(uitext.ZhTW, []model.ShippingProfile{a, b}, map[ids.ShippingProfileID]*group{profileOID(99): {1, 100}, profileOID(98): {1, 100}}, postaladdr.Address{RegionCode: "TW"}, options("標準運費"))
	var e *apperr.Error
	errors.As(err, &e)
	if e == nil || e.Reason != apperr.ReasonDestinationNotServed {
		t.Fatalf("err = %v", err)
	}
}

func TestSameContentIgnoresMemberOrderRateOrderAndIDs(t *testing.T) {
	m1, m2 := zone.Member{RegionCode: "TW", AdministrativeArea: "10016"}, zone.Member{RegionCode: "TW", AdministrativeArea: "09020"}
	cur := model.ShippingProfile{Profile: zone.Profile{ID: profileOID(5), Name: "一般", IsDefault: true, HandlingDays: 3, Zones: []zone.Zone{{ID: oid(9), Name: "離島", Members: []zone.Member{m1, m2}, Rates: []zone.Rate{rate(1, 60), rate(2, 150)}}}}}
	same := input(zone.Zone{Name: "離島", Members: []zone.Member{m2, m1}, Rates: []zone.Rate{rate(2, 150), rate(1, 60)}})
	same.Name = "一般"
	if !sameContent(cur, same) {
		t.Fatal("成員順序、費率順序與 ID 不算內容差異")
	}
	changed := same
	changed.Zones = []zone.Zone{{Name: "離島", Members: []zone.Member{m2, m1}, Rates: []zone.Rate{rate(2, 150), rate(1, 61)}}}
	if sameContent(cur, changed) {
		t.Fatal("運費不同要算有變更")
	}
	days := same
	days.HandlingDays = 4
	if sameContent(cur, days) {
		t.Fatal("處理天數不同要算有變更")
	}
}

func TestPriceProfilesFailsInsteadOfPanickingWhenAnOfferedOptionIsGone(t *testing.T) {
	a := profileWith(1, 2, zoneWith(11, rate(1, 60)))
	b := profileWith(2, 2, zoneWith(21, rate(2, 90)))
	groups := map[ids.ShippingProfileID]*group{profileOID(99): {1, 100}, profileOID(98): {1, 100}}
	_, err := priceProfiles(uitext.ZhTW, []model.ShippingProfile{a, b}, groups, postaladdr.Address{RegionCode: "TW"}, nil)
	if err == nil {
		t.Fatal("選項清單讀到時已被刪光，要回錯誤")
	}
}

func optionOID(n int) ids.ShippingOptionID { return ids.From[ids.ShippingOptionID](oid(n)) }

func profileOID(n int) ids.ShippingProfileID { return ids.From[ids.ShippingProfileID](oid(n)) }

func oid(n int) uuid.UUID { return uuid.UUID{6: 0x70, 8: 0x80, 15: byte(n)} }
