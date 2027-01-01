//go:build integration

package ordering

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestCartPreviewAndCheckoutQuoteAStaleProfileReferenceWithTheDefault(t *testing.T) {
	t.Parallel()
	f := setupCheckoutFixture(t, 2026, 2027)
	ctx := context.Background()
	sellerAccount, storeID, _, _, option := f.createStoreAndProduct(t, "seller-stale", "失效引用店", "一般商品", 100, 5)
	options, err := f.shippings.ShippingOptions(ctx, storeID)
	if err != nil {
		t.Fatal(err)
	}
	optionID := options[0].ID
	extra, err := f.shippings.CreateShippingProfile(ctx, shipping.ShippingProfileInput{
		StoreID: storeID, Name: "大件", HandlingDays: 3,
		Zones: []shipping.Zone{{
			Name: "台灣", Members: []shipping.Member{{RegionCode: "TW"}},
			Rates: []shipping.Rate{{OptionID: optionID, Kind: shipping.RateFlat, Currency: "TWD", Amount: 300, TransitDaysMin: 1, TransitDaysMax: 2}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	product, err := f.catalog.CreateProduct(ctx, storeID, media.Uploader{AccountID: sellerAccount}, catalog.ProductInput{
		Title: "大件商品", CategoryID: f.leafCategory(t), ShippingProfileID: &extra.ID,
		Gallery: []catalog.Image{{Token: stageProductImage(t, f.assets, sellerAccount)}},
		Skus:    []catalog.SkuInput{{Currency: "TWD", Price: 100, StockQty: 5}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.catalog.SetProductStatus(ctx, storeID, product.ID, product.Version, catalog.StatusActive, nil); err != nil {
		t.Fatal(err)
	}
	sku := product.Skus[0].ID
	owner := f.newAccountAndBuyer(t, "buyer-stale")
	dest := checkoutTWDest()
	if _, err := f.buyers.AddAddress(ctx, buyer.AddressInput{BuyerID: owner.BuyerID, ReceiverName: "王小明", ReceiverPhone: "0912345678", Postal: dest, IsDefault: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.cart.AddItem(ctx, cart.Owner{BuyerID: owner.BuyerID, AccountID: owner.AccountID}, sku, 1); err != nil {
		t.Fatal(err)
	}
	cartFee := func() cart.ShippingFeePreview {
		t.Helper()
		view, err := f.cart.Cart(ctx, owner.BuyerID, []ids.SkuID{sku})
		if err != nil {
			t.Fatal(err)
		}
		if len(view.Groups) != 1 || view.Groups[0].ShippingFee == nil {
			t.Fatalf("cart = %+v", view)
		}
		return *view.Groups[0].ShippingFee
	}
	items := []CheckoutItemInput{{SkuID: sku, Quantity: 1, ExpectedUnitPrice: 100, ExpectedCurrency: "TWD"}}
	preview := PreviewCheckoutInput{Owner: owner, Items: items, Destination: dest}
	if got := cartFee(); got.State != cart.ShippingFeeAmount || got.Fee != 300 {
		t.Fatalf("刪除前購物車運費 = %+v", got)
	}

	if _, err := f.d.Pool().Exec(ctx, "DELETE FROM shipping.shipping_profiles WHERE profile_id = $1", extra.ID); err != nil {
		t.Fatal(err)
	}
	if got := cartFee(); got.State != cart.ShippingFeeAmount || got.Fee != 60 {
		t.Fatalf("引用失效後購物車要用預設：%+v", got)
	}
	previewed, err := f.ordering.PreviewCheckout(ctx, preview)
	if err != nil {
		t.Fatal(err)
	}
	if previewed.ShippingFeeTotal != 60 {
		t.Fatalf("引用失效後結帳預覽要用預設：%+v", previewed)
	}
	placed, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner: owner, IdempotencyKey: "stale-profile", Items: items, ReceiverName: "王小明", ReceiverPhone: "0912345678", Destination: dest,
		StoreSelections: []ConfirmStoreSelection{{StoreID: storeID, ShippingOptionHandle: option, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(placed.Orders) != 1 || placed.Orders[0].ShippingFee != 60 {
		t.Fatalf("訂單運費 = %+v", placed.Orders)
	}

	if _, err := f.d.Pool().Exec(ctx, "DELETE FROM shipping.shipping_profiles WHERE store_id = $1", storeID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.cart.AddItem(ctx, cart.Owner{BuyerID: owner.BuyerID, AccountID: owner.AccountID}, sku, 1); err != nil {
		t.Fatal(err)
	}
	if got := cartFee(); got.State != cart.ShippingFeeNotConfigured {
		t.Fatalf("沒有預設檔時購物車 = %+v", got)
	}
	_, err = f.ordering.PreviewCheckout(ctx, preview)
	if reason := checkoutReasonOf(err); reason != apperr.ReasonShippingFeeNotConfigured {
		t.Fatalf("沒有預設檔時結帳 err = %v", err)
	}
}
