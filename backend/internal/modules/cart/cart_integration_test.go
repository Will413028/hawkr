//go:build integration

package cart_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

var accountA = idfixture.Account(9001)

var (
	buyerA   = idfixture.Buyer(101)
	buyerB   = idfixture.Buyer(102)
	storeX   = idfixture.Store(11)
	storeY   = idfixture.Store(12)
	storeOwn = idfixture.Store(13)
)

var ownerA = cart.Owner{BuyerID: buyerA, AccountID: accountA}

type fakeCatalog struct {
	mu    sync.Mutex
	skus  map[ids.SkuID]catalog.SkuSnapshot
	fails error
}

func (c *fakeCatalog) SkuCartInfo(_ context.Context, skuIDs []ids.SkuID) (map[ids.SkuID]catalog.SkuSnapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fails != nil {
		return nil, c.fails
	}
	out := map[ids.SkuID]catalog.SkuSnapshot{}
	for _, id := range skuIDs {
		if s, ok := c.skus[id]; ok {
			out[id] = s
		}
	}
	return out, nil
}

type fakeBuyers struct {
	mu       sync.Mutex
	defaults map[ids.BuyerID]buyer.Address
	accounts map[uuid.UUID]ids.AccountID
	closed   map[uuid.UUID]bool
	after    func()
}

func (b *fakeBuyers) AccountIDByBuyerID(_ context.Context, buyerID ids.BuyerID) (ids.AccountID, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if account, ok := b.accounts[buyerID.UUID()]; ok {
		return account, nil
	}
	return idfixture.Account(idfixture.Number(idfixture.Offset(buyerID.UUID(), int64(5000)))), nil
}

func (b *fakeBuyers) RequireNotClosed(_ context.Context, buyerID ids.BuyerID) error {
	b.mu.Lock()
	closed, hook := b.closed[buyerID.UUID()], b.after
	b.after = nil
	b.mu.Unlock()
	if closed {
		return apperr.DeveloperOnly(apperr.KindNotFound, "buyer closed")
	}
	if hook != nil {
		hook()
	}
	return nil
}

type recorder struct {
	mu   sync.Mutex
	args []river.JobArgs
}

func (r *recorder) Enqueue(_ context.Context, args river.JobArgs, _ *river.InsertOpts) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.args = append(r.args, args)
	return nil
}

func (b *fakeBuyers) DefaultAddress(_ context.Context, buyerID ids.BuyerID) (buyer.Address, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	a, ok := b.defaults[buyerID]
	return a, ok, nil
}

func (b *fakeBuyers) setDefault(buyerID ids.BuyerID, a *buyer.Address) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if a == nil {
		delete(b.defaults, buyerID)
		return
	}
	b.defaults[buyerID] = *a
}

func townAddress(locality string) *buyer.Address {
	return &buyer.Address{IsDefault: true, Postal: postaladdr.Address{RegionCode: "TW", PostalCode: "106", AdministrativeArea: "63000", Locality: locality, Lines: []string{"信義路 1 號"}}}
}

type fakeOption struct {
	handle string
	name   string
	rate   shipping.Rate
}

type fakeStores struct {
	own    map[ids.AccountID][]ids.StoreID
	fees   map[ids.StoreID][]fakeOption
	served map[ids.StoreID]string
}

func (s *fakeStores) StoreIDsByAccount(_ context.Context, accountID ids.AccountID) ([]ids.StoreID, error) {
	return s.own[accountID], nil
}

func (s *fakeStores) QuoteStoreShippingFee(ctx context.Context, storeID ids.StoreID, lines []shipping.ShippingQuoteLine, dest postaladdr.Address) (shipping.ShippingQuote, error) {
	options, ok := s.fees[storeID]
	if !ok {
		return shipping.ShippingQuote{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "not configured").WithReason(apperr.ReasonShippingFeeNotConfigured)
	}
	if only, restricted := s.served[storeID]; restricted && dest.Locality != only {
		return shipping.ShippingQuote{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "not served").WithReason(apperr.ReasonDestinationNotServed)
	}
	var quantity int32
	var subtotal int64
	for _, l := range lines {
		quantity += l.Quantity
		subtotal += l.Subtotal
	}
	out := shipping.ShippingQuote{Currency: "TWD"}
	for _, o := range options {
		q, err := shipping.QuoteShippingRate(uitext.LocaleFrom(ctx), o.rate, quantity, subtotal)
		if err != nil {
			return shipping.ShippingQuote{}, err
		}
		out.Options = append(out.Options, shipping.ShippingOptionQuote{Handle: o.handle, Name: o.name, Fee: q.Fee, Combined: o.handle == shipping.CombinedOptionHandle})
	}
	return out, nil
}

type fixture struct {
	t       *testing.T
	db      *db.DB
	catalog *fakeCatalog
	stores  *fakeStores
	buyers  *fakeBuyers
	jobs    *recorder
	m       *cart.Module
	clock   time.Time
	mu      sync.Mutex
}

func setup(t *testing.T) *fixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "cart", Dir: cart.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
	))
	f := &fixture{
		t:       t,
		db:      d,
		catalog: &fakeCatalog{skus: map[ids.SkuID]catalog.SkuSnapshot{}},
		stores: &fakeStores{
			own:  map[ids.AccountID][]ids.StoreID{accountA: {storeOwn}},
			fees: map[ids.StoreID][]fakeOption{storeX: {{handle: handleOf(4), name: "標準運費", rate: shipping.Rate{Kind: shipping.RateFlat, Currency: "TWD", Amount: 60, FreeShippingThreshold: ptr(int64(500))}}}},
		},
		buyers: &fakeBuyers{defaults: map[ids.BuyerID]buyer.Address{buyerA: *townAddress("63000010")}, accounts: map[uuid.UUID]ids.AccountID{}, closed: map[uuid.UUID]bool{}},
		jobs:   &recorder{},
		clock:  time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC),
	}
	p := cart.PortsOf(cart.Deps{Preservation: preservation.New(preservation.Deps{DB: d, Now: f.now}), DB: d, Now: f.now})
	p.BuyerAccounts = partyfixture.Each(f.buyers.AccountIDByBuyerID, noStoreAccount).Buyers
	p.Catalog, p.Stores, p.Shipping, p.Buyers, p.Jobs = f.catalog, f.stores, f.stores, f.buyers, f.jobs
	f.m = cart.NewForTest(p)
	return f
}

