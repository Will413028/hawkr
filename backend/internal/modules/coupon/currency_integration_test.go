//go:build integration

package coupon_test

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func (f *fixture) campaignCurrency(id interface{ String() string }) string {
	f.t.Helper()
	var currency string
	if err := f.db.Pool().QueryRow(context.Background(), "SELECT currency FROM coupon.coupon_campaigns WHERE id::text = $1", id.String()).Scan(&currency); err != nil {
		f.t.Fatal(err)
	}
	return currency
}

func (f *fixture) sellerCampaignInput() coupon.CreateCampaignInput {
	return coupon.CreateCampaignInput{
		CampaignSpec: coupon.CampaignSpec{Title: "店家券", DiscountType: coupon.DiscountCash, DiscountAmount: 100, ThresholdAmount: 500, StartAt: base.Add(-time.Hour), EndAt: base.Add(windowLen)},
		TargetType:   coupon.TargetAll,
		Issuer:       coupon.Issuer{StoreID: storeA},
		Currency:     "TWD",
	}
}

func TestCreateCampaignStoresItsCurrency(t *testing.T) {
	t.Parallel()
	f := setup(t)
	platform := f.campaign()
	if platform.Currency != "TWD" || f.campaignCurrency(platform.ID) != "TWD" {
		t.Fatalf("平台活動的幣別 = %q，DB = %q", platform.Currency, f.campaignCurrency(platform.ID))
	}
	seller, err := f.m.CreateCampaign(context.Background(), f.sellerCampaignInput())
	if err != nil {
		t.Fatal(err)
	}
	if seller.Currency != "TWD" || f.campaignCurrency(seller.ID) != "TWD" {
		t.Fatalf("店家活動的幣別 = %q，DB = %q", seller.Currency, f.campaignCurrency(seller.ID))
	}
}

func TestCreateCampaignRejectsACurrencyOutsideThePlatformTable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	for _, currency := range []string{"", "USD", "twd"} {
		in := f.sellerCampaignInput()
		in.Currency = currency
		if _, err := f.m.CreateCampaign(context.Background(), in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("店家活動幣別 %q：kind = %q，err = %v", currency, apperr.KindOf(err), err)
		}
		admin := f.sellerCampaignInput()
		admin.Issuer, admin.Currency = coupon.Issuer{AdminID: adminID}, currency
		if _, err := f.m.AdminCreateCampaign(context.Background(), actor("create-currency"), admin); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("平台活動幣別 %q：kind = %q，err = %v", currency, apperr.KindOf(err), err)
		}
	}
	if n := f.scalar("SELECT count(*) FROM coupon.coupon_campaigns"); n != 0 {
		t.Fatalf("被拒的請求寫了 %d 張活動", n)
	}
}

func TestSellerCampaignMustUseTheStoreCurrency(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.dir.setCurrency(storeA, "USD")
	_, err := f.m.CreateCampaign(context.Background(), f.sellerCampaignInput())
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("店家幣別 USD、請求 TWD：kind = %q，err = %v", apperr.KindOf(err), err)
	}
	if n := f.scalar("SELECT count(*) FROM coupon.coupon_campaigns"); n != 0 {
		t.Fatalf("被拒的請求寫了 %d 張活動", n)
	}
}

func TestCompensationCampaignTakesTheStoreCurrency(t *testing.T) {
	t.Parallel()
	f := setup(t)
	res, err := f.m.IssueCompensation(context.Background(), coupon.CompensationInput{
		SourceType: coupon.SourceAftersalesCase, SourceID: "AS-CUR", BuyerID: buyer1, StoreID: storeA,
		Amount: 100, MinOrderAmount: 600, EndAt: base.Add(windowLen), Title: "補償", Issuer: coupon.Issuer{StoreID: storeA},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Campaign.Currency != "TWD" || f.campaignCurrency(res.Campaign.ID) != "TWD" {
		t.Fatalf("補償活動的幣別 = %q，DB = %q", res.Campaign.Currency, f.campaignCurrency(res.Campaign.ID))
	}
}

func TestCompensationForAStoreWithACurrencyOutsideTheTableIsRefused(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.dir.setCurrency(storeA, "USD")
	_, err := f.m.IssueCompensation(context.Background(), coupon.CompensationInput{
		SourceType: coupon.SourceAftersalesCase, SourceID: "AS-USD", BuyerID: buyer1, StoreID: storeA,
		Amount: 100, MinOrderAmount: 600, EndAt: base.Add(windowLen), Title: "補償", Issuer: coupon.Issuer{StoreID: storeA},
	})
	if err == nil {
		t.Fatal("補償活動的幣別取自店家；店家幣別不在平台幣別表時不能建立")
	}
	if n := f.scalar("SELECT count(*) FROM coupon.coupon_campaigns"); n != 0 {
		t.Fatalf("被拒的補償寫了 %d 張活動", n)
	}
}

func TestLockAndQuoteTreatAnOrderInAnotherCurrencyAsNotApplicable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.campaign()
	v := f.claim(c, buyer1)
	in := f.lockInput(v, "O-USD")
	in.OrderCurrency = "USD"
	_, err := f.m.Lock(context.Background(), in)
	wantReason(t, err, coupon.ReasonNotApplicableToStore)
	if st := f.voucherStatus(v.ID); st != "AVAILABLE" {
		t.Fatalf("幣別不符的鎖券後券狀態 = %s", st)
	}
	_, err = f.m.Quote(context.Background(), in)
	wantReason(t, err, coupon.ReasonNotApplicableToStore)
	in.OrderCurrency = ""
	if _, err := f.m.Lock(context.Background(), in); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("空的訂單幣別：kind = %q，err = %v", apperr.KindOf(err), err)
	}
	if r := f.mustLock(v, "O-TWD"); r.Discount != 100 {
		t.Fatalf("同幣別鎖券折抵 = %d", r.Discount)
	}
}

func TestLockReplayRechecksTheOrderCurrency(t *testing.T) {
	t.Parallel()
	f := setup(t)
	v := f.claim(f.campaign(), buyer1)
	f.mustLock(v, "O-REPLAY")
	in := f.lockInput(v, "O-REPLAY")
	in.OrderCurrency = "USD"
	_, err := f.m.Lock(context.Background(), in)
	wantReason(t, err, coupon.ReasonNotApplicableToStore)
}

func TestVoucherListWithCheckoutSkipsCampaignsInAnotherCurrency(t *testing.T) {
	t.Parallel()
	f := setup(t)
	v := f.claim(f.campaign(), buyer1)
	list := func(currency string) coupon.VoucherPage {
		page, err := f.m.ListVouchers(context.Background(), coupon.VoucherListInput{
			BuyerID: buyer1, Checkout: &coupon.Checkout{OrderCurrency: currency, Stores: []coupon.StoreAmount{{StoreID: storeA, Amount: 1000}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	if page := list("USD"); len(page.Vouchers) != 0 {
		t.Fatalf("幣別不符的試算列出了 %d 張券", len(page.Vouchers))
	}
	page := list("TWD")
	if len(page.Vouchers) != 1 || page.Vouchers[0].Voucher.ID != v.ID || page.Vouchers[0].EstimatedDiscount != 100 {
		t.Fatalf("同幣別試算 = %+v", page.Vouchers)
	}
	if _, err := f.m.ListVouchers(context.Background(), coupon.VoucherListInput{
		BuyerID: buyer1, Checkout: &coupon.Checkout{Stores: []coupon.StoreAmount{{StoreID: storeA, Amount: 1000}}},
	}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("空的訂單幣別：kind = %q，err = %v", apperr.KindOf(err), err)
	}
}
