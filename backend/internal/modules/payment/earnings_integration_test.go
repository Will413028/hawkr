//go:build integration

package payment_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestTheEarningsLedgerListsOrderRefundTransferAndReversalWithSigns(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "E-1", 100)
	f.settle(t)
	r := f.acceptedRefund(t, "E-1", "k", 30)
	f.finishRefund(t, r, ChargeRefundSucceeded, "")
	f.settle(t)
	page, err := f.module.ListEarnings(context.Background(), 7, EarningsFilter{OrderNo: "E-1"}, nil, 50)
	must(t, err)
	got := map[EarningsType]int64{}
	for _, e := range page.Entries {
		got[e.Type] += e.Amount
	}
	if len(page.Entries) != 4 || got[EarningsOrder] != 100 || got[EarningsRefund] != -30 || got[EarningsTransfer] != 100 || got[EarningsReversal] != -30 {
		t.Fatalf("明細=%+v", page.Entries)
	}
}

func TestTheOrderEarningsNetIsWhatWasMovedAndAnOutstandingAmountWaitsForTheAccount(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "E-2", 100)
	f.release(t, "E-2")
	f.settle(t)
	got, err := f.module.OrderEarnings(ctx, 7, "E-2")
	must(t, err)
	if got.NetAmount != 0 || got.Outstanding == nil || *got.Outstanding != 100 || got.HoldReason != "PAYOUT_ACCOUNT_INACTIVE" {
		t.Fatalf("帳戶未開通：%+v", got)
	}
	f.enableAccount(t, 7, "acct_7", true)
	f.requeue(t, "E-2")
	f.settle(t)
	got, err = f.module.OrderEarnings(ctx, 7, "E-2")
	must(t, err)
	if got.NetAmount != 100 || got.Outstanding != nil || got.HoldReason != "" {
		t.Fatalf("轉帳之後：%+v", got)
	}
}

func TestTheOrderEarningsOfAnotherStoreIsNotFound(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "E-3", 100)
	_, err := f.module.OrderEarnings(context.Background(), 8, "E-3")
	wantKind(t, err, apperr.KindNotFound, "別家店的訂單")
	page, err := f.module.ListEarnings(context.Background(), 8, EarningsFilter{}, nil, 10)
	must(t, err)
	if len(page.Entries) != 0 {
		t.Fatalf("別家店看到了明細：%+v", page.Entries)
	}
}

func TestTheEarningsLedgerPagesNewestFirstAndFiltersByTime(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "E-4", 100)
	f.settle(t)
	ctx := context.Background()
	first, err := f.module.ListEarnings(ctx, 7, EarningsFilter{}, nil, 1)
	must(t, err)
	if len(first.Entries) != 1 || first.Next == nil {
		t.Fatalf("第一頁=%+v", first)
	}
	second, err := f.module.ListEarnings(ctx, 7, EarningsFilter{}, first.Next, 1)
	must(t, err)
	if len(second.Entries) != 1 || second.Entries[0].ID == first.Entries[0].ID {
		t.Fatalf("第二頁=%+v", second)
	}
	future := f.now.Add(24 * time.Hour)
	none, err := f.module.ListEarnings(ctx, 7, EarningsFilter{From: &future}, nil, 10)
	must(t, err)
	if len(none.Entries) != 0 {
		t.Fatalf("時間篩選=%+v", none.Entries)
	}
}

func TestEachStoreSeesOnlyItsOwnOrderRefundTransferAndReversalRows(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.ready(t, "E-7", 100)
	f.order("E-8", 12, 8, 60)
	p := f.create(t, 12, "E-8")
	must(t, f.fake.Settle(f.externalOf(t, "E-8"), PaymentStateSucceeded, f.now))
	f.sync(t, p.ID)
	f.enableAccount(t, 8, "acct_8", true)
	f.release(t, "E-8")
	f.settle(t)
	for _, c := range []struct {
		order string
		key   string
		n     int64
	}{{"E-7", "k7", 30}, {"E-8", "k8", 20}} {
		r := f.acceptedRefund(t, c.order, c.key, c.n)
		f.finishRefund(t, r, ChargeRefundSucceeded, "")
	}
	f.settle(t)
	for _, c := range []struct {
		store int64
		order string
		net   [4]int64
	}{{7, "E-7", [4]int64{100, -30, 100, -30}}, {8, "E-8", [4]int64{60, -20, 60, -20}}} {
		page, err := f.module.ListEarnings(ctx, c.store, EarningsFilter{}, nil, 50)
		must(t, err)
		got := map[EarningsType]int64{}
		for _, e := range page.Entries {
			if e.OrderNo != c.order {
				t.Fatalf("店家 %d 看到了別張訂單的明細：%+v", c.store, e)
			}
			got[e.Type] += e.Amount
		}
		if len(page.Entries) != 4 || got[EarningsOrder] != c.net[0] || got[EarningsRefund] != c.net[1] || got[EarningsTransfer] != c.net[2] || got[EarningsReversal] != c.net[3] {
			t.Fatalf("店家 %d 的明細=%+v", c.store, page.Entries)
		}
	}
}

