//go:build integration

package catalog

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/restock"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *productFixture) stocked(storeID ids.StoreID, acct ids.AccountID, title string, stock int32, active bool) (Product, ids.SkuID) {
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

func (f *productFixture) queued(sku ids.SkuID) int {
	f.t.Helper()
	return f.count(`SELECT count(*) FROM catalog.restock_queue WHERE sku_id = $1`, sku)
}

type queueRow struct {
	DueAt        time.Time
	ClaimedUntil *time.Time
	ClaimToken   *uuid.UUID
	Attempts     int32
	LastError    *string
	FailedAt     *time.Time
}

func (f *productFixture) row(table string, sku ids.SkuID) queueRow {
	f.t.Helper()
	var r queueRow
	err := f.d.Pool().QueryRow(f.ct, `SELECT due_at, claimed_until, claim_token, attempts, last_error, failed_at FROM catalog.`+table+` WHERE sku_id = $1`, sku).
		Scan(&r.DueAt, &r.ClaimedUntil, &r.ClaimToken, &r.Attempts, &r.LastError, &r.FailedAt)
	if err != nil {
		f.t.Fatalf("%s row of %v: %v", table, sku, err)
	}
	return r
}

func (f *productFixture) arm(sku ids.SkuID) {
	f.t.Helper()
	f.exec(`INSERT INTO catalog.restock_queue (sku_id, due_at) VALUES ($1, $2)
		ON CONFLICT (sku_id) DO UPDATE SET due_at = $2, claimed_until = NULL, claim_token = NULL, attempts = 0, last_error = NULL, failed_at = NULL`, sku, f.clock())
}

func (f *productFixture) waitAs(buyerID ids.BuyerID, sku ids.SkuID) {
	f.t.Helper()
	f.exec(`INSERT INTO catalog.restock_subscriptions (buyer_id, sku_id, product_id, created_at)
		SELECT $1, s.id, s.product_id, $3 FROM catalog.product_skus s WHERE s.id = $2
		ON CONFLICT DO NOTHING`, buyerID, sku, f.clock())
}

func (f *productFixture) wait(sku ids.SkuID) {
	f.t.Helper()
	f.waitAs(idfixture.Buyer(1), sku)
}

func (f *productFixture) run() {
	f.t.Helper()
	f.drain()
}

func (f *productFixture) drain() {
	f.t.Helper()
	if err := f.m.restock.Run(f.ct); err != nil {
		f.t.Fatal(err)
	}
}

func (f *productFixture) queueRestock(sku ids.SkuID) {
	f.t.Helper()
	f.wait(sku)
	f.drain()
	if got := f.queued(sku); got != 1 {
		f.t.Fatalf("a purchasable SKU with a subscriber is queued, got %d rows", got)
	}
}

func (f *productFixture) cycle() {
	f.t.Helper()
	f.drain()
	f.advance(restock.Delay)
	f.drain()
}

func (f *productFixture) setStock(storeID ids.StoreID, sku ids.SkuID, quantity, expected int32) {
	f.t.Helper()
	if err := f.m.SetStock(f.ct, storeID, sku, quantity, expected, nil); err != nil {
		f.t.Fatal(err)
	}
}

func TestRestockIsNotifiedAfterStockReturnsByEveryPath(t *testing.T) {
	t.Parallel()
	type env struct {
		f       *productFixture
		storeID ids.StoreID
		sku     ids.SkuID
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
			f.wait(sku)
			f.cycle()
			if got := f.queued(sku); got != 0 || len(f.rn.skus()) != 0 {
				t.Fatalf("an out-of-stock SKU is neither queued nor notified: %d rows, %v", got, f.rn.skus())
			}
			if err := p.act(e); err != nil {
				t.Fatal(err)
			}
			f.drain()
			if got := f.queued(sku); got != 1 {
				t.Fatalf("a restocked SKU with a subscriber is queued once, got %d", got)
			}
			r := f.row("restock_queue", sku)
			if want := f.clock().Add(restock.Delay); !r.DueAt.Equal(want) || r.ClaimedUntil != nil || r.Attempts != 0 || r.FailedAt != nil {
				t.Fatalf("the row is due %v after the scan, unclaimed, no failures: %+v, want due %v", restock.Delay, r, want)
			}
			f.advance(restock.Delay)
			f.drain()
			if got := f.rn.skus(); !slices.Equal(got, []ids.SkuID{sku}) || f.queued(sku) != 0 {
				t.Fatalf("the restocked SKU is notified and the row removed: %v, %d rows", got, f.queued(sku))
			}
		})
	}
}

