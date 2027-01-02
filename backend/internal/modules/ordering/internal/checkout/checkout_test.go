package checkout

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeRepo struct {
	checkoutsByKey     map[string]store.OrderingCheckout
	ordersByCheckoutID map[ids.CheckoutID][]store.ListOrdersByCheckoutIDRow
	inTxCalls          int
	insertedOrders     []store.InsertOrderParams
	insertedProfiles   []store.InsertOrderShippingProfileParams
	insertedItems      []store.InsertOrderItemParams
	publishedEvents    []model.OrderPlaced
	checkoutPaid       []ids.CheckoutID
}

func (f *fakeRepo) PublishSellerOrdersChanged(context.Context, ids.StoreID) error {
	return nil
}

func (f *fakeRepo) PublishCheckoutPaid(_ context.Context, checkoutID ids.CheckoutID, _ time.Time) error {
	f.checkoutPaid = append(f.checkoutPaid, checkoutID)
	return nil
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		checkoutsByKey:     map[string]store.OrderingCheckout{},
		ordersByCheckoutID: map[ids.CheckoutID][]store.ListOrdersByCheckoutIDRow{},
	}
}

func keyFor(buyerID ids.BuyerID, idemKey string) string {
	return buyerID.String() + ":" + idemKey
}

func (f *fakeRepo) GetCheckoutByKey(_ context.Context, arg store.GetCheckoutByKeyParams) (store.OrderingCheckout, error) {
	if c, ok := f.checkoutsByKey[keyFor(arg.BuyerID, arg.IdempotencyKey)]; ok {
		return c, nil
	}
	return store.OrderingCheckout{}, pgx.ErrNoRows
}

func (f *fakeRepo) ListOrdersByCheckoutID(_ context.Context, checkoutID *ids.CheckoutID) ([]store.ListOrdersByCheckoutIDRow, error) {
	if checkoutID == nil {
		return nil, nil
	}
	return f.ordersByCheckoutID[*checkoutID], nil
}

func (f *fakeRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	f.inTxCalls++
	return fn(ctx)
}

func (f *fakeRepo) InsertCheckout(_ context.Context, arg store.InsertCheckoutParams) (int64, error) {
	k := keyFor(arg.BuyerID, arg.IdempotencyKey)
	if _, exists := f.checkoutsByKey[k]; exists {
		return 0, nil
	}
	f.checkoutsByKey[k] = store.OrderingCheckout(arg)
	return 1, nil
}

func (f *fakeRepo) InsertOrdersWithNos(ctx context.Context, count int, insert func(ctx context.Context, candidateNos []string) error) ([]string, error) {
	nos := make([]string, count)
	for i := range count {
		nos[i] = fmt.Sprintf("ORD-20261210-U%04d", i+1)
	}
	if err := insert(ctx, nos); err != nil {
		return nil, err
	}
	return nos, nil
}

func (f *fakeRepo) InsertOrder(_ context.Context, arg store.InsertOrderParams) error {
	f.insertedOrders = append(f.insertedOrders, arg)
	return nil
}

func (f *fakeRepo) InsertOrderShippingProfile(_ context.Context, arg store.InsertOrderShippingProfileParams) error {
	f.insertedProfiles = append(f.insertedProfiles, arg)
	return nil
}

func (f *fakeRepo) InsertOrderItem(_ context.Context, arg store.InsertOrderItemParams) error {
	f.insertedItems = append(f.insertedItems, arg)
	return nil
}

func (f *fakeRepo) PublishOrderPlaced(_ context.Context, evt model.OrderPlaced) error {
	f.publishedEvents = append(f.publishedEvents, evt)
	return nil
}

func reasonOf(err error) apperr.Reason {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Reason
	}
	return apperr.Reason{}
}

type fakeCalendar struct {
	cal *bizcalendar.Calendar
	err error
}

func (f fakeCalendar) Load(context.Context) (*bizcalendar.Calendar, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.cal, nil
}

type fakeBuyers struct {
	err       error
	lockCalls int
	steps     *[]string

	restricted       error
	restrictionCalls int
}

func (f *fakeBuyers) RequireUnrestricted(context.Context, ids.BuyerID) error {
	f.restrictionCalls++
	return f.restricted
}

func (f *fakeBuyers) LockActive(context.Context, ids.BuyerID) error {
	f.lockCalls++
	if f.steps != nil {
		*f.steps = append(*f.steps, "lock buyer")
	}
	return f.err
}

type storePorts interface {
	Stores
	Shipping
}

type fakeStores struct {
	ownIDs   []ids.StoreID
	quote    shipping.ShippingQuote
	byStore  map[ids.StoreID]shipping.ShippingQuote
	quoteErr error
	lockErr  error
	steps    *[]string
}

func (f fakeStores) LockOpen(_ context.Context, storeIDs []ids.StoreID) error {
	if f.steps != nil {
		*f.steps = append(*f.steps, fmt.Sprintf("lock stores %v", storeIDs))
	}
	return f.lockErr
}

func (f fakeStores) StoreIDsByAccount(context.Context, ids.AccountID) ([]ids.StoreID, error) {
	return f.ownIDs, nil
}

func (f fakeStores) QuoteStoreShippingFee(_ context.Context, storeID ids.StoreID, _ []shipping.ShippingQuoteLine, _ postaladdr.Address) (shipping.ShippingQuote, error) {
	if f.quoteErr != nil {
		return shipping.ShippingQuote{}, f.quoteErr
	}
	if q, ok := f.byStore[storeID]; ok {
		return q, nil
	}
	return f.quote, nil
}

type fakeCatalog struct {
	snaps            map[ids.SkuID]catalog.SkuSnapshot
	deductErr        error
	deductCalls      int
	deductDecrements bool
	steps            *[]string
}

func (f *fakeCatalog) CheckoutSnapshot(context.Context, []ids.SkuID) (map[ids.SkuID]catalog.SkuSnapshot, error) {
	return f.snaps, nil
}

func (f *fakeCatalog) DeductStock(_ context.Context, _ string, items []catalog.StockItem) error {
	f.deductCalls++
	if f.steps != nil {
		*f.steps = append(*f.steps, "deduct stock")
	}
	if f.deductErr != nil {
		return f.deductErr
	}
	if f.deductDecrements {
		for _, it := range items {
			s := f.snaps[it.SkuID]
			s.StockQty -= it.Quantity
			f.snaps[it.SkuID] = s
		}
	}
	return nil
}

type fakeCart struct {
	removed []cart.Purchased
}

func (f *fakeCart) RemovePurchased(_ context.Context, _ ids.BuyerID, p []cart.Purchased) error {
	f.removed = append(f.removed, p...)
	return nil
}

type fakeCoupon struct {
	quoteRes coupon.LockResult
	quoteErr error
	lockRes  coupon.LockResult
	lockErr  error
	lastLock *coupon.LockInput
}