func ptr[T any](v T) *T { return &v }

func (f *fixture) now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clock = f.clock.Add(time.Second)
	return f.clock
}

func (f *fixture) sku(storeID ids.StoreID, price int64, stock int32) ids.SkuID {
	id := ids.New[ids.SkuID](uuid.New)
	f.catalog.mu.Lock()
	defer f.catalog.mu.Unlock()
	f.catalog.skus[id] = catalog.SkuSnapshot{SkuID: id, ProductID: ids.New[ids.ProductID](uuid.New), StoreID: storeID, ProductTitle: "p-" + strconv.Itoa(len(f.catalog.skus)), Price: price, StockQty: stock, Status: catalog.StatusActive, Active: true, Public: true}
	return id
}

func (f *fixture) setSku(id ids.SkuID, edit func(*catalog.SkuSnapshot)) {
	f.catalog.mu.Lock()
	defer f.catalog.mu.Unlock()
	s := f.catalog.skus[id]
	edit(&s)
	f.catalog.skus[id] = s
}

func (f *fixture) add(owner cart.Owner, id ids.SkuID, qty int32) {
	f.t.Helper()
	if _, err := f.m.AddItem(context.Background(), owner, id, qty); err != nil {
		f.t.Fatalf("AddItem: %v", err)
	}
}

func (f *fixture) hasCart(buyerID ids.BuyerID) bool {
	f.t.Helper()
	var ok bool
	if err := f.db.Pool().QueryRow(context.Background(), "SELECT EXISTS (SELECT 1 FROM cart.carts WHERE buyer_id = $1)", buyerID).Scan(&ok); err != nil {
		f.t.Fatal(err)
	}
	return ok
}

func (f *fixture) lines(buyerID ids.BuyerID) map[ids.SkuID]int32 {
	f.t.Helper()
	rows, err := f.db.Pool().Query(context.Background(), "SELECT sku_id, quantity FROM cart.cart_lines WHERE buyer_id = $1", buyerID)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	out := map[ids.SkuID]int32{}
	for rows.Next() {
		var id ids.SkuID
		var q int32
		if err := rows.Scan(&id, &q); err != nil {
			f.t.Fatal(err)
		}
		out[id] = q
	}
	if err := rows.Err(); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func wantErr(t *testing.T, err error, kind apperr.Kind, reason apperr.Reason) {
	t.Helper()
	_ = appErr(t, err, kind, reason)
}

func appErr(t *testing.T, err error, kind apperr.Kind, reason apperr.Reason) *apperr.Error {
	t.Helper()
	var e *apperr.Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want apperr %v", err, kind)
	}
	if e.Kind() != kind || e.Reason != reason {
		t.Fatalf("err = %v (kind %v, reason %q), want kind %v reason %q", err, e.Kind(), e.Reason, kind, reason)
	}
	return e
}

func TestAddItemSumsQuantityAndCapsALineAt99(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id := f.sku(storeX, 100, 500)
	f.add(ownerA, id, 60)
	f.add(ownerA, id, 39)
	if got := f.lines(buyerA)[id]; got != 99 {
		t.Fatalf("quantity = %d, want 99", got)
	}
	_, err := f.m.AddItem(context.Background(), ownerA, id, 1)
	e := appErr(t, err, apperr.KindFailedPrecondition, apperr.Reason{})
	if errsentence.Of(e) == "" {
		t.Fatal("over-99 error has no sentence")
	}
	if got := f.lines(buyerA)[id]; got != 99 {
		t.Fatalf("quantity after rejected add = %d, want 99", got)
	}
	for _, q := range []int32{0, -1, 100} {
		_, err := f.m.AddItem(context.Background(), ownerA, id, q)
		wantErr(t, err, apperr.KindInvalidInput, apperr.Reason{})
		_, err = f.m.SetItemQuantity(context.Background(), ownerA, id, q)
		wantErr(t, err, apperr.KindInvalidInput, apperr.Reason{})
	}
}

func TestAddItemRejectsTheHundredAndFirstLineButAcceptsMoreOfAnExistingOne(t *testing.T) {
	t.Parallel()
	f := setup(t)
	const limit = 100
	var first ids.SkuID
	for i := range limit {
		id := f.sku(storeX, 10, 50)
		if i == 0 {
			first = id
		}
		f.add(ownerA, id, 1)
	}
	_, err := f.m.AddItem(context.Background(), ownerA, f.sku(storeX, 10, 50), 1)
	if e := appErr(t, err, apperr.KindFailedPrecondition, apperr.ReasonCartLineLimitReached); e.Metadata["max"] != strconv.Itoa(cart.MaxLines) {
		t.Fatalf("line limit metadata = %v, want max %d", e.Metadata, cart.MaxLines)
	}
	f.add(ownerA, first, 1)
	got := f.lines(buyerA)
	if len(got) != limit || got[first] != 2 {
		t.Fatalf("lines = %d, first = %d; want %d lines and first = 2", len(got), got[first], limit)
	}
}

func TestConcurrentAddsOfDifferentSkusStayWithinTheLineLimit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	for range cart.MaxLines - 1 {
		f.add(ownerA, f.sku(storeX, 10, 50), 1)
	}
	const racers = 8
	skuIDs := make([]ids.SkuID, racers)
	for i := range skuIDs {
		skuIDs[i] = f.sku(storeX, 10, 50)
	}
	var wg sync.WaitGroup
	errs := make([]error, racers)
	start := make(chan struct{})
	for i, id := range skuIDs {
		wg.Go(func() {
			<-start
			_, errs[i] = f.m.AddItem(context.Background(), ownerA, id, 1)
		})
	}
	close(start)
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		wantErr(t, err, apperr.KindFailedPrecondition, apperr.ReasonCartLineLimitReached)
	}
	if n := len(f.lines(buyerA)); ok != 1 || n != cart.MaxLines {
		t.Fatalf("successful adds = %d, lines = %d; want 1 and %d", ok, n, cart.MaxLines)
	}
}

