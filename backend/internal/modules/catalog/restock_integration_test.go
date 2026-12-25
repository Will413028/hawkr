//go:build integration

package catalog

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/preservation"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/restock"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *productFixture) stocked(storeID, acct int64, title string, stock int32, active bool) (Product, uuid.UUID) {
	f.t.Helper()
	in := f.input(title)
	in.Skus[0].StockQty = stock
	p := f.create(storeID, acct, in)
	if active {
		f.activate(storeID, p.ID)
	}
	f.clearQueues()
	return p, p.Skus[0].ID
}

func (f *productFixture) clearQueues() {
	f.t.Helper()
	f.exec(`DELETE FROM catalog.restock_queue`)
}

func (f *productFixture) queued(sku uuid.UUID) int {
	f.t.Helper()
	return f.count(`SELECT count(*) FROM catalog.restock_queue WHERE sku_id = $1`, sku)
}

type queueRow struct {
	DueAt        time.Time
	Seq          int64
	ClaimedUntil *time.Time
	ClaimToken   *uuid.UUID
	Attempts     int32
	LastError    *string
	FailedAt     *time.Time
}

func (f *productFixture) row(table string, sku uuid.UUID) queueRow {
	f.t.Helper()
	var r queueRow
	err := f.d.Pool().QueryRow(f.ct, `SELECT due_at, seq, claimed_until, claim_token, attempts, last_error, failed_at FROM catalog.`+table+` WHERE sku_id = $1`, sku).
		Scan(&r.DueAt, &r.Seq, &r.ClaimedUntil, &r.ClaimToken, &r.Attempts, &r.LastError, &r.FailedAt)
	if err != nil {
		f.t.Fatalf("%s row of %v: %v", table, sku, err)
	}
	return r
}

func (f *productFixture) arm(sku uuid.UUID) {
	f.t.Helper()
	f.exec(`INSERT INTO catalog.restock_queue (sku_id, due_at) VALUES ($1, $2)
		ON CONFLICT (sku_id) DO UPDATE SET due_at = $2, seq = catalog.restock_queue.seq + 1, claimed_until = NULL, claim_token = NULL, attempts = 0, last_error = NULL, failed_at = NULL`, sku, f.clock())
}

func (f *productFixture) run() {
	f.t.Helper()
	if err := f.m.restock.Run(f.ct); err != nil {
		f.t.Fatal(err)
	}
}

func (f *productFixture) setStock(storeID int64, sku uuid.UUID, quantity, expected int32) {
	f.t.Helper()
	if err := f.m.SetStock(f.ct, storeID, sku, quantity, expected, nil); err != nil {
		f.t.Fatal(err)
	}
}

func TestRestockIsEnqueuedOnEveryZeroToPurchasablePath(t *testing.T) {
	t.Parallel()
	type env struct {
		f       *productFixture
		storeID int64
		sku     uuid.UUID
	}
	paths := []struct {
		name  string
		setup func(e *env)
		act   func(e *env) error
	}{
		{"SetStock", func(e *env) {}, func(e *env) error {
			return e.f.m.SetStock(e.f.ct, e.storeID, e.sku, 5, 0, nil)
		}},
		{"AdjustStock", func(e *env) {}, func(e *env) error {
			return e.f.m.AdjustStock(e.f.ct, e.storeID, e.sku, 4, nil)
		}},
		{"RestoreStock", func(e *env) {
			e.f.setStock(e.storeID, e.sku, 3, 0)
			if err := e.f.m.DeductStock(e.f.ct, "order-1", []StockItem{{SkuID: e.sku, Quantity: 3}}); err != nil {
				e.f.t.Fatal(err)
			}
			e.f.clearQueues()
		}, func(e *env) error {
			return e.f.m.RestoreStock(e.f.ct, "restore-1", "order-1", nil)
		}},
	}
	for _, p := range paths {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			f := newProductFixture(t)
			storeID, acct := f.store()
			_, sku := f.stocked(storeID, acct, "補貨", 0, true)
			e := &env{f: f, storeID: storeID, sku: sku}
			p.setup(e)
			if got := f.queued(sku); got != 0 {
				t.Fatalf("no row before the transition: %d", got)
			}
			if err := p.act(e); err != nil {
				t.Fatal(err)
			}
			if got := f.queued(sku); got != 1 {
				t.Fatalf("0 -> purchasable must enqueue exactly one row for the SKU, got %d", got)
			}
			r := f.row("restock_queue", sku)
			if want := f.clock().Add(restock.Delay); !r.DueAt.Equal(want) || r.ClaimedUntil != nil || r.Attempts != 0 || r.FailedAt != nil {
				t.Fatalf("the row is due %v after the request clock, unclaimed, no failures: %+v, want due %v", restock.Delay, r, want)
			}
		})
	}
}

