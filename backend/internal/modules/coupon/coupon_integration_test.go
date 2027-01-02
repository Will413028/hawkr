//go:build integration

package coupon_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

var base = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

const (
	longAgo   = 72 * time.Hour
	windowLen = 24 * time.Hour
)

var (
	adminID = idfixture.Admin(7)
	storeA  = idfixture.Store(501)
	storeB  = idfixture.Store(502)
	buyer1  = idfixture.Buyer(1001)
	buyer2  = idfixture.Buyer(1002)
	buyer3  = idfixture.Buyer(1003)
)

type fakeStores struct {
	mu        sync.Mutex
	suspended map[ids.StoreID]bool
	calls     atomic.Int64
}

func (f *fakeStores) suspendedFor(_ context.Context, id ids.StoreID) bool {
	f.calls.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.suspended[id]
}

func (f *fakeStores) set(id ids.StoreID, v bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.suspended[id] = v
}

type fakeBuyers struct {
	mu      sync.Mutex
	missing map[ids.BuyerID]bool
	calls   [][]ids.BuyerID
	onLock  func(ctx context.Context)

	restricted error
}

func (f *fakeBuyers) RequireUnrestricted(context.Context, ids.BuyerID) error { return f.restricted }

func (f *fakeBuyers) LockExisting(ctx context.Context, ids []ids.BuyerID) ([]ids.BuyerID, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return nil, errors.New("LockExisting outside transaction")
	}
	if f.onLock != nil {
		f.onLock(ctx)
	}
	return f.Existing(ctx, ids)
}

func (f *fakeBuyers) Existing(_ context.Context, buyerIDs []ids.BuyerID) ([]ids.BuyerID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, slices.Clone(buyerIDs))
	var out []ids.BuyerID
	for _, id := range buyerIDs {
		if !f.missing[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

type fakeDirectory struct {
	mu              sync.Mutex
	missing         map[ids.StoreID]bool
	closed          map[ids.StoreID]bool
	firstExposed    map[ids.StoreID]bool
	pendingDeletion map[ids.StoreID]bool
	currency        map[ids.StoreID]string
}

func (f *fakeDirectory) facts(id ids.StoreID) coupon.StoreFact {
	f.mu.Lock()
	defer f.mu.Unlock()
	currency := "TWD"
	if c, ok := f.currency[id]; ok {
		currency = c
	}
	return coupon.StoreFact{
		StoreID: id, Currency: currency, Exists: !f.missing[id], Closed: f.closed[id], FirstExposed: !f.firstExposed[id], Closing: f.pendingDeletion[id],
	}
}

func (f *fakeDirectory) setCurrency(id ids.StoreID, currency string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.currency[id] = currency
}

func (f *fakeDirectory) setPendingDeletion(id ids.StoreID, pending bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pendingDeletion[id] = pending
}

type fakeCouponStoreFacts struct {
	stores *fakeStores
	dir    *fakeDirectory
}

func (f fakeCouponStoreFacts) StoreFacts(ctx context.Context, id ids.StoreID) (coupon.StoreFact, error) {
	fact := f.dir.facts(id)
	fact.Suspended = f.stores.suspendedFor(ctx, id)
	return fact, nil
}

type fakeSpending struct {
	mu      sync.Mutex
	members map[[2]uuid.UUID]bool
}

type fixture struct {
	t      *testing.T
	db     *db.DB
	m      *coupon.Module
	stores *fakeStores
	buyers *fakeBuyers
	dir    *fakeDirectory
	spent  *fakeSpending
	jobs   *recorder
	clock  atomic.Int64
}

func (f *fixture) now() time.Time { return time.Unix(0, f.clock.Load()).UTC() }

func (f *fixture) member(buyerID ids.BuyerID, storeID ids.StoreID) {
	f.spent.mu.Lock()
	defer f.spent.mu.Unlock()
	f.spent.members[[2]uuid.UUID{buyerID.UUID(), storeID.UUID()}] = true
}

func (f *fixture) facts(buyerID ids.BuyerID) coupon.MemberStores {
	f.spent.mu.Lock()
	defer f.spent.mu.Unlock()
	var stores []ids.StoreID
	for key, spent := range f.spent.members {
		if spent && key[0] == buyerID.UUID() {
			stores = append(stores, ids.From[ids.StoreID](key[1]))
		}
	}
	return coupon.NewMemberStores(buyerID, stores)
}

func (f *fixture) at(buyerID ids.BuyerID, co coupon.Checkout) *coupon.Checkout {
	co.Members = f.facts(buyerID)
	return &co
}

func (f *fixture) ports() coupon.Ports {
	return coupon.Ports{Logger: slog.New(slog.DiscardHandler), Preservation: preservation.New(preservation.Deps{DB: f.db, Now: f.now}), DB: f.db, StoreFacts: fakeCouponStoreFacts{stores: f.stores, dir: f.dir}, Buyers: f.buyers, Parties: testParties(), NewID: uuid.NewV7, Now: f.now}
}

func (f *fixture) advance(d time.Duration) { f.clock.Add(int64(d)) }

func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, stores: &fakeStores{suspended: map[ids.StoreID]bool{}},
		buyers: &fakeBuyers{missing: map[ids.BuyerID]bool{}}, dir: &fakeDirectory{missing: map[ids.StoreID]bool{}, closed: map[ids.StoreID]bool{}, firstExposed: map[ids.StoreID]bool{}, pendingDeletion: map[ids.StoreID]bool{}, currency: map[ids.StoreID]string{}}}
	f.spent = &fakeSpending{members: map[[2]uuid.UUID]bool{}}
	f.jobs = &recorder{}
	f.clock.Store(base.UnixNano())
	f.db = pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "coupon", Dir: coupon.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
	))
	ports := f.ports()
	ports.Jobs = f.jobs
	f.m = coupon.NewForTest(ports)
	return f
}

