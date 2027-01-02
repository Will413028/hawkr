//go:build integration

package coupon_test

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestListVouchersCheckoutAgreesWithQuoteForSeveralStores(t *testing.T) {
	f := setup(t)
	threshold := func(n int64) func(*coupon.CreateCampaignInput) {
		return func(in *coupon.CreateCampaignInput) { in.ThresholdAmount = n }
	}
	platformOverTheSum := f.claim(f.campaign(threshold(1500)), buyer1)
	platformAboveTheSum := f.claim(f.campaign(threshold(1900)), buyer1)
	storeAWithinItsOwn := f.claim(f.sellerCampaign(storeA, threshold(900)), buyer1)
	storeAOnlyOverTheSum := f.claim(f.sellerCampaign(storeA, threshold(1200)), buyer1)
	storeBWithinItsOwn := f.claim(f.sellerCampaign(storeB, threshold(800)), buyer1)

	stores := []coupon.StoreAmount{{StoreID: storeA, Amount: 1000}, {StoreID: storeB, Amount: 800}}
	listed, err := f.m.ListVouchers(context.Background(), coupon.VoucherListInput{BuyerID: buyer1,
		Checkout: f.at(buyer1, coupon.Checkout{OrderCurrency: "TWD", Stores: stores})})
	if err != nil {
		t.Fatal(err)
	}
	estimated := map[ids.VoucherID]int64{}
	for _, v := range listed.Vouchers {
		estimated[v.Voucher.ID] = v.EstimatedDiscount
	}
	want := map[ids.VoucherID]bool{platformOverTheSum.ID: true, storeAWithinItsOwn.ID: true, storeBWithinItsOwn.ID: true,
		platformAboveTheSum.ID: false, storeAOnlyOverTheSum.ID: false}
	orders := []coupon.OrderShare{{OrderNo: "preview-a", StoreID: storeA, Amount: 1000}, {OrderNo: "preview-b", StoreID: storeB, Amount: 800}}
	for id, usable := range want {
		got, listedIt := estimated[id]
		if listedIt != usable {
			t.Errorf("券 %s 列出 = %v，預期 %v", id, listedIt, usable)
		}
		quoted, err := f.m.Quote(context.Background(), coupon.LockInput{VoucherID: id, BuyerID: buyer1, OrderCurrency: "TWD", Orders: orders})
		if (err == nil) != listedIt {
			t.Errorf("券 %s：列表列出 = %v，Quote 的錯誤 = %v", id, listedIt, err)
		}
		if err == nil && quoted.Discount != got {
			t.Errorf("券 %s：列表估 %d，Quote 算 %d", id, got, quoted.Discount)
		}
	}
}
