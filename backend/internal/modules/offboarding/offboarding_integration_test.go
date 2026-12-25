//go:build integration

package offboarding

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/testkit/jobsfixture"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	processrequest "github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/request"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type testQueue struct {
	mu    sync.Mutex
	kinds map[string]int
}

func (q *testQueue) Enqueue(_ context.Context, args river.JobArgs, _ *river.InsertOpts) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.kinds == nil {
		q.kinds = map[string]int{}
	}
	q.kinds[args.Kind()]++
	return nil
}

func (q *testQueue) count(kind string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.kinds[kind]
}

func (*testQueue) EnqueueReport(context.Context, river.JobArgs, *river.InsertOpts) (bool, error) {
	return true, nil
}

type noRegistry struct{}

func (noRegistry) Lookup(context.Context, string) (gcis.Registration, bool, error) {
	return gcis.Registration{}, false, nil
}

type noProducts struct{}

func (noProducts) ProfileUsage(context.Context, int64) (map[int64]int64, error) {
	return map[int64]int64{}, nil
}

func (noProducts) StoreIDs(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error) {
	return nil, nil
}

type testOrders struct {
	mu         sync.Mutex
	open       bool
	err        error
	calls      int
	storeOpen  bool
	storeErr   error
	storeCalls []int64
	cancelled  []uuid.UUID
	paid       map[int64][]uuid.UUID
	failOrder  map[uuid.UUID]error
	onQuery    func(context.Context, int64)
	failStore  map[int64]error
}

func (o *testOrders) HasUnsettledOrders(ctx context.Context, buyerID, storeID int64) (bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	var open bool
	var err error
	if buyerID > 0 {
		o.calls++
		open, err = o.open, o.err
	}
	if storeID > 0 {
		o.storeCalls = append(o.storeCalls, storeID)
		open, err = open || o.storeOpen, errors.Join(err, o.storeErr, o.failStore[storeID])
		if o.onQuery != nil {
			o.onQuery(ctx, storeID)
		}
	}
	return open, err
}

func (o *testOrders) ListPaidStoreOrderIDs(_ context.Context, storeID int64, after uuid.UUID, limit int) ([]uuid.UUID, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []uuid.UUID
	for _, id := range o.paid[storeID] {
		if bytes.Compare(id[:], after[:]) > 0 && len(out) < limit {
			out = append(out, id)
		}
	}
	return out, nil
}

func (o *testOrders) CancelTerminatedStoreOrder(_ context.Context, storeID int64, orderID uuid.UUID) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := o.failOrder[orderID]; err != nil {
		return err
	}
	o.cancelled = append(o.cancelled, orderID)
	o.paid[storeID] = slices.DeleteFunc(o.paid[storeID], func(id uuid.UUID) bool { return id == orderID })
	return nil
}

type fixture struct {
	db       *db.DB
	identity *identity.Module
	buyer    *buyer.Module
	seller   *seller.Module
	module   *Module
	orders   *testOrders
	queue    *testQueue
	bus      *events.Bus
}

func setup(t *testing.T) *fixture { return setupWith(t) }

func setupWith(t *testing.T, extra ...migrate.Module) *fixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Migrations(append([]migrate.Module{{Name: "identity", Dir: identity.Migrations()}, {Name: "buyer", Dir: buyer.Migrations()}, {Name: "seller", Dir: seller.Migrations()}, {Name: "offboarding", Dir: Migrations()}, {Name: preservation.Schema, Dir: preservation.Migrations()}}, extra...)...))
	bus := events.NewBus()
	queue := &testQueue{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	id := identity.New(identity.Deps{Jobs: jobsfixture.Discard{}, DB: d, Events: bus, Now: time.Now, Logger: log})
	b := buyer.New(buyer.Deps{DB: d, Events: bus, Jobs: queue, Media: media.NewFake(), Now: time.Now, Logger: log})
	events.Subscribe(bus, b.OnAccountErasable)
	kycMAC := sealtest.MAC(t)
	orders := &testOrders{}
	sl := seller.New(seller.Deps{Parties: partyfixture.DB(d), KYCMAC: kycMAC, DB: d, Events: bus, Jobs: queue, Identity: id, Media: media.NewFake(), ProductStores: noProducts{}, ProfileProducts: noProducts{}, ErasableBuyers: b.ErasableBuyerIDs, Registry: noRegistry{}, Now: time.Now, Logger: log, Payment: payment.New(payment.Deps{Parties: partyfixture.DB(d), DB: d, Audit: adminaudit.New(d, time.Now), Events: bus, Jobs: queue, Now: time.Now, Logger: log})})
	m := New(Deps{DB: d, Identity: id, Buyer: b, Seller: sl, Orders: orders, Ordering: orders, Events: bus, Jobs: queue, Now: time.Now})
	return &fixture{db: d, identity: id, buyer: b, seller: sl, orders: orders, module: m, queue: queue, bus: bus}
}

