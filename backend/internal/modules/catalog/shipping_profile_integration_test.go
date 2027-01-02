//go:build integration

package catalog

import (
	"uuid"

	"context"
	"errors"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

func (f *productFixture) extraProfile(storeID ids.StoreID, name string) ids.ShippingProfileID {
	f.t.Helper()
	sellers, err := sellerfixture.NewModule(f.d, f.clock)
	if err != nil {
		f.t.Fatal(err)
	}
	shippings := shipping.New(shipping.Deps{DB: f.d, Events: events.NewBus(), Stores: sellers, Now: f.clock, NewID: uuid.NewV7})
	optionID, err := shippingfixture.StandardOptionID(f.ct, shippings, storeID)
	if err != nil {
		f.t.Fatal(err)
	}
	in := shippingfixture.Profile(storeID, optionID)
	in.Name, in.IsDefault = name, false
	in.Zones[0].Rates[0] = shipping.Rate{OptionID: optionID, Kind: shipping.RateFlat, Currency: "TWD", Amount: 300, TransitDaysMin: 1, TransitDaysMax: 3}
	saved, err := shippings.CreateShippingProfile(f.ct, in)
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
	if _, err := createP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, bad); err == nil {
		t.Fatal("別家店的設定檔不能綁")
	} else {
		var invalid *InvalidInputError
		if !errors.As(err, &invalid) || invalid.Field != "ShippingProfileID" {
			t.Fatalf("err = %v", err)
		}
	}
	if _, err := updateP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, p.ID, withProfile(f.input("改"), foreign)); err == nil {
		t.Fatal("更新時別家店的設定檔不能綁")
	}

	cleared, err := updateP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, p.ID, f.input("清掉"))
	if err != nil {
		t.Fatal(err)
	}
	if cleared.ShippingProfileID != nil {
		t.Fatalf("不帶設定檔就是用預設：%v", cleared.ShippingProfileID)
	}
}

func withProfile(in ProductInput, id ids.ShippingProfileID) ProductInput {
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
	if err := f.m.OnShippingProfileDeleted(f.ct, shipping.ShippingProfileDeleted{StoreID: storeID, ProfileID: profile}); err != nil {
		t.Fatal(err)
	}
	usage, err = f.m.ShippingProfileUsage(f.ct, storeID)
	if err != nil || len(usage) != 0 {
		t.Fatalf("release 後 usage = %v %v", usage, err)
	}
}

func TestResavingAProductWhoseProfileWasDeletedBehindItClearsTheReference(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	up := media.Uploader{AccountID: acct}
	sellers, err := sellerfixture.NewModule(f.d, f.clock)
	if err != nil {
		t.Fatal(err)
	}
	shippings := shipping.New(shipping.Deps{DB: f.d, Events: f.bus, Stores: sellers, Now: f.clock, NewID: uuid.NewV7})
	events.SubscribeNamed(f.bus, shipping.ShippingProfileCatalogSubscriber, f.m.OnShippingProfileDeleted)
	profiles, err := shippings.ShippingProfiles(f.ct, storeID)
	if err != nil || len(profiles) != 1 || !profiles[0].IsDefault {
		t.Fatalf("開店後只有一個預設設定檔：%+v %v", profiles, err)
	}
	def := profiles[0]
	gone := f.extraProfile(storeID, "大件")
	never := ids.New[ids.ShippingProfileID](uuid.NewV7)

	var p Product
	if err := f.d.InTx(f.ct, func(txCtx context.Context) error {
		var err error
		if p, err = createP(f.m, txCtx, storeID, up, withProfile(f.input("大件商品"), gone)); err != nil {
			return err
		}
		limited, cancel := context.WithTimeout(f.ct, 10*time.Second)
		defer cancel()
		return shippings.DeleteShippingProfile(limited, storeID, gone, 1)
	}); err != nil {
		t.Fatal(err)
	}
	if got := f.mustProduct(storeID, p.ID); got.ShippingProfileID == nil || *got.ShippingProfileID != gone {
		t.Fatalf("交錯要留下失效引用：%v", got.ShippingProfileID)
	}
	q, err := shippings.QuoteStoreShippingFee(f.ct, storeID, []shipping.ShippingQuoteLine{{ShippingProfileID: &gone, Quantity: 1, Subtotal: 100}}, postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000010"})
	if err != nil || len(q.Options) != 1 || q.Options[0].Profiles[0].ProfileID != def.ID {
		t.Fatalf("失效引用用預設報價：%+v %v", q, err)
	}

	_, err = updateP(f.m, f.ct, storeID, up, p.ID, withProfile(f.input("換成不存在的"), never))
	var invalid *InvalidInputError
	if !errors.As(err, &invalid) || invalid.Field != "ShippingProfileID" {
		t.Fatalf("送來別的不存在值要拒絕：%v", err)
	}

	saved, err := updateP(f.m, f.ct, storeID, up, p.ID, withProfile(f.input("原樣存檔"), gone))
	if err != nil {
		t.Fatalf("原樣送回失效引用要能存檔：%v", err)
	}
	if saved.ShippingProfileID != nil {
		t.Fatalf("失效引用要存成未指定：%v", *saved.ShippingProfileID)
	}
}