func fillAllocated(res coupon.LockResult, in coupon.LockInput) coupon.LockResult {
	if len(res.Allocated) == 0 && res.Discount > 0 && len(in.Orders) > 0 {
		res.Allocated = []coupon.OrderDiscount{{
			OrderNo:  in.Orders[0].OrderNo,
			StoreID:  in.Orders[0].StoreID,
			Discount: res.Discount,
		}}
	}
	return res
}

func (f fakeCoupon) Quote(_ context.Context, in coupon.LockInput) (coupon.LockResult, error) {
	return fillAllocated(f.quoteRes, in), f.quoteErr
}

func (f fakeCoupon) Lock(_ context.Context, in coupon.LockInput) (coupon.LockResult, error) {
	if f.lastLock != nil {
		*f.lastLock = in
	}
	return fillAllocated(f.lockRes, in), f.lockErr
}

func buildCalendar(t *testing.T, years ...int) *bizcalendar.Calendar {
	t.Helper()
	var days []bizcalendar.Day
	for _, y := range years {
		cur := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)
		for cur.Year() == y {
			days = append(days, bizcalendar.Day{Date: cur, Holiday: cur.Weekday() == time.Saturday || cur.Weekday() == time.Sunday})
			cur = cur.AddDate(0, 0, 1)
		}
	}
	cal, err := bizcalendar.NewCalendar(days)
	if err != nil {
		t.Fatal(err)
	}
	return cal
}

func validTWDest() postaladdr.Address {
	return postaladdr.Address{
		RegionCode:         "TW",
		PostalCode:         "106",
		AdministrativeArea: "63000",
		Locality:           "63000030",
		Lines:              []string{"信義路 1 號"},
	}
}

func sampleSnap(skuID ids.SkuID, prodID ids.ProductID, storeID ids.StoreID, price int64, stock int32) catalog.SkuSnapshot {
	return catalog.SkuSnapshot{
		SkuID:        skuID,
		ProductID:    prodID,
		StoreID:      storeID,
		ProductTitle: "手工皂",
		SkuName:      "",
		CoverKey:     "products/cover.jpg",
		Price:        price,
		Currency:     "TWD",
		StockQty:     stock,
		Status:       catalog.StatusActive,
		Active:       true,
	}
}

func sampleShippingQuote() shipping.ShippingQuote {
	return shipping.ShippingQuote{
		Currency:     "TWD",
		HandlingDays: 2,
		Options: []shipping.ShippingOptionQuote{
			{
				Handle:   oid(10).String(),
				OptionID: optionOID(10),
				Name:     "宅配",
				Fee:      80,
				Profiles: []shipping.ShippingProfileQuote{{
					ProfileID: profileOID(1), ProfileVersion: 1, ZoneName: "台灣本島", OptionID: optionOID(10), OptionName: "宅配",
					Kind: shipping.RateFlat, Fee: 80, HandlingDays: 2, TransitDaysMin: 2, TransitDaysMax: 3, Currency: "TWD",
				}},
			},
			{
				Handle:   oid(11).String(),
				OptionID: optionOID(11),
				Name:     "快速宅配",
				Fee:      120,
				Profiles: []shipping.ShippingProfileQuote{{
					ProfileID: profileOID(1), ProfileVersion: 1, ZoneName: "台灣本島", OptionID: optionOID(11), OptionName: "快速宅配",
					Kind: shipping.RateFlat, Fee: 120, HandlingDays: 2, TransitDaysMin: 1, TransitDaysMax: 2, Currency: "TWD",
				}},
			},
		},
	}
}

type fakeSpending []ids.StoreID

func (f fakeSpending) StoresWithSpending(context.Context, ids.BuyerID) ([]ids.StoreID, error) {
	return f, nil
}

func newTestService(t *testing.T, cal *bizcalendar.Calendar, buyers Buyers, stores storePorts, cat Catalog, coup Coupon) *Service {
	t.Helper()
	return newTestServiceWithRepo(t, cal, buyers, stores, cat, coup, &fakeCart{}, newFakeRepo(), time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC))
}

func newTestServiceWithRepo(t *testing.T, cal *bizcalendar.Calendar, buyers Buyers, stores storePorts, cat Catalog, coup Coupon, crt Cart, r repo, now time.Time) *Service {
	t.Helper()
	return newWithRepo(Deps{
		Calendar: fakeCalendar{cal: cal},
		Buyers:   buyers,
		Stores:   stores,
		Shipping: stores,
		Catalog:  cat,
		Cart:     crt,
		Coupon:   coup,
		Spending: fakeSpending{idfixture.Store(201)},
		NewID:    uuid.NewV7,
		Now:      func() time.Time { return now },
	}, r)
}

func TestPreviewCheckoutSelectsCheapestOrRequestedOptionAndAppliesCoupon(t *testing.T) {
	t.Parallel()
	skuID := ids.New[ids.SkuID](uuid.NewV7)
	prodID := ids.New[ids.ProductID](uuid.NewV7)
	voucherID := ids.New[ids.VoucherID](uuid.NewV7)
	svc := newTestService(
		t,
		buildCalendar(t, 2026, 2027),
		&fakeBuyers{},
		fakeStores{quote: sampleShippingQuote()},
		&fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 5)}},
		fakeCoupon{quoteRes: coupon.LockResult{Discount: 50}},
	)
	res, err := svc.Preview(context.Background(), model.PreviewCheckoutInput{
		Owner:       model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
		Items:       []model.CheckoutItemInput{{SkuID: skuID, Quantity: 2, ExpectedUnitPrice: 250, ExpectedCurrency: "TWD"}},
		Destination: validTWDest(),
		VoucherID:   &voucherID,
	})
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}
	if len(res.Stores) != 1 || res.Stores[0].SelectedShippingOptionHandle != oid(10).String() || res.ShippingFeeTotal != 80 || res.DiscountTotal != 50 || res.PayableTotal != 530 {
		t.Fatalf("Preview() = %+v", res)
	}

	resSel, err := svc.Preview(context.Background(), model.PreviewCheckoutInput{
		Owner:           model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
		Items:           []model.CheckoutItemInput{{SkuID: skuID, Quantity: 2, ExpectedUnitPrice: 250, ExpectedCurrency: "TWD"}},
		Destination:     validTWDest(),
		StoreSelections: []model.PreviewStoreSelection{{StoreID: idfixture.Store(201), ShippingOptionHandle: oid(11).String()}},
	})
	if err != nil {
		t.Fatalf("Preview(selected) error = %v", err)
	}
	if resSel.Stores[0].SelectedShippingOptionHandle != oid(11).String() || resSel.ShippingFeeTotal != 120 || resSel.PayableTotal != 620 {
		t.Fatalf("Preview(selected) = %+v", resSel)
	}
}