func (f *fixture) erase(t *testing.T, accountID, buyerID int64) {
	t.Helper()
	ctx := context.Background()
	if err := f.identity.ReleaseErasure(ctx, accountID); err != nil {
		t.Fatal(err)
	}
	if err := f.buyer.EraseBuyer(ctx, buyerID); err != nil {
		t.Fatal(err)
	}
	if err := f.seller.ClearErasableBuyerBlocks(ctx, buyerID); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) account(t *testing.T) (int64, int64) {
	t.Helper()
	ctx := context.Background()
	id := f.accountWithoutBuyer(t)
	if err := f.buyer.OnAccountCreated(ctx, identity.AccountCreated{AccountID: id, Name: "測試買家"}); err != nil {
		t.Fatal(err)
	}
	p, err := f.buyer.Profile(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return id, p.BuyerID
}

func (f *fixture) accountWithoutBuyer(t *testing.T) int64 {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := f.db.Conn(ctx).QueryRow(ctx, "INSERT INTO identity.accounts DEFAULT VALUES RETURNING id").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) count(t *testing.T, accountID int64) int {
	t.Helper()
	var n int
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT count(*) FROM offboarding.deletion_requests WHERE account_id=$1", accountID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRequestClosedDeletesAccountAndCompletes(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id, buyerID := f.account(t)
	state, err := f.module.Request(context.Background(), RequestInput{AccountID: id, Requester: AccountOwner})
	if err != nil || state != Completed {
		t.Fatalf("state=%s err=%v", state, err)
	}
	a, err := f.identity.Account(context.Background(), id)
	if err != nil || !a.Deleted {
		t.Fatalf("account=%+v err=%v", a, err)
	}
	var status string
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT status FROM buyer.buyers WHERE buyer_id=$1", buyerID).Scan(&status); err != nil || status != "CLOSED" {
		t.Fatalf("buyer=%s err=%v", status, err)
	}
	if f.count(t, id) != 1 {
		t.Fatal("request not recorded")
	}
}

func TestAHeldAccountKeepsBuyerDataUntilTheHoldEnds(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	id, buyerID := f.account(t)
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE identity.accounts SET self_entered_email = 'own@example.com' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if err := f.buyer.AddFavorite(ctx, buyerID, uuid.NewV7()); err != nil {
		t.Fatal(err)
	}
	registry := preservation.New(f.db, time.Now)
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Account(id), holder, preservation.Indefinite())
	}); err != nil {
		t.Fatal(err)
	}
	if state, err := f.module.Request(ctx, RequestInput{AccountID: id, Requester: AccountOwner}); err != nil || state != Completed {
		t.Fatalf("state=%s err=%v", state, err)
	}
	kept := func() (email bool, favorites int, name bool) {
		t.Helper()
		if err := f.db.Conn(ctx).QueryRow(ctx, `SELECT a.self_entered_email IS NOT NULL,
			(SELECT count(*) FROM buyer.favorites v WHERE v.buyer_id = b.buyer_id), b.display_name IS NOT NULL
			FROM identity.accounts a, buyer.buyers b WHERE a.id = $1 AND b.buyer_id = $2`, id, buyerID).Scan(&email, &favorites, &name); err != nil {
			t.Fatal(err)
		}
		return email, favorites, name
	}
	f.erase(t, id, buyerID)
	if err := f.buyer.CleanupPII(ctx); err != nil {
		t.Fatal(err)
	}
	if email, favorites, name := kept(); !email || favorites != 1 || !name {
		t.Fatalf("保存中的帳號資料要留著：email=%v favorites=%d name=%v", email, favorites, name)
	}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.Release(ctx, preservation.OwnerIdentity, holder)
	}); err != nil {
		t.Fatal(err)
	}
	f.erase(t, id, buyerID)
	if email, favorites, name := kept(); email || favorites != 0 || name {
		t.Fatalf("解除後要清除：email=%v favorites=%d name=%v", email, favorites, name)
	}
}