func TestRestockIsEnqueuedWhenAProductBecomesActiveWithStock(t *testing.T) {
	t.Parallel()
	for _, from := range []ProductStatus{StatusDraft, StatusArchived} {
		t.Run(string(from), func(t *testing.T) {
			t.Parallel()
			f := newProductFixture(t)
			storeID, acct := f.store()
			p, sku := f.stocked(storeID, acct, "上架", 4, false)
			if from == StatusArchived {
				if err := setStatusP(f.m, f.ct, storeID, p.ID, StatusArchived); err != nil {
					t.Fatal(err)
				}
				f.clearQueues()
			}
			f.activate(storeID, p.ID)
			if got := f.queued(sku); got != 1 {
				t.Fatalf("%s -> ACTIVE with stock must enqueue a row, got %d", from, got)
			}
			f.advance(restock.Delay)
			f.run()
			if got := f.rn.skus(); !slices.Equal(got, []uuid.UUID{sku}) {
				t.Fatalf("the activated stocked SKU is notified, got %v", got)
			}
		})
	}
}

func TestActivationEnqueuesEveryLiveSkuRegardlessOfStock(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	in := f.input("並行啟用")
	in.Axes = []Axis{{Name: "尺寸", Values: []string{"S", "M", "L"}}}
	in.Skus = []SkuInput{{Currency: "TWD", Option1: "S", Price: 100}, {Currency: "TWD", Option1: "M", Price: 100}, {Currency: "TWD", Option1: "L", Price: 100}}
	p := f.create(storeID, acct, in)
	f.clearQueues()
	f.activate(storeID, p.ID)
	for _, sk := range p.Skus {
		if got := f.queued(sk.ID); got != 1 {
			t.Fatalf("SKU %v has no stock but the activation must still enqueue it, got %d rows", sk.ID, got)
		}
	}
	f.setStock(storeID, p.Skus[1].ID, 6, 0)
	f.advance(restock.Delay)
	f.run()
	if got := f.rn.skus(); !slices.Equal(got, []uuid.UUID{p.Skus[1].ID}) {
		t.Fatalf("only the SKU that has stock when the worker runs is notified, got %v", got)
	}
	if got := f.count(`SELECT count(*) FROM catalog.restock_queue`); got != 0 {
		t.Fatalf("every processed row is deleted, %d left", got)
	}
}