func TestConfirmCheckoutPrechecksRejectSelfBuyPriceChangeAndUncoveredCalendar(t *testing.T) {
	t.Parallel()
	skuID := ids.New[ids.SkuID](uuid.NewV7)
	prodID := ids.New[ids.ProductID](uuid.NewV7)
	baseInput := func() model.ConfirmCheckoutInput {
		return model.ConfirmCheckoutInput{
			Owner:          model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
			IdempotencyKey: "idem-1",
			Items:          []model.CheckoutItemInput{{SkuID: skuID, Quantity: 1, ExpectedUnitPrice: 250, ExpectedCurrency: "TWD"}},
			ReceiverName:   "王小明",
			ReceiverPhone:  "0912345678",
			Destination:    validTWDest(),
			StoreSelections: []model.ConfirmStoreSelection{{
				StoreID: idfixture.Store(201), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD",
			}},
		}
	}

	selfBuySvc := newTestService(t, buildCalendar(t, 2026, 2027), &fakeBuyers{}, fakeStores{ownIDs: []ids.StoreID{idfixture.Store(201)}, quote: sampleShippingQuote()},
		&fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 5)}}, fakeCoupon{})
	if _, err := selfBuySvc.Confirm(context.Background(), baseInput()); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("self buy err = %v", err)
	}

	priceSvc := newTestService(t, buildCalendar(t, 2026, 2027), &fakeBuyers{}, fakeStores{quote: sampleShippingQuote()},
		&fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 300, 5)}}, fakeCoupon{})
	if _, err := priceSvc.Confirm(context.Background(), baseInput()); reasonOf(err) != apperr.ReasonCheckoutPriceChanged {
		t.Fatalf("price change err = %v, reason = %s", err, reasonOf(err))
	}

	feeSvc := newTestService(t, buildCalendar(t, 2026, 2027), &fakeBuyers{}, fakeStores{quote: sampleShippingQuote()},
		&fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 5)}}, fakeCoupon{})
	inBadFee := baseInput()
	inBadFee.StoreSelections[0].ExpectedShippingFee = 60
	if _, err := feeSvc.Confirm(context.Background(), inBadFee); reasonOf(err) != apperr.ReasonCheckoutPriceChanged {
		t.Fatalf("fee change err = %v, reason = %s", err, reasonOf(err))
	}

	lateRepo := newFakeRepo()
	lateCat := &fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 5)}}
	lateSvc := newTestServiceWithRepo(
		t,
		buildCalendar(t, 2026),
		&fakeBuyers{},
		fakeStores{quote: sampleShippingQuote()},
		lateCat,
		fakeCoupon{},
		&fakeCart{},
		lateRepo,
		time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC),
	)
	if _, err := lateSvc.Confirm(context.Background(), baseInput()); reasonOf(err) != apperr.ReasonCheckoutCalendarNotCovered {
		t.Fatalf("calendar not covered err = %v, reason = %s", err, reasonOf(err))
	}
	if len(lateRepo.insertedOrders) != 0 || len(lateRepo.publishedEvents) != 0 {
		t.Fatalf("uncovered calendar must not write orders: orders=%d events=%d", len(lateRepo.insertedOrders), len(lateRepo.publishedEvents))
	}
}

func TestConfirmCheckoutPreTxReplayAndKeyReuse(t *testing.T) {
	t.Parallel()
	skuID := ids.New[ids.SkuID](uuid.NewV7)
	prodID := ids.New[ids.ProductID](uuid.NewV7)
	in := model.ConfirmCheckoutInput{
		Owner:          model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
		IdempotencyKey: "idem-replay",
		Items:          []model.CheckoutItemInput{{SkuID: skuID, Quantity: 1, ExpectedUnitPrice: 250, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    validTWDest(),
		StoreSelections: []model.ConfirmStoreSelection{{
			StoreID: idfixture.Store(201), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD",
		}},
	}
	normIn, _, _, err := normalizeAndValidateConfirm(uitext.ZhTW, in)
	if err != nil {
		t.Fatalf("normalize failed: %v", err)
	}
	reqHash := hashConfirmRequest(normIn)
	checkoutID := ids.New[ids.CheckoutID](uuid.NewV7)
	orderID := ids.New[ids.OrderID](uuid.NewV7)
	r := newFakeRepo()
	r.checkoutsByKey[keyFor(idfixture.Buyer(101), "idem-replay")] = store.OrderingCheckout{
		ID:             checkoutID,
		BuyerID:        idfixture.Buyer(101),
		IdempotencyKey: "idem-replay",
		RequestHash:    reqHash,
	}
	r.ordersByCheckoutID[checkoutID] = []store.ListOrdersByCheckoutIDRow{{
		ID:             orderID,
		OrderNo:        "ORD-EXISTING",
		StoreID:        idfixture.Store(201),
		Status:         string(model.StatusPendingPayment),
		Currency:       "TWD",
		ItemsSubtotal:  250,
		ShippingFee:    80,
		DiscountAmount: 0,
		PayableAmount:  330,
		PaymentDueAt:   time.Date(2026, 12, 10, 8, 30, 0, 0, time.UTC),
	}}
	cat := &fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 5)}}
	svc := newTestServiceWithRepo(t, buildCalendar(t, 2026, 2027), &fakeBuyers{}, fakeStores{quote: sampleShippingQuote()}, cat, fakeCoupon{}, &fakeCart{}, r, time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC))

	got, err := svc.Confirm(context.Background(), in)
	if err != nil {
		t.Fatalf("Confirm() replay err = %v", err)
	}
	if r.inTxCalls != 0 || cat.deductCalls != 0 {
		t.Fatalf("replay should skip tx and deduct: inTx=%d deduct=%d", r.inTxCalls, cat.deductCalls)
	}
	if got.CheckoutID != checkoutID || len(got.Orders) != 1 || got.Orders[0].OrderNo != "ORD-EXISTING" || got.PayableTotal != 330 {
		t.Fatalf("unexpected replay result: %+v", got)
	}

	diff := in
	diff.ReceiverName = "李大華"
	if _, err := svc.Confirm(context.Background(), diff); reasonOf(err) != apperr.ReasonIdempotencyKeyReused {
		t.Fatalf("reused key err = %v, reason = %s", err, reasonOf(err))
	}
}

