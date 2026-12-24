//go:build integration

package ordering

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/lockorder"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/shipzone"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type latePaymentOrders struct {
	mu  sync.Mutex
	ord *Module
}

func (l *latePaymentOrders) bind(ord *Module) {
	l.mu.Lock()
	l.ord = ord
	l.mu.Unlock()
}

func (l *latePaymentOrders) OrderForPayment(ctx context.Context, orderNo string) (payment.PaymentOrder, error) {
	l.mu.Lock()
	ord := l.ord
	l.mu.Unlock()
	if ord == nil {
		return payment.PaymentOrder{}, apperr.NotFound("找不到這張訂單")
	}
	return ord.OrderForPayment(ctx, orderNo)
}

type noopPaymentOwners struct{}

func (noopPaymentOwners) OwnerActive(context.Context, int64) (bool, error) { return true, nil }
func (noopPaymentOwners) OwnerContactEmail(context.Context, int64) (string, bool, error) {
	return "", false, nil
}

type lifecycleFixture struct {
	media     *media.Fake
	charge    *payment.ChargeFake
	workspace *recordingWorkspace
	t         *testing.T
	d         *db.DB
	checker   *lockorder.Checker
	bus       *events.Bus
	accounts  *identity.Module
	buyers    *buyer.Module
	sellers   *seller.Module
	catalog   *catalog.Module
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
	seq       int64
}