func TestRequestClosedDeletesBlocksInBothDirections(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	id, leaving := f.account(t)
	otherID, other := f.account(t)
	st := f.store(t, otherID)
	for _, err := range []error{
		func() error { _, err := f.seller.BlockBuyer(ctx, st.StoreID, leaving); return err }(),
		func() error { _, err := f.seller.BlockBuyer(ctx, st.StoreID, other); return err }(),
		func() error { _, err := f.buyer.BlockStore(ctx, leaving, st.StoreID); return err }(),
		func() error { _, err := f.buyer.BlockBuyer(ctx, leaving, other); return err }(),
		func() error { _, err := f.buyer.BlockBuyer(ctx, other, leaving); return err }(),
		func() error { _, err := f.buyer.BlockStore(ctx, other, st.StoreID); return err }(),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if state, err := f.module.Request(ctx, RequestInput{AccountID: id, Requester: AccountOwner}); err != nil || state != Completed {
		t.Fatalf("state=%s err=%v", state, err)
	}
	count := func(query string, args ...any) int {
		var n int
		if err := f.db.Conn(ctx).QueryRow(ctx, query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	f.erase(t, id, leaving)
	if n := count("SELECT count(*) FROM seller.store_blocks WHERE buyer_id = $1", leaving); n != 0 {
		t.Fatalf("各店對他的封鎖要刪：%d", n)
	}
	if n := count("SELECT count(*) FROM buyer.blocked_stores WHERE blocker_buyer_id = $1", leaving); n != 0 {
		t.Fatalf("他封鎖店的列要刪：%d", n)
	}
	if n := count("SELECT count(*) FROM buyer.blocked_buyers WHERE blocker_buyer_id = $1 OR blocked_buyer_id = $1", leaving); n != 0 {
		t.Fatalf("買家封鎖買家的兩個方向都要刪：%d", n)
	}
	if count("SELECT count(*) FROM seller.store_blocks WHERE buyer_id = $1", other) != 1 || count("SELECT count(*) FROM buyer.blocked_stores WHERE blocker_buyer_id = $1", other) != 1 {
		t.Fatal("無關的封鎖不受影響")
	}
}

func TestAlreadyDeletedRepeatsCompleted(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id, _ := f.account(t)
	for range 2 {
		state, err := f.module.Request(context.Background(), RequestInput{AccountID: id, Requester: AccountOwner})
		if err != nil || state != Completed {
			t.Fatalf("state=%s err=%v", state, err)
		}
	}
	if f.count(t, id) != 1 {
		t.Fatal("deleted account created a second request")
	}
	var attempts int
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT count(*) FROM offboarding.request_attempts").Scan(&attempts); err != nil || attempts != 2 {
		t.Fatalf("attempts=%d err=%v", attempts, err)
	}
}

func TestPendingRequestUniqueAndRepeatedRequest(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id, _ := f.account(t)
	f.orders.open = true
	for range 2 {
		state, err := f.module.Request(context.Background(), RequestInput{AccountID: id, Requester: AccountOwner})
		if err != nil || state != PendingOrders {
			t.Fatalf("state=%s err=%v", state, err)
		}
	}
	if f.count(t, id) != 1 {
		t.Fatal("duplicate pending request")
	}
	a, err := f.identity.Account(context.Background(), id)
	if err != nil || a.Deleted {
		t.Fatalf("account deleted while orders are open: %+v %v", a, err)
	}
	if p, err := f.buyer.Profile(context.Background(), id); err != nil || p.Status != buyer.PendingDeletion {
		t.Fatalf("buyer lost: %+v %v", p, err)
	}
	_, err = f.db.Conn(context.Background()).Exec(context.Background(), "INSERT INTO offboarding.deletion_requests (id,account_id,status,requested_at) VALUES ($1,$2,'PENDING_ORDERS',now())", uuid.NewV7(), id)
	if err == nil {
		t.Fatal("partial UNIQUE allowed a second pending request")
	}
}

func TestCompletePendingChecksOrdersAgain(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id, _ := f.account(t)
	f.orders.open = true
	if _, err := f.module.Request(context.Background(), RequestInput{AccountID: id, Requester: AccountOwner}); err != nil {
		t.Fatal(err)
	}
	state, err := f.module.CompletePending(context.Background(), id)
	if err != nil || state != PendingOrders {
		t.Fatalf("still open: %s %v", state, err)
	}
	f.orders.open = false
	state, err = f.module.CompletePending(context.Background(), id)
	if err != nil || state != Completed {
		t.Fatalf("completed: %s %v", state, err)
	}
	a, err := f.identity.Account(context.Background(), id)
	if err != nil || !a.Deleted {
		t.Fatalf("account=%+v err=%v", a, err)
	}
	state, err = f.module.CompletePending(context.Background(), id)
	if err != nil || state != Completed {
		t.Fatalf("repeat=%s %v", state, err)
	}
}

func TestCompletePendingWithoutARequestDoesNotQueryOrders(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id, _ := f.account(t)
	_, err := f.module.CompletePending(context.Background(), id)
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("no pending request: %v", err)
	}
	f.orders.mu.Lock()
	defer f.orders.mu.Unlock()
	if f.orders.calls != 0 || len(f.orders.storeCalls) != 0 {
		t.Fatalf("訂單 RPC 被呼叫：calls=%d storeCalls=%v", f.orders.calls, f.orders.storeCalls)
	}
}

func TestOrdersErrorWritesNothing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id, _ := f.account(t)
	f.orders.err = errors.New("offline")
	_, err := f.module.Request(context.Background(), RequestInput{AccountID: id, Requester: AccountOwner})
	if apperr.KindOf(err) != apperr.KindUnavailable || f.count(t, id) != 0 {
		t.Fatalf("orders error: %v count=%d", err, f.count(t, id))
	}
}

type beforeAccountLock struct {
	*identity.Module
	hook func()
}

func (b *beforeAccountLock) LockAccount(ctx context.Context, id int64) (bool, error) {
	if hook := b.hook; hook != nil {
		b.hook = nil
		hook()
	}
	return b.Module.LockAccount(ctx, id)
}