func TestConcurrentAddsOfTheSameSkuSumEveryQuantity(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id := f.sku(storeX, 10, 500)
	const racers = 10
	var wg sync.WaitGroup
	errs := make([]error, racers)
	start := make(chan struct{})
	for i := range racers {
		wg.Go(func() {
			<-start
			_, errs[i] = f.m.AddItem(context.Background(), ownerA, id, 3)
		})
	}
	close(start)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatalf("AddItem: %v", err)
		}
	}
	if got := f.lines(buyerA)[id]; got != racers*3 {
		t.Fatalf("quantity = %d, want %d", got, racers*3)
	}
}

func TestWritesCheckPurchasabilityAndStockAgainstTheCatalog(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()

	_, err := f.m.AddItem(ctx, ownerA, ids.New[ids.SkuID](uuid.New), 1)
	wantErr(t, err, apperr.KindNotFound, apperr.Reason{})

	hidden := f.sku(storeX, 10, 50)
	f.setSku(hidden, func(s *catalog.SkuSnapshot) { s.Active = false })
	_, err = f.m.AddItem(ctx, ownerA, hidden, 1)
	wantErr(t, err, apperr.KindFailedPrecondition, apperr.ReasonProductNotPurchasable)

	hiddenSoldOut := f.sku(storeX, 10, 0)
	f.setSku(hiddenSoldOut, func(s *catalog.SkuSnapshot) { s.Active = false })
	_, err = f.m.AddItem(ctx, ownerA, hiddenSoldOut, 1)
	wantErr(t, err, apperr.KindFailedPrecondition, apperr.ReasonProductNotPurchasable)

	soldOut := f.sku(storeX, 10, 0)
	_, err = f.m.AddItem(ctx, ownerA, soldOut, 1)
	if e := appErr(t, err, apperr.KindFailedPrecondition, apperr.ReasonOutOfStock); len(e.Metadata) != 0 {
		t.Fatalf("out of stock metadata = %v, want none", e.Metadata)
	}

	few := f.sku(storeX, 10, 5)
	f.add(ownerA, few, 3)
	_, err = f.m.AddItem(ctx, ownerA, few, 3)
	if e := appErr(t, err, apperr.KindFailedPrecondition, apperr.ReasonInsufficientStock); e.Metadata["availableQuantity"] != "5" {
		t.Fatalf("insufficient stock metadata = %v, want availableQuantity 5", e.Metadata)
	}
	_, err = f.m.SetItemQuantity(ctx, ownerA, few, 6)
	if e := appErr(t, err, apperr.KindFailedPrecondition, apperr.ReasonInsufficientStock); e.Metadata["availableQuantity"] != "5" {
		t.Fatalf("set quantity metadata = %v, want availableQuantity 5", e.Metadata)
	}
	if _, err := f.m.SetItemQuantity(ctx, ownerA, few, 5); err != nil {
		t.Fatal(err)
	}
	if got := f.lines(buyerA); len(got) != 1 || got[few] != 5 {
		t.Fatalf("lines = %v, want only %v = 5", got, few)
	}

	_, err = f.m.SetItemQuantity(ctx, ownerA, f.sku(storeX, 10, 5), 1)
	wantErr(t, err, apperr.KindNotFound, apperr.Reason{})
}

func TestAddingASkuOfANonPublicProductLooksMissing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, missing := f.m.AddItem(ctx, ownerA, ids.New[ids.SkuID](uuid.New), 1)
	wantErr(t, missing, apperr.KindNotFound, apperr.Reason{})
	for name, storeID := range map[string]ids.StoreID{"別人的店": storeX, "自己的店": storeOwn} {
		unlisted := f.sku(storeID, 10, 50)
		f.setSku(unlisted, func(s *catalog.SkuSnapshot) { s.Active, s.Public = false, false })
		_, err := f.m.AddItem(ctx, ownerA, unlisted, 1)
		if err == nil || err.Error() != missing.Error() {
			t.Errorf("%s的非公開商品要和不存在相同：%v，不存在是 %v", name, err, missing)
		}
	}

	carted := f.sku(storeX, 10, 50)
	f.add(ownerA, carted, 1)
	f.setSku(carted, func(s *catalog.SkuSnapshot) { s.Active, s.Public = false, false })
	_, err := f.m.AddItem(ctx, ownerA, carted, 1)
	wantErr(t, err, apperr.KindFailedPrecondition, apperr.ReasonProductNotPurchasable)
}

func TestBuyersCannotAddTheirOwnStoresProducts(t *testing.T) {
	t.Parallel()
	f := setup(t)
	own := f.sku(storeOwn, 10, 50)
	_, err := f.m.AddItem(context.Background(), ownerA, own, 1)
	if e := appErr(t, err, apperr.KindFailedPrecondition, apperr.Reason{}); errsentence.Of(e) == "" {
		t.Fatal("own store error has no sentence")
	}
	if got := f.lines(buyerA); len(got) != 0 {
		t.Fatalf("lines = %v, want none", got)
	}
	f.add(cart.Owner{BuyerID: buyerB, AccountID: idfixture.Account(9002)}, own, 1)
}