func TestRestockIsNotEnqueuedWithoutAZeroToPurchasableTransition(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()

	_, sku := f.stocked(storeID, acct, "有貨", 5, true)
	f.setStock(storeID, sku, 7, 5)
	if err := f.m.AdjustStock(f.ct, storeID, sku, 3, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.m.DeductStock(f.ct, "order-pos", []StockItem{{SkuID: sku, Quantity: 2}}); err != nil {
		t.Fatal(err)
	}
	if err := f.m.RestoreStock(f.ct, "restore-pos", "order-pos", nil); err != nil {
		t.Fatal(err)
	}
	if got := f.queued(sku); got != 0 {
		t.Fatalf("stock > 0 to > 0 must not enqueue a row, got %d", got)
	}

	f.setStock(storeID, sku, 0, 10)
	if got := f.queued(sku); got != 0 {
		t.Fatalf("a decrease to 0 must not enqueue a row, got %d", got)
	}

	for _, st := range []ProductStatus{StatusDraft, StatusArchived} {
		p, s := f.stocked(storeID, acct, "未上架"+string(st), 0, false)
		if st == StatusArchived {
			f.activate(storeID, p.ID)
			if err := setStatusP(f.m, f.ct, storeID, p.ID, StatusArchived); err != nil {
				t.Fatal(err)
			}
			f.clearQueues()
		}
		f.setStock(storeID, s, 5, 0)
		if got := f.queued(s); got != 0 {
			t.Fatalf("a %s product is not purchasable, got %d rows", st, got)
		}
	}

	other, otherAcct := f.store()
	_, s2 := f.stocked(other, otherAcct, "不曝光", 0, true)
	f.setExposable(other, false)
	f.setStock(other, s2, 5, 0)
	if got := f.queued(s2); got != 0 {
		t.Fatalf("a store that is not exposable makes the SKU not purchasable, got %d rows", got)
	}

	p3, s3 := f.stocked(storeID, acct, "將刪除", 3, true)
	if err := f.m.DeductStock(f.ct, "order-deleted", []StockItem{{SkuID: s3, Quantity: 3}}); err != nil {
		t.Fatal(err)
	}
	if err := f.m.DeleteProduct(f.ct, storeID, p3.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	f.clearQueues()
	if err := f.m.RestoreStock(f.ct, "restore-deleted", "order-deleted", nil); err != nil {
		t.Fatal(err)
	}
	if got := f.queued(s3); got != 0 {
		t.Fatalf("a deleted SKU is not purchasable, got %d rows", got)
	}
}

func TestRestockIsEnqueuedInTheCallersTransaction(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, sku := f.stocked(storeID, acct, "交易", 0, true)

	errRollback := errors.New("rollback on purpose")
	err := f.d.InTx(f.ct, func(ctx context.Context) error {
		if err := f.m.SetStock(ctx, storeID, sku, 5, 0, nil); err != nil {
			return err
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatalf("transaction error = %v", err)
	}
	if got := f.queued(sku); got != 0 {
		t.Fatalf("a rolled-back transaction must leave no row, got %d", got)
	}
	var stock int32
	if err := f.d.Pool().QueryRow(f.ct, `SELECT stock_qty FROM catalog.product_skus WHERE id = $1`, sku).Scan(&stock); err != nil || stock != 0 {
		t.Fatalf("stock after rollback = %d, %v", stock, err)
	}

	if err := f.d.InTx(f.ct, func(ctx context.Context) error { return f.m.SetStock(ctx, storeID, sku, 5, 0, nil) }); err != nil {
		t.Fatal(err)
	}
	if got := f.queued(sku); got != 1 {
		t.Fatalf("a committed transaction leaves the row, got %d", got)
	}
}

func TestRestockTransitionsWithinTheWindowCoalesceIntoOneNotification(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, sku := f.stocked(storeID, acct, "合併", 0, true)
	f.setStock(storeID, sku, 5, 0)
	first := f.row("restock_queue", sku)
	f.advance(time.Minute)
	f.setStock(storeID, sku, 0, 5)
	f.setStock(storeID, sku, 3, 0)
	if got := f.count(`SELECT count(*) FROM catalog.restock_queue`); got != 1 {
		t.Fatalf("transitions of the same SKU share one row, got %d", got)
	}
	if r := f.row("restock_queue", sku); !r.DueAt.Equal(first.DueAt) || r.Seq != first.Seq {
		t.Fatalf("an unclaimed row is left as it is (earliest due, original seq): %+v, first %+v", r, first)
	}

	f.run()
	if len(f.rn.skus()) != 0 {
		t.Fatalf("not due yet: %v", f.rn.skus())
	}
	f.advance(restock.Delay)
	f.run()
	f.run()
	if got := f.rn.skus(); !slices.Equal(got, []uuid.UUID{sku}) {
		t.Fatalf("two transitions in the window notify once, got %v", got)
	}
	if got := f.queued(sku); got != 0 {
		t.Fatalf("a notified row is deleted, got %d", got)
	}
}

func TestRestockTransitionWhileTheRowIsClaimedIsNotLost(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, sku := f.stocked(storeID, acct, "處理中", 0, true)
	f.setStock(storeID, sku, 5, 0)
	before := f.row("restock_queue", sku)
	f.advance(restock.Delay)
	f.rn.onNotify = func() {
		f.setStock(storeID, sku, 0, 5)
		f.setStock(storeID, sku, 3, 0)
		if r := f.row("restock_queue", sku); r.Seq != before.Seq+1 || r.ClaimedUntil == nil || r.ClaimToken == nil {
			t.Errorf("a request while the row is claimed bumps seq and keeps the claim: %+v, seq before %d", r, before.Seq)
		}
	}
	f.run()
	f.rn.onNotify = nil
	if got := len(f.rn.skus()); got != 1 {
		t.Fatalf("first run notifies once, got %d", got)
	}
	if got := f.queued(sku); got != 1 {
		t.Fatalf("the transition during processing keeps the row, got %d rows", got)
	}
	r := f.row("restock_queue", sku)
	if want := f.clock().Add(restock.Delay); r.ClaimedUntil != nil || r.ClaimToken != nil || !r.DueAt.Equal(want) || r.Attempts != 0 {
		t.Fatalf("the row is re-armed (unclaimed, due now + %v = %v): %+v", restock.Delay, want, r)
	}
	f.run()
	if got := len(f.rn.skus()); got != 1 {
		t.Fatalf("the re-armed row waits out the delay, got %d notifications", got)
	}
	f.advance(restock.Delay)
	f.run()
	if got := f.rn.skus(); !slices.Equal(got, []uuid.UUID{sku, sku}) {
		t.Fatalf("the second transition is notified later, got %v", got)
	}
	if got := f.queued(sku); got != 0 {
		t.Fatalf("done, got %d rows", got)
	}
}

func TestRestockRearmKeepsTheAttemptsOfTheRow(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, sku := f.stocked(storeID, acct, "重排", 0, true)
	f.setStock(storeID, sku, 5, 0)
	f.advance(restock.Delay)
	f.rn.failNotify = errors.New("fanout down")
	f.run()
	if r := f.row("restock_queue", sku); r.Attempts != 1 {
		t.Fatalf("one failure recorded: %+v", r)
	}
	f.rn.failNotify = nil
	f.advance(restock.Backoff(1))
	once := true
	f.rn.onNotify = func() {
		if once {
			once = false
			f.setStock(storeID, sku, 0, 5)
			f.setStock(storeID, sku, 3, 0)
		}
	}
	f.run()
	f.rn.onNotify = nil
	r := f.row("restock_queue", sku)
	if r.Attempts != 1 || r.ClaimedUntil != nil || !r.DueAt.Equal(f.clock().Add(restock.Delay)) {
		t.Fatalf("the re-armed row keeps its attempts and waits the delay: %+v", r)
	}
}

func TestRestockClaimedRowIsReprocessedOnlyAfterTheLeaseExpires(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, sku := f.stocked(storeID, acct, "crash", 0, true)
	f.setStock(storeID, sku, 5, 0)
	f.advance(restock.Delay)
	f.exec(`UPDATE catalog.restock_queue SET claimed_until = $2 WHERE sku_id = $1`, sku, f.clock().Add(restock.Lease))

	f.run()
	if got := len(f.rn.skus()); got != 0 {
		t.Fatalf("a row under a live lease belongs to its worker, got %d notifications", got)
	}
	f.advance(restock.Lease - time.Second)
	f.run()
	if got := len(f.rn.skus()); got != 0 {
		t.Fatalf("the lease has not expired yet, got %d notifications", got)
	}
	f.advance(2 * time.Second)
	f.run()
	if got := f.rn.skus(); !slices.Equal(got, []uuid.UUID{sku}) {
		t.Fatalf("an expired lease is reclaimed and processed, got %v", got)
	}
	if got := f.queued(sku); got != 0 {
		t.Fatalf("processed, got %d rows", got)
	}
}

func TestRestockStartCountsTheAttemptBeforeNotifyAndACrashedRowIsReclaimedWithIt(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, sku := f.stocked(storeID, acct, "崩潰", 0, true)
	f.setStock(storeID, sku, 5, 0)
	f.advance(restock.Delay)

	var seen int32
	f.rn.onNotify = func() {
		seen = f.row("restock_queue", sku).Attempts
		runtime.Goexit()
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = f.m.restock.Run(f.ct)
	}()
	<-done
	if seen != 1 {
		t.Fatalf("the attempt is committed before the handler runs, handler saw %d", seen)
	}
	if r := f.row("restock_queue", sku); r.Attempts != 1 || r.ClaimedUntil == nil {
		t.Fatalf("a crashed worker leaves the claim and the counted attempt: %+v", r)
	}

	f.advance(restock.Lease + time.Second)
	f.rn.onNotify = func() { seen = f.row("restock_queue", sku).Attempts }
	f.run()
	if seen != 2 || f.queued(sku) != 0 {
		t.Fatalf("the reclaimed row counts a second attempt, handler saw %d, %d rows left", seen, f.queued(sku))
	}
}

func TestRestockShutdownReleasesTheRowWithItsAttemptsRestoredAndDueNow(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, sku := f.stocked(storeID, acct, "關機", 0, true)
	f.setStock(storeID, sku, 5, 0)
	f.advance(restock.Delay)
	f.rn.failNotify = errors.New("fanout down")
	f.run()
	f.rn.failNotify = errors.New("interrupted")
	f.advance(restock.Backoff(1))

	ctx, cancel := context.WithCancel(f.ct)
	defer cancel()
	f.rn.onNotify = cancel
	if err := f.m.restock.Run(ctx); err != nil {
		t.Fatal(err)
	}
	r := f.row("restock_queue", sku)
	if r.Attempts != 1 || r.ClaimedUntil != nil || r.ClaimToken != nil || r.FailedAt != nil || r.DueAt.After(f.clock()) {
		t.Fatalf("a shutdown restores the attempts, drops the claim and is due now: %+v", r)
	}
}

func TestRestockNotifierFailureBacksOffAndStopsAtMaxAttempts(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, sku := f.stocked(storeID, acct, "失敗", 0, true)
	f.setStock(storeID, sku, 5, 0)
	f.advance(restock.Delay)
	f.rn.failNotify = errors.New("fanout down")

	for attempt := int32(1); attempt <= restock.MaxAttempts; attempt++ {
		f.run()
		r := f.row("restock_queue", sku)
		if r.Attempts != attempt || r.ClaimedUntil != nil || r.LastError == nil || !strings.Contains(*r.LastError, "fanout down") {
			t.Fatalf("attempt %d: the failure is recorded on the same row: %+v", attempt, r)
		}
		if want := f.clock().Add(restock.Backoff(attempt)); !r.DueAt.Equal(want) {
			t.Fatalf("attempt %d: due %v, want %v (exponential backoff)", attempt, r.DueAt, want)
		}
		if got := len(f.rn.notified); got != int(attempt) {
			t.Fatalf("attempt %d: %d calls", attempt, got)
		}
		if attempt < restock.MaxAttempts {
			f.run()
			if got := len(f.rn.notified); got != int(attempt) {
				t.Fatalf("attempt %d: retried before the backoff passed, %d calls", attempt, got)
			}
			if r.FailedAt != nil {
				t.Fatalf("attempt %d: not stopped yet: %+v", attempt, r)
			}
		}
		f.advance(restock.Backoff(attempt))
	}
	r := f.row("restock_queue", sku)
	if r.FailedAt == nil || r.Attempts != restock.MaxAttempts {
		t.Fatalf("after %d failures the row stops: %+v", restock.MaxAttempts, r)
	}
	f.advance(24 * time.Hour)
	f.run()
	if got := len(f.rn.notified); got != restock.MaxAttempts {
		t.Fatalf("a stopped row is not retried, %d calls", got)
	}

	f.rn.failNotify = nil
	f.setStock(storeID, sku, 0, 5)
	f.setStock(storeID, sku, 2, 0)
	r = f.row("restock_queue", sku)
	if r.FailedAt != nil || r.Attempts != 0 || r.LastError != nil {
		t.Fatalf("a new request resets a stopped row: %+v", r)
	}
	f.advance(restock.Delay)
	f.run()
	if got := len(f.rn.notified); got != restock.MaxAttempts+1 || f.queued(sku) != 0 {
		t.Fatalf("the reset row notifies and is deleted: %d calls, %d rows", got, f.queued(sku))
	}
}

func TestRestockRechecksPurchasabilityWhenItRuns(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p, sku := f.stocked(storeID, acct, "重新確認", 0, true)
	f.setStock(storeID, sku, 5, 0)

	cases := []struct {
		name   string
		change func()
		undo   func()
	}{
		{"stock back to 0", func() { f.setStock(storeID, sku, 0, 5) }, func() { f.setStock(storeID, sku, 5, 0) }},
		{"product archived", func() {
			if err := setStatusP(f.m, f.ct, storeID, p.ID, StatusArchived); err != nil {
				t.Fatal(err)
			}
		}, func() { f.activate(storeID, p.ID) }},
		{"store not exposable", func() { f.setExposable(storeID, false) }, func() { f.setExposable(storeID, true) }},
		{"product deleted", func() {
			if err := f.m.DeleteProduct(f.ct, storeID, p.ID, 0, nil); err != nil {
				t.Fatal(err)
			}
		}, func() {}},
	}
	for _, c := range cases {
		f.clearQueues()
		f.arm(sku)
		c.change()
		f.run()
		if got := f.rn.skus(); len(got) != 0 {
			t.Fatalf("%s: a row whose SKU is not purchasable must not notify, got %v", c.name, got)
		}
		if got := f.queued(sku); got != 0 {
			t.Fatalf("%s: the row is deleted, got %d", c.name, got)
		}
		c.undo()
	}
}

func TestRestockDoesNotNotifyProductUnderTakedown(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p, sku := f.stocked(storeID, acct, "措施中的商品", 5, true)
	f.arm(sku)

	sellers, err := sellerfixture.NewModule(f.d, f.clock)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sellers.CreateMeasure(f.ct, seller.CreateMeasureInput{
		AdminID: 7, StoreID: storeID, Kind: seller.MeasureContentTakedown, StatementToSeller: "商品下架", Note: "內部紀錄",
		Violation: &seller.ViolationBasis{Finding: &seller.NewFinding{Category: policy.Counterfeit, Severity: seller.SeverityLow}},
		Takedown: &seller.ContentTakedown{Contents: []seller.TakedownContent{{
			ContentRef: seller.ContentRef{Kind: contentkind.Product, ID: p.ID},
		}}},
	}); err != nil {
		t.Fatal(err)
	}

	f.advance(restock.Delay)
	f.run()
	if got := f.rn.skus(); len(got) != 0 {
		t.Fatalf("商品下架措施生效時不得發補貨通知，收到 %v", got)
	}
	if got := f.queued(sku); got != 0 {
		t.Fatalf("已處理的補貨佇列列數 = %d，預期 0", got)
	}
}

func TestRestockNotifiesWithTheLatestSnapshotOfTheSkuThatChanged(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	in := f.input("舊名")
	in.Axes = []Axis{{Name: "尺寸", Values: []string{"S", "M"}}}
	in.Skus = []SkuInput{{Currency: "TWD", Option1: "S", Price: 100}, {Currency: "TWD", Option1: "M", Price: 100}}
	p := f.create(storeID, acct, in)
	f.activate(storeID, p.ID)
	restocked, sibling := p.Skus[0].ID, p.Skus[1].ID
	f.clearQueues()

	f.setStock(storeID, restocked, 5, 0)
	if f.queued(sibling) != 0 || f.queued(restocked) != 1 {
		t.Fatalf("only the restocked SKU gets a row: sibling %d, restocked %d", f.queued(sibling), f.queued(restocked))
	}

	in2 := in
	in2.Title = "新名"
	in2.Gallery = []Image{{Token: "restock-new-cover"}}
	if _, err := updateP(f.m, f.ct, storeID, media.Uploader{ID: acct}, p.ID, in2); err != nil {
		t.Fatal(err)
	}
	f.advance(restock.Delay)
	f.run()
	if len(f.rn.notified) != 1 {
		t.Fatalf("one notification, got %+v", f.rn.notified)
	}
	got := f.rn.notified[0]
	var coverKey string
	if err := f.d.Pool().QueryRow(f.ct, `SELECT object_key FROM catalog.product_images WHERE product_id = $1 AND kind = 'GALLERY' ORDER BY position LIMIT 1`, p.ID).Scan(&coverKey); err != nil {
		t.Fatal(err)
	}
	if got.SKUID != restocked || got.ProductID != p.ID || got.StoreID != storeID || got.Name != "新名" || got.ImageKey != coverKey || coverKey == "" || !got.OccurredAt.Equal(f.clock()) {
		t.Fatalf("notification = %+v, want sku %v product %v store %d name 新名 image %q at %v", got, restocked, p.ID, storeID, coverKey, f.clock())
	}

	f.arm(sibling)
	f.run()
	if !slices.Equal(f.rn.skus(), []uuid.UUID{restocked}) {
		t.Fatalf("only the restocked SKU is notified, got %v", f.rn.skus())
	}
}

func (f *productFixture) purgeJobs(sku uuid.UUID) int {
	f.t.Helper()
	return f.count(`SELECT count(*) FROM river.river_job WHERE kind = 'catalog.restock_purge_sku' AND args->>'sku_id' = $1`, sku.String())
}

func TestDeletingAProductOrSkuEnqueuesAPurgeJobInTheDeleteTransaction(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	in := f.input("清訂閱")
	in.Axes = []Axis{{Name: "尺寸", Values: []string{"S", "M"}}}
	in.Skus = []SkuInput{{Currency: "TWD", Option1: "S", Price: 100}, {Currency: "TWD", Option1: "M", Price: 100}}
	p := f.create(storeID, acct, in)
	jc, err := jobs.NewInsertOnly(f.d)
	if err != nil {
		t.Fatal(err)
	}
	deps := f.deps(f.d, f.media)
	deps.Jobs = jc
	m := New(deps)

	keep := in
	keep.Axes = []Axis{{Name: "尺寸", Values: []string{"S"}}}
	keep.Skus = []SkuInput{{Currency: "TWD", Option1: "S", Price: 100}}
	var removed, kept uuid.UUID
	for _, sk := range p.Skus {
		if sk.Option1 == "M" {
			removed = sk.ID
		} else {
			kept = sk.ID
		}
	}
	if _, err := updateP(m, f.ct, storeID, media.Uploader{ID: acct}, p.ID, keep); err != nil {
		t.Fatal(err)
	}
	if f.purgeJobs(removed) != 1 || f.count(`SELECT count(*) FROM river.river_job WHERE kind = 'catalog.restock_purge_sku'`) != 1 {
		t.Fatalf("removing a SKU enqueues exactly that SKU's purge job, got %d", f.purgeJobs(removed))
	}
	var attempts int
	var unique bool
	var state string
	if err := f.d.Pool().QueryRow(f.ct, `SELECT max_attempts, unique_key IS NOT NULL, state::text FROM river.river_job WHERE kind = 'catalog.restock_purge_sku'`).Scan(&attempts, &unique, &state); err != nil {
		t.Fatal(err)
	}
	if attempts != 10 || !unique || state != "available" {
		t.Fatalf("the purge job is unique by args with 10 attempts, runnable at once: attempts %d unique %v state %s", attempts, unique, state)
	}
	if err := m.restock.SkusDeleted(f.ct, []uuid.UUID{removed}); err != nil {
		t.Fatal(err)
	}
	if got := f.purgeJobs(removed); got != 1 {
		t.Fatalf("a second request for the same SKU is deduplicated, got %d jobs", got)
	}

	if _, err := updateP(m, f.ct, storeID, media.Uploader{ID: acct}, p.ID, keep); err != nil {
		t.Fatal(err)
	}
	if got := f.count(`SELECT count(*) FROM river.river_job WHERE kind = 'catalog.restock_purge_sku'`); got != 1 {
		t.Fatalf("an update that keeps every SKU enqueues nothing, got %d", got)
	}

	errRollback := errors.New("rollback on purpose")
	err = f.d.InTx(f.ct, func(ctx context.Context) error {
		if err := m.DeleteProduct(ctx, storeID, p.ID, 0, nil); err != nil {
			return err
		}
		if f.purgeJobs(kept) != 0 {
			t.Error("the job must not be visible outside the delete transaction before it commits")
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatalf("transaction error = %v", err)
	}
	if got := f.purgeJobs(kept); got != 0 {
		t.Fatalf("a rolled-back delete leaves no purge job, got %d", got)
	}
	if err := m.DeleteProduct(f.ct, storeID, p.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if got := f.purgeJobs(kept); got != 1 {
		t.Fatalf("a committed delete leaves one purge job per remaining SKU, got %d", got)
	}
}

func TestRestockPurgeSKUCallsTheNotifierWithThatSKUAndReturnsItsError(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	sku := uuid.NewV7()
	f.rn.failPurge = errors.New("purge down")
	if err := f.m.restock.PurgeSKU(f.ct, sku); err == nil || !strings.Contains(err.Error(), "purge down") {
		t.Fatalf("a failing purge returns its error so River retries: %v", err)
	}
	f.rn.failPurge = nil
	if err := f.m.restock.PurgeSKU(f.ct, sku); err != nil {
		t.Fatal(err)
	}
	if len(f.rn.purged) != 2 || !slices.Equal(f.rn.purged[1], []uuid.UUID{sku}) {
		t.Fatalf("purged = %v, want the one SKU each time", f.rn.purged)
	}
}

func TestRestockRunJobIsUniqueWhileUnfinished(t *testing.T) {
	t.Parallel()
	d := pg.NewDB(t, testdb.Jobs())
	jc, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	insert := func() bool {
		t.Helper()
		inserted, err := jc.EnqueueReport(ctx, restock.RunArgs{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return inserted
	}
	setState := func(to, from string) {
		t.Helper()
		if _, err := d.Pool().Exec(ctx, `UPDATE river.river_job SET state = $1::river.river_job_state, attempted_at = now(), attempt = 1, attempted_by = ARRAY['test'], finalized_at = CASE WHEN $1 = 'completed' THEN now() END WHERE state = $2::river.river_job_state`, to, from); err != nil {
			t.Fatal(err)
		}
	}
	if !insert() {
		t.Fatal("the first run job must be inserted")
	}
	if insert() {
		t.Fatal("a run job is skipped while one is available")
	}
	setState("running", "available")
	if insert() {
		t.Fatal("a run job is skipped while one is running")
	}
	setState("completed", "running")
	if !insert() {
		t.Fatal("a run job is inserted again once the previous one completed")
	}
}

func TestRestockOrphanSweepRequeuesDeletedSKUsThatStillHaveSubscribers(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	gone := f.create(storeID, acct, f.input("已刪"))
	kept := f.create(storeID, acct, f.input("還在"))
	jc, err := jobs.NewInsertOnly(f.d)
	if err != nil {
		t.Fatal(err)
	}
	deps := f.deps(f.d, f.media)
	deps.Jobs = jc
	m := New(deps)
	if err := m.DeleteProduct(f.ct, storeID, gone.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	f.exec(`DELETE FROM river.river_job WHERE kind = 'catalog.restock_purge_sku'`)
	f.rn.subscribed = []uuid.UUID{gone.Skus[0].ID, kept.Skus[0].ID}

	n, err := m.SweepDeletedSKUs(f.ct)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || f.purgeJobs(gone.Skus[0].ID) != 1 || f.purgeJobs(kept.Skus[0].ID) != 0 {
		t.Fatalf("swept %d, deleted SKU jobs %d, live SKU jobs %d", n, f.purgeJobs(gone.Skus[0].ID), f.purgeJobs(kept.Skus[0].ID))
	}
}

func TestRestockPurgeReleasesOnlyBuyersNobodyHolds(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	buyerOf := func(account int64) int64 {
		var id int64
		if err := f.d.Pool().QueryRow(f.ct, `INSERT INTO buyer.buyers (account_id, display_name, created_at, updated_at) VALUES ($1, 'b', now(), now()) RETURNING buyer_id`, account).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	held, free := buyerOf(9001), buyerOf(9002)
	registry := preservation.New(f.d, time.Now)
	if err := f.d.InTx(f.ct, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Account(9001), preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}, preservation.Indefinite())
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.m.restock.PurgeSKU(f.ct, uuid.NewV7()); err != nil {
		t.Fatal(err)
	}

	var released []int64
	err := f.d.InTx(f.ct, func(ctx context.Context) error {
		var err error
		released, err = f.rn.release(ctx, []int64{held, free})
		return err
	})

	if err != nil || !slices.Equal(released, []int64{free}) {
		t.Fatalf("released = %v（%v），預期只有 %d", released, err, free)
	}
}
