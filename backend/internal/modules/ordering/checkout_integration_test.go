//go:build integration

package ordering

import (
	"bytes"
	"context"
	"errors"
	stdimage "image"
	"image/png"
	"log/slog"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/lockorder"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/catalogfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

type checkoutFixture struct {
	workspace *recordingWorkspace
	t         *testing.T
	d         *db.DB
	checker   *lockorder.Checker
	bus       *events.Bus
	accounts  *sellerfixture.Identity
	buyers    *buyer.Module
	sellers   *seller.Module
	shippings *shipping.Module
	catalog   *catalog.Module
	assets    *media.Module
	cart      *cart.Module
	coupon    *coupon.Module
	calendar  *bizcalendar.Store
	ordering  *Module
	now       time.Time
	mu        sync.Mutex
	placed    []OrderPlaced
}

func stageProductImage(t *testing.T, assets *media.Module, accountID ids.AccountID) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, stdimage.NewRGBA(stdimage.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	res, err := assets.PutPublic(context.Background(), media.Uploader{AccountID: accountID}, &b)
	if err != nil {
		t.Fatal(err)
	}
	return res.Token
}

func checkoutReasonOf(err error) apperr.Reason {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Reason
	}
	return apperr.Reason{}
}

func setupCheckoutFixture(t *testing.T, years ...int) *checkoutFixture {
	t.Helper()
	d, checker := pg.NewDBWithChecker(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: bizcalendar.Schema, Dir: bizcalendar.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
		catalogfixture.ContentMatchMigration(),
		sellerfixture.IdentityMigration(),
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "payment", Dir: payment.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		shippingfixture.Migration(),
		migrate.Module{Name: "catalog", Dir: catalog.Migrations()},
		migrate.Module{Name: "cart", Dir: cart.Migrations()},
		migrate.Module{Name: "coupon", Dir: coupon.Migrations()},
		migrate.Module{Name: "ordering", Dir: Migrations()},
	))
	logger := slog.New(slog.DiscardHandler)
	bus := events.NewBus()
	now := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	f := &checkoutFixture{
		t:       t,
		d:       d,
		checker: checker,
		bus:     bus,
		now:     now,
	}
	clock := func() time.Time {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.now
	}
	accounts := sellerfixture.NewIdentity(d, bus, jobs.NewDiscard(), clock, logger)
	buyers := buyer.New(buyer.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}), Media: &media.Module{}, Jobs: jobs.NewDiscard(), DB: d, Events: bus, Now: clock, Logger: logger})
	events.Subscribe(bus, buyers.OnAccountCreated)
	med := mediatest.NewFake()
	audit := adminaudit.New(d, clock)
	calendar := bizcalendar.New(d, audit)
	for _, y := range years {
		ctx := context.Background()
		if _, err := calendar.Import(ctx, adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "seed"}, y, yearCSV(y)); err != nil {
			t.Fatal(err)
		}
	}
	sellers, err := sellerfixture.NewModuleWithEvents(d, bus, clock)
	if err != nil {
		t.Fatal(err)
	}
	shippings := shipping.New(shipping.Deps{DB: d, Events: bus, Stores: sellers, Now: clock, NewID: uuid.NewV7})
	queue, err := jobs.NewInsertOnly(d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	assets, err := sellerfixture.NewMedia(d, queue, sellerfixture.NewMemoryStore(), clock, logger)
	if err != nil {
		t.Fatal(err)
	}
	cat := catalogfixture.New(catalog.Deps{
		Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}),
		DB:           d, Events: bus, Jobs: queue, Media: assets, Buyer: buyers, Seller: sellers, Shipping: shippings,
		NewID: uuid.NewV7, Now: clock, Logger: logger,
	})
	events.SubscribeNamed(bus, catalog.ContentSubscriber, func(context.Context, catalog.ProductContentChanged) error { return nil })
	crt := cart.New(cart.Deps{Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}), DB: d, Catalog: cat, Stores: sellers, Shipping: shippings, Jobs: jobs.NewDiscard(), Buyers: buyers, Now: clock})
	coup := coupon.New(coupon.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}), Jobs: jobs.NewDiscard(), DB: d, Stores: sellers, Buyers: buyers, Events: bus, NewID: uuid.NewV7, Now: clock})
	workspace := &recordingWorkspace{}
	f.workspace = workspace
	workspace.subscribe(bus)
	ord := newModule(ports{
		Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}),
		Parties:      partyfixture.DB(d),
		DB:           d,
		Events:       bus,
		Jobs:         queue,
		Calendar:     calendar,
		Buyers:       buyers,
		Stores:       sellers,
		Shipping:     shippings,
		Catalog:      cat,
		Cart:         crt,
		Coupon:       coup,
		Payments:     stubPayments{},
		Media:        med,
		NewID:        uuid.NewV7,
		Now:          clock,
		Logger:       logger,
	})
	events.Subscribe(bus, func(_ context.Context, e OrderPlaced) error {
		f.mu.Lock()
		f.placed = append(f.placed, e)
		f.mu.Unlock()
		return nil
	})
	f.accounts = accounts
	f.buyers = buyers
	f.sellers = sellers
	f.shippings = shippings
	f.catalog = cat
	f.assets = assets
	f.cart = crt
	f.coupon = coup
	f.calendar = calendar
	f.ordering = ord
	return f
}