func (f *fixture) requestWithHook(hook func()) *processrequest.Service {
	return processrequest.New(processrequest.Deps{DB: f.db, Identity: &beforeAccountLock{Module: f.identity, hook: hook}, Buyer: f.buyer, Seller: f.seller, HasUnsettledOrders: f.orders.HasUnsettledOrders, Ordering: f.orders, Events: f.bus, Jobs: f.queue, Now: time.Now, NewID: uuid.NewV7})
}

func TestStoreOpenedBetweenSnapshotAndTransactionWritesNothing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id, _ := f.account(t)
	s := f.requestWithHook(func() { f.store(t, id) })
	_, err := s.Request(context.Background(), RequestInput{AccountID: id, Requester: AccountOwner})
	if apperr.KindOf(err) != apperr.KindUnavailable || f.count(t, id) != 0 {
		t.Fatalf("err=%v rows=%d", err, f.count(t, id))
	}
	a, err := f.identity.Account(context.Background(), id)
	if err != nil || a.Deleted {
		t.Fatalf("account=%+v err=%v", a, err)
	}
}

type grantSellerBeforeLock struct {
	inner     *identity.Module
	accountID int64
}

func (g *grantSellerBeforeLock) Account(ctx context.Context, id int64) (identity.Account, error) {
	return g.inner.Account(ctx, id)
}
func (g *grantSellerBeforeLock) LockAccount(ctx context.Context, id int64) (bool, error) {
	if err := g.inner.GrantRole(context.Background(), identity.GrantRoleInput{AccountID: g.accountID, Role: identity.RoleSeller}); err != nil {
		return false, err
	}
	return g.inner.LockAccount(ctx, id)
}
func (g *grantSellerBeforeLock) BeginDeletion(ctx context.Context, id int64) error {
	return g.inner.BeginDeletion(ctx, id)
}
func (g *grantSellerBeforeLock) DeleteAccount(ctx context.Context, id int64) error {
	return g.inner.DeleteAccount(ctx, id)
}

func TestSellerGrantedBeforeTransactionLockIsNotDeleted(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id, _ := f.account(t)
	identityWithHook := &grantSellerBeforeLock{inner: f.identity, accountID: id}
	s := processrequest.New(processrequest.Deps{DB: f.db, Identity: identityWithHook, Buyer: f.buyer, Seller: f.seller, HasUnsettledOrders: f.orders.HasUnsettledOrders, Ordering: f.orders, Events: f.bus, Jobs: f.queue, Now: time.Now, NewID: uuid.NewV7})
	_, err := s.Request(context.Background(), RequestInput{AccountID: id, Requester: AccountOwner})
	if apperr.KindOf(err) != apperr.KindInternal || f.count(t, id) != 0 {
		t.Fatalf("err=%v rows=%d", err, f.count(t, id))
	}
	a, err := f.identity.Account(context.Background(), id)
	if err != nil || a.Deleted {
		t.Fatalf("account=%+v err=%v", a, err)
	}
}

func TestConcurrentRequestsReuseOneProcessRow(t *testing.T) {
	t.Parallel()
	for _, open := range []bool{false, true} {
		t.Run(map[bool]string{false: "completed", true: "pending"}[open], func(t *testing.T) {
			f := setup(t)
			id, _ := f.account(t)
			f.orders.open = open
			start := make(chan struct{})
			results := make(chan error, 2)
			for range 2 {
				go func() {
					<-start
					_, err := f.module.Request(context.Background(), RequestInput{AccountID: id, Requester: AccountOwner})
					results <- err
				}()
			}
			close(start)
			for range 2 {
				if err := <-results; err != nil {
					t.Fatal(err)
				}
			}
			var status string
			if err := f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT status FROM offboarding.deletion_requests WHERE account_id=$1", id).Scan(&status); err != nil {
				t.Fatal(err)
			}
			want := "COMPLETED"
			if open {
				want = "PENDING_ORDERS"
			}
			if f.count(t, id) != 1 || status != want {
				t.Fatalf("count=%d status=%s", f.count(t, id), status)
			}
			var attempts int
			if err := f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT count(*) FROM offboarding.request_attempts").Scan(&attempts); err != nil || attempts != 2 {
				t.Fatalf("attempts=%d err=%v", attempts, err)
			}
		})
	}
}

func TestAccountWithoutBuyerIsInternalError(t *testing.T) {
	t.Parallel()
	cases := map[string]func(*fixture, int64){
		"account without buyer": func(*fixture, int64) {},
		"seller without buyer": func(f *fixture, id int64) {
			if err := f.identity.GrantRole(context.Background(), identity.GrantRoleInput{AccountID: id, Role: identity.RoleSeller}); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			id := f.accountWithoutBuyer(t)
			prepare(f, id)
			for _, call := range []func() error{
				func() error {
					_, err := f.module.Request(context.Background(), RequestInput{AccountID: id, Requester: AccountOwner})
					return err
				},
				func() error { _, err := f.module.CompletePending(context.Background(), id); return err },
			} {
				if err := call(); err == nil || apperr.KindOf(err) != apperr.KindInternal {
					t.Fatalf("err=%v kind=%v", err, apperr.KindOf(err))
				}
			}
			if f.orders.calls != 0 || f.count(t, id) != 0 {
				t.Fatalf("orders=%d rows=%d", f.orders.calls, f.count(t, id))
			}
			a, err := f.identity.Account(context.Background(), id)
			if err != nil || a.Deleted {
				t.Fatalf("account=%+v err=%v", a, err)
			}
		})
	}
}