func TestGetCartGroupsByStoreAndShowsDeletedSkusAsNotPurchasableInTheirStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	x1 := f.sku(storeX, 200, 50)
	y1 := f.sku(storeY, 30, 120)
	x2 := f.sku(storeX, 100, 1)
	hidden := f.sku(storeX, 10, 5)
	discontinued := f.sku(storeX, 10, 50)
	deleted := f.sku(storeY, 10, 50)
	f.add(ownerA, x1, 2)
	f.add(ownerA, y1, 1)
	f.add(ownerA, x2, 1)
	f.add(ownerA, hidden, 1)
	f.add(ownerA, discontinued, 1)
	f.add(ownerA, deleted, 1)
	f.setSku(x2, func(s *catalog.SkuSnapshot) { s.StockQty = 0 })
	f.setSku(hidden, func(s *catalog.SkuSnapshot) { s.Active = false })
	f.setSku(discontinued, func(s *catalog.SkuSnapshot) { s.Status = catalog.StatusArchived })
	f.setSku(deleted, func(s *catalog.SkuSnapshot) {
		s.Deleted = true
		s.Active = false
	})
	c, err := f.m.Cart(context.Background(), buyerA, []ids.SkuID{x1, x2, y1, deleted, ids.New[ids.SkuID](uuid.New)})
	if err != nil {
		t.Fatal(err)
	}
	if c.TotalQuantity != 7 || len(c.Groups) != 2 {
		t.Fatalf("total = %d, groups = %d; want 7 and 2", c.TotalQuantity, len(c.Groups))
	}
	x, y := c.Groups[0], c.Groups[1]
	if x.StoreID != storeX || len(x.Lines) != 4 || x.Lines[0].SkuID != x1 || x.Lines[1].SkuID != x2 || x.Lines[2].SkuID != hidden || x.Lines[3].SkuID != discontinued {
		t.Fatalf("store X group = %+v", x)
	}
	if x.Lines[1].Purchase.Status != catalog.PurchaseOutOfStock || x.Lines[0].Purchase.Status != catalog.PurchaseOK {
		t.Fatalf("store X statuses = %v, %v", x.Lines[0].Purchase, x.Lines[1].Purchase)
	}
	if x.Lines[0].MaxQuantity != 50 || x.Lines[0].MaxQuantityMessage == nil || x.Lines[0].MaxQuantityMessage.String() != "這個商品規格目前只剩 50 件" {
		t.Fatalf("stock-bound quantity = %d, message = %+v; want 50 and stock sentence", x.Lines[0].MaxQuantity, x.Lines[0].MaxQuantityMessage)
	}
	if x.Lines[1].MaxQuantity != 0 || x.Lines[1].MaxQuantityMessage != nil {
		t.Fatalf("out-of-stock quantity = %d, message = %+v; want 0 and no message", x.Lines[1].MaxQuantity, x.Lines[1].MaxQuantityMessage)
	}
	if x.Lines[2].Purchase.Status != catalog.PurchaseNotPurchasable || x.Lines[2].MaxQuantity != 0 || x.Lines[2].MaxQuantityMessage != nil {
		t.Fatalf("hidden line = %+v; want not purchasable, 0 and no message", x.Lines[2])
	}
	if x.Lines[3].Purchase.Status != catalog.PurchaseNotPurchasable || x.Lines[3].MaxQuantity != 0 || x.Lines[3].MaxQuantityMessage != nil {
		t.Fatalf("discontinued line = %+v; want not purchasable, 0 and no message", x.Lines[3])
	}
	if x.SelectedSubtotal != 400 || x.ShippingFee == nil || x.ShippingFee.State != cart.ShippingFeeAmount || x.ShippingFee.Fee != 60 {
		t.Fatalf("store X subtotal = %d, fee = %+v; want 400 and configured 60", x.SelectedSubtotal, x.ShippingFee)
	}
	if y.StoreID != storeY || y.SelectedSubtotal != 30 || y.ShippingFee == nil || y.ShippingFee.State != cart.ShippingFeeNotConfigured {
		t.Fatalf("store Y group = %+v, fee = %+v; want subtotal 30 and fee not configured", y, y.ShippingFee)
	}
	if y.Lines[0].MaxQuantity != 99 || y.Lines[0].MaxQuantityMessage == nil || y.Lines[0].MaxQuantityMessage.String() != "同一個規格在購物車裡最多 99 件" {
		t.Fatalf("cap-bound quantity = %d, message = %+v; want 99 and cap sentence", y.Lines[0].MaxQuantity, y.Lines[0].MaxQuantityMessage)
	}
	if len(y.Lines) != 2 || y.Lines[1].SkuID != deleted {
		t.Fatalf("store Y lines = %+v; want y1 then the deleted sku", y.Lines)
	}
	if gone := y.Lines[1]; gone.Sku != nil || gone.Purchase.Status != catalog.PurchaseNotPurchasable || gone.MaxQuantity != 0 || gone.MaxQuantityMessage != nil {
		t.Fatalf("deleted sku line = %+v; want no sku details, not purchasable, 0 and no message", gone)
	}

	free, err := f.m.Cart(context.Background(), buyerA, []ids.SkuID{x1, x1})
	if err != nil {
		t.Fatal(err)
	}
	if g := free.Groups[0]; g.SelectedSubtotal != 400 || g.ShippingFee.Fee != 60 {
		t.Fatalf("duplicate selection group = %+v", g)
	}
	f.setSku(x1, func(s *catalog.SkuSnapshot) { s.Price = 300 })
	free, err = f.m.Cart(context.Background(), buyerA, []ids.SkuID{x1})
	if err != nil {
		t.Fatal(err)
	}
	if g := free.Groups[0]; g.SelectedSubtotal != 600 || g.ShippingFee.Fee != 0 {
		t.Fatalf("free shipping group = %+v, fee = %+v; want 600 and fee 0", g, g.ShippingFee)
	}
	if free.Groups[1].ShippingFee != nil {
		t.Fatal("unselected store has a shipping preview")
	}
}