func TestConfirmCheckoutInTxRaceReplayAndKeyReuse(t *testing.T) {
	t.Parallel()
	skuID := ids.New[ids.SkuID](uuid.NewV7)
	prodID := ids.New[ids.ProductID](uuid.NewV7)
	in := model.ConfirmCheckoutInput{
		Owner:          model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
		IdempotencyKey: "idem-race",
		Items:          []model.CheckoutItemInput{{SkuID: skuID, Quantity: 1, ExpectedUnitPrice: 250, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    validTWDest(),
		StoreSelections: []model.ConfirmStoreSelection{{
			StoreID: idfixture.Store(201), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD",
		}},
	}
	normIn, _, _, _ := normalizeAndValidateConfirm(uitext.ZhTW, in)
	reqHash := hashConfirmRequest(normIn)
	checkoutID := ids.New[ids.CheckoutID](uuid.NewV7)

	buyers := &fakeBuyers{}
	cat := &fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 5)}}
	r := &inTxRaceRepo{
		fakeRepo: newFakeRepo(),
		onInsertCheckout: func(fr *fakeRepo) {
			fr.checkoutsByKey[keyFor(idfixture.Buyer(101), "idem-race")] = store.OrderingCheckout{
				ID:             checkoutID,
				BuyerID:        idfixture.Buyer(101),
				IdempotencyKey: "idem-race",
				RequestHash:    reqHash,
			}
			fr.ordersByCheckoutID[checkoutID] = []store.ListOrdersByCheckoutIDRow{{
				ID:            ids.New[ids.OrderID](uuid.NewV7),
				OrderNo:       "ORD-RACE",
				StoreID:       idfixture.Store(201),
				Status:        string(model.StatusPendingPayment),
				Currency:      "TWD",
				PayableAmount: 330,
			}}
		},
	}
	svc := newTestServiceWithRepo(t, buildCalendar(t, 2026, 2027), buyers, fakeStores{quote: sampleShippingQuote()}, cat, fakeCoupon{}, &fakeCart{}, r, time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC))

	got, err := svc.Confirm(context.Background(), in)
	if err != nil {
		t.Fatalf("Confirm() race replay err = %v", err)
	}
	if buyers.lockCalls != 0 || cat.deductCalls != 0 || got.Orders[0].OrderNo != "ORD-RACE" {
		t.Fatalf("race replay unexpected: lock=%d deduct=%d got=%+v", buyers.lockCalls, cat.deductCalls, got)
	}

	diff := in
	diff.ReceiverName = "李大華"
	if _, err := svc.Confirm(context.Background(), diff); reasonOf(err) != apperr.ReasonIdempotencyKeyReused {
		t.Fatalf("race key reused err = %v, reason = %s", err, reasonOf(err))
	}
}

type inTxRaceRepo struct {
	*fakeRepo
	onInsertCheckout func(*fakeRepo)
}

func (r *inTxRaceRepo) InsertCheckout(_ context.Context, _ store.InsertCheckoutParams) (int64, error) {
	if r.onInsertCheckout != nil {
		r.onInsertCheckout(r.fakeRepo)
	}
	return 0, nil
}

func TestConfirmCheckoutAllowsBuyingExactRemainingStock(t *testing.T) {
	t.Parallel()
	skuID := ids.New[ids.SkuID](uuid.NewV7)
	prodID := ids.New[ids.ProductID](uuid.NewV7)
	r := newFakeRepo()
	crt := &fakeCart{}
	cat := &fakeCatalog{
		snaps:            map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 3)},
		deductDecrements: true,
	}
	svc := newTestServiceWithRepo(t, buildCalendar(t, 2026, 2027), &fakeBuyers{}, fakeStores{quote: sampleShippingQuote()}, cat, fakeCoupon{}, crt, r, time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC))

	got, err := svc.Confirm(context.Background(), model.ConfirmCheckoutInput{
		Owner:          model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
		IdempotencyKey: "idem-last-stock",
		Items:          []model.CheckoutItemInput{{SkuID: skuID, Quantity: 3, ExpectedUnitPrice: 250, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    validTWDest(),
		StoreSelections: []model.ConfirmStoreSelection{{
			StoreID: idfixture.Store(201), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD", BuyerNote: "注意易碎",
		}},
	})
	if err != nil {
		t.Fatalf("Confirm() exact last stock err = %v", err)
	}
	if got.Orders[0].Status != model.StatusPendingPayment || got.PayableTotal != 830 {
		t.Fatalf("unexpected result: %+v", got)
	}
	if len(r.checkoutPaid) != 0 {
		t.Fatalf("a checkout with nothing paid must not ask for the group paid check, got %v", r.checkoutPaid)
	}
	if len(r.insertedOrders) != 1 || len(r.insertedProfiles) != 1 || len(r.insertedItems) != 1 || len(r.publishedEvents) != 1 || len(crt.removed) != 1 {
		t.Fatalf("writes mismatch: orders=%d profiles=%d items=%d events=%d cart=%d",
			len(r.insertedOrders), len(r.insertedProfiles), len(r.insertedItems), len(r.publishedEvents), len(crt.removed))
	}
	if r.insertedItems[0].Unit != nil || r.insertedItems[0].SkuName != "" {
		t.Fatalf("expected nil unit and empty sku_name, got %+v", r.insertedItems[0])
	}
}

func TestConfirmCheckoutLocksOpenStoresBeforeDeductingStock(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		lockErr error
		steps   []string
		reason  apperr.Reason
	}{
		{name: "open store", steps: []string{"lock buyer", "lock stores [" + idfixture.Store(201).String() + "]", "deduct stock"}},
		{name: "store stopped taking orders", lockErr: apperr.DeveloperOnly(apperr.KindFailedPrecondition, "closed"), steps: []string{"lock buyer", "lock stores [" + idfixture.Store(201).String() + "]"}, reason: apperr.ReasonProductNotPurchasable},
		{name: "store gone", lockErr: apperr.DeveloperOnly(apperr.KindNotFound, "gone"), steps: []string{"lock buyer", "lock stores [" + idfixture.Store(201).String() + "]"}, reason: apperr.ReasonProductNotPurchasable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var steps []string
			skuID := ids.New[ids.SkuID](uuid.NewV7)
			r := newFakeRepo()
			cat := &fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, ids.New[ids.ProductID](uuid.NewV7), idfixture.Store(201), 250, 3)}, steps: &steps}
			svc := newTestServiceWithRepo(t, buildCalendar(t, 2026, 2027), &fakeBuyers{steps: &steps}, fakeStores{quote: sampleShippingQuote(), lockErr: tc.lockErr, steps: &steps}, cat, fakeCoupon{}, &fakeCart{}, r, time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC))

			_, err := svc.Confirm(context.Background(), model.ConfirmCheckoutInput{
				Owner:          model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
				IdempotencyKey: "idem-store-lock",
				Items:          []model.CheckoutItemInput{{SkuID: skuID, Quantity: 1, ExpectedUnitPrice: 250, ExpectedCurrency: "TWD"}},
				ReceiverName:   "王小明",
				ReceiverPhone:  "0912345678",
				Destination:    validTWDest(),
				StoreSelections: []model.ConfirmStoreSelection{{
					StoreID: idfixture.Store(201), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD",
				}},
			})
			if reasonOf(err) != tc.reason || (tc.lockErr == nil) != (err == nil) {
				t.Fatalf("Confirm() err = %v, reason = %v, want %v", err, reasonOf(err), tc.reason)
			}
			if !slices.Equal(steps, tc.steps) {
				t.Fatalf("steps = %v, want %v", steps, tc.steps)
			}
			if tc.lockErr != nil && len(r.insertedOrders) != 0 {
				t.Fatalf("a store that cannot take orders got %d orders", len(r.insertedOrders))
			}
		})
	}
}

