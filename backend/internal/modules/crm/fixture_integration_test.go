//go:build integration

package crm_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/orderfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type queue struct {
	mu   sync.Mutex
	args []river.JobArgs
}

func (q *queue) Enqueue(ctx context.Context, args river.JobArgs, _ *river.InsertOpts) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("enqueue outside transaction")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.args = append(q.args, args)
	return nil
}

func (*queue) EnqueueReport(context.Context, river.JobArgs, *river.InsertOpts) (bool, error) {
	return true, nil
}

func (q *queue) count(kind string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	for _, a := range q.args {
		if a.Kind() == kind {
			n++
		}
	}
	return n
}

type fixture struct {
	t       *testing.T
	db      *db.DB
	m       *crm.Module
	q       *queue
	owner   *buyer.Module
	bus     *events.Bus
	gate    *suspendable
	onNow   *atomic.Pointer[func()]
	tick    *atomic.Int64
	onNewID *atomic.Pointer[func()]
	storeA  ids.StoreID
	storeB  ids.StoreID
	storeC  ids.StoreID
}

type suspendable struct {
	*seller.Module
	suspended atomic.Bool
}

func (g *suspendable) Store(ctx context.Context, storeID ids.StoreID) (seller.Store, error) {
	st, err := g.Module.Store(ctx, storeID)
	if err == nil && g.suspended.Load() {
		st.Sanctions = nil
	}
	return st, err
}

func seedBuyers(t *testing.T, d *db.DB, lo, hi uuid.UUID) {
	t.Helper()
	if _, err := d.Pool().Exec(context.Background(), `INSERT INTO buyer.buyers (buyer_id, account_id, display_name, created_at, updated_at)
		SELECT ('00000000-0000-7000-800b-' || lpad(to_hex(g), 12, '0'))::uuid, ('00000000-0000-7000-800a-' || lpad(to_hex(1000000 + g), 12, '0'))::uuid, 'b', now(), now() FROM generate_series($1::int, $2::int) AS g`, idfixture.Number(lo), idfixture.Number(hi)); err != nil {
		t.Fatal(err)
	}
}

var (
	buyer1 = idfixture.Buyer(100)
	buyer2 = idfixture.Buyer(101)
)

var epoch = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

func newIDs() func() uuid.UUID {
	var n atomic.Uint64
	return func() uuid.UUID {
		var u uuid.UUID
		v := n.Add(1)
		for i := 0; i < 8; i++ {
			u[15-i] = byte(v >> (8 * i))
		}
		u[6] = 0x70 | (u[6] & 0x0f)
		u[8] = 0x80 | (u[8] & 0x3f)
		return u
	}
}

func setup(t *testing.T) *fixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		sellerfixture.MediaMigration(),
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		sellerfixture.IdentityMigration(),
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		sellerfixture.PaymentMigration(),
		migrate.Module{Name: "crm", Dir: crm.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
		migrate.Module{Name: "ordering", Dir: ordering.Migrations()},
	))
	var tick atomic.Int64
	q := &queue{}
	bus := events.NewBus()
	sellerfixture.FillStoreSubscribers(bus)
	now := func() time.Time { return epoch.Add(time.Duration(tick.Add(1)) * time.Second) }
	owners := sellerfixture.NewProviders(t, d, now, slog.New(slog.DiscardHandler))
	owner := buyer.New(buyer.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: now}), DB: d, Events: bus, Now: now, Logger: slog.New(slog.DiscardHandler), Media: owners.Media, Jobs: owners.Jobs})
	log := slog.New(slog.DiscardHandler)
	id := sellerfixture.NewIdentity(d, bus, jobs.NewDiscard(), now, log)
	sl := seller.New(seller.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: now}), Buyer: owner, KYCMAC: sealtest.MAC(t), DB: d, Events: bus, Identity: id, Now: now, Logger: log, Payment: sellerfixture.NewPayment(d, bus, owners.Jobs, now, log), Media: owners.Media, Jobs: owners.Jobs, Registry: owners.Registry})
	gate := &suspendable{Module: sl}
	storeIDs := make([]ids.StoreID, 3)
	for i, name := range []string{"店 A", "店 B", "店 C"} {
		accountID, err := sellerfixture.NewAccount(context.Background(), d, epoch)
		if err != nil {
			t.Fatal(err)
		}
		storeID, err := sellerfixture.ExposableStoreNamed(context.Background(), d, accountID, epoch, name)
		if err != nil {
			t.Fatal(err)
		}
		storeIDs[i] = storeID
	}
	seedBuyers(t, d, buyer1.UUID(), idfixture.Offset(buyer1.UUID(), int64(99)))
	ids, hook := newIDs(), &atomic.Pointer[func()]{}
	newID := func() uuid.UUID {
		if h := hook.Load(); h != nil {
			(*h)()
		}
		return ids()
	}
	onNow := &atomic.Pointer[func()]{}
	moduleNow := func() time.Time {
		if h := onNow.Swap(nil); h != nil {
			(*h)()
		}
		return now()
	}
	p := crm.PortsOf(crm.Deps{Preservation: preservation.New(preservation.Deps{DB: d, Now: now}), DB: d, NewID: newID, Now: moduleNow, Logger: log})
	p.Jobs, p.Buyers, p.Stores, p.Parties = q, owner, gate, partyfixture.DB(d)
	m := crm.NewForTest(p)
	events.Subscribe(bus, m.OnBuyerErasable)
	events.Subscribe(bus, m.OnStoreRetired)
	return &fixture{t: t, db: d, m: m, q: q, owner: owner, bus: bus, gate: gate, onNow: onNow, tick: &tick, onNewID: hook, storeA: storeIDs[0], storeB: storeIDs[1], storeC: storeIDs[2]}
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Pool().Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatalf("%s：%v", sql, err)
	}
}

func (f *fixture) scalar(sql string, args ...any) int64 {
	f.t.Helper()
	var n int64
	if err := f.db.Pool().QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		f.t.Fatalf("%s：%v", sql, err)
	}
	return n
}

func (f *fixture) count(table string) int64 { return f.scalar("SELECT count(*) FROM " + table) }

func (f *fixture) order(storeID ids.StoreID, buyerID ids.BuyerID, amount int64, status string) ids.OrderID {
	f.t.Helper()
	at := epoch.Add(time.Duration(f.tick.Add(1)) * time.Second)
	id, err := orderfixture.Insert(context.Background(), f.db, orderfixture.Order{StoreID: storeID, BuyerID: buyerID, Payable: amount, Status: status, CompletedAt: at})
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fixture) mustOrder(storeID ids.StoreID, buyerID ids.BuyerID, amount int64) ids.OrderID {
	f.t.Helper()
	return f.order(storeID, buyerID, amount, "COMPLETED")
}

func (f *fixture) refund(orderID ids.OrderID, amount int64) {
	f.t.Helper()
	if err := orderfixture.Return(context.Background(), f.db, orderID, "RECEIVED", &amount, epoch); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) notReceived(orderID ids.OrderID, status string) {
	f.t.Helper()
	if err := orderfixture.NotReceived(context.Background(), f.db, orderID, status, epoch); err != nil {
		f.t.Fatal(err)
	}
}

func parallel(n int, fn func(i int) error) []error {
	errs := make([]error, n)
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	ready.Add(n)
	done.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			errs[i] = fn(i)
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()
	return errs
}

func noErrors(t *testing.T, errs []error) {
	t.Helper()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("第 %d 個並行呼叫失敗：%v", i, err)
		}
	}
}

func errOnly[T any](_ T, err error) error { return err }