func TestRestockIsNotifiedWhenAProductBecomesActiveWithStock(t *testing.T) {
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
			}
			f.wait(sku)
			f.cycle()
			if got := f.rn.skus(); len(got) != 0 {
				t.Fatalf("a %s product is not notified, got %v", from, got)
			}
			f.activate(storeID, p.ID)
			f.cycle()
			if got := f.rn.skus(); !slices.Equal(got, []ids.SkuID{sku}) {
				t.Fatalf("the activated stocked SKU is notified, got %v", got)
			}
		})
	}
}

func TestRestockNotifiesOnlyTheSubscribedSkuThatHasStock(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, small, medium := f.twoSizes(storeID, acct)
	f.wait(small)
	f.wait(medium)
	f.setStock(storeID, medium, 6, 0)
	f.cycle()
	if got := f.rn.skus(); !slices.Equal(got, []ids.SkuID{medium}) {
		t.Fatalf("only the SKU that has stock is notified, got %v", got)
	}
	if got := f.count(`SELECT count(*) FROM catalog.restock_queue`); got != 0 {
		t.Fatalf("every processed row is deleted, %d left", got)
	}
}

func TestRestockIsNotifiedOnceTheProductIsVisibleAgain(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		hide func(f *productFixture, storeID ids.StoreID, product ids.ProductID)
		show func(f *productFixture, storeID ids.StoreID, product ids.ProductID)
	}{
		{"held for review",
			func(f *productFixture, _ ids.StoreID, p ids.ProductID) {
				f.exec(`INSERT INTO catalog.match_holds (product_id, created_at) VALUES ($1, $2)`, p, f.clock())
			},
			func(f *productFixture, _ ids.StoreID, p ids.ProductID) {
				f.exec(`DELETE FROM catalog.match_holds WHERE product_id = $1`, p)
			}},
		{"taken down",
			func(f *productFixture, _ ids.StoreID, p ids.ProductID) {
				f.exec(`INSERT INTO catalog.content_takedowns (measure_id, product_id) VALUES ($1, $2)`, uuid.NewV7(), p)
			},
			func(f *productFixture, _ ids.StoreID, p ids.ProductID) {
				f.exec(`DELETE FROM catalog.content_takedowns WHERE product_id = $1`, p)
			}},
		{"store suspended",
			func(f *productFixture, storeID ids.StoreID, _ ids.ProductID) { f.setExposable(storeID, false) },
			func(f *productFixture, storeID ids.StoreID, _ ids.ProductID) { f.setExposable(storeID, true) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newProductFixture(t)
			storeID, acct := f.store()
			p, sku := f.stocked(storeID, acct, "看不到", 0, true)
			f.wait(sku)
			c.hide(f, storeID, p.ID)
			f.setStock(storeID, sku, 5, 0)
			f.cycle()
			if got := f.queued(sku); got != 0 || len(f.rn.skus()) != 0 {
				t.Fatalf("a hidden product is neither queued nor notified: %d rows, %v", got, f.rn.skus())
			}
			c.show(f, storeID, p.ID)
			f.cycle()
			f.cycle()
			if got := f.rn.skus(); !slices.Equal(got, []ids.SkuID{sku}) {
				t.Fatalf("the restock is notified once after the product is visible again, got %v", got)
			}
		})
	}
}