func (f *fixture) campaign(mod ...func(*coupon.CreateCampaignInput)) coupon.Campaign {
	f.t.Helper()
	in := coupon.CreateCampaignInput{
		CampaignSpec: coupon.CampaignSpec{Title: "活動", DiscountType: coupon.DiscountCash, DiscountAmount: 100, StartAt: base.Add(-time.Hour), EndAt: base.Add(windowLen)},
		TargetType:   coupon.TargetAll,
		Issuer:       coupon.Issuer{AdminID: adminID},
		Currency:     "TWD",
	}
	for _, m := range mod {
		m(&in)
	}
	c, err := f.m.CreateCampaign(context.Background(), in)
	if err != nil {
		f.t.Fatalf("建立活動：%v", err)
	}
	if c.Status == coupon.StatusDraft {
		if err := f.m.PublishCampaign(context.Background(), c.ID); err != nil {
			f.t.Fatalf("發布活動：%v", err)
		}
	}
	return c
}

func (f *fixture) claim(c coupon.Campaign, buyer ids.BuyerID) coupon.Voucher {
	f.t.Helper()
	r, err := f.m.Claim(context.Background(), c.ID, buyer, f.facts(buyer))
	if err != nil {
		f.t.Fatalf("買家 %s 領券：%v", buyer, err)
	}
	return r.Voucher
}

func (f *fixture) lockInput(v coupon.Voucher, order string) coupon.LockInput {
	return coupon.LockInput{
		VoucherID:     v.ID,
		BuyerID:       v.BuyerID,
		Members:       f.facts(v.BuyerID),
		LockKey:       order,
		OrderCurrency: "TWD",
		Orders:        []coupon.OrderShare{{OrderNo: order, StoreID: storeA, Amount: 1000}},
	}
}

func (f *fixture) lock(v coupon.Voucher, order string) (coupon.LockResult, error) {
	return f.m.Lock(context.Background(), f.lockInput(v, order))
}

func (f *fixture) mustLock(v coupon.Voucher, order string) coupon.LockResult {
	f.t.Helper()
	r, err := f.lock(v, order)
	if err != nil {
		f.t.Fatalf("鎖券（訂單 %s）：%v", order, err)
	}
	return r
}

func (f *fixture) scalar(sql string, args ...any) int64 {
	f.t.Helper()
	var n int64
	if err := f.db.Pool().QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		f.t.Fatalf("%s：%v", sql, err)
	}
	return n
}

func (f *fixture) exec(sql string, args ...any) error {
	_, err := f.db.Pool().Exec(context.Background(), sql, args...)
	return err
}

func (f *fixture) voucherStatus(id ids.VoucherID) string {
	f.t.Helper()
	var s string
	if err := f.db.Pool().QueryRow(context.Background(), "SELECT status FROM coupon.coupon_vouchers WHERE id = $1", id).Scan(&s); err != nil {
		f.t.Fatal(err)
	}
	return s
}

func (f *fixture) issued(id ids.CampaignID) int64 {
	return f.scalar("SELECT issued_count FROM coupon.coupon_campaigns WHERE id = $1", id)
}

func wantReason(t *testing.T, err error, want coupon.Reason) {
	t.Helper()
	if err == nil {
		t.Fatalf("要失敗並帶原因 %s，卻成功了", want)
	}
	if got := coupon.ReasonOf(err); got != want {
		t.Fatalf("原因 = %q，要 %q（%v）", got, want, err)
	}
}

func wantConstraint(t *testing.T, err error, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != constraint {
		t.Fatalf("要被 %s 擋下，得到 %v", constraint, err)
	}
}

func parallel(n int, fn func(i int) error) []error {
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = fn(i)
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

func (f *fixture) voucherOf(c coupon.Campaign, buyer ids.BuyerID) coupon.Voucher {
	f.t.Helper()
	return f.claim(c, buyer)
}

func TestARestrictedBuyerKeepsAHeldVoucherButCannotClaimAnother(t *testing.T) {
	t.Parallel()
	f := setup(t)
	held := f.campaign()
	other := f.campaign()
	first := f.claim(held, idfixture.Buyer(7))
	f.buyers.restricted = apperr.DeveloperOnly(apperr.KindPermissionDenied, "restricted").WithReason(apperr.ReasonBuyerRestricted)
	if again := f.claim(held, idfixture.Buyer(7)); again.ID != first.ID {
		t.Fatalf("受限買家重送要回原本的券：%+v", again)
	}
	_, err := f.m.Claim(context.Background(), other.ID, idfixture.Buyer(7), f.facts(idfixture.Buyer(7)))
	var denied *apperr.Error
	if !errors.As(err, &denied) || denied.Reason != apperr.ReasonBuyerRestricted {
		t.Fatalf("受限買家領新券要回 BUYER_RESTRICTED：%v", err)
	}
	if n := f.issued(other.ID); n != 0 {
		t.Fatalf("被拒的領券發出了 %d 張", n)
	}
}
