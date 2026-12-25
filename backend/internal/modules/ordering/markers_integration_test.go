//go:build integration

package ordering

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/fulfillment"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
)

const unacceptedRefundSources = `SELECT (
    (SELECT count(*) FROM ordering.cancellations WHERE refund_accepted_at IS NULL)
  + (SELECT count(*) FROM ordering.return_requests WHERE status = 'RECEIVED' AND refund_accepted_at IS NULL)
  + (SELECT count(*) FROM ordering.not_received_reports WHERE status = 'APPROVED' AND refund_accepted_at IS NULL)
  + (SELECT count(*) FROM ordering.seller_refunds WHERE refund_accepted_at IS NULL))::text`

func (f *lifecycleFixture) unacceptedRefunds(t *testing.T) string {
	t.Helper()
	return f.scalar(t, unacceptedRefundSources)
}

func (f *lifecycleFixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.d.Pool().Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func TestAnAcceptedCancellationRefundIsNotScannedAgain(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.paidOrderWithPayment(t, "accepted-not-scanned")
	if _, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No); err != nil {
		t.Fatal(err)
	}
	f.dropJobs(t, lifecycle.KindSubmitRefund)
	f.exec(t, `UPDATE ordering.cancellations SET refund_accepted_at = created_at`)
	f.advance(fulfillment.TransferResubmitGrace + time.Minute)
	resubmit(t, f.fulfillmentService(t))
	if got := f.refundCommands(t); len(got) != 0 {
		t.Fatalf("a marked cancellation must not be requeued, got %+v", got)
	}
}

func TestALatePaymentReopensTheCancellationThatWasAlreadyClosed(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.pendingOrder(t, "reopen-late")
	p := f.startPayment(t, o)
	if _, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No); err != nil {
		t.Fatal(err)
	}
	f.exec(t, `UPDATE ordering.cancellations SET refund_accepted_at = created_at`)
	f.settlePayment(t, o, p)
	if got := f.unacceptedRefunds(t); got != "1" {
		t.Fatalf("a late success must reopen the cancellation, unaccepted = %s", got)
	}
	f.dropJobs(t, lifecycle.KindSubmitRefund)
	f.advance(fulfillment.TransferResubmitGrace + time.Minute)
	resubmit(t, f.fulfillmentService(t))
	requeued := f.refundCommands(t)
	if len(requeued) != 1 || requeued[0].OrderNo != o.No || !requeued[0].Auto {
		t.Fatalf("requeued = %+v, want the late payment refund of %s", requeued, o.No)
	}
	if err := f.lifecycleServiceWith(t, f.payments).SubmitRefund(ctx, requeued[0]); err != nil {
		t.Fatal(err)
	}
	if got := f.unacceptedRefunds(t); got != "0" {
		t.Fatalf("the accepted late refund must close the cancellation, unaccepted = %s", got)
	}
}

func TestACancellationOfAnOrderWithNothingToPayIsNeverPending(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.pendingOrder(t, "nothing-to-pay")
	f.exec(t, `UPDATE ordering.orders SET discount_amount = items_subtotal + shipping_fee, payable_amount = 0 WHERE id = $1`, o.ID)
	if _, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No); err != nil {
		t.Fatal(err)
	}
	if got := f.unacceptedRefunds(t); got != "0" {
		t.Fatalf("unaccepted = %s, want 0", got)
	}
}