func TestCartPreviewQuotesTheDefaultAddress(t *testing.T) {
	f := setup(t)
	f.stores.served = map[ids.StoreID]string{storeX: "63000010"}
	sku := f.sku(storeX, 200, 50)
	if _, err := f.m.AddItem(context.Background(), ownerA, sku, 2); err != nil {
		t.Fatal(err)
	}
	selected := []ids.SkuID{sku}
	get := func() cart.Cart {
		c, err := f.m.Cart(context.Background(), buyerA, selected)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := get()
	if d := c.ShippingDestination; d == nil || d.RegionCode != "TW" || d.AdministrativeArea != "63000" || d.Locality != "63000010" {
		t.Fatalf("destination = %+v; want the default address area", c.ShippingDestination)
	}
	if p := *c.Groups[0].ShippingFee; p.State != cart.ShippingFeeAmount || p.Fee != 60 {
		t.Fatalf("served default address preview = %+v; want amount 60", p)
	}
	f.buyers.setDefault(buyerA, townAddress("63000020"))
	if p := *get().Groups[0].ShippingFee; p.State != cart.ShippingFeeNotServed || p.Fee != 0 {
		t.Fatalf("unserved default address preview = %+v; want not served", p)
	}
	f.buyers.setDefault(buyerA, nil)
	c = get()
	if c.ShippingDestination != nil {
		t.Fatalf("destination = %+v; want none without a default address", c.ShippingDestination)
	}
	if p := *c.Groups[0].ShippingFee; p.State != cart.ShippingFeeAddressRequired || p.Fee != 0 {
		t.Fatalf("preview without default address = %+v; want address required", p)
	}
	none, err := f.m.Cart(context.Background(), buyerA, nil)
	if err != nil {
		t.Fatal(err)
	}
	if none.Groups[0].ShippingFee != nil {
		t.Fatal("unselected store has a shipping preview")
	}
}

func TestGetCartInsufficientStockLineOmitsMaxQuantityMessage(t *testing.T) {
	t.Parallel()
	f := setup(t)
	sku := f.sku(storeX, 100, 5)
	f.add(ownerA, sku, 5)
	f.setSku(sku, func(s *catalog.SkuSnapshot) { s.StockQty = 3 })

	c, err := f.m.Cart(context.Background(), buyerA, nil)
	if err != nil {
		t.Fatal(err)
	}
	line := c.Groups[0].Lines[0]
	if line.Purchase.Status != catalog.PurchaseInsufficientStock || line.MaxQuantity != 3 || line.MaxQuantityMessage != nil {
		t.Fatalf("line = %+v; want insufficient stock, max 3 and no max message", line)
	}
}

func TestGetCartFailsWhenTheCatalogCannotBeRead(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.add(ownerA, f.sku(storeX, 10, 5), 1)
	f.catalog.mu.Lock()
	f.catalog.fails = errors.New("catalog down")
	f.catalog.mu.Unlock()
	if _, err := f.m.Cart(context.Background(), buyerA, nil); err == nil {
		t.Fatal("Cart succeeded while the catalog failed")
	}
}

func TestRemoveItemsIgnoresUnknownSkusAndRejectsAnEmptyList(t *testing.T) {
	t.Parallel()
	f := setup(t)
	keep, drop := f.sku(storeX, 10, 5), f.sku(storeX, 10, 5)
	f.add(ownerA, keep, 1)
	f.add(ownerA, drop, 1)
	if _, err := f.m.RemoveItems(context.Background(), buyerA, []ids.SkuID{drop, ids.New[ids.SkuID](uuid.New)}); err != nil {
		t.Fatal(err)
	}
	if got := f.lines(buyerA); len(got) != 1 || got[keep] != 1 {
		t.Fatalf("lines = %v, want only keep", got)
	}
	_, err := f.m.RemoveItems(context.Background(), buyerA, nil)
	wantErr(t, err, apperr.KindInvalidInput, apperr.Reason{})
}

func TestRemovePurchasedSubtractsTheBoughtQuantityOnlyInTheCallersTransaction(t *testing.T) {
	t.Parallel()
	f := setup(t)
	all, more, less, gone, untouched := f.sku(storeX, 10, 50), f.sku(storeX, 10, 50), f.sku(storeX, 10, 50), f.sku(storeY, 10, 50), f.sku(storeY, 10, 50)
	f.add(ownerA, all, 2)
	f.add(ownerA, more, 5)
	f.add(ownerA, less, 1)
	f.add(ownerA, untouched, 4)
	f.add(cart.Owner{BuyerID: buyerB, AccountID: idfixture.Account(9002)}, all, 2)
	ctx := context.Background()
	bought := []cart.Purchased{{SkuID: all, Quantity: 2}, {SkuID: more, Quantity: 1}, {SkuID: more, Quantity: 1}, {SkuID: less, Quantity: 2}, {SkuID: gone, Quantity: 1}}

	if err := f.m.RemovePurchased(ctx, buyerA, bought); err == nil {
		t.Fatal("RemovePurchased outside a transaction succeeded")
	}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return f.m.RemovePurchased(ctx, buyerA, []cart.Purchased{{SkuID: all, Quantity: 0}})
	}); err == nil {
		t.Fatal("RemovePurchased accepted a zero quantity")
	}
	rollback := errors.New("order failed")
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		if err := f.m.RemovePurchased(ctx, buyerA, bought); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("InTx = %v", err)
	}
	if got := f.lines(buyerA); len(got) != 4 || got[more] != 5 {
		t.Fatalf("lines after rollback = %v, want all 4 unchanged", got)
	}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return f.m.RemovePurchased(ctx, buyerA, bought)
	}); err != nil {
		t.Fatal(err)
	}
	got := f.lines(buyerA)
	want := map[ids.SkuID]int32{more: 3, untouched: 4}
	if len(got) != len(want) || got[more] != 3 || got[untouched] != 4 {
		t.Fatalf("lines after commit = %v, want %v", got, want)
	}
	if b := f.lines(buyerB); b[all] != 2 {
		t.Fatalf("other buyer's lines = %v, want untouched", b)
	}
}

func TestSetQuantityOnAMissingLineIsNotFoundBeforeAnyOtherCheck(t *testing.T) {
	t.Parallel()
	f := setup(t)
	own := f.sku(storeOwn, 10, 50)
	f.add(ownerA, f.sku(storeX, 10, 50), 1)
	_, err := f.m.SetItemQuantity(context.Background(), ownerA, own, 1)
	wantErr(t, err, apperr.KindNotFound, apperr.Reason{})
	f.catalog.mu.Lock()
	f.catalog.fails = errors.New("catalog down")
	f.catalog.mu.Unlock()
	_, err = f.m.SetItemQuantity(context.Background(), ownerA, ids.New[ids.SkuID](uuid.New), 1)
	wantErr(t, err, apperr.KindNotFound, apperr.Reason{})
}

