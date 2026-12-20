//go:build integration

package catalog

import (
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/shipzone"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *productFixture) extraProfile(storeID int64, name string) int64 {
	f.t.Helper()
	sellers, err := sellerfixture.NewModule(f.d, f.clock)
	if err != nil {
		f.t.Fatal(err)
	}
	optionID, err := sellerfixture.StandardOptionID(f.ct, sellers, storeID)
	if err != nil {
		f.t.Fatal(err)
	}
	in := sellerfixture.DefaultShippingProfile(storeID, optionID)
	in.Name, in.IsDefault = name, false
	in.Zones[0].Rates[0] = shipzone.Rate{OptionID: optionID, Kind: shipzone.RateFlat, Currency: "TWD", Amount: 300, TransitDaysMin: 1, TransitDaysMax: 3}
	saved, err := sellers.CreateShippingProfile(f.ct, in)
	if err != nil {
		f.t.Fatal(err)
	}
	return saved.ID
}

func TestProductShippingProfileMustBelongToTheSameStore(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	otherStore, _ := f.store()
	own := f.extraProfile(storeID, "大件")
	foreign := f.extraProfile(otherStore, "別家")

	in := f.input("大件商品")
	in.ShippingProfileID = &own
	p := f.create(storeID, acct, in)
	if p.ShippingProfileID == nil || *p.ShippingProfileID != own {
		t.Fatalf("商品要帶出設定檔：%v", p.ShippingProfileID)
	}
	if got := f.mustProduct(storeID, p.ID); got.ShippingProfileID == nil || *got.ShippingProfileID != own {
		t.Fatalf("讀回：%v", got.ShippingProfileID)
	}

	bad := f.input("跨店設定檔")
	bad.ShippingProfileID = &foreign
	if _, err := createP(f.m, f.ct, storeID, media.Uploader{ID: acct}, bad); err == nil {
		t.Fatal("別家店的設定檔不能綁")
	} else {
		var invalid *InvalidInputError
		if !errors.As(err, &invalid) || invalid.Field != "ShippingProfileID" {
			t.Fatalf("err = %v", err)
		}
	}
	if _, err := updateP(f.m, f.ct, storeID, media.Uploader{ID: acct}, p.ID, withProfile(f.input("改"), foreign)); err == nil {
		t.Fatal("更新時別家店的設定檔不能綁")
	}

	cleared, err := updateP(f.m, f.ct, storeID, media.Uploader{ID: acct}, p.ID, f.input("清掉"))
	if err != nil {
		t.Fatal(err)
	}
	if cleared.ShippingProfileID != nil {
		t.Fatalf("不帶設定檔就是用預設：%v", cleared.ShippingProfileID)
	}
}

func withProfile(in ProductInput, id int64) ProductInput {
	in.ShippingProfileID = &id
	return in
}

func TestShippingProfileUsageCountsLiveProductsAndTheDeletedEventFallsBackToDefault(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	profile := f.extraProfile(storeID, "大件")
	for _, title := range []string{"甲", "乙"} {
		f.create(storeID, acct, withProfile(f.input(title), profile))
	}
	f.create(storeID, acct, f.input("丙"))
	usage, err := f.m.ShippingProfileUsage(f.ct, storeID)
	if err != nil || usage[profile] != 2 || len(usage) != 1 {
		t.Fatalf("usage = %v %v", usage, err)
	}
	if err := f.m.OnShippingProfileDeleted(f.ct, seller.ShippingProfileDeleted{StoreID: storeID, ProfileID: profile}); err != nil {
		t.Fatal(err)
	}
	usage, err = f.m.ShippingProfileUsage(f.ct, storeID)
	if err != nil || len(usage) != 0 {
		t.Fatalf("release 後 usage = %v %v", usage, err)
	}
}