func TestAnAcceptedTransferIsNotScannedAgainAndAnUnmarkedOneConverges(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	svc := f.fulfillmentService(t)
	o := f.paidOrderWithPayment(t, "transfer-marked")
	f.ship(t, o)
	f.completeAfterReceipt(t, o)
	unaccepted := func() string {
		return f.scalar(t, "SELECT count(*)::text FROM ordering.orders WHERE status = 'COMPLETED' AND transfer_accepted_at IS NULL")
	}
	f.dropJobs(t, fulfillment.KindSubmitTransfer)
	f.advance(fulfillment.TransferResubmitGrace + time.Minute)
	if _, err := svc.ResubmitUnreleasedTransfers(ctx, uuid.Nil()); err != nil {
		t.Fatal(err)
	}
	if f.jobCount(t, fulfillment.KindSubmitTransfer) != 1 || unaccepted() != "1" {
		t.Fatalf("a dropped transfer must be requeued and stay unaccepted, jobs = %d, unaccepted = %s", f.jobCount(t, fulfillment.KindSubmitTransfer), unaccepted())
	}
	if err := svc.SubmitTransfer(ctx, o.No); err != nil {
		t.Fatal(err)
	}
	if got := unaccepted(); got != "0" {
		t.Fatalf("the accepted transfer must be marked, unaccepted = %s", got)
	}
	f.exec(t, `UPDATE ordering.orders SET transfer_accepted_at = NULL`)
	f.dropJobs(t, fulfillment.KindSubmitTransfer)
	if _, err := svc.ResubmitUnreleasedTransfers(ctx, uuid.Nil()); err != nil {
		t.Fatal(err)
	}
	if f.jobCount(t, fulfillment.KindSubmitTransfer) != 0 || unaccepted() != "0" {
		t.Fatalf("a released order must be marked without a job, jobs = %d, unaccepted = %s", f.jobCount(t, fulfillment.KindSubmitTransfer), unaccepted())
	}
}

func (f *lifecycleFixture) loggingService(t *testing.T, payments fulfillment.Payments, out *bytes.Buffer) *fulfillment.Service {
	t.Helper()
	deps := f.fulfillmentDeps(t, payments)
	deps.Logger = slog.New(slog.NewTextHandler(out, nil))
	return fulfillment.New(deps)
}

func TestTheSweepsReportCommandsStillUnacceptedAfterADay(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	t.Run("refund", func(t *testing.T) {
		t.Parallel()
		f := setupLifecycleFixture(t, 2026, 2027)
		var out bytes.Buffer
		svc := f.loggingService(t, f.payments, &out)
		o := f.pendingOrder(t, "overdue-refund")
		f.startPayment(t, o)
		if _, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No); err != nil {
			t.Fatal(err)
		}
		f.advance(3 * time.Hour)
		resubmit(t, svc)
		if strings.Contains(out.String(), "ordering.refund_command_overdue") {
			t.Fatalf("a command younger than a day must not be reported: %s", out.String())
		}
		f.advance(22 * time.Hour)
		resubmit(t, svc)
		if !strings.Contains(out.String(), "ordering.refund_command_overdue count=1") {
			t.Fatalf("log = %s", out.String())
		}
	})
	t.Run("transfer", func(t *testing.T) {
		t.Parallel()
		f := setupLifecycleFixture(t, 2026, 2027)
		var out bytes.Buffer
		svc := f.loggingService(t, &releaseTrackingPayments{Module: f.payments, released: map[string]bool{}}, &out)
		f.completedOrderNos(t)
		if _, err := svc.ResubmitUnreleasedTransfers(ctx, uuid.Nil()); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "ordering.transfer_command_overdue") {
			t.Fatalf("a command younger than a day must not be reported: %s", out.String())
		}
		f.advance(22 * time.Hour)
		if _, err := svc.ResubmitUnreleasedTransfers(ctx, uuid.Nil()); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "ordering.transfer_command_overdue count=3") {
			t.Fatalf("log = %s", out.String())
		}
	})
}

func TestAClosedOrMissingPaymentClosesTheCancellation(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	svc := f.fulfillmentService(t)
	open, ended, none := f.pendingOrder(t, "mark-open"), f.pendingOrder(t, "mark-ended"), f.pendingOrder(t, "mark-none")
	f.startPayment(t, open)
	endedPayment := f.startPayment(t, ended)
	for _, o := range []fulfillmentOrder{open, ended, none} {
		if _, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.payments.CloseOrderPaymentAttempt(ctx, endedPayment.ID); err != nil {
		t.Fatal(err)
	}
	if closed, err := f.payments.PaymentsByOrderNos(ctx, []string{ended.No}); err != nil || len(closed) != 1 || closed[0].Status != payment.PaymentCanceled {
		t.Fatalf("payment = %+v err=%v", closed, err)
	}
	f.advance(fulfillment.TransferResubmitGrace + time.Minute)
	resubmit(t, svc)
	pending := f.scalar(t, `SELECT COALESCE(string_agg(o.order_no, ','), '') FROM ordering.cancellations c JOIN ordering.orders o ON o.id = c.order_id WHERE c.refund_accepted_at IS NULL`)
	if pending != open.No {
		t.Fatalf("pending cancellations = %q, want only %s", pending, open.No)
	}
}