func TestEveryWritePathWaitsForTheBuyerLock(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id := f.sku(storeX, 10, 50)
	writes := map[string]func(context.Context) error{
		"add": func(ctx context.Context) error { _, err := f.m.AddItem(ctx, ownerA, id, 1); return err },
		"set": func(ctx context.Context) error { _, err := f.m.SetItemQuantity(ctx, ownerA, id, 2); return err },
		"remove": func(ctx context.Context) error {
			_, err := f.m.RemoveItems(ctx, buyerA, []ids.SkuID{id})
			return err
		},
		"purchased": func(ctx context.Context) error {
			return f.db.InTx(ctx, func(ctx context.Context) error {
				return f.m.RemovePurchased(ctx, buyerA, []cart.Purchased{{SkuID: id, Quantity: 1}})
			})
		},
		"erase": func(ctx context.Context) error { return f.m.Purge(ctx, buyerA) },
	}
	for name, write := range writes {
		f.add(ownerA, id, 1)
		ctx := context.Background()
		holder, err := f.db.Pool().Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := holder.Exec(ctx, "SELECT 1 FROM cart.carts WHERE buyer_id = $1 FOR UPDATE", buyerA); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- write(ctx) }()
		waited, early := false, false
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			var n int
			if err := f.db.Pool().QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n > 0 {
				waited = true
				if _, err := holder.Exec(ctx, "SELECT 1 FROM cart.cart_lines WHERE buyer_id = $1 FOR UPDATE NOWAIT", buyerA); err != nil {
					_ = holder.Rollback(ctx)
					t.Fatalf("%s changed lines before taking the buyer lock: %v, then %v", name, err, <-done)
				}
				break
			}
			select {
			case err := <-done:
				early = true
				done <- err
			case <-time.After(10 * time.Millisecond):
			}
			if early {
				break
			}
		}
		if err := holder.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		if early {
			t.Fatalf("%s finished while the buyer lock was held", name)
		}
		if err := <-done; err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !waited {
			t.Fatalf("%s never waited for the buyer lock", name)
		}
	}
}

func TestGetCartFailsWhenALineReferencesASkuCatalogDoesNotKnow(t *testing.T) {
	t.Parallel()
	f := setup(t)
	kept, gone := f.sku(storeX, 10, 50), f.sku(storeY, 10, 50)
	f.add(ownerA, kept, 1)
	f.add(ownerA, gone, 1)
	f.catalog.mu.Lock()
	delete(f.catalog.skus, gone)
	f.catalog.mu.Unlock()

	_, err := f.m.Cart(context.Background(), buyerA, nil)
	var appErr *apperr.Error
	if err == nil || errors.As(err, &appErr) {
		t.Fatalf("err = %v; want an internal error, not a client-facing one", err)
	}
}

func TestExpireDeletesWholeCartsUntouchedForNinetyDaysOnly(t *testing.T) {
	t.Parallel()
	f := setup(t)
	old, fresh, touched := f.sku(storeX, 10, 50), f.sku(storeX, 10, 50), f.sku(storeY, 10, 50)
	ownerB := cart.Owner{BuyerID: buyerB, AccountID: idfixture.OffsetAccount(accountA, 1)}
	f.add(ownerA, old, 1)
	f.add(ownerB, touched, 1)
	f.clock = f.clock.Add(cart.ExpireAfter - time.Hour)
	f.add(ownerB, fresh, 1)
	f.clock = f.clock.Add(2 * time.Hour)

	n, err := f.m.Expire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || len(f.lines(buyerA)) != 0 {
		t.Fatalf("expired = %d, buyer A lines = %v; want 1 and none", n, f.lines(buyerA))
	}
	if got := f.lines(buyerB); len(got) != 2 {
		t.Fatalf("buyer B lines = %v; want both kept because one changed within 90 days", got)
	}

	f.clock = f.clock.Add(cart.ExpireAfter)
	if n, err := f.m.Expire(context.Background()); err != nil || n != 1 || len(f.lines(buyerB)) != 0 {
		t.Fatalf("second run expired = %d, err = %v, buyer B lines = %v; want 1, nil and none", n, err, f.lines(buyerB))
	}
}

func TestExpireSkipsACartBeingChangedAndKeepsItOnceTheChangeCommits(t *testing.T) {
	t.Parallel()
	f := setup(t)
	a, b := f.sku(storeX, 10, 50), f.sku(storeX, 10, 50)
	f.add(ownerA, a, 1)
	f.add(ownerA, b, 1)
	f.clock = f.clock.Add(cart.ExpireAfter + time.Hour)
	ctx := context.Background()
	holder, err := f.db.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if _, err := holder.Exec(ctx, "UPDATE cart.carts SET updated_at = $1 WHERE buyer_id = $2", f.clock, buyerA); err != nil {
		t.Fatal(err)
	}
	expireCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	n, err := f.m.Expire(expireCtx)
	if err != nil {
		t.Fatalf("expire did not skip the locked cart: %v", err)
	}
	if n != 0 {
		t.Fatalf("expired = %d; want 0 because the only expired cart is being changed", n)
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if n, err := f.m.Expire(ctx); err != nil || n != 0 {
		t.Fatalf("after commit expired = %d, err = %v; want 0 because the cart just changed", n, err)
	}
	if got := f.lines(buyerA); len(got) != 2 {
		t.Fatalf("lines = %v; want both kept", got)
	}
}

func TestAnEmptiedCartIsKeptUntilItExpires(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id := f.sku(storeX, 10, 50)
	f.add(ownerA, id, 1)
	ctx := context.Background()
	if _, err := f.m.RemoveItems(ctx, buyerA, []ids.SkuID{id}); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(cart.ExpireAfter - time.Hour)
	if n, err := f.m.Expire(ctx); err != nil || n != 0 || !f.hasCart(buyerA) {
		t.Fatalf("expired = %d, err = %v, cart kept = %v; want 0, nil and kept", n, err, f.hasCart(buyerA))
	}
	f.clock = f.clock.Add(2 * time.Hour)
	if n, err := f.m.Expire(ctx); err != nil || n != 1 || f.hasCart(buyerA) {
		t.Fatalf("expired = %d, err = %v, cart kept = %v; want 1, nil and gone", n, err, f.hasCart(buyerA))
	}
}

func TestRemovalsCountAsChangesForExpiry(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ownerB := cart.Owner{BuyerID: buyerB, AccountID: idfixture.OffsetAccount(accountA, 1)}
	removed, kept, bought, left := f.sku(storeX, 10, 50), f.sku(storeX, 10, 50), f.sku(storeY, 10, 50), f.sku(storeY, 10, 50)
	f.add(ownerA, removed, 1)
	f.add(ownerA, kept, 1)
	f.add(ownerB, bought, 1)
	f.add(ownerB, left, 1)
	f.clock = f.clock.Add(cart.ExpireAfter - time.Hour)
	ctx := context.Background()
	if _, err := f.m.RemoveItems(ctx, buyerA, []ids.SkuID{removed}); err != nil {
		t.Fatal(err)
	}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return f.m.RemovePurchased(ctx, buyerB, []cart.Purchased{{SkuID: bought, Quantity: 1}})
	}); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(2 * time.Hour)
	if n, err := f.m.Expire(ctx); err != nil || n != 0 {
		t.Fatalf("expired = %d, err = %v; want 0 because both carts just changed", n, err)
	}
	if a, b := f.lines(buyerA), f.lines(buyerB); len(a) != 1 || a[kept] != 1 || len(b) != 1 || b[left] != 1 {
		t.Fatalf("buyer A = %v, buyer B = %v; want the remaining line of each kept", a, b)
	}
}