func TestReconcileBatchesAndContinuesAfterError(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var failedID int64
	for i := 0; i < 101; i++ {
		id, _ := f.account(t)
		if i == 0 {
			failedID = id
			if err := f.identity.GrantRole(ctx, identity.GrantRoleInput{AccountID: id, Role: identity.RoleSeller}); err != nil {
				t.Fatal(err)
			}
		}
		_, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO offboarding.deletion_requests (id,account_id,status,requested_at) VALUES ($1,$2,'PENDING_ORDERS',now())", uuid.NewV7(), id)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := f.module.EnqueuePendingAccounts(ctx); err != nil || f.queue.count("offboarding.complete_account") != 101 {
		t.Fatalf("err=%v count=%d", err, f.queue.count("offboarding.complete_account"))
	}
	if err := f.completePending(ctx); err == nil {
		t.Fatal("seller error not reported")
	}
	var pending int
	if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM offboarding.deletion_requests WHERE status='PENDING_ORDERS'").Scan(&pending); err != nil || pending != 1 {
		t.Fatalf("pending=%d err=%v", pending, err)
	}
	if f.count(t, failedID) != 1 {
		t.Fatal("failed account request missing")
	}
}

func TestAdminAttemptAfterOwnerPendingIsRecorded(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id, _ := f.account(t)
	f.orders.open = true
	ctx := context.Background()
	if _, err := f.module.Request(ctx, RequestInput{AccountID: id, Requester: AccountOwner}); err != nil {
		t.Fatal(err)
	}
	adminID := int64(99)
	if _, err := f.module.Request(ctx, RequestInput{AccountID: id, Requester: Admin, OperatorAdminID: &adminID, Reason: "管理員申請"}); err != nil {
		t.Fatal(err)
	}
	if f.count(t, id) != 1 {
		t.Fatal("repeat created another state row")
	}
	rows, err := f.db.Conn(ctx).Query(ctx, "SELECT requester,operator_admin_id,reason FROM offboarding.request_attempts ORDER BY attempted_at,id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]int{}
	for rows.Next() {
		var requester, reason string
		var operator *int64
		if err := rows.Scan(&requester, &operator, &reason); err != nil {
			t.Fatal(err)
		}
		if requester == "ADMIN" && operator != nil && *operator == adminID && reason == "管理員申請" {
			got["admin"]++
		}
		if requester == "ACCOUNT_OWNER" && operator == nil && reason == "" {
			got["owner"]++
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if got["admin"] != 1 || got["owner"] != 1 {
		t.Fatal(got)
	}
}

func TestRequestConstraints(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id, _ := f.account(t)
	ctx := context.Background()
	requestID := uuid.NewV7()
	_, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO offboarding.deletion_requests (id,account_id,status,requested_at,completed_at) VALUES ($1,$2,'COMPLETED',now(),now())", requestID, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range []struct {
		status    string
		completed *time.Time
	}{{"UNKNOWN", nil}, {"PENDING_ORDERS", ptrTime(time.Now())}, {"COMPLETED", nil}} {
		_, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO offboarding.deletion_requests (id,account_id,status,requested_at,completed_at) VALUES ($1,$2,$3,now(),$4)", uuid.NewV7(), id, pair.status, pair.completed)
		if err == nil {
			t.Fatalf("state constraint accepted %+v", pair)
		}
	}
	for _, attempt := range []struct {
		requester string
		operator  *int64
		reason    string
	}{{"UNKNOWN", nil, ""}, {"ADMIN", nil, "原因"}, {"ADMIN", ptrInt(1), ""}, {"ACCOUNT_OWNER", ptrInt(1), ""}, {"ACCOUNT_OWNER", nil, strings.Repeat("a", 1001)}} {
		_, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO offboarding.request_attempts (id,request_id,requester,operator_admin_id,reason,attempted_at) VALUES ($1,$2,$3,$4,$5,now())", uuid.NewV7(), requestID, attempt.requester, attempt.operator, attempt.reason)
		if err == nil {
			t.Fatalf("attempt constraint accepted %+v", attempt)
		}
	}
}
func ptrTime(v time.Time) *time.Time { return &v }
func ptrInt(v int64) *int64          { return &v }

func (f *fixture) store(t *testing.T, accountID int64) seller.Store {
	t.Helper()
	s, err := f.seller.Apply(context.Background(), seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: accountID, StoreName: "測試小店"})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *fixture) storeStatus(t *testing.T, storeID int64) seller.Status {
	t.Helper()
	s, err := f.seller.Store(context.Background(), storeID)
	if err != nil {
		t.Fatal(err)
	}
	return s.Status
}

func (f *fixture) buyerStatus(t *testing.T, buyerID int64) string {
	t.Helper()
	var status string
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT status FROM buyer.buyers WHERE buyer_id=$1", buyerID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func adminRequest(accountID int64) RequestInput {
	adminID := int64(99)
	return RequestInput{AccountID: accountID, Requester: Admin, OperatorAdminID: &adminID, Reason: "管理員刪除帳號"}
}

func TestAdminRequestClosesStoreBuyerAndAccountTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id, buyerID := f.account(t)
	s := f.store(t, id)
	state, err := f.module.Request(context.Background(), adminRequest(id))
	if err != nil || state != Completed {
		t.Fatalf("state=%s err=%v", state, err)
	}
	a, err := f.identity.Account(context.Background(), id)
	if err != nil || !a.Deleted {
		t.Fatalf("account=%+v err=%v", a, err)
	}
	if f.storeStatus(t, s.StoreID) != seller.Closed || f.buyerStatus(t, buyerID) != "CLOSED" {
		t.Fatalf("store=%s buyer=%s", f.storeStatus(t, s.StoreID), f.buyerStatus(t, buyerID))
	}
}

