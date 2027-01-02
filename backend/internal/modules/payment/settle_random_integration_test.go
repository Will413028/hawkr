//go:build integration

package payment_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type randomWorld struct {
	f        *chargeFixture
	rng      *rand.Rand
	orders   []randomOrder
	steps    []string
	accounts map[ids.StoreID]string
}

type randomOrder struct {
	no       string
	amount   int64
	store    ids.StoreID
	released bool
}

func (w *randomWorld) log(format string, args ...any) {
	w.steps = append(w.steps, fmt.Sprintf(format, args...))
}

func newRandomWorld(t *testing.T, seed uint64) *randomWorld {
	t.Helper()
	f := setupCharge(t)
	w := &randomWorld{f: f, rng: rand.New(rand.NewPCG(seed, seed*7919+1))} //nolint:gosec // 固定種子的測試事件序列，不是安全用途
	amounts := []int64{100, 250, 80, 500}
	for i, amount := range amounts {
		store := idfixture.Store(7)
		if i == 3 {
			store = idfixture.Store(8)
		}
		no := fmt.Sprintf("RND-%d-%d", seed, i)
		f.order(no, idfixture.Buyer(11), store, amount)
		p := f.create(t, idfixture.Buyer(11), no)
		must(t, f.fake.Settle(f.externalOf(t, no), PaymentStateSucceeded, f.now))
		f.sync(t, p.ID)
		w.orders = append(w.orders, randomOrder{no: no, amount: amount, store: store})
	}
	w.accounts = map[ids.StoreID]string{idfixture.Store(7): f.openAccount(t, idfixture.Store(7)), idfixture.Store(8): f.openAccount(t, idfixture.Store(8))}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("seed=%d\n%s", seed, strings.Join(w.steps, "\n"))
		}
	})
	return w
}

func (w *randomWorld) refundable(t *testing.T, o randomOrder) int64 {
	t.Helper()
	taken := w.f.count(t, "SELECT COALESCE(SUM(r.amount), 0)::bigint FROM payment.refunds r JOIN payment.payment_orders o ON o.id = r.payment_order_id WHERE o.order_no = $1 AND r.status <> 'WAIVED'", o.no)
	return o.amount - taken
}

func (w *randomWorld) step(t *testing.T) {
	t.Helper()
	f := w.f
	ctx := context.Background()
	o := &w.orders[w.rng.IntN(len(w.orders))]
	switch w.rng.IntN(15) {
	case 0, 1:
		if !o.released {
			w.log("release %s", o.no)
			f.release(t, o.no)
			o.released = true
		}
	case 2, 3:
		left := w.refundable(t, *o)
		if left <= 0 {
			return
		}
		amt := 1 + w.rng.Int64N(left)
		mode := w.rng.IntN(4)
		w.log("refund %s %d mode %d", o.no, amt, mode)
		key := uuid.NewV7().String()
		switch mode {
		case 0:
			f.fake.NextRefundState(ChargeRefundPending)
			f.createRefund(t, o.no, key, amt, false)
		case 1:
			f.fake.NextRefundState(ChargeRefundPending)
			r := f.createRefund(t, o.no, key, amt, false)
			_ = f.runRefund(r.ID, false)
		case 2:
			f.fake.NextRefundState(ChargeRefundSucceeded)
			r := f.createRefund(t, o.no, key, amt, false)
			_ = f.runRefund(r.ID, false)
		case 3:
			f.fake.FailRefund(fmt.Errorf("%w：拒絕", ErrChargePermanent))
			r := f.createRefund(t, o.no, key, amt, false)
			_ = f.runRefund(r.ID, false)
		}
	case 4:
		w.progressRefunds(t)
	case 5:
		switch w.rng.IntN(10) {
		case 0, 1:
			w.log("inject transfer throttled")
			f.fake.FailTransfer(errThrottled)
		case 2, 3:
			w.log("inject transfer platform balance")
			f.fake.FailTransfer(errPlatformBalance)
		case 4:
			w.log("inject transfer refused")
			f.fake.FailTransfer(refused("rnd"))
		case 5, 6, 7:
			w.log("inject transfer lost reply")
			f.fake.FailTransferAfterCreate(errLost)
		}
	case 6:
		switch w.rng.IntN(6) {
		case 0, 1:
			w.log("inject reversal throttled")
			f.fake.FailReversal(errThrottled)
		case 2:
			w.log("inject reversal refused")
			f.fake.FailReversal(refused("rnd"))
		case 3, 4:
			w.log("inject reversal lost reply")
			f.fake.FailReversalAfterCreate(errLost)
		}
	case 7:
		d := time.Duration(1+w.rng.IntN(180)) * time.Minute
		if w.rng.IntN(8) == 0 {
			d = 25 * time.Hour
		}
		w.log("advance %v", d)
		f.now = f.now.Add(d)
	case 8:
		store := idfixture.Store(int64(7 + w.rng.IntN(2)))
		active := w.rng.IntN(3) != 0
		w.log("account of store %s transfers active=%v", store, active)
		f.setTransfers(t, store, w.accounts[store], active)
	case 13:
		w.log("drive calling movements")
		w.driveCalling(t)
	case 14:
		w.failASucceededRefund(t)
	case 9, 10, 11, 12:
		w.log("settle")
		f.settle(t)
	}
	_ = ctx
}