func TestConfirmCheckoutZeroYuanOrderBecomesPaidWithHandlingDueAndEvent(t *testing.T) {
	t.Parallel()
	skuID := ids.New[ids.SkuID](uuid.NewV7)
	prodID := ids.New[ids.ProductID](uuid.NewV7)
	voucherID := ids.New[ids.VoucherID](uuid.NewV7)
	r := newFakeRepo()
	cat := &fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 200, 5)}}
	svc := newTestServiceWithRepo(t, buildCalendar(t, 2026, 2027), &fakeBuyers{}, fakeStores{quote: sampleShippingQuote()}, cat, fakeCoupon{lockRes: coupon.LockResult{Discount: 280}}, &fakeCart{}, r, time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC))

	got, err := svc.Confirm(context.Background(), model.ConfirmCheckoutInput{
		Owner:          model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
		IdempotencyKey: "idem-zero",
		Items:          []model.CheckoutItemInput{{SkuID: skuID, Quantity: 1, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"}},
		VoucherID:      &voucherID,
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    validTWDest(),
		StoreSelections: []model.ConfirmStoreSelection{{
			StoreID: idfixture.Store(201), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD",
		}},
	})
	if err != nil {
		t.Fatalf("Confirm() zero-yuan err = %v", err)
	}
	if got.Orders[0].Status != model.StatusPaid || got.PayableTotal != 0 {
		t.Fatalf("unexpected zero-yuan order: %+v", got)
	}
	if r.insertedOrders[0].PaidAt == nil || r.insertedOrders[0].HandlingDueAt == nil {
		t.Fatalf("expected PaidAt and HandlingDueAt set: %+v", r.insertedOrders[0])
	}
	if len(r.publishedEvents) != 1 || r.publishedEvents[0].Status != model.StatusPaid || r.publishedEvents[0].PayableAmount != 0 {
		t.Fatalf("unexpected published event: %+v", r.publishedEvents)
	}
	if len(r.checkoutPaid) != 1 || r.checkoutPaid[0] != got.CheckoutID {
		t.Fatalf("a zero-yuan checkout must ask for the group paid check once, got %v", r.checkoutPaid)
	}
}

func TestConfirmCheckoutErrorMappings(t *testing.T) {
	t.Parallel()
	skuID := ids.New[ids.SkuID](uuid.NewV7)
	prodID := ids.New[ids.ProductID](uuid.NewV7)
	voucherID := ids.New[ids.VoucherID](uuid.NewV7)
	base := model.ConfirmCheckoutInput{
		Owner:          model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
		IdempotencyKey: "idem-err",
		Items:          []model.CheckoutItemInput{{SkuID: skuID, Quantity: 2, ExpectedUnitPrice: 250, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    validTWDest(),
		StoreSelections: []model.ConfirmStoreSelection{{
			StoreID: idfixture.Store(201), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD",
		}},
	}

	outOfStockSvc := newTestServiceWithRepo(t, buildCalendar(t, 2026, 2027), &fakeBuyers{}, fakeStores{quote: sampleShippingQuote()},
		&switchStockCatalog{
			pre:  sampleSnap(skuID, prodID, idfixture.Store(201), 250, 5),
			post: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 1),
			err:  &catalog.InsufficientStockError{SkuID: skuID},
		}, fakeCoupon{}, &fakeCart{}, newFakeRepo(), time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC))
	if _, err := outOfStockSvc.Confirm(context.Background(), base); reasonOf(err) != apperr.ReasonInsufficientStock {
		t.Fatalf("expected ReasonInsufficientStock, got %v (%s)", err, reasonOf(err))
	}

	outZeroSvc := newTestServiceWithRepo(t, buildCalendar(t, 2026, 2027), &fakeBuyers{}, fakeStores{quote: sampleShippingQuote()},
		&switchStockCatalog{
			pre:  sampleSnap(skuID, prodID, idfixture.Store(201), 250, 5),
			post: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 0),
			err:  &catalog.InsufficientStockError{SkuID: skuID},
		}, fakeCoupon{}, &fakeCart{}, newFakeRepo(), time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC))
	if _, err := outZeroSvc.Confirm(context.Background(), base); reasonOf(err) != apperr.ReasonOutOfStock {
		t.Fatalf("expected ReasonOutOfStock, got %v (%s)", err, reasonOf(err))
	}

	notPurchasableSvc := newTestService(t, buildCalendar(t, 2026, 2027), &fakeBuyers{}, fakeStores{quote: sampleShippingQuote()},
		&fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 5)}, deductErr: catalog.ErrProductNotPurchasable}, fakeCoupon{})
	if _, err := notPurchasableSvc.Confirm(context.Background(), base); reasonOf(err) != apperr.ReasonProductNotPurchasable {
		t.Fatalf("expected ReasonProductNotPurchasable, got %v (%s)", err, reasonOf(err))
	}

	notServedSvc := newTestService(t, buildCalendar(t, 2026, 2027), &fakeBuyers{},
		fakeStores{quoteErr: apperr.DeveloperOnly(apperr.KindFailedPrecondition, "dest not served").WithReason(apperr.ReasonDestinationNotServed)},
		&fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 5)}}, fakeCoupon{})
	if _, err := notServedSvc.Preview(context.Background(), model.PreviewCheckoutInput{
		Owner: base.Owner, Items: base.Items, Destination: base.Destination,
	}); reasonOf(err) != apperr.ReasonDestinationNotServed {
		t.Fatalf("expected ReasonDestinationNotServed on preview, got %v", err)
	}
	if _, err := notServedSvc.Confirm(context.Background(), base); reasonOf(err) != apperr.ReasonDestinationNotServed {
		t.Fatalf("expected ReasonDestinationNotServed on confirm, got %v", err)
	}

	feeNotConfiguredSvc := newTestService(t, buildCalendar(t, 2026, 2027), &fakeBuyers{},
		fakeStores{quoteErr: apperr.DeveloperOnly(apperr.KindFailedPrecondition, "shipping fee not configured").WithReason(apperr.ReasonShippingFeeNotConfigured)},
		&fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 5)}}, fakeCoupon{})
	if _, err := feeNotConfiguredSvc.Preview(context.Background(), model.PreviewCheckoutInput{
		Owner: base.Owner, Items: base.Items, Destination: base.Destination,
	}); reasonOf(err) != apperr.ReasonShippingFeeNotConfigured {
		t.Fatalf("expected ReasonShippingFeeNotConfigured on preview, got %v", err)
	}
	if _, err := feeNotConfiguredSvc.Confirm(context.Background(), base); reasonOf(err) != apperr.ReasonShippingFeeNotConfigured {
		t.Fatalf("expected ReasonShippingFeeNotConfigured on confirm, got %v", err)
	}

	for _, reason := range []apperr.Reason{apperr.ReasonDestinationNotServed, apperr.ReasonShippingFeeNotConfigured} {
		for name, call := range map[string]func(*Service) error{
			"preview": func(svc *Service) error {
				_, err := svc.Preview(context.Background(), model.PreviewCheckoutInput{Owner: base.Owner, Items: base.Items, Destination: base.Destination})
				return err
			},
			"confirm": func(svc *Service) error {
				_, err := svc.Confirm(context.Background(), base)
				return err
			},
		} {
			svc := newTestService(t, buildCalendar(t, 2026, 2027), &fakeBuyers{},
				fakeStores{quoteErr: apperr.DeveloperOnly(apperr.KindFailedPrecondition, "no shipping quote").WithReason(reason)},
				&fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 5)}}, fakeCoupon{})
			var e *apperr.Error
			if err := call(svc); !errors.As(err, &e) || e.Metadata["storeId"] != idfixture.Store(201).String() {
				t.Errorf("%s %s: metadata storeId should name store 201, got %v", reason, name, err)
			}
		}
	}

	inVoucher := base
	inVoucher.VoucherID = &voucherID
	coupFallbackSvc := newTestService(t, buildCalendar(t, 2026, 2027), &fakeBuyers{}, fakeStores{quote: sampleShippingQuote()},
		&fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 5)}},
		fakeCoupon{lockErr: apperr.DeveloperOnly(apperr.KindFailedPrecondition, "below coupon threshold")})
	if _, err := coupFallbackSvc.Confirm(context.Background(), inVoucher); reasonOf(err) != apperr.ReasonCheckoutVoucherUnavailable {
		t.Fatalf("expected ReasonCheckoutVoucherUnavailable, got %v", err)
	}
	if got := mapCouponReason(coupon.ReasonCampaignNotActive); reasonOf(got) != apperr.ReasonCouponCampaignNotActive {
		t.Fatalf("expected ReasonCouponCampaignNotActive, got %v", got)
	}
	if got := mapCouponReason(coupon.ReasonStoreNotFound); apperr.KindOf(got) != apperr.KindNotFound || reasonOf(got) != apperr.ReasonCouponStoreNotFound {
		t.Fatalf("expected KindNotFound + ReasonCouponStoreNotFound, got %v", got)
	}
	if got := mapCouponReason(coupon.ReasonBelowThreshold); reasonOf(got) != apperr.ReasonCheckoutVoucherUnavailable {
		t.Fatalf("expected ReasonCheckoutVoucherUnavailable, got %v", got)
	}
}

