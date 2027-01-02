//go:build integration

package ordering

import (
	"bytes"
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/fulfillment"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/lockorder"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/catalogfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

type lifecycleFixture struct {
	media     *mediatest.Fake
	charge    *paymenttest.ChargeFake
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
	payments  *payment.Module
	ordering  *Module
	calendar  *bizcalendar.Store
	now       time.Time
	mu        sync.Mutex
	paid      []OrderPaid
	cancels   []OrderCancelled
	logs      bytes.Buffer
}

func setupLifecycleFixture(t *testing.T, years ...int) *lifecycleFixture {
	t.Helper()
	d, checker := pg.NewDBWithChecker(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: bizcalendar.Schema, Dir: bizcalendar.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
		catalogfixture.ContentMatchMigration(),
		migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()},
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
	f := &lifecycleFixture{
		t:       t,
		d:       d,
		checker: checker,
		bus:     events.NewBus(),
		now:     time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC),
	}
	logger := slog.New(slog.NewJSONHandler(&f.logs, nil))
	clock := func() time.Time {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.now
	}
	accounts := sellerfixture.NewIdentity(d, f.bus, jobs.NewDiscard(), clock, logger)
	buyers := buyer.New(buyer.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}), Media: &media.Module{}, Jobs: jobs.NewDiscard(), DB: d, Events: f.bus, Now: clock, Logger: logger})
	events.Subscribe(f.bus, buyers.OnAccountCreated)
	med := mediatest.NewFake()
	audit := adminaudit.New(d, clock)
	calendar := bizcalendar.New(d, audit)
	for _, y := range years {
		if _, err := calendar.Import(context.Background(), adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "seed"}, y, yearCSV(y)); err != nil {
			t.Fatal(err)
		}
	}
	sellers, err := sellerfixture.NewModuleWithEvents(d, f.bus, clock)
	if err != nil {
		t.Fatal(err)
	}
	shippings := shipping.New(shipping.Deps{DB: d, Events: f.bus, Stores: sellers, Now: clock, NewID: uuid.NewV7})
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
		DB:           d, Events: f.bus, Jobs: queue, Media: assets, Buyer: buyers, Seller: sellers, Shipping: shippings,
		NewID: uuid.NewV7, Now: clock, Logger: logger,
	})
	events.SubscribeNamed(f.bus, catalog.ContentSubscriber, func(context.Context, catalog.ProductContentChanged) error { return nil })
	crt := cart.New(cart.Deps{Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}), DB: d, Catalog: cat, Stores: sellers, Shipping: shippings, Jobs: jobs.NewDiscard(), Buyers: buyers, Now: clock})
	coup := coupon.New(coupon.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}), Jobs: jobs.NewDiscard(), DB: d, Stores: sellers, Buyers: buyers, Events: f.bus, NewID: uuid.NewV7, Now: clock})
	chargeFake := paymenttest.NewChargeFake()
	box := inbox.New(inbox.Deps{DB: d, Jobs: queue, Now: clock, Logger: logger})
	payments := payment.New(payment.Deps{Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}), DB: d, Events: f.bus, Jobs: queue, Inbox: box, Audit: audit, Provider: paymenttest.Provider(paymenttest.NewFake()), Identity: accounts, Charge: paymenttest.ChargeProvider(chargeFake), Now: clock, Logger: logger})
	workspace := &recordingWorkspace{}
	f.workspace = workspace
	workspace.subscribe(f.bus)
	ord := newModule(ports{
		Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}),
		Parties:      partyfixture.DB(d),
		DB:           d,
		Events:       f.bus,
		Jobs:         queue,
		Calendar:     calendar,
		Buyers:       buyers,
		Stores:       sellers,
		Shipping:     shippings,
		Catalog:      cat,
		Cart:         crt,
		Coupon:       coup,
		Payments:     payments,
		Media:        med,
		NewID:        uuid.NewV7,
		Now:          clock,
		Logger:       logger,
	})
	events.Subscribe(f.bus, ord.OnPaymentChanged)
	events.Subscribe(f.bus, ord.OnRefundWaiverVoided)
	events.Subscribe(f.bus, ord.OnStoreSuspended)
	events.Subscribe(f.bus, func(_ context.Context, e OrderPaid) error {
		f.mu.Lock()
		f.paid = append(f.paid, e)
		f.mu.Unlock()
		return nil
	})
	events.Subscribe(f.bus, func(_ context.Context, e OrderCancelled) error {
		f.mu.Lock()
		f.cancels = append(f.cancels, e)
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
	f.payments = payments
	f.charge = chargeFake
	f.ordering = ord
	f.calendar = calendar
	f.media = med
	return f
}

func (f *lifecycleFixture) setNow(t time.Time) {
	f.mu.Lock()
	f.now = t
	f.mu.Unlock()
}

func (f *lifecycleFixture) newBuyer(t *testing.T, subject string) Owner {
	t.Helper()
	login, err := f.accounts.Login(context.Background(), sellerfixture.LoginInput{
		Identity: sellerfixture.ProviderIdentity{Provider: sellerfixture.ProviderGoogle, Subject: subject, Name: subject},
		Client:   sellerfixture.ClientApp,
	})
	if err != nil {
		t.Fatal(err)
	}
	prof, err := f.buyers.Profile(context.Background(), login.AccountID)
	if err != nil {
		t.Fatal(err)
	}
	return Owner{BuyerID: prof.BuyerID, AccountID: login.AccountID}
}

func (f *lifecycleFixture) createStoreAndProduct(t *testing.T, subject, storeName, title string, price int64, stock int32) (ids.StoreID, ids.SkuID, string) {
	t.Helper()
	ctx := context.Background()
	owner := f.newBuyer(t, subject)
	storeID, err := sellerfixture.ExposableStoreNamed(ctx, f.d, owner.AccountID, f.now, storeName, shippingfixture.DefaultProfile(f.d, func() time.Time { return f.now }))
	if err != nil {
		t.Fatal(err)
	}
	cats, err := f.catalog.Categories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var catID ids.CategoryID
	for _, c := range cats {
		if c.IsLeaf() {
			catID = c.ID
			break
		}
	}
	tok := stageProductImage(t, f.assets, owner.AccountID)
	p, err := f.catalog.CreateProduct(ctx, storeID, media.Uploader{AccountID: owner.AccountID}, catalog.ProductInput{
		Title:      title,
		CategoryID: catID,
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
		t.Fatal(err)
	}
	return storeID, p.Skus[0].ID, opts[0].ID.String()
}

func (f *lifecycleFixture) claimPlatformVoucher(t *testing.T, buyerID ids.BuyerID, discount, threshold int64) ids.VoucherID {
	t.Helper()
	ctx := context.Background()
	c, err := f.coupon.CreateCampaign(ctx, coupon.CreateCampaignInput{
		CampaignSpec: coupon.CampaignSpec{
			Title:           "平台活動",
			DiscountType:    coupon.DiscountCash,
			DiscountAmount:  discount,
			ThresholdAmount: threshold,
			StartAt:         f.now.Add(-time.Hour),
			EndAt:           f.now.Add(24 * time.Hour),
		},
		TargetType: coupon.TargetAll,
		Issuer:     coupon.Issuer{AdminID: idfixture.Admin(1)},
		Currency:   "TWD",
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Status == coupon.StatusDraft {
		if err := f.coupon.PublishCampaign(ctx, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	res, err := f.coupon.Claim(ctx, c.ID, buyerID, coupon.NewMemberStores(buyerID, nil))
	if err != nil {
		t.Fatal(err)
	}
	return res.Voucher.ID
}

func (f *lifecycleFixture) claimStoreVoucher(t *testing.T, storeID ids.StoreID, buyerID ids.BuyerID, discount, threshold int64) ids.VoucherID {
	t.Helper()
	ctx := context.Background()
	c, err := f.coupon.CreateCampaign(ctx, coupon.CreateCampaignInput{
		CampaignSpec: coupon.CampaignSpec{
			Title:           "店家活動",
			DiscountType:    coupon.DiscountCash,
			DiscountAmount:  discount,
			ThresholdAmount: threshold,
			StartAt:         f.now.Add(-time.Hour),
			EndAt:           f.now.Add(24 * time.Hour),
		},
		StoreID:    storeID,
		TargetType: coupon.TargetAll,
		Issuer:     coupon.Issuer{StoreID: storeID},
		Currency:   "TWD",
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Status == coupon.StatusDraft {
		if err := f.coupon.PublishCampaign(ctx, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	res, err := f.coupon.Claim(ctx, c.ID, buyerID, coupon.NewMemberStores(buyerID, nil))
	if err != nil {
		t.Fatal(err)
	}
	return res.Voucher.ID
}

func (f *lifecycleFixture) orderStatus(t *testing.T, orderNo string) string {
	t.Helper()
	var s string
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT status FROM ordering.orders WHERE order_no = $1`, orderNo).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *lifecycleFixture) orderVoucherID(t *testing.T, orderNo string) *ids.VoucherID {
	t.Helper()
	var id *ids.VoucherID
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT voucher_id FROM ordering.orders WHERE order_no = $1`, orderNo).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *lifecycleFixture) voucherStatus(t *testing.T, voucherID ids.VoucherID) string {
	t.Helper()
	var s string
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT status FROM coupon.coupon_vouchers WHERE id = $1`, voucherID).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *lifecycleFixture) cancellationReason(t *testing.T, orderID ids.OrderID) string {
	t.Helper()
	var reason string
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT reason_code FROM ordering.cancellations WHERE order_id = $1`, orderID).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	return reason
}

func (f *lifecycleFixture) setZeroShipping(t *testing.T, storeID ids.StoreID, optHandle string) {
	t.Helper()
	ctx := context.Background()
	profs, err := f.shippings.ShippingProfiles(ctx, storeID)
	if err != nil || len(profs) == 0 {
		t.Fatalf("ShippingProfiles(%s): profs=%v err=%v", storeID, profs, err)
	}
	optID, err := ids.Parse[ids.ShippingOptionID](optHandle)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.shippings.UpdateShippingProfile(ctx, shipping.ShippingProfileInput{
		StoreID:         storeID,
		ProfileID:       profs[0].ID,
		ExpectedVersion: profs[0].Version,
		Name:            profs[0].Name,
		IsDefault:       profs[0].IsDefault,
		HandlingDays:    profs[0].HandlingDays,
		Zones: []shipping.Zone{{
			Name:    "免運",
			Members: []shipping.Member{{RegionCode: "TW"}},
			Rates:   []shipping.Rate{{OptionID: optID, Kind: shipping.RateFlat, Currency: "TWD", Amount: 0, TransitDaysMin: 1, TransitDaysMax: 2}},
		}},
	}); err != nil {
		t.Fatal(err)
	}
}

func (f *lifecycleFixture) jobArgsByKind(t *testing.T, kind string) [][]byte {
	t.Helper()
	rows, err := f.d.Pool().Query(context.Background(), `SELECT args FROM river.river_job WHERE kind = $1 ORDER BY id ASC`, kind)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out [][]byte
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		out = append(out, raw)
	}
	return out
}

func (f *lifecycleFixture) assertLockOrderClean(t *testing.T) {
	t.Helper()
	if errs := f.checker.Errors(); len(errs) != 0 {
		t.Fatalf("lockorder errors: %v", errs)
	}
	if vs := f.checker.Violations(); len(vs) != 0 {
		t.Fatalf("lockorder violations: %v", vs)
	}
}

func orderByStore(t *testing.T, orders []CreatedOrder, storeID ids.StoreID) CreatedOrder {
	t.Helper()
	for _, o := range orders {
		if o.StoreID == storeID {
			return o
		}
	}
	t.Fatalf("store %s not found in orders %+v", storeID, orders)
	return CreatedOrder{}
}

func TestStep4MultiStoreCheckoutPlatformAndStoreCouponAndMixedZeroYuan(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()

	storeA, skuA, optA := f.createStoreAndProduct(t, "s4-ms-a", "店A", "品A", 300, 10)
	storeB, skuB, optB := f.createStoreAndProduct(t, "s4-ms-b", "店B", "品B", 700, 10)
	buyerOwner := f.newBuyer(t, "s4-ms-buyer")

	platVoucher := f.claimPlatformVoucher(t, buyerOwner.BuyerID, 100, 500)
	res, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "s4-plat",
		Items: []CheckoutItemInput{
			{SkuID: skuB, Quantity: 1, ExpectedUnitPrice: 700, ExpectedCurrency: "TWD"},
			{SkuID: skuA, Quantity: 1, ExpectedUnitPrice: 300, ExpectedCurrency: "TWD"},
		},
		VoucherID:     &platVoucher,
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination:   checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: storeB, ShippingOptionHandle: optB, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
			{StoreID: storeA, ShippingOptionHandle: optA, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
		},
	})
	if err != nil {
		t.Fatalf("ConfirmCheckout(platform) err = %v", err)
	}
	if len(res.Orders) != 2 || res.Orders[0].DiscountAmount != 30 || res.Orders[1].DiscountAmount != 70 {
		t.Fatalf("unexpected proportional allocation: %+v", res.Orders)
	}
	if res.PayableTotal != res.Orders[0].PayableAmount+res.Orders[1].PayableAmount {
		t.Fatalf("PayableTotal mismatch: %+v", res)
	}
	if f.orderVoucherID(t, res.Orders[0].OrderNo) == nil || f.orderVoucherID(t, res.Orders[1].OrderNo) == nil {
		t.Fatal("expected voucher_id on both allocated orders")
	}
	pay, err := f.ordering.CreatePayment(ctx, buyerOwner.BuyerID, []string{res.Orders[0].OrderNo, res.Orders[1].OrderNo})
	if err != nil || pay.Amount != res.PayableTotal || len(pay.Orders) != 2 {
		t.Fatalf("CreatePayment(2 orders) = %+v err=%v", pay, err)
	}

	storeVoucher := f.claimStoreVoucher(t, storeA, buyerOwner.BuyerID, 50, 200)
	resStore, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "s4-store",
		Items: []CheckoutItemInput{
			{SkuID: skuA, Quantity: 1, ExpectedUnitPrice: 300, ExpectedCurrency: "TWD"},
			{SkuID: skuB, Quantity: 1, ExpectedUnitPrice: 700, ExpectedCurrency: "TWD"},
		},
		VoucherID:     &storeVoucher,
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination:   checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: storeA, ShippingOptionHandle: optA, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
			{StoreID: storeB, ShippingOptionHandle: optB, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
		},
	})
	if err != nil {
		t.Fatalf("ConfirmCheckout(store voucher) err = %v", err)
	}
	if resStore.Orders[0].DiscountAmount != 50 || resStore.Orders[1].DiscountAmount != 0 {
		t.Fatalf("store voucher discount mismatch: %+v", resStore.Orders)
	}
	if f.orderVoucherID(t, resStore.Orders[0].OrderNo) == nil || f.orderVoucherID(t, resStore.Orders[1].OrderNo) != nil {
		t.Fatal("store voucher must set voucher_id only on matching store")
	}

	storeZero, skuZero, optZero := f.createStoreAndProduct(t, "s4-ms-z", "免運店", "品Z", 300, 5)
	f.setZeroShipping(t, storeZero, optZero)
	zeroStoreVoucher := f.claimStoreVoucher(t, storeZero, buyerOwner.BuyerID, 300, 0)
	resMixed, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "s4-mixed-zero",
		Items: []CheckoutItemInput{
			{SkuID: skuZero, Quantity: 1, ExpectedUnitPrice: 300, ExpectedCurrency: "TWD"},
			{SkuID: skuB, Quantity: 1, ExpectedUnitPrice: 700, ExpectedCurrency: "TWD"},
		},
		VoucherID:     &zeroStoreVoucher,
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination:   checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: storeZero, ShippingOptionHandle: optZero, ExpectedShippingFee: 0, ExpectedShippingCurrency: "TWD"},
			{StoreID: storeB, ShippingOptionHandle: optB, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
		},
	})
	if err != nil {
		t.Fatalf("ConfirmCheckout(mixed zero) err = %v", err)
	}
	ordMixedZero := orderByStore(t, resMixed.Orders, storeZero)
	ordMixedB := orderByStore(t, resMixed.Orders, storeB)
	if ordMixedZero.Status != StatusPaid || ordMixedZero.PayableAmount != 0 || ordMixedB.Status != StatusPendingPayment || ordMixedB.PayableAmount != 760 {
		t.Fatalf("mixed zero/pending mismatch: %+v", resMixed.Orders)
	}
	f.assertLockOrderClean(t)
}