func entryShape(entries []EarningsEntry) map[EarningsType]int {
	out := map[EarningsType]int{}
	for _, e := range entries {
		out[e.Type]++
	}
	return out
}

func (f *chargeFixture) entries(t *testing.T, orderNo string) []EarningsEntry {
	t.Helper()
	page, err := f.module.ListEarnings(context.Background(), 7, EarningsFilter{OrderNo: orderNo}, nil, 50)
	must(t, err)
	return page.Entries
}

func TestATransferRefusedThreeTimesThenAcceptedListsOnlyTheAcceptedTransfer(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "E-10", 100)
	f.enableAccount(t, 7, "acct_7", true)
	f.release(t, "E-10")
	for i := 1; i <= 3; i++ {
		f.fake.FailTransfer(errThrottled)
		f.now = f.now.Add(2 * time.Hour)
		f.requeue(t, "E-10")
		f.settle(t)
		if got := entryShape(f.entries(t, "E-10")); got[EarningsTransfer] != 0 || got[EarningsOrder] != 1 {
			t.Fatalf("第 %d 次被拒之後明細=%v", i, got)
		}
		earn, err := f.module.OrderEarnings(ctx, 7, "E-10")
		must(t, err)
		if earn.NetAmount != 0 || earn.Outstanding == nil || *earn.Outstanding != 100 {
			t.Fatalf("第 %d 次被拒之後：%+v", i, earn)
		}
	}
	f.now = f.now.Add(2 * time.Hour)
	f.requeue(t, "E-10")
	f.settle(t)
	if len(f.movements(t, "E-10")) != 4 {
		t.Fatalf("移動=%v", shape(f.movements(t, "E-10")))
	}
	entries := f.entries(t, "E-10")
	if got := entryShape(entries); got[EarningsTransfer] != 1 || len(entries) != 2 {
		t.Fatalf("成功之後明細=%+v", entries)
	}
	earn, err := f.module.OrderEarnings(ctx, 7, "E-10")
	must(t, err)
	if earn.NetAmount != 100 || earn.Outstanding != nil {
		t.Fatalf("成功之後：%+v", earn)
	}
}

func TestARefundIsListedOnlyOnceTheProviderHasAcceptedIt(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.ready(t, "E-11", 100)
	f.settle(t)
	f.refundRow(t, "E-11", 10, "ANOMALY")
	f.fake.NextRefundState(ChargeRefundPending)
	r := f.createRefund(t, "E-11", "k", 30, false)
	if got := entryShape(f.entries(t, "E-11")); got[EarningsRefund] != 0 {
		t.Fatalf("還沒送到金流商的退款與結果不明的退款不該在明細：%v", got)
	}
	must(t, f.runRefund(r.ID, false))
	entries := f.entries(t, "E-11")
	if got := entryShape(entries); got[EarningsRefund] != 1 {
		t.Fatalf("被接受之後明細=%+v", entries)
	}
	for _, e := range entries {
		if e.Type == EarningsRefund && e.Amount != -30 {
			t.Fatalf("退款列=%+v", e)
		}
	}
	f.finishRefund(t, r.ID, ChargeRefundSucceeded, "")
	if got := entryShape(f.entries(t, "E-11")); got[EarningsRefund] != 1 {
		t.Fatalf("成功之後明細=%v", got)
	}
}