func (f *checkoutFixture) newAccountAndBuyer(t *testing.T, subject string) Owner {
	t.Helper()
	ctx := context.Background()
	login, err := f.accounts.Login(ctx, sellerfixture.LoginInput{
		Identity: sellerfixture.ProviderIdentity{Provider: sellerfixture.ProviderGoogle, Subject: subject, Name: subject},
		Client:   sellerfixture.ClientApp,
	})
	if err != nil {
		t.Fatal(err)
	}
	prof, err := f.buyers.Profile(ctx, login.AccountID)
	if err != nil {
		t.Fatal(err)
	}
	return Owner{BuyerID: prof.BuyerID, AccountID: login.AccountID}
}

func (f *checkoutFixture) leafCategory(t *testing.T) ids.CategoryID {
	t.Helper()
	cats, err := f.catalog.Categories(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cats {
		if c.IsLeaf() {
			return c.ID
		}
	}
	t.Fatal("no leaf category")
	return ids.CategoryID{}
}

func (f *checkoutFixture) createStoreAndProduct(t *testing.T, subject, storeName, productTitle string, price int64, stock int32) (sellerAccount ids.AccountID, storeID ids.StoreID, prod catalog.Product, skuID ids.SkuID, optionHandle string) {
	t.Helper()
	ctx := context.Background()
	owner := f.newAccountAndBuyer(t, subject)
	sellerAccount = owner.AccountID
	var err error
	storeID, err = sellerfixture.ExposableStoreNamed(ctx, f.d, sellerAccount, f.now, storeName, shippingfixture.DefaultProfile(f.d, func() time.Time { return f.now }))
	if err != nil {
		t.Fatal(err)
	}
	tok := stageProductImage(t, f.assets, sellerAccount)
	p, err := f.catalog.CreateProduct(ctx, storeID, media.Uploader{AccountID: sellerAccount}, catalog.ProductInput{
		Title:      productTitle,
		CategoryID: f.leafCategory(t),
		Gallery:    []catalog.Image{{Token: tok}},
		Skus:       []catalog.SkuInput{{Currency: "TWD", Price: price, StockQty: stock}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err = f.catalog.SetProductStatus(ctx, storeID, p.ID, p.Version, catalog.StatusActive, nil)
	if err != nil {
		t.Fatal(err)
	}
	opts, err := f.shippings.ShippingOptions(ctx, storeID)
	if err != nil || len(opts) == 0 {
		t.Fatalf("ShippingOptions(%s): opts=%v err=%v", storeID, opts, err)
	}
	return sellerAccount, storeID, p, p.Skus[0].ID, opts[0].ID.String()
}

func checkoutTWDest() postaladdr.Address {
	return postaladdr.Address{
		RegionCode:         "TW",
		PostalCode:         "106",
		AdministrativeArea: "63000",
		Locality:           "63000030",
		Lines:              []string{"信義路 1 號"},
	}
}

func (f *checkoutFixture) assertLockOrderClean(t *testing.T) {
	t.Helper()
	if errs := f.checker.Errors(); len(errs) != 0 {
		t.Fatalf("lockorder checker errors: %v", errs)
	}
	if violations := f.checker.Violations(); len(violations) != 0 {
		t.Fatalf("lockorder violations: %v", violations)
	}
}

func TestCheckoutIntegrationHappyPathExactStockAndCoupon(t *testing.T) {
	t.Parallel()
	f := setupCheckoutFixture(t, 2026, 2027)
	ctx := context.Background()

	_, storeA, prodA, skuA, optA := f.createStoreAndProduct(t, "seller-happy-a", "幸福皂坊", "手工皂", 250, 3)
	buyerOwner := f.newAccountAndBuyer(t, "buyer-happy-a")

	if _, err := f.cart.AddItem(ctx, cart.Owner{BuyerID: buyerOwner.BuyerID, AccountID: buyerOwner.AccountID}, skuA, 2); err != nil {
		t.Fatal(err)
	}

	prev, err := f.ordering.PreviewCheckout(ctx, PreviewCheckoutInput{
		Owner:       buyerOwner,
		Items:       []CheckoutItemInput{{SkuID: skuA, Quantity: 3, ExpectedUnitPrice: 250, ExpectedCurrency: "TWD"}},
		Destination: checkoutTWDest(),
	})
	if err != nil {
		t.Fatalf("PreviewCheckout() error = %v", err)
	}
	if len(prev.Stores) != 1 || prev.Stores[0].SelectedShippingOptionHandle != optA || prev.ShippingFeeTotal != 60 || prev.PayableTotal != 810 {
		t.Fatalf("unexpected PreviewCheckout = %+v", prev)
	}

	res, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "happy-exact-stock",
		Items:          []CheckoutItemInput{{SkuID: skuA, Quantity: 3, ExpectedUnitPrice: 250, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{{
			StoreID:                  storeA,
			ShippingOptionHandle:     optA,
			ExpectedShippingFee:      60,
			ExpectedShippingCurrency: "TWD",
			BuyerNote:                "放警衛室",
		}},
	})
	if err != nil {
		t.Fatalf("ConfirmCheckout() error = %v", err)
	}
	if len(res.Orders) != 1 || res.Orders[0].Status != StatusPendingPayment || res.PayableTotal != 810 {
		t.Fatalf("unexpected ConfirmCheckout = %+v", res)
	}
	f.assertLockOrderClean(t)

	snaps, err := f.catalog.CheckoutSnapshot(ctx, []ids.SkuID{skuA})
	if err != nil || snaps[skuA].StockQty != 0 {
		t.Fatalf("expected stock=0 after exact purchase, got %+v err=%v", snaps[skuA], err)
	}
	crt, err := f.cart.Cart(ctx, buyerOwner.BuyerID, nil)
	if err != nil || crt.TotalQuantity != 0 {
		t.Fatalf("expected cart emptied, got %+v err=%v", crt, err)
	}

	var sourceKind, skuName string
	var unit *string
	var profileCount int
	if err := f.d.Pool().QueryRow(ctx,
		`SELECT o.source_kind, oi.sku_name, oi.unit
		 FROM ordering.orders o
		 JOIN ordering.order_items oi ON oi.order_id = o.id
		 WHERE o.id = $1 AND oi.product_id = $2`,
		res.Orders[0].OrderID, prodA.ID,
	).Scan(&sourceKind, &skuName, &unit); err != nil {
		t.Fatal(err)
	}
	if sourceKind != string(SourceCatalog) || skuName != "" || unit != nil {
		t.Fatalf("unexpected persisted row: source=%q skuName=%q unit=%v", sourceKind, skuName, unit)
	}
	if err := f.d.Pool().QueryRow(ctx,
		`SELECT count(*) FROM ordering.order_shipping_profiles WHERE order_id = $1`,
		res.Orders[0].OrderID,
	).Scan(&profileCount); err != nil || profileCount != 1 {
		t.Fatalf("expected 1 order_shipping_profiles row, got %d err=%v", profileCount, err)
	}
	if len(f.placed) != 1 || f.placed[0].OrderID != res.Orders[0].OrderID || f.placed[0].Status != StatusPendingPayment {
		t.Fatalf("unexpected OrderPlaced events: %+v", f.placed)
	}

	_, storeB, _, skuB, optB := f.createStoreAndProduct(t, "seller-happy-b", "免費券店", "香氛蠟燭", 200, 5)
	profsB, err := f.shippings.ShippingProfiles(ctx, storeB)
	if err != nil || len(profsB) == 0 {
		t.Fatalf("ShippingProfiles(%s): profs=%v err=%v", storeB, profsB, err)
	}
	optBID, err := ids.Parse[ids.ShippingOptionID](optB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.shippings.UpdateShippingProfile(ctx, shipping.ShippingProfileInput{
		StoreID:         storeB,
		ProfileID:       profsB[0].ID,
		ExpectedVersion: profsB[0].Version,
		Name:            profsB[0].Name,
		IsDefault:       profsB[0].IsDefault,
		HandlingDays:    profsB[0].HandlingDays,
		Zones: []shipping.Zone{{
			Name:    "全台灣免運",
			Members: []shipping.Member{{RegionCode: "TW"}},
			Rates:   []shipping.Rate{{OptionID: optBID, Kind: shipping.RateFlat, Currency: "TWD", Amount: 0, TransitDaysMin: 1, TransitDaysMax: 2}},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	camp, err := f.coupon.CreateCampaign(ctx, coupon.CreateCampaignInput{
		Currency: "TWD",
		CampaignSpec: coupon.CampaignSpec{
			Title:          "折抵 500",
			DiscountType:   coupon.DiscountCash,
			DiscountAmount: 500,
			StartAt:        f.now.Add(-time.Hour),
			EndAt:          f.now.Add(24 * time.Hour),
		},
		TargetType: coupon.TargetAll,
		Issuer:     coupon.Issuer{StoreID: storeB},
	})
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := f.coupon.Claim(ctx, camp.ID, buyerOwner.BuyerID, coupon.NewMemberStores(buyerOwner.BuyerID, nil))
	if err != nil {
		t.Fatal(err)
	}
	voucherID := claimed.Voucher.ID

	zeroRes, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "happy-zero-yuan",
		Items:          []CheckoutItemInput{{SkuID: skuB, Quantity: 1, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{{
			StoreID:                  storeB,
			ShippingOptionHandle:     optB,
			ExpectedShippingFee:      0,
			ExpectedShippingCurrency: "TWD",
		}},
		VoucherID: &voucherID,
	})
	if err != nil {
		t.Fatalf("zero-yuan ConfirmCheckout() error = %v", err)
	}
	if zeroRes.Orders[0].Status != StatusPaid || zeroRes.PayableTotal != 0 {
		t.Fatalf("expected PAID zero-yuan order, got %+v", zeroRes)
	}
	var paidAt, handlingDueAt *time.Time
	if err := f.d.Pool().QueryRow(ctx,
		`SELECT paid_at, handling_due_at FROM ordering.orders WHERE id = $1`,
		zeroRes.Orders[0].OrderID,
	).Scan(&paidAt, &handlingDueAt); err != nil || paidAt == nil || handlingDueAt == nil {
		t.Fatalf("expected paid_at and handling_due_at set, got %v / %v err=%v", paidAt, handlingDueAt, err)
	}
	f.assertLockOrderClean(t)
}

func TestCheckoutIntegrationIdempotencyAndConcurrency(t *testing.T) {
	t.Parallel()
	f := setupCheckoutFixture(t, 2026, 2027)
	ctx := context.Background()

	_, storeA, _, skuA, optA := f.createStoreAndProduct(t, "seller-idem", "冪等商店", "木梳", 300, 10)
	buyerOwner := f.newAccountAndBuyer(t, "buyer-idem")

	req := ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "idem-replay-key",
		Items:          []CheckoutItemInput{{SkuID: skuA, Quantity: 2, ExpectedUnitPrice: 300, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{{
			StoreID:                  storeA,
			ShippingOptionHandle:     optA,
			ExpectedShippingFee:      60,
			ExpectedShippingCurrency: "TWD",
		}},
	}
	first, err := f.ordering.ConfirmCheckout(ctx, req)
	if err != nil {
		t.Fatalf("first ConfirmCheckout() error = %v", err)
	}
	replay, err := f.ordering.ConfirmCheckout(ctx, req)
	if err != nil {
		t.Fatalf("replay ConfirmCheckout() error = %v", err)
	}
	if replay.CheckoutID != first.CheckoutID || replay.Orders[0].OrderNo != first.Orders[0].OrderNo {
		t.Fatalf("replay mismatch: %+v vs %+v", replay, first)
	}
	diff := req
	diff.ReceiverName = "陳大文"
	if _, err := f.ordering.ConfirmCheckout(ctx, diff); checkoutReasonOf(err) != apperr.ReasonIdempotencyKeyReused {
		t.Fatalf("expected IDEMPOTENCY_KEY_REUSED, got %v", err)
	}
	diffOpt := req
	diffOpt.StoreSelections = []ConfirmStoreSelection{{
		StoreID:                  storeA,
		ShippingOptionHandle:     "combined",
		ExpectedShippingFee:      60,
		ExpectedShippingCurrency: "TWD",
	}}
	if _, err := f.ordering.ConfirmCheckout(ctx, diffOpt); checkoutReasonOf(err) != apperr.ReasonIdempotencyKeyReused {
		t.Fatalf("expected IDEMPOTENCY_KEY_REUSED for changed shipping handle, got %v", err)
	}

	concReq := req
	concReq.IdempotencyKey = "idem-concurrent-key"
	var wg sync.WaitGroup
	results := make([]ConfirmCheckoutResult, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = f.ordering.ConfirmCheckout(ctx, concReq)
		}(i)
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("concurrent ConfirmCheckout errs = %v", errs)
	}
	if results[0].CheckoutID != results[1].CheckoutID || results[0].Orders[0].OrderNo != results[1].Orders[0].OrderNo {
		t.Fatalf("concurrent mismatch: %+v vs %+v", results[0], results[1])
	}

	snaps, err := f.catalog.CheckoutSnapshot(ctx, []ids.SkuID{skuA})
	if err != nil || snaps[skuA].StockQty != 6 {
		t.Fatalf("expected 4 total deducted across 2 checkouts (stock=6), got %+v err=%v", snaps[skuA], err)
	}
	f.assertLockOrderClean(t)
}

func TestCheckoutIntegrationPrechecksPriceFeeSelfBuyMultiStoreDestAndCalendar(t *testing.T) {
	t.Parallel()
	f := setupCheckoutFixture(t, 2026)
	ctx := context.Background()

	sellerAccount, storeA, _, skuA, optA := f.createStoreAndProduct(t, "seller-check-a", "檢核店 A", "瓷杯", 200, 5)
	_, storeB, _, skuB, optB := f.createStoreAndProduct(t, "seller-check-b", "檢核店 B", "鐵壺", 400, 5)
	sellerProfA, err := f.buyers.Profile(ctx, sellerAccount)
	if err != nil {
		t.Fatal(err)
	}
	buyerOwner := f.newAccountAndBuyer(t, "buyer-check")

	makeConfirm := func(key string) ConfirmCheckoutInput {
		return ConfirmCheckoutInput{
			Owner:          buyerOwner,
			IdempotencyKey: key,
			Items:          []CheckoutItemInput{{SkuID: skuA, Quantity: 1, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"}},
			ReceiverName:   "王小明",
			ReceiverPhone:  "0912345678",
			Destination:    checkoutTWDest(),
			StoreSelections: []ConfirmStoreSelection{{
				StoreID: storeA, ShippingOptionHandle: optA, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD",
			}},
		}
	}

	badPrice := makeConfirm("bad-price")
	badPrice.Items[0].ExpectedUnitPrice = 199
	if _, err := f.ordering.ConfirmCheckout(ctx, badPrice); checkoutReasonOf(err) != apperr.ReasonCheckoutPriceChanged {
		t.Fatalf("expected CHECKOUT_PRICE_CHANGED for price, got %v", err)
	}

	badFee := makeConfirm("bad-fee")
	badFee.StoreSelections[0].ExpectedShippingFee = 50
	if _, err := f.ordering.ConfirmCheckout(ctx, badFee); checkoutReasonOf(err) != apperr.ReasonCheckoutPriceChanged {
		t.Fatalf("expected CHECKOUT_PRICE_CHANGED for fee, got %v", err)
	}

	selfBuy := makeConfirm("self-buy")
	selfBuy.Owner = Owner{BuyerID: sellerProfA.BuyerID, AccountID: sellerAccount}
	if _, err := f.ordering.ConfirmCheckout(ctx, selfBuy); apperr.KindOf(err) != apperr.KindFailedPrecondition || checkoutReasonOf(err) != (apperr.Reason{}) {
		t.Fatalf("expected plain FailedPrecondition for self-buy, got %v", err)
	}

	previewMulti, err := f.ordering.PreviewCheckout(ctx, PreviewCheckoutInput{
		Owner: buyerOwner,
		Items: []CheckoutItemInput{
			{SkuID: skuB, Quantity: 1, ExpectedUnitPrice: 400, ExpectedCurrency: "TWD"},
			{SkuID: skuA, Quantity: 1, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"},
		},
		Destination: checkoutTWDest(),
	})
	if err != nil || len(previewMulti.Stores) != 2 || previewMulti.Stores[0].StoreID != storeA || previewMulti.Stores[1].StoreID != storeB {
		t.Fatalf("expected multi-store preview sorted by store_id ASC, got %+v err=%v", previewMulti, err)
	}

	profs, err := f.shippings.ShippingProfiles(ctx, storeB)
	if err != nil || len(profs) == 0 {
		t.Fatal(err)
	}
	optBID, _ := ids.Parse[ids.ShippingOptionID](optB)
	if _, err := f.shippings.UpdateShippingProfile(ctx, shipping.ShippingProfileInput{
		StoreID:         storeB,
		ProfileID:       profs[0].ID,
		ExpectedVersion: profs[0].Version,
		Name:            profs[0].Name,
		IsDefault:       profs[0].IsDefault,
		HandlingDays:    profs[0].HandlingDays,
		Zones: []shipping.Zone{{
			Name:    "台北市",
			Members: []shipping.Member{{RegionCode: "TW", AdministrativeArea: "63000"}},
			Rates:   []shipping.Rate{{OptionID: optBID, Kind: shipping.RateFlat, Currency: "TWD", Amount: 60, TransitDaysMin: 1, TransitDaysMax: 2}},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	unservedDest := postaladdr.Address{
		RegionCode: "TW", PostalCode: "800", AdministrativeArea: "64000", Locality: "64000010", Lines: []string{"中山路 1 號"},
	}
	if _, err := f.ordering.PreviewCheckout(ctx, PreviewCheckoutInput{
		Owner:       buyerOwner,
		Items:       []CheckoutItemInput{{SkuID: skuB, Quantity: 1, ExpectedUnitPrice: 400, ExpectedCurrency: "TWD"}},
		Destination: unservedDest,
	}); checkoutReasonOf(err) != apperr.ReasonDestinationNotServed {
		t.Fatalf("expected DESTINATION_NOT_SERVED, got %v", err)
	}

	f.mu.Lock()
	f.now = time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)
	f.mu.Unlock()
	calErrIn := makeConfirm("cal-not-covered")
	if _, err := f.ordering.ConfirmCheckout(ctx, calErrIn); checkoutReasonOf(err) != apperr.ReasonCheckoutCalendarNotCovered {
		t.Fatalf("expected CHECKOUT_CALENDAR_NOT_COVERED, got %v", err)
	}

	f.mu.Lock()
	f.now = time.Date(2026, 11, 2, 8, 0, 0, 0, time.UTC)
	f.mu.Unlock()
	if err := f.buyers.BeginDeletion(ctx, buyerOwner.BuyerID); err != nil {
		t.Fatal(err)
	}
	inactiveIn := makeConfirm("inactive-buyer")
	if _, err := f.ordering.ConfirmCheckout(ctx, inactiveIn); apperr.KindOf(err) != apperr.KindFailedPrecondition || checkoutReasonOf(err) != (apperr.Reason{}) {
		t.Fatalf("expected plain FailedPrecondition for inactive buyer, got %v", err)
	}

	snaps, err := f.catalog.CheckoutSnapshot(ctx, []ids.SkuID{skuA})
	if err != nil || snaps[skuA].StockQty != 5 {
		t.Fatalf("failed prechecks must not deduct stock: got %+v err=%v", snaps[skuA], err)
	}
	f.assertLockOrderClean(t)
}

func TestCheckoutIntegrationInsufficientStockRollsBackCartAndVoucher(t *testing.T) {
	t.Parallel()
	f := setupCheckoutFixture(t, 2026, 2027)
	ctx := context.Background()

	_, storeA, _, skuA, optA := f.createStoreAndProduct(t, "seller-rollback", "回滾店", "手工蠟燭", 200, 2)
	buyerOwner := f.newAccountAndBuyer(t, "buyer-rollback")
	if _, err := f.cart.AddItem(ctx, cart.Owner{BuyerID: buyerOwner.BuyerID, AccountID: buyerOwner.AccountID}, skuA, 1); err != nil {
		t.Fatal(err)
	}
	camp, err := f.coupon.CreateCampaign(ctx, coupon.CreateCampaignInput{
		Currency: "TWD",
		CampaignSpec: coupon.CampaignSpec{
			Title: "回滾測試券", DiscountType: coupon.DiscountCash, DiscountAmount: 50, StartAt: f.now.Add(-time.Hour), EndAt: f.now.Add(24 * time.Hour),
		},
		TargetType: coupon.TargetAll,
		Issuer:     coupon.Issuer{StoreID: storeA},
	})
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := f.coupon.Claim(ctx, camp.ID, buyerOwner.BuyerID, coupon.NewMemberStores(buyerOwner.BuyerID, nil))
	if err != nil {
		t.Fatal(err)
	}
	voucherID := claimed.Voucher.ID

	if _, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "rollback-stock",
		Items:          []CheckoutItemInput{{SkuID: skuA, Quantity: 3, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{{
			StoreID: storeA, ShippingOptionHandle: optA, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD",
		}},
		VoucherID: &voucherID,
	}); checkoutReasonOf(err) != apperr.ReasonInsufficientStock {
		t.Fatalf("expected INSUFFICIENT_STOCK, got %v", err)
	}

	crt, err := f.cart.Cart(ctx, buyerOwner.BuyerID, nil)
	if err != nil || crt.TotalQuantity != 1 {
		t.Fatalf("cart must remain unchanged after insufficient stock, got %+v err=%v", crt, err)
	}
	if _, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "rollback-retry-valid",
		Items:          []CheckoutItemInput{{SkuID: skuA, Quantity: 1, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{{
			StoreID: storeA, ShippingOptionHandle: optA, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD",
		}},
		VoucherID: &voucherID,
	}); err != nil {
		t.Fatalf("voucher should still be usable after stock failure: %v", err)
	}
	f.assertLockOrderClean(t)
}

func TestCheckoutIntegrationShippingProfilesCombinedAndSnapshotImmutability(t *testing.T) {
	t.Parallel()
	f := setupCheckoutFixture(t, 2026, 2027)
	ctx := context.Background()

	sellerAccount := f.newAccountAndBuyer(t, "seller-combined").AccountID
	storeID, err := sellerfixture.ExposableStoreNamed(ctx, f.d, sellerAccount, f.now, "多設定檔合寄店", shippingfixture.DefaultProfile(f.d, func() time.Time { return f.now }))
	if err != nil {
		t.Fatal(err)
	}
	opts, err := f.shippings.ShippingOptions(ctx, storeID)
	if err != nil || len(opts) == 0 {
		t.Fatal(err)
	}
	optA := opts[0].ID
	optBRes, err := f.shippings.CreateShippingOption(ctx, shipping.ShippingOptionInput{StoreID: storeID, Name: "冷藏宅配"})
	if err != nil {
		t.Fatal(err)
	}
	profs, err := f.shippings.ShippingProfiles(ctx, storeID)
	if err != nil || len(profs) == 0 {
		t.Fatal(err)
	}
	threshold := int64(400)
	if _, err := f.shippings.UpdateShippingProfile(ctx, shipping.ShippingProfileInput{
		StoreID:         storeID,
		ProfileID:       profs[0].ID,
		ExpectedVersion: profs[0].Version,
		Name:            profs[0].Name,
		IsDefault:       true,
		HandlingDays:    3,
		Zones: []shipping.Zone{{
			Name:    "本島常溫",
			Members: []shipping.Member{{RegionCode: "TW"}},
			Rates: []shipping.Rate{{
				OptionID: optA, Kind: shipping.RateFlat, Currency: "TWD", Amount: 60, FreeShippingThreshold: &threshold, TransitDaysMin: 2, TransitDaysMax: 3,
			}},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	profB, err := f.shippings.CreateShippingProfile(ctx, shipping.ShippingProfileInput{
		StoreID:      storeID,
		Name:         "冷藏品",
		IsDefault:    false,
		HandlingDays: 5,
		Zones: []shipping.Zone{{
			Name:    "本島冷藏",
			Members: []shipping.Member{{RegionCode: "TW"}},
			Rates: []shipping.Rate{{
				OptionID: optBRes.ID, Kind: shipping.RateFlat, Currency: "TWD", Amount: 150, TransitDaysMin: 1, TransitDaysMax: 2,
			}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	leaf := f.leafCategory(t)
	prodA, err := f.catalog.CreateProduct(ctx, storeID, media.Uploader{AccountID: sellerAccount}, catalog.ProductInput{
		Title: "常溫果乾", CategoryID: leaf, Gallery: []catalog.Image{{Token: stageProductImage(t, f.assets, sellerAccount)}}, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 500, StockQty: 5}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.catalog.SetProductStatus(ctx, storeID, prodA.ID, prodA.Version, catalog.StatusActive, nil); err != nil {
		t.Fatal(err)
	}
	prodB, err := f.catalog.CreateProduct(ctx, storeID, media.Uploader{AccountID: sellerAccount}, catalog.ProductInput{
		Title: "冷藏鮮乳", CategoryID: leaf, ShippingProfileID: &profB.ID, Gallery: []catalog.Image{{Token: stageProductImage(t, f.assets, sellerAccount)}}, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 200, StockQty: 5}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.catalog.SetProductStatus(ctx, storeID, prodB.ID, prodB.Version, catalog.StatusActive, nil); err != nil {
		t.Fatal(err)
	}

	buyerOwner := f.newAccountAndBuyer(t, "buyer-combined")
	prev, err := f.ordering.PreviewCheckout(ctx, PreviewCheckoutInput{
		Owner: buyerOwner,
		Items: []CheckoutItemInput{
			{SkuID: prodA.Skus[0].ID, Quantity: 1, ExpectedUnitPrice: 500, ExpectedCurrency: "TWD"},
			{SkuID: prodB.Skus[0].ID, Quantity: 1, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"},
		},
		Destination: checkoutTWDest(),
	})
	if err != nil {
		t.Fatalf("PreviewCheckout(combined) err = %v", err)
	}
	if len(prev.Stores) != 1 || prev.Stores[0].SelectedShippingOptionHandle != "combined" || prev.ShippingFeeTotal != 150 || prev.Stores[0].HandlingDays != 5 {
		t.Fatalf("expected combined option fee=150 handlingDays=5, got %+v", prev)
	}

	res, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "combined-no-cart",
		Items: []CheckoutItemInput{
			{SkuID: prodA.Skus[0].ID, Quantity: 1, ExpectedUnitPrice: 500, ExpectedCurrency: "TWD"},
			{SkuID: prodB.Skus[0].ID, Quantity: 1, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"},
		},
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination:   checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{{
			StoreID: storeID, ShippingOptionHandle: "combined", ExpectedShippingFee: 150, ExpectedShippingCurrency: "TWD",
		}},
	})
	if err != nil {
		t.Fatalf("ConfirmCheckout(combined) err = %v", err)
	}

	var optHandle string
	var optCombined bool
	var handlingDays int32
	if err := f.d.Pool().QueryRow(ctx,
		`SELECT shipping_option_handle, shipping_option_combined, handling_days FROM ordering.orders WHERE id = $1`,
		res.Orders[0].OrderID,
	).Scan(&optHandle, &optCombined, &handlingDays); err != nil {
		t.Fatal(err)
	}
	if optHandle != "combined" || !optCombined || handlingDays != 5 {
		t.Fatalf("unexpected order shipping summary: handle=%q combined=%v handlingDays=%d", optHandle, optCombined, handlingDays)
	}

	if _, err := f.shippings.UpdateShippingProfile(ctx, shipping.ShippingProfileInput{
		StoreID:         storeID,
		ProfileID:       profB.ID,
		ExpectedVersion: profB.Version,
		Name:            "冷藏品新版",
		IsDefault:       false,
		HandlingDays:    7,
		Zones: []shipping.Zone{{
			Name:    "新版區域",
			Members: []shipping.Member{{RegionCode: "TW"}},
			Rates: []shipping.Rate{{
				OptionID: optBRes.ID, Kind: shipping.RateFlat, Currency: "TWD", Amount: 999, TransitDaysMin: 4, TransitDaysMax: 6,
			}},
		}},
	}); err != nil {
		t.Fatal(err)
	}

	rows, err := f.d.Pool().Query(ctx,
		`SELECT profile_id, profile_version, zone_name, fee, free_shipping_applied, handling_days
		 FROM ordering.order_shipping_profiles WHERE order_id = $1 ORDER BY profile_id`,
		res.Orders[0].OrderID,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var count int
	for rows.Next() {
		var pID ids.ShippingProfileID
		var pVer, fee int64
		var zone string
		var free bool
		var hDays int32
		if err := rows.Scan(&pID, &pVer, &zone, &fee, &free, &hDays); err != nil {
			t.Fatal(err)
		}
		count++
		if pID == profB.ID && (pVer != profB.Version || zone != "本島冷藏" || fee != 150 || free || hDays != 5) {
			t.Fatalf("profile B snapshot mutated or wrong: ver=%d zone=%q fee=%d free=%v hDays=%d", pVer, zone, fee, free, hDays)
		}
		if pID == profs[0].ID && (zone != "本島常溫" || fee != 0 || !free || hDays != 3) {
			t.Fatalf("default profile snapshot wrong: zone=%q fee=%d free=%v hDays=%d", zone, fee, free, hDays)
		}
	}
	if err := rows.Err(); err != nil || count != 2 {
		t.Fatalf("expected 2 profile snapshots, got %d err=%v", count, err)
	}

	prodSmall, err := f.catalog.CreateProduct(ctx, storeID, media.Uploader{AccountID: sellerAccount}, catalog.ProductInput{
		Title: "小包果乾", CategoryID: leaf, Gallery: []catalog.Image{{Token: stageProductImage(t, f.assets, sellerAccount)}}, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 200, StockQty: 5}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.catalog.SetProductStatus(ctx, storeID, prodSmall.ID, prodSmall.Version, catalog.StatusActive, nil); err != nil {
		t.Fatal(err)
	}
	belowRes, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "below-free-threshold",
		Items:          []CheckoutItemInput{{SkuID: prodSmall.Skus[0].ID, Quantity: 1, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{{
			StoreID: storeID, ShippingOptionHandle: optA.String(), ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD",
		}},
	})
	if err != nil {
		t.Fatalf("ConfirmCheckout(below threshold) err = %v", err)
	}
	var belowFee int64
	var belowFree bool
	if err := f.d.Pool().QueryRow(ctx,
		`SELECT fee, free_shipping_applied FROM ordering.order_shipping_profiles WHERE order_id = $1`,
		belowRes.Orders[0].OrderID,
	).Scan(&belowFee, &belowFree); err != nil || belowFee != 60 || belowFree {
		t.Fatalf("expected below-threshold fee=60 free=false, got fee=%d free=%v err=%v", belowFee, belowFree, err)
	}

	_, storeNoProf, _, skuNoProf, _ := f.createStoreAndProduct(t, "seller-noprof", "無運費設定店", "木盤", 300, 5)
	if _, err := f.d.Pool().Exec(ctx, `DELETE FROM shipping.shipping_profiles WHERE store_id = $1`, storeNoProf); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ordering.PreviewCheckout(ctx, PreviewCheckoutInput{
		Owner:       buyerOwner,
		Items:       []CheckoutItemInput{{SkuID: skuNoProf, Quantity: 1, ExpectedUnitPrice: 300, ExpectedCurrency: "TWD"}},
		Destination: checkoutTWDest(),
	}); checkoutReasonOf(err) != apperr.ReasonShippingFeeNotConfigured {
		t.Fatalf("expected SHIPPING_FEE_NOT_CONFIGURED, got %v", err)
	}
	f.assertLockOrderClean(t)
}

func TestCheckoutIntegrationCouponErrors(t *testing.T) {
	t.Parallel()
	f := setupCheckoutFixture(t, 2026, 2027)
	ctx := context.Background()

	_, storeA, _, skuA, optA := f.createStoreAndProduct(t, "seller-coup-err", "券錯誤店", "陶碗", 250, 5)
	buyerOwner := f.newAccountAndBuyer(t, "buyer-coup-err")

	campThreshold, err := f.coupon.CreateCampaign(ctx, coupon.CreateCampaignInput{
		Currency: "TWD",
		CampaignSpec: coupon.CampaignSpec{
			Title:           "滿千折百",
			DiscountType:    coupon.DiscountCash,
			DiscountAmount:  100,
			ThresholdAmount: 1000,
			StartAt:         f.now.Add(-time.Hour),
			EndAt:           f.now.Add(2 * time.Hour),
		},
		TargetType: coupon.TargetAll,
		Issuer:     coupon.Issuer{StoreID: storeA},
	})
	if err != nil {
		t.Fatal(err)
	}
	vThresh, err := f.coupon.Claim(ctx, campThreshold.ID, buyerOwner.BuyerID, coupon.NewMemberStores(buyerOwner.BuyerID, nil))
	if err != nil {
		t.Fatal(err)
	}

	in := ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "coup-threshold",
		Items:          []CheckoutItemInput{{SkuID: skuA, Quantity: 1, ExpectedUnitPrice: 250, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{{
			StoreID: storeA, ShippingOptionHandle: optA, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD",
		}},
		VoucherID: &vThresh.Voucher.ID,
	}
	if _, err := f.ordering.ConfirmCheckout(ctx, in); checkoutReasonOf(err) != apperr.ReasonCheckoutVoucherUnavailable {
		t.Fatalf("expected CHECKOUT_VOUCHER_UNAVAILABLE below threshold, got %v", err)
	}

	f.mu.Lock()
	f.now = f.now.Add(3 * time.Hour)
	f.mu.Unlock()
	inExpired := in
	inExpired.IdempotencyKey = "coup-expired"
	if _, err := f.ordering.ConfirmCheckout(ctx, inExpired); checkoutReasonOf(err) != apperr.ReasonCouponOutsideWindow {
		t.Fatalf("expected COUPON_OUTSIDE_WINDOW, got %v", err)
	}
	f.assertLockOrderClean(t)
}

func TestARestrictedBuyerReplaysAPlacedCheckoutAndCannotPlaceAnother(t *testing.T) {
	t.Parallel()
	f := setupCheckoutFixture(t, 2026, 2027)
	ctx := context.Background()
	_, storeID, _, skuID, option := f.createStoreAndProduct(t, "seller-restricted", "限制商店", "木梳", 300, 10)
	owner := f.newAccountAndBuyer(t, "buyer-restricted")
	req := ConfirmCheckoutInput{
		Owner:          owner,
		IdempotencyKey: "restricted-replay",
		Items:          []CheckoutItemInput{{SkuID: skuID, Quantity: 2, ExpectedUnitPrice: 300, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{{
			StoreID: storeID, ShippingOptionHandle: option, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD",
		}},
	}
	first, err := f.ordering.ConfirmCheckout(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.buyers.RestrictBuyer(ctx, buyer.RestrictInput{MeasureID: ids.New[ids.MeasureID](uuid.New), BuyerID: owner.BuyerID, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	replay, err := f.ordering.ConfirmCheckout(ctx, req)
	if err != nil || replay.CheckoutID != first.CheckoutID || replay.Orders[0].OrderNo != first.Orders[0].OrderNo {
		t.Fatalf("受限買家重送要回原結果：%+v, %v", replay, err)
	}
	next := req
	next.IdempotencyKey = "restricted-new"
	_, err = f.ordering.ConfirmCheckout(ctx, next)
	if apperr.KindOf(err) != apperr.KindPermissionDenied || checkoutReasonOf(err) != apperr.ReasonBuyerRestricted {
		t.Fatalf("受限買家的新下單要回 BUYER_RESTRICTED：%v", err)
	}
	var checkouts, orders int
	if err := f.d.Pool().QueryRow(ctx, "SELECT (SELECT count(*) FROM ordering.checkouts WHERE buyer_id = $1), (SELECT count(*) FROM ordering.orders WHERE buyer_id = $1)", owner.BuyerID).Scan(&checkouts, &orders); err != nil {
		t.Fatal(err)
	}
	snaps, err := f.catalog.CheckoutSnapshot(ctx, []ids.SkuID{skuID})
	if err != nil {
		t.Fatal(err)
	}
	if checkouts != 1 || orders != 1 || snaps[skuID].StockQty != 8 {
		t.Fatalf("被拒的下單留下了東西：checkouts %d、orders %d、庫存 %d", checkouts, orders, snaps[skuID].StockQty)
	}
}