type switchStockCatalog struct {
	pre   catalog.SkuSnapshot
	post  catalog.SkuSnapshot
	err   error
	calls int
}

func (s *switchStockCatalog) CheckoutSnapshot(context.Context, []ids.SkuID) (map[ids.SkuID]catalog.SkuSnapshot, error) {
	s.calls++
	if s.calls == 1 {
		return map[ids.SkuID]catalog.SkuSnapshot{s.pre.SkuID: s.pre}, nil
	}
	return map[ids.SkuID]catalog.SkuSnapshot{s.post.SkuID: s.post}, nil
}

func (s *switchStockCatalog) DeductStock(context.Context, string, []catalog.StockItem) error {
	return s.err
}

func TestRequestHashDeterminismAndSensitivity(t *testing.T) {
	t.Parallel()
	skuA := ids.From[ids.SkuID](uuid.MustParse("01930000-0000-7000-8000-000000000001"))
	skuB := ids.From[ids.SkuID](uuid.MustParse("01930000-0000-7000-8000-000000000002"))
	dest := validTWDest()
	in1 := model.ConfirmCheckoutInput{
		Owner:          model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
		IdempotencyKey: "k1",
		Items: []model.CheckoutItemInput{
			{SkuID: skuB, Quantity: 2, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"},
			{SkuID: skuA, Quantity: 1, ExpectedUnitPrice: 100, ExpectedCurrency: "TWD"},
		},
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination:   dest,
		StoreSelections: []model.ConfirmStoreSelection{{
			StoreID: idfixture.Store(201), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD", BuyerNote: "請放警衛室",
		}},
	}
	in2 := in1
	in2.IdempotencyKey = "k2"
	in2.Items = []model.CheckoutItemInput{in1.Items[1], in1.Items[0]}
	h1 := hashConfirmRequest(in1)
	h2 := hashConfirmRequest(in2)
	if len(h1) != 32 || hex.EncodeToString(h1) != hex.EncodeToString(h2) {
		t.Fatalf("hashes should match independent of item order and idempotency key: %x vs %x", h1, h2)
	}
	in3 := in1
	in3.StoreSelections = []model.ConfirmStoreSelection{{
		StoreID: idfixture.Store(201), ShippingOptionHandle: oid(11).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD", BuyerNote: "請放警衛室",
	}}
	if hex.EncodeToString(hashConfirmRequest(in3)) == hex.EncodeToString(h1) {
		t.Fatal("changing shipping_option_handle must change request_hash")
	}
}

func TestMultiStorePreviewConfirmCouponAllocationAndMixedZeroYuan(t *testing.T) {
	t.Parallel()
	skuA, prodA := ids.New[ids.SkuID](uuid.NewV7), ids.New[ids.ProductID](uuid.NewV7)
	skuB, prodB := ids.New[ids.SkuID](uuid.NewV7), ids.New[ids.ProductID](uuid.NewV7)
	voucherID := ids.New[ids.VoucherID](uuid.NewV7)

	quoteA := sampleShippingQuote()
	quoteB := sampleShippingQuote()
	quoteB.HandlingDays = 4

	snaps := map[ids.SkuID]catalog.SkuSnapshot{
		skuA: sampleSnap(skuA, prodA, idfixture.Store(201), 200, 5),
		skuB: sampleSnap(skuB, prodB, idfixture.Store(202), 500, 5),
	}
	stores := fakeStores{byStore: map[ids.StoreID]shipping.ShippingQuote{idfixture.Store(201): quoteA, idfixture.Store(202): quoteB}}
	alloc := []coupon.OrderDiscount{
		{OrderNo: "ORD-20261210-U0001", StoreID: idfixture.Store(201), Discount: 280},
		{OrderNo: "ORD-20261210-U0002", StoreID: idfixture.Store(202), Discount: 100},
	}
	var lockedIn coupon.LockInput
	coup := fakeCoupon{
		quoteRes: coupon.LockResult{Discount: 380, Allocated: []coupon.OrderDiscount{{StoreID: idfixture.Store(201), Discount: 280}, {StoreID: idfixture.Store(202), Discount: 100}}},
		lockRes:  coupon.LockResult{Discount: 380, Allocated: alloc},
		lastLock: &lockedIn,
	}
	r := newFakeRepo()
	crt := &fakeCart{}
	svc := newTestServiceWithRepo(t, buildCalendar(t, 2026, 2027), &fakeBuyers{}, stores, &fakeCatalog{snaps: snaps}, coup, crt, r, time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC))

	items := []model.CheckoutItemInput{
		{SkuID: skuB, Quantity: 1, ExpectedUnitPrice: 500, ExpectedCurrency: "TWD"},
		{SkuID: skuA, Quantity: 1, ExpectedUnitPrice: 200, ExpectedCurrency: "TWD"},
	}
	prev, err := svc.Preview(context.Background(), model.PreviewCheckoutInput{
		Owner:       model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
		Items:       items,
		Destination: validTWDest(),
		VoucherID:   &voucherID,
	})
	if err != nil {
		t.Fatalf("Preview() err = %v", err)
	}
	if len(prev.Stores) != 2 || prev.Stores[0].StoreID != idfixture.Store(201) || prev.Stores[1].StoreID != idfixture.Store(202) {
		t.Fatalf("stores not sorted by store_id ASC: %+v", prev.Stores)
	}
	if prev.ItemsSubtotal != 700 || prev.ShippingFeeTotal != 160 || prev.DiscountTotal != 380 || prev.PayableTotal != 480 {
		t.Fatalf("preview totals mismatch: %+v", prev)
	}

	conf, err := svc.Confirm(context.Background(), model.ConfirmCheckoutInput{
		Owner:          model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
		IdempotencyKey: "idem-multi-1",
		Items:          items,
		VoucherID:      &voucherID,
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    validTWDest(),
		StoreSelections: []model.ConfirmStoreSelection{
			{StoreID: idfixture.Store(202), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD"},
			{StoreID: idfixture.Store(201), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD"},
		},
	})
	if err != nil {
		t.Fatalf("Confirm() err = %v", err)
	}
	if conf.PayableTotal != 480 || len(conf.Orders) != 2 {
		t.Fatalf("Confirm() = %+v", conf)
	}
	if conf.Orders[0].Status != model.StatusPaid || conf.Orders[0].PayableAmount != 0 || conf.Orders[1].Status != model.StatusPendingPayment || conf.Orders[1].PayableAmount != 480 {
		t.Fatalf("mixed zero-yuan/pending mismatch: %+v", conf.Orders)
	}
	if lockedIn.LockKey != "checkout:"+conf.CheckoutID.String() || len(lockedIn.Orders) != 2 {
		t.Fatalf("coupon.Lock input mismatch: %+v", lockedIn)
	}
	for storeID, want := range map[ids.StoreID]bool{idfixture.Store(201): true, idfixture.Store(202): false} {
		if got, err := lockedIn.Members.Spent(idfixture.Buyer(101), storeID); err != nil || got != want {
			t.Fatalf("coupon.Lock 拿到的消費事實：Spent(101, %s) = %v, %v，預期 %v", storeID, got, err, want)
		}
	}
	if r.insertedOrders[0].VoucherID == nil || r.insertedOrders[1].VoucherID == nil {
		t.Fatalf("expected voucher_id on both allocated orders")
	}
}

func TestMultiStoreStoreVoucherOnlySetsVoucherOnMatchedStoreAndRejectsSelfBuyOnSecondStore(t *testing.T) {
	t.Parallel()
	skuA, prodA := ids.New[ids.SkuID](uuid.NewV7), ids.New[ids.ProductID](uuid.NewV7)
	skuB, prodB := ids.New[ids.SkuID](uuid.NewV7), ids.New[ids.ProductID](uuid.NewV7)
	voucherID := ids.New[ids.VoucherID](uuid.NewV7)
	snaps := map[ids.SkuID]catalog.SkuSnapshot{
		skuA: sampleSnap(skuA, prodA, idfixture.Store(201), 300, 5),
		skuB: sampleSnap(skuB, prodB, idfixture.Store(202), 400, 5),
	}
	items := []model.CheckoutItemInput{
		{SkuID: skuA, Quantity: 1, ExpectedUnitPrice: 300, ExpectedCurrency: "TWD"},
		{SkuID: skuB, Quantity: 1, ExpectedUnitPrice: 400, ExpectedCurrency: "TWD"},
	}

	selfBuySecond := newTestService(t, buildCalendar(t, 2026, 2027), &fakeBuyers{}, fakeStores{ownIDs: []ids.StoreID{idfixture.Store(202)}, quote: sampleShippingQuote()},
		&fakeCatalog{snaps: snaps}, fakeCoupon{})
	if _, err := selfBuySecond.Preview(context.Background(), model.PreviewCheckoutInput{
		Owner: model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)}, Items: items, Destination: validTWDest(),
	}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("expected self-buy rejection on second store, got %v", err)
	}

	r := newFakeRepo()
	coup := fakeCoupon{lockRes: coupon.LockResult{
		Discount:  50,
		Allocated: []coupon.OrderDiscount{{OrderNo: "ORD-20261210-U0001", StoreID: idfixture.Store(201), Discount: 50}},
	}}
	svc := newTestServiceWithRepo(t, buildCalendar(t, 2026, 2027), &fakeBuyers{}, fakeStores{quote: sampleShippingQuote()},
		&fakeCatalog{snaps: snaps}, coup, &fakeCart{}, r, time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC))
	if _, err := svc.Confirm(context.Background(), model.ConfirmCheckoutInput{
		Owner:          model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
		IdempotencyKey: "idem-store-voucher",
		Items:          items,
		VoucherID:      &voucherID,
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    validTWDest(),
		StoreSelections: []model.ConfirmStoreSelection{
			{StoreID: idfixture.Store(201), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD"},
			{StoreID: idfixture.Store(202), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD"},
		},
	}); err != nil {
		t.Fatalf("Confirm() err = %v", err)
	}
	if r.insertedOrders[0].VoucherID == nil || r.insertedOrders[1].VoucherID != nil {
		t.Fatalf("store voucher must only set voucher_id on matched store: %v vs %v", r.insertedOrders[0].VoucherID, r.insertedOrders[1].VoucherID)
	}
}

func TestConfirmCheckoutRejectsWhenCompletionDeadlineExceedsCalendar(t *testing.T) {
	t.Parallel()
	skuID := ids.New[ids.SkuID](uuid.NewV7)
	prodID := ids.New[ids.ProductID](uuid.NewV7)
	in := model.ConfirmCheckoutInput{
		Owner:          model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
		IdempotencyKey: "idem-transit",
		Items:          []model.CheckoutItemInput{{SkuID: skuID, Quantity: 1, ExpectedUnitPrice: 250, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    validTWDest(),
		StoreSelections: []model.ConfirmStoreSelection{{
			StoreID: idfixture.Store(201), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD",
		}},
	}
	quote := sampleShippingQuote()
	quote.Options[0].Profiles[0].TransitDaysMax = 10
	repo := newFakeRepo()
	cat := &fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, prodID, idfixture.Store(201), 250, 5)}}
	svc := newTestServiceWithRepo(t, buildCalendar(t, 2026), &fakeBuyers{}, fakeStores{quote: quote}, cat, fakeCoupon{}, &fakeCart{}, repo, time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC))
	if _, err := svc.Confirm(context.Background(), in); reasonOf(err) != apperr.ReasonCheckoutCalendarNotCovered {
		t.Fatalf("err = %v, reason = %s, want CHECKOUT_CALENDAR_NOT_COVERED", err, reasonOf(err))
	}
	if len(repo.insertedOrders) != 0 || len(repo.publishedEvents) != 0 {
		t.Fatalf("uncovered calendar must not write orders: orders=%d events=%d", len(repo.insertedOrders), len(repo.publishedEvents))
	}
}

