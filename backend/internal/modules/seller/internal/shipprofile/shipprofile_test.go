package shipprofile

import (
	"context"
	"errors"
	"testing"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/shipzone"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func rate(amount int64) shipzone.Rate {
	return shipzone.Rate{Kind: shipzone.RateFlat, Currency: "TWD", Amount: amount}
}

func zone(name string, members ...shipzone.Member) shipzone.Zone {
	return shipzone.Zone{Name: name, HandlingDays: 3, TransitDaysMin: 1, TransitDaysMax: 3, Members: members, Rate: rate(60)}
}

func input(zones ...shipzone.Zone) model.SaveShippingProfileInput {
	return model.SaveShippingProfileInput{StoreID: 1, Name: "一般", IsDefault: true, Zones: zones}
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
	rest := zone("其他")
	rest.IsRestOfWorld = true
	in := input(
		zone("本島", shipzone.Member{RegionCode: "TW", AdministrativeArea: "63000"}),
		zone("離島", shipzone.Member{RegionCode: "TW", AdministrativeArea: "10016"}),
		rest,
	)
	if err := Validate(context.Background(), "TWD", in); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejectsOverlappingMembersInOneProfile(t *testing.T) {
	in := input(
		zone("台灣", shipzone.Member{RegionCode: "TW"}),
		zone("離島", shipzone.Member{RegionCode: "TW", AdministrativeArea: "10016"}),
	)
	err := Validate(context.Background(), "TWD", in)
	if apperr.KindOf(err) != apperr.KindInvalidInput || !fields(err)["Zones[1].Members"] {
		t.Fatalf("err = %v, fields = %v", err, fields(err))
	}
}

func TestValidateRejectsOverlapInsideOneZone(t *testing.T) {
	in := input(zone("台灣", shipzone.Member{RegionCode: "TW"}, shipzone.Member{RegionCode: "TW", AdministrativeArea: "10016"}))
	err := Validate(context.Background(), "TWD", in)
	if !fields(err)["Zones[0].Members"] {
		t.Fatalf("fields = %v", fields(err))
	}
}

func TestValidateChecksZonesAndRates(t *testing.T) {
	bad := zone("", shipzone.Member{RegionCode: "tw"})
	bad.HandlingDays = 8
	bad.TransitDaysMin, bad.TransitDaysMax = 5, 2
	bad.Rate = shipzone.Rate{Kind: "WEIGHT", Currency: "USD", Amount: -1, AdditionalItemAmount: 5, FreeShippingThreshold: i64(0)}
	err := Validate(context.Background(), "TWD", input(bad))
	want := []string{
		"Zones[0].Name", "Zones[0].HandlingDays", "Zones[0].TransitDays", "Zones[0].Members[0]",
		"Zones[0].Rate.Kind", "Zones[0].Rate.Currency", "Zones[0].Rate.Amount", "Zones[0].Rate.FreeShippingThreshold",
	}
	got := fields(err)
	for _, f := range want {
		if !got[f] {
			t.Errorf("缺欄位錯誤 %s；實際 %v", f, got)
		}
	}
}

func TestValidateRuleBoundaries(t *testing.T) {
	ok := func(mutate func(*shipzone.Zone)) error {
		z := zone("本島", shipzone.Member{RegionCode: "TW"})
		mutate(&z)
		return Validate(context.Background(), "TWD", input(z))
	}
	for name, c := range map[string]struct {
		mutate func(*shipzone.Zone)
		valid  bool
	}{
		"處理天數 1":        {func(z *shipzone.Zone) { z.HandlingDays = 1 }, true},
		"處理天數 7":        {func(z *shipzone.Zone) { z.HandlingDays = 7 }, true},
		"處理天數 0":        {func(z *shipzone.Zone) { z.HandlingDays = 0 }, false},
		"處理天數 8":        {func(z *shipzone.Zone) { z.HandlingDays = 8 }, false},
		"門檻 1":          {func(z *shipzone.Zone) { z.Rate.FreeShippingThreshold = i64(1) }, true},
		"零運費有門檻":        {func(z *shipzone.Zone) { z.Rate.Amount = 0; z.Rate.FreeShippingThreshold = i64(500) }, false},
		"零運費沒有門檻":       {func(z *shipzone.Zone) { z.Rate.Amount = 0 }, true},
		"固定運費不能設每多一件":   {func(z *shipzone.Zone) { z.Rate.AdditionalItemAmount = 5 }, false},
		"按件數可設每多一件":     {func(z *shipzone.Zone) { z.Rate.Kind = shipzone.RatePerItem; z.Rate.AdditionalItemAmount = 5 }, true},
		"運送天數 1 到 90":   {func(z *shipzone.Zone) { z.TransitDaysMax = 90 }, true},
		"運送天數上限 91":     {func(z *shipzone.Zone) { z.TransitDaysMax = 91 }, false},
		"一般區域沒有成員":      {func(z *shipzone.Zone) { z.Members = nil }, false},
		"locality 沒有縣市": {func(z *shipzone.Zone) { z.Members = []shipzone.Member{{RegionCode: "TW", Locality: "10014160"}} }, false},
		"其他地區帶成員":       {func(z *shipzone.Zone) { z.IsRestOfWorld = true }, false},
		"其他地區沒有成員":      {func(z *shipzone.Zone) { z.IsRestOfWorld = true; z.Members = nil }, true},
		"運費超過上限":        {func(z *shipzone.Zone) { z.Rate.Amount = model.MaxShippingAmount + 1 }, false},
		"運費剛好上限":        {func(z *shipzone.Zone) { z.Rate.Amount = model.MaxShippingAmount }, true},
	} {
		if err := ok(c.mutate); (err == nil) != c.valid {
			t.Errorf("%s：err = %v，預期合法 = %v", name, err, c.valid)
		}
	}
}

func TestValidateRequiresAZoneAndOneRestOfWorld(t *testing.T) {
	if err := Validate(context.Background(), "TWD", input()); !fields(err)["Zones"] {
		t.Fatalf("沒有區域：%v", err)
	}
	a, b := zone("甲"), zone("乙")
	a.IsRestOfWorld, b.IsRestOfWorld = true, true
	a.Members, b.Members = nil, nil
	if err := Validate(context.Background(), "TWD", input(a, b)); !fields(err)["Zones[1].IsRestOfWorld"] {
		t.Fatalf("兩個其他地區：%v", err)
	}
	long := input(zone("本島", shipzone.Member{RegionCode: "TW"}))
	long.Name = ""
	if err := Validate(context.Background(), "TWD", long); !fields(err)["Name"] {
		t.Fatalf("名稱空白：%v", err)
	}
}

func i64(v int64) *int64 { return &v }

func profileOf(id int64, zones ...shipzone.Zone) model.ShippingProfile {
	return model.ShippingProfile{Profile: shipzone.Profile{ID: id, Version: id + 10, Zones: zones}}
}

func TestGroupLinesUsesTheDefaultProfileWhenAProductHasNone(t *testing.T) {
	big := int64(7)
	groups, err := groupLines(uitext.ZhTW, 3, []model.QuoteLine{
		{ProductID: uuid.NewV7(), Quantity: 2, Subtotal: 200},
		{ProductID: uuid.NewV7(), ShippingProfileID: &big, Quantity: 1, Subtotal: 900},
		{ProductID: uuid.NewV7(), Quantity: 1, Subtotal: 50},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 || groups[3] == nil || groups[3].quantity != 3 || groups[3].subtotal != 250 {
		t.Fatalf("預設檔：%+v", groups[3])
	}
	if groups[7] == nil || groups[7].quantity != 1 || groups[7].subtotal != 900 {
		t.Fatalf("指定檔：%+v", groups[7])
	}
}

func TestPriceProfilesAddsEveryProfile(t *testing.T) {
	tw := shipzone.Member{RegionCode: "TW"}
	a := profileOf(1, shipzone.Zone{ID: 11, Name: "本島", Members: []shipzone.Member{tw}, Rate: rate(60), HandlingDays: 2, TransitDaysMin: 1, TransitDaysMax: 3})
	b := profileOf(2, shipzone.Zone{ID: 21, Name: "大件", Members: []shipzone.Member{tw}, Rate: rate(300), HandlingDays: 5, TransitDaysMin: 2, TransitDaysMax: 4})
	got, err := priceProfiles(uitext.ZhTW, []model.ShippingProfile{b, a}, map[int64]*group{1: {1, 100}, 2: {1, 900}}, postaladdr.Address{RegionCode: "TW"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 360 || got.Currency != "TWD" || len(got.Profiles) != 2 {
		t.Fatalf("quote = %+v", got)
	}
	if first := got.Profiles[0]; first.ProfileID != 1 || first.Fee != 60 || first.ZoneID != 11 || first.ProfileVersion != 11 || first.HandlingDays != 2 || first.TransitDaysMax != 3 {
		t.Fatalf("第一個：%+v", first)
	}
	if second := got.Profiles[1]; second.ProfileID != 2 || second.Fee != 300 {
		t.Fatalf("第二個：%+v", second)
	}
}

func TestPriceProfilesFailsWhenAnyProfileDoesNotServeTheDestination(t *testing.T) {
	a := profileOf(1, shipzone.Zone{ID: 11, Members: []shipzone.Member{{RegionCode: "TW"}}, Rate: rate(60)})
	b := profileOf(2, shipzone.Zone{ID: 21, Members: []shipzone.Member{{RegionCode: "JP"}}, Rate: rate(60)})
	_, err := priceProfiles(uitext.ZhTW, []model.ShippingProfile{a, b}, map[int64]*group{1: {1, 100}, 2: {1, 100}}, postaladdr.Address{RegionCode: "TW"})
	var e *apperr.Error
	errors.As(err, &e)
	if e == nil || e.Reason != apperr.ReasonDestinationNotServed {
		t.Fatalf("err = %v", err)
	}
}

func TestSameContentIgnoresMemberOrderAndIDs(t *testing.T) {
	m1, m2 := shipzone.Member{RegionCode: "TW", AdministrativeArea: "10016"}, shipzone.Member{RegionCode: "TW", AdministrativeArea: "09020"}
	cur := model.ShippingProfile{Profile: shipzone.Profile{ID: 5, Name: "一般", IsDefault: true, Zones: []shipzone.Zone{{ID: 9, Name: "離島", Members: []shipzone.Member{m1, m2}, Rate: rate(60), HandlingDays: 3, TransitDaysMin: 1, TransitDaysMax: 3}}}}
	same := input(shipzone.Zone{Name: "離島", Members: []shipzone.Member{m2, m1}, Rate: rate(60), HandlingDays: 3, TransitDaysMin: 1, TransitDaysMax: 3})
	same.Name = "一般"
	if !sameContent(cur, same) {
		t.Fatal("成員順序與 ID 不算內容差異")
	}
	changed := same
	changed.Zones = []shipzone.Zone{{Name: "離島", Members: []shipzone.Member{m2, m1}, Rate: rate(61), HandlingDays: 3, TransitDaysMin: 1, TransitDaysMax: 3}}
	if sameContent(cur, changed) {
		t.Fatal("運費不同要算有變更")
	}
}
