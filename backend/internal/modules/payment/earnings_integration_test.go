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
}

func TestATransferRefusedThreeTimesThenAcceptedCountsOnlyTheAcceptedTransferInTheNet(t *testing.T) {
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
	earn, err := f.module.OrderEarnings(ctx, 7, "E-10")
	must(t, err)
	if earn.NetAmount != 100 || earn.Outstanding != nil {
		t.Fatalf("成功之後：%+v", earn)
	}
}

func TestARefundThatSucceededAndThenFailedBeforeTheTransferIsTheSellerGetsTheFullAmount(t *testing.T) {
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
	f.finishRefund(t, r, ChargeRefundFailed, "declined")
	if f.refundText(t, "status", r) != "FAILED" || f.refundText(t, "failure_reason", r) != "provider_failed:declined" {
		t.Fatalf("退款狀態=%s，原因=%s", f.refundText(t, "status", r), f.refundText(t, "failure_reason", r))
	}
	f.settle(t)
	wantShape(t, f.movements(t, "E-12"), "TRANSFER:SUCCEEDED:100")
	earn, err := f.module.OrderEarnings(ctx, 7, "E-12")
	must(t, err)
	if earn.NetAmount != 100 || earn.Outstanding != nil {
		t.Fatalf("%+v", earn)
	}
}

func TestARefundThatSucceededAndThenFailedAfterTheReversalIsTransferredBack(t *testing.T) {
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

func TestTheOrderEarningsNetAndOutstandingAreReadFromOneSnapshotTakenWhenTheCallStarts(t *testing.T) {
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
		if _, err := f.db.Conn(txCtx).Exec(txCtx, "LOCK TABLE payment.movements IN ACCESS EXCLUSIVE MODE"); err != nil {
			return err
		}
		startRead()
		f.awaitRelationWaiter(txCtx, t)
		_, err := f.db.Conn(txCtx).Exec(txCtx, `INSERT INTO payment.movements (id, payment_order_id, kind, amount, destination_account_id, status, external_id, send_count, called_at, created_at, updated_at, currency)
SELECT $1, id, 'TRANSFER', 100, 'acct_7', 'SUCCEEDED', 'tr_snapshot', 1, now(), now(), now(), 'TWD' FROM payment.payment_orders WHERE order_no = 'E-14'`, uuid.NewV7())
		return err
	}))
	r := <-done
	must(t, r.err)
	if r.got.NetAmount != 0 || r.got.Outstanding == nil || *r.got.Outstanding != 100 {
		t.Fatalf("呼叫開始之後才提交的轉帳不該出現在這次讀取：%+v", r.got)
	}
	after, err := f.module.OrderEarnings(context.Background(), 7, "E-14")
	must(t, err)
	if after.NetAmount != 100 || after.Outstanding != nil {
		t.Fatalf("提交之後：%+v", after)
	}
}