func TestRestockOnlyQueuesWhatCanBeBoughtByAnOpenBuyer(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()

	_, empty := f.stocked(storeID, acct, "缺貨", 0, true)
	_, draft := f.stocked(storeID, acct, "草稿", 5, false)
	gone, deleted := f.stocked(storeID, acct, "已刪", 5, true)
	_, closedOnly := f.stocked(storeID, acct, "只剩關閉買家", 5, true)
	_, unwanted := f.stocked(storeID, acct, "沒人訂", 5, true)
	f.wait(empty)
	f.wait(draft)
	f.wait(deleted)
	if err := f.m.DeleteProduct(f.ct, storeID, gone.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	closed := f.buyer()
	f.waitAs(closed.id, closedOnly)
	if err := f.buyers.CloseForDeletion(f.ct, closed.id); err != nil {
		t.Fatal(err)
	}
	f.drain()
	for name, sku := range map[string]ids.SkuID{"out of stock": empty, "draft": draft, "deleted": deleted, "closed buyer only": closedOnly, "no subscriber": unwanted} {
		if got := f.queued(sku); got != 0 {
			t.Errorf("%s: must not be queued, got %d rows", name, got)
		}
	}
}

func TestRestockQueuedRowKeepsItsDueTime(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, sku := f.stocked(storeID, acct, "合併", 5, true)
	f.queueRestock(sku)
	first := f.row("restock_queue", sku)
	f.advance(time.Minute)
	f.setStock(storeID, sku, 0, 5)
	f.setStock(storeID, sku, 3, 0)
	f.drain()
	if r := f.row("restock_queue", sku); !r.DueAt.Equal(first.DueAt) {
		t.Fatalf("a later scan leaves the queued row as it is: %+v, first %+v", r, first)
	}
	f.advance(restock.Delay - time.Minute)
	f.drain()
	f.drain()
	if got := f.rn.skus(); !slices.Equal(got, []ids.SkuID{sku}) {
		t.Fatalf("restocks within the delay notify once, got %v", got)
	}
}

func TestRestockSoldOutWithinTheDelayWaitsForTheNextRestock(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, sku := f.stocked(storeID, acct, "又賣完", 5, true)
	f.queueRestock(sku)
	f.setStock(storeID, sku, 0, 5)
	f.advance(restock.Delay)
	f.drain()
	if got := f.queued(sku); got != 0 || len(f.rn.skus()) != 0 {
		t.Fatalf("sold out before the delay ended: %d rows, %v", got, f.rn.skus())
	}
	f.setStock(storeID, sku, 2, 0)
	f.cycle()
	if got := f.rn.skus(); !slices.Equal(got, []ids.SkuID{sku}) {
		t.Fatalf("the next restock notifies the kept subscriber, got %v", got)
	}
}

func TestRestockedDuringProcessingNotifiesOnce(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, sku := f.stocked(storeID, acct, "處理中補貨", 5, true)
	f.queueRestock(sku)
	f.advance(restock.Delay)
	f.rn.onNotify = func() {
		f.setStock(storeID, sku, 0, 5)
		f.setStock(storeID, sku, 3, 0)
	}
	f.drain()
	f.rn.onNotify = nil
	f.cycle()
	if got := f.rn.skus(); !slices.Equal(got, []ids.SkuID{sku}) || f.queued(sku) != 0 {
		t.Fatalf("one notification and no leftover row: %v, %d rows", got, f.queued(sku))
	}
}

func TestRestockSoldOutDuringFanOutKeepsTheRemainingSubscribers(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p, sku := f.stocked(storeID, acct, "分批中賣完", 5, true)
	const subscribers = model.MaxRestockBatch + 5
	f.exec(`INSERT INTO catalog.restock_subscriptions (buyer_id, sku_id, product_id, created_at) SELECT ('00000000-0000-7000-800b-' || lpad(to_hex(g), 12, '0'))::uuid, $1, $2, $3 FROM generate_series(1, $4::int) g`, sku, p.ID, f.clock(), subscribers)
	f.drain()
	f.advance(restock.Delay)
	sold := false
	f.rn.onNotify = func() {
		if !sold {
			sold = true
			f.setStock(storeID, sku, 0, 5)
		}
	}
	f.drain()
	f.rn.onNotify = nil
	if got := f.subscriptions(`sku_id = $1`, sku); got != subscribers-model.MaxRestockBatch || f.queued(sku) != 0 {
		t.Fatalf("after selling out the rest stay subscribed: %d left, %d rows", got, f.queued(sku))
	}
	f.setStock(storeID, sku, 3, 0)
	f.cycle()
	if got := f.subscriptions(`sku_id = $1`, sku); got != 0 || len(f.rn.notified) != subscribers {
		t.Fatalf("the next restock notifies the rest once: %d left, %d notifications", got, len(f.rn.notified))
	}
}

func TestRestockAfterNotifyingAndSellingOutNotifiesNewSubscribers(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, sku := f.stocked(storeID, acct, "再次補貨", 5, true)
	f.wait(sku)
	f.cycle()
	f.setStock(storeID, sku, 0, 5)
	f.waitAs(idfixture.Buyer(2), sku)
	f.cycle()
	f.setStock(storeID, sku, 4, 0)
	f.cycle()
	f.cycle()
	got := []ids.BuyerID{}
	for _, e := range f.rn.notified {
		got = append(got, e.BuyerID)
	}
	if !slices.Equal(got, []ids.BuyerID{idfixture.Buyer(1), idfixture.Buyer(2)}) {
		t.Fatalf("each subscription is notified exactly once, got %v", got)
	}
}

func TestRestockClaimedRowIsReprocessedOnlyAfterTheLeaseExpires(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, sku := f.stocked(storeID, acct, "crash", 5, true)
	f.queueRestock(sku)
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
	if got := f.rn.skus(); !slices.Equal(got, []ids.SkuID{sku}) {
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
	_, sku := f.stocked(storeID, acct, "崩潰", 5, true)
	f.queueRestock(sku)
	f.advance(restock.Delay)

	var seen int32
	f.rn.onNotify = func() {
		seen = f.row("restock_queue", sku).Attempts
		panic("crash")
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { _ = recover() }()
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
	_, sku := f.stocked(storeID, acct, "關機", 5, true)
	f.queueRestock(sku)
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
	_, sku := f.stocked(storeID, acct, "失敗", 5, true)
	f.queueRestock(sku)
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
	stoppedAt, due := *r.FailedAt, r.DueAt
	f.advance(stoppedAt.Add(restock.FailedRetryAfter - time.Second).Sub(f.clock()))
	f.run()
	f.run()
	r = f.row("restock_queue", sku)
	if r.FailedAt == nil || !r.FailedAt.Equal(stoppedAt) || r.Attempts != restock.MaxAttempts || !r.DueAt.Equal(due) || len(f.rn.notified) != restock.MaxAttempts {
		t.Fatalf("a stopped row is left alone for a day: %+v, %d calls", r, len(f.rn.notified))
	}

	f.rn.failNotify = nil
	f.advance(time.Second)
	f.run()
	r = f.row("restock_queue", sku)
	if r.FailedAt != nil || r.Attempts != 0 || r.LastError != nil || !r.DueAt.Equal(f.clock().Add(restock.Delay)) {
		t.Fatalf("after a day the stopped row is queued again from scratch: %+v", r)
	}
	f.advance(restock.Delay)
	f.run()
	if got := len(f.rn.notified); got != restock.MaxAttempts+1 || f.queued(sku) != 0 {
		t.Fatalf("the reset row notifies and is deleted: %d calls, %d rows", got, f.queued(sku))
	}
}

func TestRestockAfterAStoppedRowSoldOutStartsFresh(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	_, sku := f.stocked(storeID, acct, "失敗後賣完再補", 5, true)
	f.queueRestock(sku)
	f.exec(`UPDATE catalog.restock_queue SET failed_at = $2, attempts = $3, last_error = 'down' WHERE sku_id = $1`, sku, f.clock(), restock.MaxAttempts)
	f.run()
	if r := f.row("restock_queue", sku); r.FailedAt == nil {
		t.Fatalf("a stopped row stays while the SKU is still purchasable: %+v", r)
	}
	f.setStock(storeID, sku, 0, 5)
	f.run()
	f.setStock(storeID, sku, 3, 0)
	f.cycle()
	if got := f.rn.skus(); !slices.Equal(got, []ids.SkuID{sku}) || f.queued(sku) != 0 {
		t.Fatalf("the next restock notifies without waiting a day: %v, %d rows", got, f.queued(sku))
	}
}

func TestRestockRechecksPurchasabilityWhenItRuns(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p, sku := f.stocked(storeID, acct, "重新確認", 5, true)
	f.wait(sku)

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
	f.wait(sku)
	f.arm(sku)

	measureID := ids.New[ids.MeasureID](uuid.NewV7)
	if err := f.d.InTx(f.ct, func(ctx context.Context) error {
		return f.m.product.ApplyTakedown(ctx, measureID, []ids.ProductID{p.ID})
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

	f.wait(restocked)
	f.wait(sibling)
	f.setStock(storeID, restocked, 5, 0)
	f.run()
	if f.queued(sibling) != 0 || f.queued(restocked) != 1 {
		t.Fatalf("only the restocked SKU gets a row: sibling %d, restocked %d", f.queued(sibling), f.queued(restocked))
	}

	in2 := in
	in2.Title = "新名"
	in2.Gallery = []Image{{Token: "restock-new-cover"}}
	if _, err := updateP(f.m, f.ct, storeID, media.Uploader{AccountID: acct}, p.ID, in2); err != nil {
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
	if got.SKUID != restocked || got.ProductID != p.ID || got.ProductName != "新名" || got.ImageKey != coverKey || coverKey == "" || !got.OccurredAt.Equal(f.clock()) {
		t.Fatalf("notification = %+v, want sku %v product %v name 新名 image %q at %v", got, restocked, p.ID, coverKey, f.clock())
	}

	f.arm(sibling)
	f.run()
	if !slices.Equal(f.rn.skus(), []ids.SkuID{restocked}) {
		t.Fatalf("only the restocked SKU is notified, got %v", f.rn.skus())
	}
}

func TestRestockRunJobIsUniqueWhileUnfinished(t *testing.T) {
	t.Parallel()
	d := pg.NewDB(t, testdb.Jobs())
	jc, err := jobs.NewInsertOnly(d, slog.New(slog.DiscardHandler))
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