func TestStep4PaymentChangedSuccessMismatchPaidIdempotencyAndCancelledRefund(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()

	storeA, skuA, optA := f.createStoreAndProduct(t, "s4-pc-a", "店A", "茶葉", 200, 10)
	storeB, skuB, optB := f.createStoreAndProduct(t, "s4-pc-b", "店B", "陶杯", 400, 10)
	buyerOwner := f.newBuyer(t, "s4-pc-buyer")

	res, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "s4-pc-1",
		Items: []CheckoutItemInput{
			{SkuID: skuA, Quantity: 1, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"},
			{SkuID: skuB, Quantity: 1, ExpectedUnitPrice: 400, ExpectedCurrency: "TWD"},
		},
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination:   checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: storeA, ShippingOptionHandle: optA, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
			{StoreID: storeB, ShippingOptionHandle: optB, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ordA, ordB := res.Orders[0], res.Orders[1]

	if _, err := f.ordering.CreatePayment(ctx, buyerOwner.BuyerID, []string{ordA.OrderNo, ordB.OrderNo}); err != nil {
		t.Fatalf("before the deadline the orders must be payable: %v", err)
	}
	f.setNow(ordA.PaymentDueAt)
	if _, err := f.ordering.CreatePayment(ctx, buyerOwner.BuyerID, []string{ordA.OrderNo, ordB.OrderNo}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("at exact payment_due_at expected FailedPrecondition, got %v", err)
	}
	f.setNow(ordA.PaymentDueAt.Add(-25 * time.Minute))

	if err := publishInTx(ctx, f.d, f.bus, payment.PaymentChanged{
		PaymentID: ids.New[ids.PaymentID](uuid.NewV7),
		Status:    payment.PaymentSucceeded, PaidAt: new(f.now),
		Orders: []payment.PaymentOrderReceivable{
			{OrderNo: ordA.OrderNo, Amount: ordA.PayableAmount, Currency: "TWD"},
			{OrderNo: ordB.OrderNo, Amount: ordB.PayableAmount - 1, Currency: "TWD"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, ordA.OrderNo) != string(StatusPaid) || f.orderStatus(t, ordB.OrderNo) != string(StatusPendingPayment) {
		t.Fatalf("statuses after PaymentChanged = %s, %s", f.orderStatus(t, ordA.OrderNo), f.orderStatus(t, ordB.OrderNo))
	}

	if err := publishInTx(ctx, f.d, f.bus, payment.PaymentChanged{
		PaymentID: ids.New[ids.PaymentID](uuid.NewV7),
		Status:    payment.PaymentSucceeded, PaidAt: new(f.now),
		Orders: []payment.PaymentOrderReceivable{{OrderNo: ordA.OrderNo, Amount: ordA.PayableAmount, Currency: "TWD"}},
	}); err != nil {
		t.Fatal(err)
	}
	if got := f.refundCommands(t); len(got) != 1 || got[0].OrderNo != ordB.OrderNo || got[0].Amount != ordB.PayableAmount-1 {
		t.Fatalf("only the mismatched order is refunded, never the PAID one (D-4): %+v", got)
	}

	if _, err := f.d.Pool().Exec(ctx, `UPDATE ordering.orders SET status = 'CANCELLED', cancelled_at = $1 WHERE order_no = $2`, f.now, ordB.OrderNo); err != nil {
		t.Fatal(err)
	}
	if err := publishInTx(ctx, f.d, f.bus, payment.PaymentChanged{
		PaymentID: ids.New[ids.PaymentID](uuid.NewV7),
		Status:    payment.PaymentSucceeded, PaidAt: new(f.now),
		Orders: []payment.PaymentOrderReceivable{{OrderNo: ordB.OrderNo, Amount: ordB.PayableAmount, Currency: "TWD"}},
	}); err != nil {
		t.Fatal(err)
	}
	refundJobs := f.refundCommands(t)
	if len(refundJobs) != 2 {
		t.Fatalf("expected one more ordering.submit_refund for the CANCELLED order, got %+v", refundJobs)
	}
	if late := refundJobs[1]; late.OrderNo != ordB.OrderNo || late.Amount != ordB.PayableAmount || !late.Auto {
		t.Fatalf("unexpected refund job payload: %+v", late)
	}
	f.assertLockOrderClean(t)
}

type mismatchedPayment struct {
	paid, mismatched CreatedOrder
	buyerID          ids.BuyerID
	paymentID        ids.PaymentID
}

func payTwoStoresWithOneMismatch(t *testing.T, f *lifecycleFixture, key string) mismatchedPayment {
	t.Helper()
	ctx := context.Background()
	res, storeA, storeB := f.twoStoreCheckout(t, key)
	a, b := orderByStore(t, res.Orders, storeA), orderByStore(t, res.Orders, storeB)
	buyerID := f.orderOwner(t, a.OrderNo)
	p, err := f.ordering.CreatePayment(ctx, buyerID, []string{a.OrderNo, b.OrderNo})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Pool().Exec(ctx, `UPDATE ordering.orders SET shipping_fee = shipping_fee - 1, payable_amount = payable_amount - 1 WHERE order_no = $1`, b.OrderNo); err != nil {
		t.Fatal(err)
	}
	f.settlePayment(t, fulfillmentOrder{No: a.OrderNo}, p)
	return mismatchedPayment{paid: a, mismatched: b, buyerID: buyerID, paymentID: p.ID}
}

func TestAMismatchedOrderOfAMultiStorePaymentIsRefundedAloneAndTimesOut(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	m := payTwoStoresWithOneMismatch(t, f, "mismatch-refund")

	if f.orderStatus(t, m.paid.OrderNo) != string(StatusPaid) || f.orderStatus(t, m.mismatched.OrderNo) != string(StatusPendingPayment) {
		t.Fatalf("statuses = %s, %s", f.orderStatus(t, m.paid.OrderNo), f.orderStatus(t, m.mismatched.OrderNo))
	}
	commands := f.refundCommands(t)
	if len(commands) != 1 || commands[0].OrderNo != m.mismatched.OrderNo || commands[0].Amount != m.mismatched.PayableAmount || !commands[0].Auto {
		t.Fatalf("refund commands = %+v", commands)
	}
	lifecycleService := f.lifecycleServiceWith(t, f.payments)
	if err := lifecycleService.SubmitRefund(ctx, commands[0]); err != nil {
		t.Fatal(err)
	}
	refunds, err := f.payments.RefundsByRequestKeys(ctx, []string{commands[0].RequestKey})
	if err != nil || len(refunds) != 1 {
		t.Fatalf("refunds = %+v err=%v", refunds, err)
	}
	if err := f.payments.RefundPayment(ctx, refunds[0].ID, false); err != nil {
		t.Fatal(err)
	}

	f.setNow(m.mismatched.PaymentDueAt.Add(time.Second))
	if err := f.ordering.CancelExpiredPayments(ctx); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, m.paid.OrderNo) != string(StatusPaid) || f.orderStatus(t, m.mismatched.OrderNo) != string(StatusCancelled) {
		t.Fatalf("statuses after timeout = %s, %s", f.orderStatus(t, m.paid.OrderNo), f.orderStatus(t, m.mismatched.OrderNo))
	}
	if err := lifecycleService.ClosePayment(ctx, m.mismatched.OrderNo); err != nil {
		t.Fatal(err)
	}
	view, err := f.ordering.BuyerOrderView(ctx, m.buyerID, m.mismatched.OrderNo)
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.ordering.OrderRefunds(ctx, []Order{view.Order})
	if err != nil {
		t.Fatal(err)
	}
	if r := got[m.mismatched.OrderID]; len(r) != 1 || r[0].State != RefundStateRefunded || r[0].Amount != m.mismatched.PayableAmount {
		t.Fatalf("buyer refund = %+v", r)
	}
	f.assertLockOrderClean(t)
}

func TestPaymentCommandSweepRestoresALostMismatchRefund(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	svc := f.fulfillmentService(t)
	m := payTwoStoresWithOneMismatch(t, f, "mismatch-sweep")
	lost := f.refundCommands(t)
	if len(lost) != 1 {
		t.Fatalf("refund commands = %+v", lost)
	}
	f.setNow(m.mismatched.PaymentDueAt.Add(time.Second))
	if err := f.ordering.CancelExpiredPayments(ctx); err != nil {
		t.Fatal(err)
	}
	f.dropJobs(t, lifecycle.KindSubmitRefund)
	f.advance(fulfillment.TransferResubmitGrace + time.Minute)
	resubmit(t, svc)
	if got := f.refundCommands(t); len(got) != 1 || got[0] != lost[0] {
		t.Fatalf("requeued = %+v, want %+v", got, lost[0])
	}
}

func TestStep4TimeoutBoundaryAndMixedZeroYuanGroupCancellation(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()

	storeA, skuA, optA := f.createStoreAndProduct(t, "s4-to-a", "店A", "品A", 200, 5)
	storeB, skuB, optB := f.createStoreAndProduct(t, "s4-to-b", "店B", "品B", 500, 5)
	buyerOwner := f.newBuyer(t, "s4-to-buyer")

	platVoucher := f.claimPlatformVoucher(t, buyerOwner.BuyerID, 260, 0)
	resPending, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "s4-to-pending",
		Items: []CheckoutItemInput{
			{SkuID: skuA, Quantity: 1, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"},
			{SkuID: skuB, Quantity: 1, ExpectedUnitPrice: 500, ExpectedCurrency: "TWD"},
		},
		VoucherID:     &platVoucher,
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination:   checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: storeA, ShippingOptionHandle: optA, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
			{StoreID: storeB, ShippingOptionHandle: optB, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	f.setNow(resPending.Orders[0].PaymentDueAt.Add(-time.Second))
	if err := f.ordering.CancelExpiredPayments(ctx); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, resPending.Orders[0].OrderNo) != string(StatusPendingPayment) || f.orderStatus(t, resPending.Orders[1].OrderNo) != string(StatusPendingPayment) {
		t.Fatal("must not cancel at 30m - 1s")
	}

	f.setNow(resPending.Orders[0].PaymentDueAt.Add(time.Second))
	if err := f.ordering.CancelExpiredPayments(ctx); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, resPending.Orders[0].OrderNo) != string(StatusCancelled) || f.orderStatus(t, resPending.Orders[1].OrderNo) != string(StatusCancelled) {
		t.Fatal("must cancel all pending orders at 30m + 1s")
	}
	snaps, err := f.catalog.CheckoutSnapshot(ctx, []ids.SkuID{skuA, skuB})
	if err != nil || snaps[skuA].StockQty != 5 || snaps[skuB].StockQty != 5 {
		t.Fatalf("expected stock restored to 5/5, got %+v err=%v", snaps, err)
	}
	if f.voucherStatus(t, platVoucher) != "AVAILABLE" {
		t.Fatalf("expected voucher returned to AVAILABLE, got %s", f.voucherStatus(t, platVoucher))
	}

	storeZero, skuZero, optZero := f.createStoreAndProduct(t, "s4-to-z", "免運店Z", "品Z", 200, 5)
	f.setZeroShipping(t, storeZero, optZero)
	mixedVoucher := f.claimPlatformVoucher(t, buyerOwner.BuyerID, 1200, 0)
	resMixed, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "s4-to-mixed",
		Items: []CheckoutItemInput{
			{SkuID: skuZero, Quantity: 1, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"},
			{SkuID: skuB, Quantity: 2, ExpectedUnitPrice: 500, ExpectedCurrency: "TWD"},
		},
		VoucherID:     &mixedVoucher,
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination:   checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: storeZero, ShippingOptionHandle: optZero, ExpectedShippingFee: 0, ExpectedShippingCurrency: "TWD"},
			{StoreID: storeB, ShippingOptionHandle: optB, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ordMixedZero := orderByStore(t, resMixed.Orders, storeZero)
	ordMixedB := orderByStore(t, resMixed.Orders, storeB)
	if ordMixedZero.Status != StatusPaid || ordMixedB.Status != StatusPendingPayment {
		t.Fatalf("expected storeZero PAID (0) and storeB PENDING_PAYMENT, got %+v", resMixed.Orders)
	}
	f.setNow(ordMixedB.PaymentDueAt.Add(time.Second))
	if err := f.ordering.CancelExpiredPayments(ctx); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, ordMixedZero.OrderNo) != string(StatusPaid) || f.orderStatus(t, ordMixedB.OrderNo) != string(StatusCancelled) {
		t.Fatalf("mixed statuses after timeout = %s, %s", f.orderStatus(t, ordMixedZero.OrderNo), f.orderStatus(t, ordMixedB.OrderNo))
	}
	if f.voucherStatus(t, mixedVoucher) == "AVAILABLE" {
		t.Fatal("voucher must remain locked while mixed 0-yuan PAID order stays active")
	}
	snaps, err = f.catalog.CheckoutSnapshot(ctx, []ids.SkuID{skuZero, skuB})
	if err != nil || snaps[skuZero].StockQty != 4 || snaps[skuB].StockQty != 5 {
		t.Fatalf("expected stockZero=4 (PAID) stockB=5 (restored), got %+v", snaps)
	}
	closeJobs := f.jobArgsByKind(t, "ordering.close_payment")
	if len(closeJobs) < 3 {
		t.Fatalf("expected ordering.close_payment enqueued for cancelled pending orders, got %d", len(closeJobs))
	}
	f.assertLockOrderClean(t)
}

func TestStep4StoreSuspendedCancelsCheckoutGroupAtomicallyWithLockOrder(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()

	storeA, skuA, optA := f.createStoreAndProduct(t, "s4-susp-a", "店A", "品A", 300, 6)
	storeB, skuB, optB := f.createStoreAndProduct(t, "s4-susp-b", "店B", "品B", 500, 6)
	buyerOwner := f.newBuyer(t, "s4-susp-buyer")
	platVoucher := f.claimPlatformVoucher(t, buyerOwner.BuyerID, 100, 200)

	res, err := f.ordering.ConfirmCheckout(ctx, ConfirmCheckoutInput{
		Owner:          buyerOwner,
		IdempotencyKey: "s4-susp-1",
		Items: []CheckoutItemInput{
			{SkuID: skuA, Quantity: 2, ExpectedUnitPrice: 300, ExpectedCurrency: "TWD"},
			{SkuID: skuB, Quantity: 1, ExpectedUnitPrice: 500, ExpectedCurrency: "TWD"},
		},
		VoucherID:     &platVoucher,
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination:   checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: storeA, ShippingOptionHandle: optA, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
			{StoreID: storeB, ShippingOptionHandle: optB, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.ordering.CreatePayment(ctx, buyerOwner.BuyerID, []string{res.Orders[0].OrderNo, res.Orders[1].OrderNo}); err != nil {
		t.Fatal(err)
	}

	if err := publishInTx(ctx, f.d, f.bus, seller.StoreSuspended{
		EventID:      uuid.NewV7(),
		OccurredAt:   f.now,
		StoreID:      storeA,
		AccountID:    idfixture.Account(1),
		SuspensionID: uuid.NewV7(),
	}); err != nil {
		t.Fatal(err)
	}
	suspJobs := f.jobArgsByKind(t, "ordering.cancel_store_pending_orders")
	if len(suspJobs) != 1 {
		t.Fatalf("expected 1 ordering.cancel_store_pending_orders job, got %d", len(suspJobs))
	}

	if err := f.ordering.CancelStorePendingOrders(ctx, storeA, uuid.NewV7()); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, res.Orders[0].OrderNo) != string(StatusCancelled) || f.orderStatus(t, res.Orders[1].OrderNo) != string(StatusCancelled) {
		t.Fatal("expected both orders in checkout group cancelled on suspension")
	}
	if gotA := f.cancellationReason(t, res.Orders[0].OrderID); gotA != string(CancelReasonStoreSuspended) {
		t.Fatalf("storeA cancellation reason = %q, want STORE_SUSPENDED", gotA)
	}
	if gotB := f.cancellationReason(t, res.Orders[1].OrderID); gotB != string(CancelReasonCheckoutGroupCancelled) {
		t.Fatalf("storeB sibling cancellation reason = %q, want CHECKOUT_GROUP_CANCELLED", gotB)
	}
	snaps, err := f.catalog.CheckoutSnapshot(ctx, []ids.SkuID{skuA, skuB})
	if err != nil || snaps[skuA].StockQty != 6 || snaps[skuB].StockQty != 6 {
		t.Fatalf("expected both stores stock restored to 6/6, got %+v", snaps)
	}
	if f.voucherStatus(t, platVoucher) != "AVAILABLE" {
		t.Fatalf("expected voucher returned to AVAILABLE, got %s", f.voucherStatus(t, platVoucher))
	}
	if closed, err := f.payments.CloseOrderPayment(ctx, res.Orders[0].OrderNo); err != nil || !closed {
		t.Fatalf("CloseOrderPayment after suspension = %v, %v", closed, err)
	}
	f.assertLockOrderClean(t)
}

func TestStep4ModulePeriodicJobsCount(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026)
	jobs := f.ordering.PeriodicJobs()
	if len(jobs) != 12 {
		t.Fatalf("len(PeriodicJobs()) = %d, want 12", len(jobs))
	}
}

func publishInTx[E any](ctx context.Context, d *db.DB, bus *events.Bus, e E) error {
	return d.InTx(ctx, func(ctx context.Context) error { return events.Publish(ctx, bus, e) })
}

type recordingWorkspace struct {
	mu     sync.Mutex
	stores []ids.StoreID
}

func (w *recordingWorkspace) SellerOrdersChanged(_ context.Context, storeID ids.StoreID) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.stores = append(w.stores, storeID)
	return nil
}

func (w *recordingWorkspace) subscribe(bus *events.Bus) {
	events.SubscribeNamed(bus, SellerOrdersChangedSubscriber, func(ctx context.Context, e SellerOrdersChanged) error {
		return w.SellerOrdersChanged(ctx, e.StoreID)
	})
}

func (w *recordingWorkspace) Stores() []ids.StoreID {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]ids.StoreID(nil), w.stores...)
}