func TestAdminRequestDeletesSuspendedSeller(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, _ := f.account(t)
	s := f.store(t, id)
	review := time.Now().Add(7 * 24 * time.Hour)
	if _, err := f.seller.CreateMeasure(ctx, seller.CreateMeasureInput{
		AdminID: 7, StoreID: s.StoreID, Kind: seller.MeasureSuspension, StatementToSeller: "風險", Note: "內部紀錄", ReviewBy: &review,
		Risk: &seller.RiskBasis{Ground: seller.RiskFraud},
	}); err != nil {
		t.Fatal(err)
	}
	state, err := f.module.Request(ctx, adminRequest(id))
	if err != nil || state != Completed || f.storeStatus(t, s.StoreID) != seller.Closed {
		t.Fatalf("state=%s err=%v store=%s", state, err, f.storeStatus(t, s.StoreID))
	}
}

func TestAdminPendingIncludesStoreAndCompletesIt(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, buyerID := f.account(t)
	s := f.store(t, id)
	f.orders.open = true
	state, err := f.module.Request(ctx, adminRequest(id))
	if err != nil || state != PendingOrders {
		t.Fatalf("state=%s err=%v", state, err)
	}
	if a, err := f.identity.Account(ctx, id); err != nil || a.Lifecycle != identity.LifecyclePendingDeletion {
		t.Fatalf("account=%+v err=%v", a, err)
	}
	if f.storeStatus(t, s.StoreID) != seller.Closing || f.buyerStatus(t, buyerID) != "PENDING_DELETION" {
		t.Fatalf("store=%s buyer=%s", f.storeStatus(t, s.StoreID), f.buyerStatus(t, buyerID))
	}
	f.orders.open = false
	state, err = f.module.CompletePending(ctx, id)
	if err != nil || state != Completed {
		t.Fatalf("complete: state=%s err=%v", state, err)
	}
	if f.storeStatus(t, s.StoreID) != seller.Closed || f.buyerStatus(t, buyerID) != "CLOSED" {
		t.Fatalf("store=%s buyer=%s", f.storeStatus(t, s.StoreID), f.buyerStatus(t, buyerID))
	}
	a, err := f.identity.Account(ctx, id)
	if err != nil || !a.Deleted {
		t.Fatalf("account=%+v err=%v", a, err)
	}
}

func TestStoreCannotOpenWhileAccountPendingDeletion(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, _ := f.account(t)
	f.orders.open = true
	if state, err := f.module.Request(ctx, RequestInput{AccountID: id, Requester: AccountOwner}); err != nil || state != PendingOrders {
		t.Fatalf("state=%s err=%v", state, err)
	}
	a, err := f.identity.Account(ctx, id)
	if err != nil || a.Lifecycle != identity.LifecyclePendingDeletion {
		t.Fatalf("account=%+v err=%v", a, err)
	}
	if _, err := f.seller.Apply(ctx, seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: id, StoreName: "測試小店"}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("apply while pending: %v", err)
	}
	if _, err := f.seller.CurrentStore(ctx, id); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("store opened while pending: %v", err)
	}
	f.orders.open = false
	if state, err := f.module.CompletePending(ctx, id); err != nil || state != Completed {
		t.Fatalf("complete: state=%s err=%v", state, err)
	}
	if a, err := f.identity.Account(ctx, id); err != nil || a.Lifecycle != identity.LifecycleDeleted {
		t.Fatalf("account=%+v err=%v", a, err)
	}
}

func TestPendingStoreCannotBeClosedOrReplacedByOwner(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, _ := f.account(t)
	s := f.store(t, id)
	f.orders.open = true
	if state, err := f.module.Request(ctx, adminRequest(id)); err != nil || state != PendingOrders {
		t.Fatalf("state=%s err=%v", state, err)
	}
	if _, err := sellerfixture.Close(ctx, f.db, f.seller, id); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("owner closes a pending store: %v", err)
	}
	if _, err := f.seller.Apply(ctx, seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: id, StoreName: "第二間"}); err == nil {
		t.Fatal("second store while pending")
	}
	f.orders.open = false
	if state, err := f.module.CompletePending(ctx, id); err != nil || state != Completed || f.storeStatus(t, s.StoreID) != seller.Closed {
		t.Fatalf("state=%s err=%v store=%s", state, err, f.storeStatus(t, s.StoreID))
	}
}