func TestAKeyWhoseRequestHashWasRemovedIsAConflictAndCreatesNoOrder(t *testing.T) {
	in := model.ConfirmCheckoutInput{
		Owner:          model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1001)},
		IdempotencyKey: "idem-purged",
		Items:          []model.CheckoutItemInput{{SkuID: ids.New[ids.SkuID](uuid.NewV7), Quantity: 1, ExpectedUnitPrice: 250, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    postaladdr.Address{RegionCode: "TW", PostalCode: "106", AdministrativeArea: "63000", Locality: "63000030", Lines: []string{"信義路 1 號"}},
		StoreSelections: []model.ConfirmStoreSelection{
			{StoreID: idfixture.Store(201), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD"},
		},
	}
	r := newFakeRepo()
	r.checkoutsByKey[keyFor(idfixture.Buyer(101), "idem-purged")] = store.OrderingCheckout{ID: ids.New[ids.CheckoutID](uuid.NewV7), BuyerID: idfixture.Buyer(101), IdempotencyKey: "idem-purged"}
	cat, buyers := &fakeCatalog{}, &fakeBuyers{}
	svc := newTestServiceWithRepo(t, buildCalendar(t, 2026, 2027), buyers, fakeStores{quote: sampleShippingQuote()}, cat, fakeCoupon{}, &fakeCart{}, r, time.Date(2027, 7, 1, 8, 0, 0, 0, time.UTC))
	if _, err := svc.Confirm(context.Background(), in); reasonOf(err) != apperr.ReasonIdempotencyKeyReused {
		t.Fatalf("err = %v", err)
	}
	if buyers.lockCalls != 0 || cat.deductCalls != 0 {
		t.Fatalf("a new order was attempted: lock=%d deduct=%d", buyers.lockCalls, cat.deductCalls)
	}
}

func TestARestrictedBuyerCanReplayACheckoutButNotStartOne(t *testing.T) {
	t.Parallel()
	skuID := ids.New[ids.SkuID](uuid.NewV7)
	in := model.ConfirmCheckoutInput{
		Owner:          model.Owner{BuyerID: idfixture.Buyer(101), AccountID: idfixture.Account(1)},
		IdempotencyKey: "idem-restricted",
		Items:          []model.CheckoutItemInput{{SkuID: skuID, Quantity: 1, ExpectedUnitPrice: 250, ExpectedCurrency: "TWD"}},
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    validTWDest(),
		StoreSelections: []model.ConfirmStoreSelection{{
			StoreID: idfixture.Store(201), ShippingOptionHandle: oid(10).String(), ExpectedShippingFee: 80, ExpectedShippingCurrency: "TWD",
		}},
	}
	normIn, _, _, err := normalizeAndValidateConfirm(uitext.ZhTW, in)
	if err != nil {
		t.Fatal(err)
	}
	checkoutID := ids.New[ids.CheckoutID](uuid.NewV7)
	r := newFakeRepo()
	r.checkoutsByKey[keyFor(idfixture.Buyer(101), "idem-restricted")] = store.OrderingCheckout{ID: checkoutID, BuyerID: idfixture.Buyer(101), IdempotencyKey: "idem-restricted", RequestHash: hashConfirmRequest(normIn)}
	r.ordersByCheckoutID[checkoutID] = []store.ListOrdersByCheckoutIDRow{{ID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: "20261227-FIRST", StoreID: idfixture.Store(201), Currency: "TWD"}}
	buyers := &fakeBuyers{restricted: apperr.DeveloperOnly(apperr.KindPermissionDenied, "restricted").WithReason(apperr.ReasonBuyerRestricted)}
	cat := &fakeCatalog{snaps: map[ids.SkuID]catalog.SkuSnapshot{skuID: sampleSnap(skuID, ids.New[ids.ProductID](uuid.NewV7), idfixture.Store(201), 250, 5)}}
	svc := newTestServiceWithRepo(t, buildCalendar(t, 2026, 2027), buyers, fakeStores{quote: sampleShippingQuote()}, cat, fakeCoupon{}, &fakeCart{}, r, time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC))

	replayed, err := svc.Confirm(context.Background(), in)
	if err != nil || len(replayed.Orders) != 1 || replayed.Orders[0].OrderNo != "20261227-FIRST" || buyers.restrictionCalls != 0 {
		t.Fatalf("受限買家重送要回原結果：%+v, %v, 查限制 %d 次", replayed, err, buyers.restrictionCalls)
	}

	next := in
	next.IdempotencyKey = "idem-restricted-new"
	_, err = svc.Confirm(context.Background(), next)
	if apperr.KindOf(err) != apperr.KindPermissionDenied || reasonOf(err) != apperr.ReasonBuyerRestricted {
		t.Fatalf("受限買家的新下單要回 BUYER_RESTRICTED：%v", err)
	}
	if cat.deductCalls != 0 || len(r.insertedOrders) != 0 {
		t.Fatalf("被拒的下單扣了 %d 次庫存、寫了 %d 張訂單", cat.deductCalls, len(r.insertedOrders))
	}
}

func optionOID(n int) ids.ShippingOptionID { return ids.From[ids.ShippingOptionID](oid(n)) }

func profileOID(n int) ids.ShippingProfileID { return ids.From[ids.ShippingProfileID](oid(n)) }

func oid(n int) uuid.UUID { return uuid.UUID{6: 0x70, 8: 0x80, 15: byte(n)} }