func TestAnAddStampedBeforeTheCartWasOpenedDoesNotMoveItsTimeBack(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id := f.sku(storeX, 10, 50)
	later := f.clock.Add(time.Hour)
	if _, err := f.db.Pool().Exec(context.Background(), "INSERT INTO cart.carts (buyer_id, created_at, updated_at) VALUES ($1, $2, $2)", buyerA, later); err != nil {
		t.Fatal(err)
	}
	f.add(ownerA, id, 1)
	var got time.Time
	if err := f.db.Pool().QueryRow(context.Background(), "SELECT updated_at FROM cart.carts WHERE buyer_id = $1", buyerA).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if !got.Equal(later) {
		t.Fatalf("updated_at = %v; want it kept at %v", got, later)
	}
}

func TestQuantityChangesCountAsChangesForExpiry(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id := f.sku(storeX, 10, 50)
	f.add(ownerA, id, 1)
	f.clock = f.clock.Add(cart.ExpireAfter - time.Hour)
	ctx := context.Background()
	if _, err := f.m.SetItemQuantity(ctx, ownerA, id, 2); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(2 * time.Hour)
	if n, err := f.m.Expire(ctx); err != nil || n != 0 || f.lines(buyerA)[id] != 2 {
		t.Fatalf("expired = %d, err = %v, lines = %v; want 0, nil and the changed line kept", n, err, f.lines(buyerA))
	}
}

func TestSetQuantityFailsWhenTheLinesSkuIsUnknownToCatalog(t *testing.T) {
	t.Parallel()
	f := setup(t)
	gone := f.sku(storeX, 10, 50)
	f.add(ownerA, gone, 1)
	f.catalog.mu.Lock()
	delete(f.catalog.skus, gone)
	f.catalog.mu.Unlock()
	_, err := f.m.SetItemQuantity(context.Background(), ownerA, gone, 2)
	var appErr *apperr.Error
	if err == nil || errors.As(err, &appErr) {
		t.Fatalf("err = %v; want an internal error, not a client-facing one", err)
	}
}

func (f *fixture) twoOptions() {
	f.stores.fees[storeX] = []fakeOption{
		{handle: handleOf(4), name: "標準運費", rate: shipping.Rate{Kind: shipping.RateFlat, Currency: "TWD", Amount: 60}},
		{handle: handleOf(6), name: "快遞", rate: shipping.Rate{Kind: shipping.RateFlat, Currency: "TWD", Amount: 150}},
	}
}

func (f *fixture) previewOf(buyerID ids.BuyerID, selected []ids.SkuID) cart.ShippingFeePreview {
	f.t.Helper()
	c, err := f.m.Cart(context.Background(), buyerID, selected)
	if err != nil {
		f.t.Fatal(err)
	}
	if len(c.Groups) == 0 || c.Groups[0].ShippingFee == nil {
		f.t.Fatalf("沒有運費預覽：%+v", c)
	}
	return *c.Groups[0].ShippingFee
}

func TestShippingSelectionDefaultsToTheCheapestOptionAndIsPersisted(t *testing.T) {
	f := setup(t)
	f.twoOptions()
	sku := f.sku(storeX, 200, 50)
	f.add(ownerA, sku, 1)
	selected := []ids.SkuID{sku}
	p := f.previewOf(buyerA, selected)
	if p.SelectedHandle != handleOf(4) || p.Fee != 60 || p.SelectionChanged || len(p.Options) != 2 || p.Options[1].Handle != handleOf(6) || p.Options[1].Fee != 150 {
		t.Fatalf("預設選最便宜且不標示變更：%+v", p)
	}
	c, err := f.m.SetShippingSelection(context.Background(), buyerA, storeX, handleOf(6), selected)
	if err != nil {
		t.Fatal(err)
	}
	if got := *c.Groups[0].ShippingFee; got.SelectedHandle != handleOf(6) || got.Fee != 150 || got.SelectionChanged {
		t.Fatalf("選擇後回傳的購物車：%+v", got)
	}
	if again := f.previewOf(buyerA, selected); again.SelectedHandle != handleOf(6) || again.Fee != 150 {
		t.Fatalf("選擇存在購物車，重新讀取仍記得：%+v", again)
	}
}