func TestSellerRoleWithoutStoreIsInternalError(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, _ := f.account(t)
	if err := f.identity.GrantRole(ctx, identity.GrantRoleInput{AccountID: id, Role: identity.RoleSeller}); err != nil {
		t.Fatal(err)
	}
	for _, in := range []RequestInput{{AccountID: id, Requester: AccountOwner}, adminRequest(id)} {
		_, err := f.module.Request(ctx, in)
		if err == nil || apperr.KindOf(err) != apperr.KindInternal || f.count(t, id) != 0 {
			t.Fatalf("%s: err=%v kind=%v rows=%d", in.Requester, err, apperr.KindOf(err), f.count(t, id))
		}
	}
	if _, err := f.module.CompletePending(ctx, id); err == nil {
		t.Fatal("沒有待辦的帳號不應完成")
	}
	a, err := f.identity.Account(ctx, id)
	if err != nil || a.Deleted {
		t.Fatalf("account=%+v err=%v", a, err)
	}
}

func TestStoreWithoutSellerRoleIsInternalError(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, _ := f.account(t)
	f.store(t, id)
	if err := f.identity.RemoveRole(ctx, identity.RemoveRoleInput{AccountID: id, Role: identity.RoleSeller}); err != nil {
		t.Fatal(err)
	}
	for _, in := range []RequestInput{{AccountID: id, Requester: AccountOwner}, adminRequest(id)} {
		_, err := f.module.Request(ctx, in)
		if err == nil || apperr.KindOf(err) != apperr.KindInternal || f.count(t, id) != 0 {
			t.Fatalf("%s: err=%v rows=%d", in.Requester, err, f.count(t, id))
		}
	}
}

func TestAdminRequestIsPendingWhileTheStoreHasOpenOrders(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, buyerID := f.account(t)
	s := f.store(t, id)
	f.orders.storeOpen = true
	state, err := f.module.Request(ctx, adminRequest(id))
	if err != nil || state != PendingOrders {
		t.Fatalf("state=%s err=%v", state, err)
	}
	if len(f.orders.storeCalls) != 1 || f.orders.storeCalls[0] != s.StoreID {
		t.Fatalf("store orders must be asked with the store_id (not the account): %v", f.orders.storeCalls)
	}
	if a, err := f.identity.Account(ctx, id); err != nil || a.Deleted || a.Lifecycle != identity.LifecyclePendingDeletion {
		t.Fatalf("account=%+v err=%v", a, err)
	}
	if f.storeStatus(t, s.StoreID) != seller.Closing || f.buyerStatus(t, buyerID) != "PENDING_DELETION" {
		t.Fatalf("store=%s buyer=%s", f.storeStatus(t, s.StoreID), f.buyerStatus(t, buyerID))
	}
	if state, err = f.module.CompletePending(ctx, id); err != nil || state != PendingOrders {
		t.Fatalf("still open: %s %v", state, err)
	}
	f.orders.storeOpen = false
	if state, err = f.module.CompletePending(ctx, id); err != nil || state != Completed {
		t.Fatalf("cleared: %s %v", state, err)
	}
	if a, err := f.identity.Account(ctx, id); err != nil || !a.Deleted {
		t.Fatalf("account=%+v err=%v", a, err)
	}
	if f.storeStatus(t, s.StoreID) != seller.Closed || f.buyerStatus(t, buyerID) != "CLOSED" {
		t.Fatalf("store=%s buyer=%s", f.storeStatus(t, s.StoreID), f.buyerStatus(t, buyerID))
	}
}

func TestCompletePendingChecksTheStoreAfterTheBuyerSideClears(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, _ := f.account(t)
	f.store(t, id)
	f.orders.open = true
	if state, err := f.module.Request(ctx, adminRequest(id)); err != nil || state != PendingOrders {
		t.Fatalf("state=%s err=%v", state, err)
	}
	f.orders.open, f.orders.storeOpen = false, true
	if state, err := f.module.CompletePending(ctx, id); err != nil || state != PendingOrders {
		t.Fatalf("store side must still block: %s %v", state, err)
	}
	f.orders.storeOpen = false
	if state, err := f.module.CompletePending(ctx, id); err != nil || state != Completed {
		t.Fatalf("both cleared: %s %v", state, err)
	}
}