func (w *randomWorld) progressRefunds(t *testing.T) {
	t.Helper()
	f := w.f
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, "SELECT r.id, r.status, COALESCE(c.external_refund_id, '') FROM payment.refunds r LEFT JOIN payment.refund_current_attempts c ON c.refund_id = r.id WHERE r.status IN ('PENDING', 'REFUNDING') ORDER BY r.id")
	must(t, err)
	type r struct {
		id     ids.RefundID
		status string
		ext    string
	}
	var todo []r
	for rows.Next() {
		var x r
		must(t, rows.Scan(&x.id, &x.status, &x.ext))
		todo = append(todo, x)
	}
	rows.Close()
	for _, x := range todo {
		switch {
		case x.status == "PENDING":
			f.fake.NextRefundState(ChargeRefundPending)
			w.log("run refund %s", x.id)
			_ = f.runRefund(x.id, false)
		case w.rng.IntN(2) == 0:
			w.log("refund %s succeeds", x.id)
			must(t, f.fake.SetRefundState(x.ext, ChargeRefundSucceeded, ""))
			f.syncRefund(t, ctx, x.id)
		default:
			w.log("refund %s fails", x.id)
			must(t, f.fake.SetRefundState(x.ext, ChargeRefundFailed, "declined"))
			f.syncRefund(t, ctx, x.id)
		}
	}
}

func (w *randomWorld) failASucceededRefund(t *testing.T) {
	t.Helper()
	f := w.f
	ctx := context.Background()
	var id ids.RefundID
	var ext string
	err := f.db.Conn(ctx).QueryRow(ctx, "SELECT r.id, c.external_refund_id FROM payment.refunds r JOIN payment.refund_current_attempts c ON c.refund_id = r.id WHERE r.status = 'SUCCEEDED' ORDER BY r.id LIMIT 1 OFFSET $1", w.rng.IntN(3)).Scan(&id, &ext)
	if err != nil {
		return
	}
	w.log("succeeded refund %s fails", id)
	must(t, f.fake.SetRefundState(ext, ChargeRefundFailed, "declined"))
	f.syncRefund(t, ctx, id)
}

func (w *randomWorld) driveCalling(t *testing.T) {
	t.Helper()
	f := w.f
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, "SELECT id FROM payment.movements WHERE status = 'CALLING' ORDER BY id")
	must(t, err)
	var called []ids.MovementID
	for rows.Next() {
		var id ids.MovementID
		must(t, rows.Scan(&id))
		called = append(called, id)
	}
	rows.Close()
	for _, id := range called {
		_ = f.sendMovement(id, false)
	}
}

func (w *randomWorld) invariants(t *testing.T) {
	t.Helper()
	for _, o := range w.orders {
		moved := w.f.moved(t, o.no)
		if moved < 0 || moved > o.amount {
			t.Fatalf("%s 已移動 %d，不在 0..%d", o.no, moved, o.amount)
		}
		if !o.released && moved != 0 {
			t.Fatalf("%s 還沒放行卻移動了 %d", o.no, moved)
		}
	}
	w.f.ledgerAgrees(t)
	for store := range w.accounts {
		w.f.balancesAddUp(t, store)
	}
	w.f.noViolations(t)
}

func (w *randomWorld) entitled(t *testing.T, o randomOrder) int64 {
	t.Helper()
	return o.amount - w.f.count(t, "SELECT COALESCE(SUM(r.amount), 0)::bigint FROM payment.refunds r JOIN payment.payment_orders o ON o.id = r.payment_order_id WHERE o.order_no = $1 AND r.status <> 'WAIVED'", o.no)
}

func (w *randomWorld) heal(t *testing.T) {
	t.Helper()
	f := w.f
	ctx := context.Background()
	for round := 0; round < 12; round++ {
		w.progressRefunds(t)
		n := f.count(t, "SELECT count(*) FROM payment.refunds WHERE status IN ('PENDING', 'REFUNDING')")
		if n == 0 {
			break
		}
	}
	if n := f.count(t, "SELECT count(*) FROM payment.refunds WHERE status IN ('PENDING', 'REFUNDING')"); n != 0 {
		t.Fatalf("退款沒有走到終局：%d 筆", n)
	}
	w.log("heal")
	quiet := 0
	for round := 0; round < 80 && quiet < 3; round++ {
		before := f.count(t, "SELECT count(*) FROM payment.movements") + f.count(t, "SELECT count(*) FROM payment.movements WHERE status = 'SUCCEEDED'")
		f.now = f.now.Add(26 * time.Hour)
		must(t, f.module.RunSettle(ctx))
		w.driveCalling(t)
		f.settle(t)
		after := f.count(t, "SELECT count(*) FROM payment.movements") + f.count(t, "SELECT count(*) FROM payment.movements WHERE status = 'SUCCEEDED'")
		if after == before && f.count(t, "SELECT count(*) FROM payment.movements WHERE status = 'CALLING'") == 0 {
			quiet++
		} else {
			quiet = 0
		}
	}
	if quiet < 3 {
		t.Fatal("八十輪之後仍沒有靜止")
	}
}