func TestShippingSelectionFallsBackToTheCheapestAndFlagsItWhenTheOptionDisappears(t *testing.T) {
	f := setup(t)
	f.twoOptions()
	sku := f.sku(storeX, 200, 50)
	f.add(ownerA, sku, 1)
	selected := []ids.SkuID{sku}
	if _, err := f.m.SetShippingSelection(context.Background(), buyerA, storeX, handleOf(6), selected); err != nil {
		t.Fatal(err)
	}
	f.stores.fees[storeX] = f.stores.fees[storeX][:1]
	p := f.previewOf(buyerA, selected)
	if p.SelectedHandle != handleOf(4) || p.Fee != 60 || !p.SelectionChanged {
		t.Fatalf("選項消失要退回最便宜並標示：%+v", p)
	}
	f.stores.fees[storeX] = []fakeOption{
		{handle: handleOf(4), name: "標準運費", rate: shipping.Rate{Kind: shipping.RateFlat, Currency: "TWD", Amount: 500}},
		{handle: handleOf(7), name: "超商", rate: shipping.Rate{Kind: shipping.RateFlat, Currency: "TWD", Amount: 90}},
	}
	if p := f.previewOf(buyerA, selected); p.SelectedHandle != handleOf(7) || p.Fee != 90 || !p.SelectionChanged {
		t.Fatalf("退回的是現在最便宜的，不是舊的預設：%+v", p)
	}
}

func TestShippingSelectionCanBeTheCombinedHandleAndTiesPickTheFirstOption(t *testing.T) {
	f := setup(t)
	f.stores.fees[storeX] = []fakeOption{{handle: shipping.CombinedOptionHandle, name: "標準運費", rate: shipping.Rate{Kind: shipping.RateFlat, Currency: "TWD", Amount: 110}}}
	sku := f.sku(storeX, 200, 50)
	f.add(ownerA, sku, 1)
	selected := []ids.SkuID{sku}
	if _, err := f.m.SetShippingSelection(context.Background(), buyerA, storeX, shipping.CombinedOptionHandle, selected); err != nil {
		t.Fatal(err)
	}
	var option *uuid.UUID
	var rows int
	if err := f.db.Pool().QueryRow(context.Background(), "SELECT count(*), (array_agg(option_id))[1] FROM cart.cart_shipping_selections WHERE buyer_id = $1", buyerA).Scan(&rows, &option); err != nil || rows != 1 || option != nil {
		t.Fatalf("合成選項存成 NULL：rows=%d option=%v err=%v", rows, option, err)
	}
	if p := f.previewOf(buyerA, selected); p.SelectedHandle != shipping.CombinedOptionHandle || p.SelectionChanged {
		t.Fatalf("preview = %+v", p)
	}
	f.stores.fees[storeX] = []fakeOption{
		{handle: handleOf(4), name: "甲", rate: shipping.Rate{Kind: shipping.RateFlat, Currency: "TWD", Amount: 60}},
		{handle: handleOf(6), name: "乙", rate: shipping.Rate{Kind: shipping.RateFlat, Currency: "TWD", Amount: 60}},
	}
	if p := f.previewOf(buyerA, selected); p.SelectedHandle != handleOf(4) || !p.SelectionChanged {
		t.Fatalf("合成選項不再成立，同價時取第一個：%+v", p)
	}
}

func TestSetShippingSelectionRejectsUnknownHandlesAndStoresNotInTheCart(t *testing.T) {
	f := setup(t)
	f.twoOptions()
	sku := f.sku(storeX, 200, 50)
	f.add(ownerA, sku, 1)
	selected := []ids.SkuID{sku}
	ctx := context.Background()
	for _, handle := range []string{"", "abc", "0", "4", uuid.Nil().String(), strings.ToUpper(handleOf(4)), "{" + handleOf(4) + "}"} {
		_, err := f.m.SetShippingSelection(ctx, buyerA, storeX, handle, selected)
		wantErr(t, err, apperr.KindInvalidInput, apperr.Reason{})
	}
	_, err := f.m.SetShippingSelection(ctx, buyerA, storeX, handleOf(99), selected)
	wantErr(t, err, apperr.KindFailedPrecondition, apperr.Reason{})
	_, err = f.m.SetShippingSelection(ctx, buyerA, idfixture.OffsetStore(storeX, int64(1000)), handleOf(4), selected)
	wantErr(t, err, apperr.KindNotFound, apperr.Reason{})
	_, err = f.m.SetShippingSelection(ctx, ids.From[ids.BuyerID](idfixture.Offset(buyerA.UUID(), int64(1))), storeX, handleOf(4), selected)
	wantErr(t, err, apperr.KindNotFound, apperr.Reason{})
	var rows int
	if err := f.db.Pool().QueryRow(ctx, "SELECT count(*) FROM cart.cart_shipping_selections").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("被拒絕的請求不能留下選擇：%d %v", rows, err)
	}
}

func TestShippingSelectionsBelongToTheBuyerAndGoWithTheCart(t *testing.T) {
	f := setup(t)
	f.twoOptions()
	sku := f.sku(storeX, 200, 50)
	f.add(ownerA, sku, 1)
	other := cart.Owner{BuyerID: ids.From[ids.BuyerID](idfixture.Offset(buyerA.UUID(), int64(1))), AccountID: idfixture.OffsetAccount(accountA, 1)}
	f.add(other, sku, 1)
	selected := []ids.SkuID{sku}
	if _, err := f.m.SetShippingSelection(context.Background(), buyerA, storeX, handleOf(6), selected); err != nil {
		t.Fatal(err)
	}
	f.buyers.defaults[other.BuyerID] = *townAddress("63000010")
	if p := f.previewOf(other.BuyerID, selected); p.SelectedHandle != handleOf(4) {
		t.Fatalf("別的買家不受影響：%+v", p)
	}
	if err := f.m.Purge(context.Background(), buyerA); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := f.db.Pool().QueryRow(context.Background(), "SELECT count(*) FROM cart.cart_shipping_selections WHERE buyer_id = $1", buyerA).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("刪除買家要一併清掉選擇：%d %v", rows, err)
	}
}

func noStoreAccount(_ context.Context, storeID ids.StoreID) (ids.AccountID, error) {
	return ids.AccountID{}, fmt.Errorf("cart 不查店家帳號，卻查了 %s", storeID)
}

func handleOf(n int) string { return uuid.UUID{0: 0xab, 6: 0x70, 8: 0x80, 15: byte(n)}.String() }