func TestStoreOrdersErrorFailsClosed(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, _ := f.account(t)
	s := f.store(t, id)
	f.orders.storeErr = errors.New("offline")
	_, err := f.module.Request(ctx, adminRequest(id))
	if apperr.KindOf(err) != apperr.KindUnavailable || f.count(t, id) != 0 || f.storeStatus(t, s.StoreID) != seller.Active {
		t.Fatalf("request: %v count=%d store=%s", err, f.count(t, id), f.storeStatus(t, s.StoreID))
	}
	if a, err := f.identity.Account(ctx, id); err != nil || a.Deleted || a.Lifecycle == identity.LifecyclePendingDeletion {
		t.Fatalf("account touched: %+v %v", a, err)
	}
	f.orders.storeErr = nil
	f.orders.storeOpen = true
	if state, err := f.module.Request(ctx, adminRequest(id)); err != nil || state != PendingOrders {
		t.Fatalf("state=%s err=%v", state, err)
	}
	f.orders.storeOpen, f.orders.storeErr = false, errors.New("offline")
	state, err := f.module.CompletePending(ctx, id)
	if apperr.KindOf(err) != apperr.KindUnavailable || state == Completed {
		t.Fatalf("complete: %s %v", state, err)
	}
	if a, err := f.identity.Account(ctx, id); err != nil || a.Deleted {
		t.Fatalf("account deleted on a failed check: %+v %v", a, err)
	}
	if f.storeStatus(t, s.StoreID) != seller.Closing {
		t.Fatalf("store=%s", f.storeStatus(t, s.StoreID))
	}
}

func TestOwnerRequestClosesStoreBuyerAndAccountTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, buyerID := f.account(t)
	s := f.store(t, id)
	state, err := f.module.Request(ctx, RequestInput{AccountID: id, Requester: AccountOwner})
	if err != nil || state != Completed {
		t.Fatalf("state=%s err=%v", state, err)
	}
	if len(f.orders.storeCalls) != 1 || f.orders.storeCalls[0] != s.StoreID {
		t.Fatalf("store orders must be asked with the store_id: %v", f.orders.storeCalls)
	}
	if a, err := f.identity.Account(ctx, id); err != nil || !a.Deleted {
		t.Fatalf("account=%+v err=%v", a, err)
	}
	if f.storeStatus(t, s.StoreID) != seller.Closed || f.buyerStatus(t, buyerID) != "CLOSED" {
		t.Fatalf("store=%s buyer=%s", f.storeStatus(t, s.StoreID), f.buyerStatus(t, buyerID))
	}
}

func TestOwnerRequestIsPendingWhileTheStoreHasOpenOrders(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, buyerID := f.account(t)
	s := f.store(t, id)
	f.orders.storeOpen = true
	state, err := f.module.Request(ctx, RequestInput{AccountID: id, Requester: AccountOwner})
	if err != nil || state != PendingOrders {
		t.Fatalf("state=%s err=%v", state, err)
	}
	if a, err := f.identity.Account(ctx, id); err != nil || a.Deleted || a.Lifecycle != identity.LifecyclePendingDeletion {
		t.Fatalf("account=%+v err=%v", a, err)
	}
	if f.storeStatus(t, s.StoreID) != seller.Closing || f.buyerStatus(t, buyerID) != "PENDING_DELETION" {
		t.Fatalf("store=%s buyer=%s", f.storeStatus(t, s.StoreID), f.buyerStatus(t, buyerID))
	}
	if _, err := sellerfixture.Close(ctx, f.db, f.seller, id); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("owner closes a pending store: %v", err)
	}
	if state, err = f.module.CompletePending(ctx, id); err != nil || state != PendingOrders {
		t.Fatalf("still open: %s %v", state, err)
	}
	f.orders.storeOpen = false
	if state, err = f.module.CompletePending(ctx, id); err != nil || state != Completed {
		t.Fatalf("cleared: %s %v", state, err)
	}
	if a, err := f.identity.Account(ctx, id); err != nil || !a.Deleted {
		t.Fatalf("account=%+v err=%v", a, err)
	}
	if f.storeStatus(t, s.StoreID) != seller.Closed || f.buyerStatus(t, buyerID) != "CLOSED" {
		t.Fatalf("store=%s buyer=%s", f.storeStatus(t, s.StoreID), f.buyerStatus(t, buyerID))
	}
}

func TestStoreReplacedAfterTheSnapshotWritesNothing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id, _ := f.account(t)
	first := f.store(t, id)
	service := f.requestWithHook(func() {
		if _, err := sellerfixture.Close(ctx, f.db, f.seller, id); err != nil {
			t.Error(err)
			return
		}
		if _, err := f.seller.Apply(ctx, seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: id, StoreName: "新店"}); err != nil {
			t.Error(err)
		}
	})
	_, err := service.Request(ctx, adminRequest(id))
	if apperr.KindOf(err) != apperr.KindUnavailable || f.count(t, id) != 0 {
		t.Fatalf("err=%v count=%d", err, f.count(t, id))
	}
	if a, err := f.identity.Account(ctx, id); err != nil || a.Deleted {
		t.Fatalf("account=%+v err=%v", a, err)
	}
	current, err := f.seller.CurrentStore(ctx, id)
	if err != nil || current.StoreID == first.StoreID || current.Status != seller.Active {
		t.Fatalf("current=%+v err=%v", current, err)
	}
}