func (w *randomWorld) atRest(t *testing.T) {
	t.Helper()
	f := w.f
	for _, o := range w.orders {
		if got, want := f.count(t, "SELECT COALESCE(SUM(e.net), 0)::bigint FROM payment.earnings_entries e JOIN payment.payment_orders o ON o.id = e.payment_order_id WHERE o.order_no = $1", o.no), w.entitled(t, o); got != want {
			t.Fatalf("%s 靜止之後明細合計 %d，應得 %d", o.no, got, want)
		}
		moved := f.moved(t, o.no)
		reason := f.blockedReason(t, o.no)
		if !o.released {
			if moved != 0 {
				t.Fatalf("%s 沒放行卻有 %d", o.no, moved)
			}
			continue
		}
		switch reason {
		case "":
			if want := w.entitled(t, o); moved != want {
				t.Fatalf("%s 靜止之後已移動 %d，應得 %d，沒有卡住的原因", o.no, moved, want)
			}
		case "ACCOUNT_INACTIVE":
			if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND transfers_active", o.store) != 0 {
				t.Fatalf("%s 帳戶已開通，卻還停在帳戶未開通", o.no)
			}
			if want := w.entitled(t, o); moved >= want {
				t.Fatalf("%s 已移動 %d 不小於應得 %d，卻停在帳戶未開通", o.no, moved, want)
			}
		case "PROVIDER_REFUSED":
		default:
			t.Fatalf("%s 靜止之後原因 %q", o.no, reason)
		}
		if n := f.count(t, "SELECT count(*) FROM payment.movements m JOIN payment.payment_orders o ON o.id = m.payment_order_id WHERE o.order_no = $1 AND m.status IN ('CALLING', 'ANOMALY')", o.no); n != 0 {
			t.Fatalf("%s 還有 %d 筆未定的移動", o.no, n)
		}
	}
}

func TestRandomEventSequencesSettleEveryOrderOrLeaveItBlockedWithAReason(t *testing.T) {
	t.Parallel()
	for seed := uint64(1); seed <= 16; seed++ {
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			t.Parallel()
			w := newRandomWorld(t, seed)
			for i := 0; i < 120; i++ {
				w.step(t)
				w.invariants(t)
			}
			w.heal(t)
			w.invariants(t)
			w.atRest(t)
			w.log("activate every account")
			for store, ext := range w.accounts {
				f := w.f
				f.setTransfers(t, store, ext, true)
			}
			w.heal(t)
			w.invariants(t)
			w.atRest(t)
			t.Logf("seed %d：移動 %d 列，其中失敗 %d 列，退款 %d 筆", seed, w.f.count(t, "SELECT count(*) FROM payment.movements"), w.f.count(t, "SELECT count(*) FROM payment.movements WHERE status = 'FAILED'"), w.f.count(t, "SELECT count(*) FROM payment.refunds"))
		})
	}
}

func TestRefundsWrittenWhileTheReconcilerRunsAreNeverLost(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	orders := []string{"CON-1", "CON-2", "CON-3"}
	for _, no := range orders {
		f.ready(t, no, 300)
	}
	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			_ = f.module.RunSettle(ctx)
			jobIDs, err := f.jobIDsErr(kindMovementSend, "movement_id")
			if err != nil {
				t.Error(err)
				return
			}
			for _, id := range jobIDs {
				_ = f.sendMovement(ids.From[ids.MovementID](id), false)
			}
		}
	}()
	for i := 0; i < 12; i++ {
		no := orders[i%len(orders)]
		f.fake.NextRefundState(ChargeRefundSucceeded)
		r, err := f.module.CreatePaymentRefund(ctx, RefundRequest{OrderNo: no, Amount: 10, RequestKey: fmt.Sprintf("con-%d", i)})
		must(t, err)
		_ = f.runRefund(r.ID, false)
	}
	close(stop)
	wg.Wait()
	f.settle(t)
	for _, no := range orders {
		if got := f.moved(t, no); got != 300-40 || f.blockedReason(t, no) != "" {
			t.Fatalf("%s 已移動 %d，預期 %d，原因 %q", no, got, 300-40, f.blockedReason(t, no))
		}
	}
	f.noViolations(t)
}