func TestARefundThatSucceededAndThenFailedBeforeTheTransferIsDroppedFromTheLedgerAndTheSellerGetsTheFullAmount(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.paidPayment(t, "E-12", 100)
	f.enableAccount(t, 7, "acct_7", true)
	f.release(t, "E-12")
	r := f.acceptedRefund(t, "E-12", "k", 30)
	f.finishRefund(t, r, ChargeRefundSucceeded, "")
	if f.refundText(t, "status", r) != "SUCCEEDED" {
		t.Fatalf("退款狀態=%s", f.refundText(t, "status", r))
	}
	if got := entryShape(f.entries(t, "E-12")); got[EarningsRefund] != 1 {
		t.Fatalf("成功的退款沒有列：%v", got)
	}
	f.finishRefund(t, r, ChargeRefundFailed, "declined")
	if f.refundText(t, "status", r) != "FAILED" || f.refundText(t, "failure_reason", r) != "provider_failed:declined" {
		t.Fatalf("退款狀態=%s，原因=%s", f.refundText(t, "status", r), f.refundText(t, "failure_reason", r))
	}
	if got := entryShape(f.entries(t, "E-12")); got[EarningsRefund] != 0 {
		t.Fatalf("失敗的退款還在明細：%v", got)
	}
	f.settle(t)
	wantShape(t, f.movements(t, "E-12"), "TRANSFER:SUCCEEDED:100")
	earn, err := f.module.OrderEarnings(ctx, 7, "E-12")
	must(t, err)
	if earn.NetAmount != 100 || earn.Outstanding != nil {
		t.Fatalf("%+v", earn)
	}
}

func TestARefundThatSucceededAndThenFailedAfterTheReversalIsTransferredBackAndDroppedFromTheLedger(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	ctx := context.Background()
	f.ready(t, "E-13", 100)
	f.settle(t)
	r := f.acceptedRefund(t, "E-13", "k", 30)
	f.finishRefund(t, r, ChargeRefundSucceeded, "")
	f.settle(t)
	wantShape(t, f.movements(t, "E-13"), "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:30")
	f.finishRefund(t, r, ChargeRefundFailed, "declined")
	f.settle(t)
	wantShape(t, f.movements(t, "E-13"), "TRANSFER:SUCCEEDED:100", "REVERSAL:SUCCEEDED:30", "TRANSFER:SUCCEEDED:30")
	entries := f.entries(t, "E-13")
	if got := entryShape(entries); got[EarningsRefund] != 0 || got[EarningsOrder] != 1 || got[EarningsTransfer] != 2 || got[EarningsReversal] != 1 || len(entries) != 4 {
		t.Fatalf("明細=%+v", entries)
	}
	earn, err := f.module.OrderEarnings(ctx, 7, "E-13")
	must(t, err)
	if earn.NetAmount != 100 || earn.Outstanding != nil {
		t.Fatalf("%+v", earn)
	}
}

func (f *chargeFixture) awaitRelationWaiter(ctx context.Context, t *testing.T) {
	t.Helper()
	_, err := f.db.Conn(ctx).Exec(ctx, `DO $$ BEGIN
PERFORM pg_stat_clear_snapshot();
WHILE NOT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND wait_event = 'relation') LOOP
  PERFORM pg_sleep(0.005);
  PERFORM pg_stat_clear_snapshot();
END LOOP;
END $$`)
	must(t, err)
}

func TestTheOrderEarningsEntriesNetAndOutstandingAreReadFromOneSnapshotTakenWhenTheCallStarts(t *testing.T) {
	t.Parallel()
	f := setupCharge(t)
	f.paidPayment(t, "E-14", 100)
	f.enableAccount(t, 7, "acct_7", true)
	f.release(t, "E-14")
	type result struct {
		got OrderEarnings
		err error
	}
	done := make(chan result, 1)
	startRead := func() {
		go func() {
			got, err := f.module.OrderEarnings(context.Background(), 7, "E-14")
			done <- result{got, err}
		}()
	}
	must(t, f.db.InTx(context.Background(), func(txCtx context.Context) error {
		if _, err := f.db.Conn(txCtx).Exec(txCtx, "LOCK TABLE payment.refunds IN ACCESS EXCLUSIVE MODE"); err != nil {
			return err
		}
		startRead()
		f.awaitRelationWaiter(txCtx, t)
		_, err := f.db.Conn(txCtx).Exec(txCtx, `INSERT INTO payment.movements (id, payment_order_id, kind, amount, destination_account_id, status, external_id, send_count, called_at, created_at, updated_at)
SELECT $1, id, 'TRANSFER', 100, 'acct_7', 'SUCCEEDED', 'tr_snapshot', 1, now(), now(), now() FROM payment.payment_orders WHERE order_no = 'E-14'`, uuid.NewV7())
		return err
	}))
	r := <-done
	must(t, r.err)
	if r.got.NetAmount != 0 || r.got.Outstanding == nil || *r.got.Outstanding != 100 || len(r.got.Entries) != 1 {
		t.Fatalf("呼叫開始之後才提交的轉帳不該出現在這次讀取：%+v", r.got)
	}
	after, err := f.module.OrderEarnings(context.Background(), 7, "E-14")
	must(t, err)
	if after.NetAmount != 100 || after.Outstanding != nil || len(after.Entries) != 2 {
		t.Fatalf("提交之後：%+v", after)
	}
}