func setupLifecycleFixture(t *testing.T, years ...int) *lifecycleFixture {
	t.Helper()
	d, checker := pg.NewDBWithChecker(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: bizcalendar.Schema, Dir: bizcalendar.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
		migrate.Module{Name: contentmatch.Schema, Dir: contentmatch.Migrations()},
		migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()},
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "payment", Dir: payment.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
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
	accounts := identity.New(identity.Deps{DB: d, Events: f.bus, Now: clock, Logger: logger})
	buyers := buyer.New(buyer.Deps{DB: d, Events: f.bus, Now: clock, Logger: logger})
	events.Subscribe(f.bus, buyers.OnAccountCreated)
	med := media.NewFake()
	audit := adminaudit.New(d, clock)
	calendar := bizcalendar.New(d, audit)
	for _, y := range years {
		if _, err := calendar.Import(context.Background(), adminaudit.Actor{AdminID: 1, Action: "seed"}, y, yearCSV(y)); err != nil {
			t.Fatal(err)
		}
	}
	sellers, err := sellerfixture.NewModuleWithEvents(d, f.bus, clock)
	if err != nil {
		t.Fatal(err)
	}
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	matcher := contentmatch.New(d, clock, uuid.NewV7)
	cat := catalog.New(catalog.Deps{
		DB:                      d,
		NewID:                   uuid.NewV7,
		Now:                     clock,
		Media:                   med,
		Fingerprints:            med,
		ContentMatch:            matcher,
		MeasureLinkedAccountIDs: func(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error) { return nil, nil },
		Events:                  f.bus,
		HasActiveMeasure:        func(context.Context, uuid.UUID) (bool, error) { return false, nil },
		HasOpenMatchReview:      func(context.Context, uuid.UUID) (bool, error) { return false, nil },
		ShippingFeeConfigured:   sellers.ShippingFeeConfigured,
		ShippingProfileInStore:  sellers.ShippingProfileInStore,
		StoreAccount: func(ctx context.Context, storeID int64) (int64, error) {
			s, err := sellers.Store(ctx, storeID)
			return s.AccountID, err
		},
		LockStoreNotRetired: sellers.LockNotRetired,
		StoreCurrency:       sellers.StoreCurrency,
		Jobs:                queue,
		MatchCandidates:     checkoutMatchCandidates{},
		AssessRepost: func(context.Context, seller.AssessRepostInput) (seller.AssessRepostResult, error) {
			return seller.AssessRepostResult{}, nil
		},
		Restock: noopRestock{},
		Logger:  logger,
	})
	crt := cart.New(cart.Deps{DB: d, Catalog: cat, Stores: sellers, Buyers: buyers, Now: clock})
	coup := coupon.New(coupon.Deps{DB: d, StoreFacts: checkoutCouponStores{sellers}, Spending: NewReader(d, clock), Buyers: checkoutCouponBuyers{buyers}, Events: f.bus, NewID: uuid.NewV7, Now: clock})
	payOrders := &latePaymentOrders{}
	chargeFake := payment.NewChargeFake()
	box := inbox.New(inbox.Deps{DB: d, Jobs: queue, Now: clock, Logger: logger})
	payments := payment.New(payment.Deps{
		DB:            d,
		Events:        f.bus,
		Jobs:          queue,
		Inbox:         box,
		Audit:         audit,
		Provider:      payment.NewFake(),
		Owners:        noopPaymentOwners{},
		Charge:        chargeFake,
		PaymentOrders: payOrders,
		Now:           clock,
		Logger:        logger,
	})
	workspace := &recordingWorkspace{}
	f.workspace = workspace
	ord := New(Deps{
		DB:        d,
		Events:    f.bus,
		Jobs:      queue,
		Calendar:  calendar,
		Buyers:    buyers,
		Stores:    sellers,
		Catalog:   cat,
		Cart:      crt,
		Coupon:    coup,
		Payments:  payments,
		Media:     med,
		Workspace: workspace,
		NewID:     uuid.NewV7,
		Now:       clock,
		Logger:    logger,
	})
	payOrders.bind(ord)
	events.Subscribe(f.bus, ord.OnPaymentChanged)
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
	f.catalog = cat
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
	login, err := f.accounts.Login(context.Background(), identity.LoginInput{
		Identity: identity.ProviderIdentity{Provider: identity.ProviderGoogle, Subject: subject, Name: subject},
		Client:   identity.ClientApp,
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

func (f *lifecycleFixture) createStoreAndProduct(t *testing.T, subject, storeName, title string, price int64, stock int32) (int64, uuid.UUID, string) {
	t.Helper()
	ctx := context.Background()
	owner := f.newBuyer(t, subject)
	storeID, err := sellerfixture.ExposableStoreNamed(ctx, f.d, owner.AccountID, f.now, storeName)
	if err != nil {
		t.Fatal(err)
	}
	cats, err := f.catalog.Categories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var catID uuid.UUID
	for _, c := range cats {
		if c.IsLeaf() {
			catID = c.ID
			break
		}
	}
	f.mu.Lock()
	f.seq++
	tok := fmt.Sprintf("tok-life-%d", f.seq)
	f.mu.Unlock()
	p, err := f.catalog.CreateProduct(ctx, storeID, media.Uploader{ID: owner.AccountID}, catalog.ProductInput{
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
	opts, err := f.sellers.ShippingOptions(ctx, storeID)
	if err != nil || len(opts) == 0 {
		t.Fatal(err)
	}
	return storeID, p.Skus[0].ID, strconv.FormatInt(opts[0].ID, 10)
}

func (f *lifecycleFixture) claimPlatformVoucher(t *testing.T, buyerID, discount, threshold int64) uuid.UUID {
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
		Issuer:     coupon.Issuer{AdminID: 1},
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
	res, err := f.coupon.Claim(ctx, c.ID, buyerID)
	if err != nil {
		t.Fatal(err)
	}
	return res.Voucher.ID
}

func (f *lifecycleFixture) claimStoreVoucher(t *testing.T, storeID, buyerID, discount, threshold int64) uuid.UUID {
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
	res, err := f.coupon.Claim(ctx, c.ID, buyerID)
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

func (f *lifecycleFixture) orderVoucherID(t *testing.T, orderNo string) *uuid.UUID {
	t.Helper()
	var id *uuid.UUID
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT voucher_id FROM ordering.orders WHERE order_no = $1`, orderNo).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *lifecycleFixture) voucherStatus(t *testing.T, voucherID uuid.UUID) string {
	t.Helper()
	var s string
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT status FROM coupon.coupon_vouchers WHERE id = $1`, voucherID).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *lifecycleFixture) cancellationReason(t *testing.T, orderID uuid.UUID) string {
	t.Helper()
	var reason string
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT reason_code FROM ordering.cancellations WHERE order_id = $1`, orderID).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	return reason
}

func (f *lifecycleFixture) setZeroShipping(t *testing.T, storeID int64, optHandle string) {
	t.Helper()
	ctx := context.Background()
	profs, err := f.sellers.ShippingProfiles(ctx, storeID)
	if err != nil || len(profs) == 0 {
		t.Fatalf("ShippingProfiles(%d): profs=%v err=%v", storeID, profs, err)
	}
	optID, err := strconv.ParseInt(optHandle, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.sellers.UpdateShippingProfile(ctx, seller.ShippingProfileInput{
		StoreID:         storeID,
		ProfileID:       profs[0].ID,
		ExpectedVersion: profs[0].Version,
		Name:            profs[0].Name,
		IsDefault:       profs[0].IsDefault,
		HandlingDays:    profs[0].HandlingDays,
		Zones: []shipzone.Zone{{
			Name:    "免運",
			Members: []shipzone.Member{{RegionCode: "TW"}},
			Rates:   []shipzone.Rate{{OptionID: optID, Kind: shipzone.RateFlat, Currency: "TWD", Amount: 0, TransitDaysMin: 1, TransitDaysMax: 2}},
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

func orderByStore(t *testing.T, orders []CreatedOrder, storeID int64) CreatedOrder {
	t.Helper()
	for _, o := range orders {
		if o.StoreID == storeID {
			return o
		}
	}
	t.Fatalf("store %d not found in orders %+v", storeID, orders)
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
	pay, err := f.payments.CreatePayment(ctx, buyerOwner.BuyerID, []string{res.Orders[0].OrderNo, res.Orders[1].OrderNo})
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

	poBefore, err := f.ordering.OrderForPayment(ctx, ordA.OrderNo)
	if err != nil || !poBefore.Payable {
		t.Fatalf("before deadline expected Payable=true, got %+v err=%v", poBefore, err)
	}
	f.setNow(ordA.PaymentDueAt)
	poAt, err := f.ordering.OrderForPayment(ctx, ordA.OrderNo)
	if err != nil || poAt.Payable {
		t.Fatalf("at exact payment_due_at expected Payable=false, got %+v err=%v", poAt, err)
	}
	f.setNow(ordA.PaymentDueAt.Add(-25 * time.Minute))

	if err := publishInTx(ctx, f.d, f.bus, payment.PaymentChanged{
		PaymentID: uuid.NewV7(),
		Status:    payment.PaymentSucceeded,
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
		PaymentID: uuid.NewV7(),
		Status:    payment.PaymentSucceeded,
		Orders:    []payment.PaymentOrderReceivable{{OrderNo: ordA.OrderNo, Amount: ordA.PayableAmount, Currency: "TWD"}},
	}); err != nil {
		t.Fatal(err)
	}
	if got := f.jobArgsByKind(t, "ordering.submit_refund"); len(got) != 0 {
		t.Fatalf("second PaymentSucceeded on PAID must not enqueue refund (D-4): %d jobs", len(got))
	}

	if _, err := f.d.Pool().Exec(ctx, `UPDATE ordering.orders SET status = 'CANCELLED', cancelled_at = $1 WHERE order_no = $2`, f.now, ordB.OrderNo); err != nil {
		t.Fatal(err)
	}
	if err := publishInTx(ctx, f.d, f.bus, payment.PaymentChanged{
		PaymentID: uuid.NewV7(),
		Status:    payment.PaymentSucceeded,
		Orders:    []payment.PaymentOrderReceivable{{OrderNo: ordB.OrderNo, Amount: ordB.PayableAmount, Currency: "TWD"}},
	}); err != nil {
		t.Fatal(err)
	}
	refundJobs := f.jobArgsByKind(t, "ordering.submit_refund")
	if len(refundJobs) != 1 {
		t.Fatalf("expected 1 ordering.submit_refund for CANCELLED order, got %d", len(refundJobs))
	}
	var payload struct {
		OrderNo string `json:"order_no"`
		Amount  int64  `json:"amount"`
		Auto    bool   `json:"auto"`
	}
	if err := json.Unmarshal(refundJobs[0], &payload); err != nil {
		t.Fatal(err)
	}
	if payload.OrderNo != ordB.OrderNo || payload.Amount != ordB.PayableAmount || !payload.Auto {
		t.Fatalf("unexpected refund job payload: %+v", payload)
	}
	f.assertLockOrderClean(t)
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
	snaps, err := f.catalog.CheckoutSnapshot(ctx, []uuid.UUID{skuA, skuB})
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
	snaps, err = f.catalog.CheckoutSnapshot(ctx, []uuid.UUID{skuZero, skuB})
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
	if _, err := f.payments.CreatePayment(ctx, buyerOwner.BuyerID, []string{res.Orders[0].OrderNo, res.Orders[1].OrderNo}); err != nil {
		t.Fatal(err)
	}

	if err := publishInTx(ctx, f.d, f.bus, seller.StoreSuspended{
		EventID:    uuid.NewV7(),
		OccurredAt: f.now,
		StoreID:    storeA,
		AccountID:  1,
		PeriodID:   1,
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
	snaps, err := f.catalog.CheckoutSnapshot(ctx, []uuid.UUID{skuA, skuB})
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
	if len(jobs) != 11 {
		t.Fatalf("len(PeriodicJobs()) = %d, want 11", len(jobs))
	}
}

func publishInTx[E any](ctx context.Context, d *db.DB, bus *events.Bus, e E) error {
	return d.InTx(ctx, func(ctx context.Context) error { return events.Publish(ctx, bus, e) })
}
