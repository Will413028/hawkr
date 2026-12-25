//go:build integration

package ordering

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/fulfillment"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func (f *lifecycleFixture) startPayment(t *testing.T, o fulfillmentOrder) payment.Payment {
	t.Helper()
	p, err := f.ordering.CreatePayment(context.Background(), o.Owner.BuyerID, []string{o.No})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *lifecycleFixture) settlePayment(t *testing.T, o fulfillmentOrder, p payment.Payment) {
	t.Helper()
	ctx := context.Background()
	var external string
	if err := f.d.Pool().QueryRow(ctx, `SELECT p.external_payment_id FROM payment.payments p JOIN payment.payment_orders o ON o.payment_id = p.id WHERE o.order_no = $1`, o.No).Scan(&external); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	now := f.now
	f.mu.Unlock()
	if err := f.charge.Settle(external, payment.PaymentStateSucceeded, now); err != nil {
		t.Fatal(err)
	}
	if _, err := f.payments.SyncPayment(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
}

func (f *lifecycleFixture) paidOrderWithPayment(t *testing.T, key string) fulfillmentOrder {
	t.Helper()
	o := f.pendingOrder(t, key)
	f.settlePayment(t, o, f.startPayment(t, o))
	if f.orderStatus(t, o.No) != string(StatusPaid) {
		t.Fatalf("order %s must be paid", o.No)
	}
	return o
}

func (f *lifecycleFixture) dropJobs(t *testing.T, kind string) {
	t.Helper()
	if _, err := f.d.Pool().Exec(context.Background(), `DELETE FROM river.river_job WHERE kind = $1`, kind); err != nil {
		t.Fatal(err)
	}
}

func (f *lifecycleFixture) advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

func (f *lifecycleFixture) refundCommands(t *testing.T) []lifecycle.SubmitRefundArgs {
	t.Helper()
	var out []lifecycle.SubmitRefundArgs
	for _, raw := range f.jobArgsByKind(t, lifecycle.KindSubmitRefund) {
		var args lifecycle.SubmitRefundArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			t.Fatal(err)
		}
		out = append(out, args)
	}
	return out
}

func resubmit(t *testing.T, svc *fulfillment.Service) {
	t.Helper()
	if _, err := svc.ResubmitPaymentCommands(context.Background(), uuid.Nil()); err != nil {
		t.Fatal(err)
	}
}

func TestPaymentCommandSweepRestoresALostRefundFromEverySource(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	shipped := func(t *testing.T, f *lifecycleFixture) shippedOrder {
		o := f.paidOrderWithPayment(t, "sweep-shipped")
		res := f.ship(t, o)
		return shippedOrder{fulfillmentOrder: o, shippedAt: res.ShippedAt, due: res.CompletionDueAt}
	}
	for name, commit := range map[string]func(*testing.T, *lifecycleFixture){
		"cancellation": func(t *testing.T, f *lifecycleFixture) {
			o := f.paidOrderWithPayment(t, "sweep-cancel")
			if _, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No); err != nil {
				t.Fatal(err)
			}
		},
		"return": func(t *testing.T, f *lifecycleFixture) {
			o := shipped(t, f)
			id := f.requestReturn(t, o, ReturnReasonDefective)
			if err := f.ordering.RefundReturnWithoutShipping(ctx, o.StoreID, id); err != nil {
				t.Fatal(err)
			}
		},
		"not received": func(t *testing.T, f *lifecycleFixture) {
			o := shipped(t, f)
			f.setNow(o.shippedAt.Add(14 * 24 * time.Hour))
			id, err := f.ordering.ReportNotReceived(ctx, ReportNotReceivedInput{Owner: o.Owner, OrderNo: o.No, RequestID: uuid.NewV4()})
			if err != nil {
				t.Fatal(err)
			}
			if err := f.ordering.ApproveNotReceivedReport(ctx, o.StoreID, id); err != nil {
				t.Fatal(err)
			}
		},
		"seller refund": func(t *testing.T, f *lifecycleFixture) {
			o := shipped(t, f)
			if _, err := f.ordering.RefundSellerOrder(ctx, RefundSellerOrderInput{StoreID: o.StoreID, OrderNo: o.No, Currency: "TWD", Amount: 100, Reason: "少一件"}); err != nil {
				t.Fatal(err)
			}
		},
		"late payment": func(t *testing.T, f *lifecycleFixture) {
			o := f.pendingOrder(t, "sweep-late")
			p := f.startPayment(t, o)
			if _, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No); err != nil {
				t.Fatal(err)
			}
			f.settlePayment(t, o, p)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setupLifecycleFixture(t, 2026, 2027)
			svc := f.fulfillmentService(t)
			commit(t, f)
			lost := f.refundCommands(t)
			if len(lost) != 1 {
				t.Fatalf("refund jobs after the source committed = %+v", lost)
			}
			f.dropJobs(t, lifecycle.KindSubmitRefund)

			resubmit(t, svc)
			if got := f.refundCommands(t); len(got) != 0 {
				t.Fatalf("within the grace period nothing may be requeued, got %+v", got)
			}
			f.advance(fulfillment.TransferResubmitGrace + time.Minute)
			resubmit(t, svc)
			resubmit(t, svc)
			requeued := f.refundCommands(t)
			if len(requeued) != 1 || requeued[0] != lost[0] {
				t.Fatalf("requeued = %+v, want exactly %+v", requeued, lost[0])
			}

			if err := f.lifecycleServiceWith(t, f.payments).SubmitRefund(ctx, requeued[0]); err != nil {
				t.Fatal(err)
			}
			refunds, err := f.payments.RefundsByRequestKeys(ctx, []string{lost[0].RequestKey})
			if err != nil || len(refunds) != 1 || refunds[0].Amount != lost[0].Amount || refunds[0].Status != payment.RefundPending {
				t.Fatalf("refunds = %+v err=%v", refunds, err)
			}
			if got := f.unacceptedRefunds(t); got != "0" {
				t.Fatalf("an accepted command must mark its source, unaccepted = %s", got)
			}
			for _, table := range []string{"cancellations", "return_requests", "not_received_reports", "seller_refunds"} {
				f.exec(t, "UPDATE ordering."+table+" SET refund_accepted_at = NULL")
			}
			f.dropJobs(t, lifecycle.KindSubmitRefund)
			resubmit(t, svc)
			if got := f.refundCommands(t); len(got) != 0 || f.unacceptedRefunds(t) != "0" {
				t.Fatalf("a command taken before the mark must converge without a job, got %+v, unaccepted = %s", got, f.unacceptedRefunds(t))
			}
			for _, status := range []payment.PaymentRefundStatus{payment.RefundPending, payment.RefundNeedsAction} {
				if status == payment.RefundNeedsAction {
					if _, err := f.d.Pool().Exec(ctx, `UPDATE payment.refunds SET status = 'NEEDS_ACTION'`); err != nil {
						t.Fatal(err)
					}
				}
				f.dropJobs(t, lifecycle.KindSubmitRefund)
				resubmit(t, svc)
				if got := f.refundCommands(t); len(got) != 0 {
					t.Fatalf("a %s refund row must not be requeued, got %+v", status, got)
				}
			}
			f.assertLockOrderClean(t)
		})
	}
}

func TestPaymentCommandSweepClosesOnlyAPaymentThatIsStillOpen(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	svc := f.fulfillmentService(t)
	open, ended, unpaid := f.pendingOrder(t, "close-open"), f.pendingOrder(t, "close-ended"), f.pendingOrder(t, "close-none")
	openPayment, endedPayment := f.startPayment(t, open), f.startPayment(t, ended)
	for _, o := range []fulfillmentOrder{open, ended, unpaid} {
		if _, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.payments.CloseOrderPaymentAttempt(ctx, endedPayment.ID); err != nil {
		t.Fatal(err)
	}
	f.dropJobs(t, lifecycle.KindClosePayment)

	resubmit(t, svc)
	if got := f.jobArgsByKind(t, lifecycle.KindClosePayment); len(got) != 0 {
		t.Fatalf("within the grace period nothing may be requeued, got %q", got)
	}
	f.advance(fulfillment.TransferResubmitGrace + time.Minute)
	resubmit(t, svc)
	resubmit(t, svc)
	got := f.jobArgsByKind(t, lifecycle.KindClosePayment)
	var args lifecycle.ClosePaymentArgs
	if len(got) != 1 || json.Unmarshal(got[0], &args) != nil || args.OrderNo != open.No {
		t.Fatalf("close jobs = %q, want exactly one for %s", got, open.No)
	}

	if err := f.lifecycleServiceWith(t, f.payments).ClosePayment(ctx, args.OrderNo); err != nil {
		t.Fatal(err)
	}
	if err := f.payments.CloseOrderPaymentAttempt(ctx, openPayment.ID); err != nil {
		t.Fatal(err)
	}
	closed, err := f.payments.PaymentsByOrderNos(ctx, []string{open.No})
	if err != nil || len(closed) != 1 || closed[0].Status != payment.PaymentCanceled {
		t.Fatalf("payment = %+v err=%v", closed, err)
	}
	f.dropJobs(t, lifecycle.KindClosePayment)
	resubmit(t, svc)
	if got := f.jobArgsByKind(t, lifecycle.KindClosePayment); len(got) != 0 {
		t.Fatalf("a closed payment must not be requeued, got %q", got)
	}
	f.assertLockOrderClean(t)
}

func TestARefundPaymentRefusesIsResubmittedUntilTheQuotaFrees(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	svc := f.fulfillmentService(t)
	o := f.paidOrderWithPayment(t, "refused")
	if _, err := f.payments.CreatePaymentRefund(ctx, payment.RefundRequest{OrderNo: o.No, Amount: o.Amount, RequestKey: "elsewhere"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No); err != nil {
		t.Fatal(err)
	}
	lost := f.refundCommands(t)
	if len(lost) != 1 {
		t.Fatalf("refund jobs = %+v", lost)
	}
	submit := f.lifecycleServiceWith(t, f.payments)
	if err := submit.SubmitRefund(ctx, lost[0]); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("payment must refuse while the quota is taken, got %v", err)
	}
	wantState := func(want RefundState) {
		t.Helper()
		view, err := f.ordering.BuyerOrderView(ctx, o.Owner.BuyerID, o.No)
		if err != nil {
			t.Fatal(err)
		}
		got, err := svc.OrderRefunds(ctx, []Order{view.Order})
		if err != nil || len(got[o.ID]) != 1 || got[o.ID][0].State != want {
			t.Fatalf("refunds = %+v err=%v, want %s", got, err, want)
		}
	}
	wantState(RefundStateInProgress)

	f.dropJobs(t, lifecycle.KindSubmitRefund)
	f.advance(fulfillment.TransferResubmitGrace + time.Minute)
	resubmit(t, svc)
	requeued := f.refundCommands(t)
	if len(requeued) != 1 || requeued[0] != lost[0] {
		t.Fatalf("requeued = %+v, want %+v", requeued, lost[0])
	}

	if _, err := f.d.Pool().Exec(ctx, `UPDATE payment.refunds SET status = 'WAIVED' WHERE request_key = 'elsewhere'`); err != nil {
		t.Fatal(err)
	}
	if err := submit.SubmitRefund(ctx, requeued[0]); err != nil {
		t.Fatal(err)
	}
	refunds, err := f.payments.RefundsByRequestKeys(ctx, []string{requeued[0].RequestKey})
	if err != nil || len(refunds) != 1 {
		t.Fatalf("refunds = %+v err=%v", refunds, err)
	}
	if err := f.payments.RefundPayment(ctx, refunds[0].ID, false); err != nil {
		t.Fatal(err)
	}
	wantState(RefundStateRefunded)
	f.dropJobs(t, lifecycle.KindSubmitRefund)
	resubmit(t, svc)
	if left := f.refundCommands(t); len(left) != 0 {
		t.Fatalf("a recorded refund must not be requeued, got %+v", left)
	}
}

type pageRecordingPayments struct {
	*payment.Module
	pages [][]string
}

func (p *pageRecordingPayments) PaymentsByOrderNos(ctx context.Context, orderNos []string) ([]payment.OrderPayment, error) {
	p.pages = append(p.pages, slices.Clone(orderNos))
	return p.Module.PaymentsByOrderNos(ctx, orderNos)
}

func (f *lifecycleFixture) pagingService(t *testing.T, payments fulfillment.Payments) *fulfillment.Service {
	t.Helper()
	deps := f.fulfillmentDeps(t, payments)
	deps.SweepBatchSize = 2
	return fulfillment.New(deps)
}

func checkSweepPaging(t *testing.T, run func(context.Context, uuid.UUID) (*uuid.UUID, error), payments *pageRecordingPayments, orderNos []string) {
	t.Helper()
	next, err := run(context.Background(), uuid.Nil())
	if err != nil || next == nil {
		t.Fatalf("a full page must name the next one, got %v err=%v", next, err)
	}
	if next, err = run(context.Background(), *next); err != nil || next != nil {
		t.Fatalf("a short page must end the pass, got %v err=%v", next, err)
	}
	want := [][]string{{orderNos[2], orderNos[1]}, {orderNos[0]}}
	if !slices.EqualFunc(payments.pages, want, slices.Equal) {
		t.Fatalf("pages = %v, want %v", payments.pages, want)
	}
}

func (f *lifecycleFixture) cancelledPendingOrders(t *testing.T) []fulfillmentOrder {
	t.Helper()
	var out []fulfillmentOrder
	for _, key := range []string{"page-a", "page-b", "page-c"} {
		out = append(out, f.pendingOrder(t, key))
	}
	return out
}

func (f *lifecycleFixture) completedOrderNos(t *testing.T) []string {
	t.Helper()
	var orderNos []string
	var due time.Time
	for _, key := range []string{"transfer-a", "transfer-b", "transfer-c"} {
		o := f.paidOrder(t, key, nil, 1)
		due = f.ship(t, o).CompletionDueAt
		orderNos = append(orderNos, o.No)
	}
	f.setNow(due)
	if err := f.fulfillmentService(t).CompleteDueOrders(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.advance(fulfillment.TransferResubmitGrace + time.Minute)
	return orderNos
}

func TestPaymentCommandSweepWalksEveryPageNewestFirst(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	var orderNos []string
	for _, o := range f.cancelledPendingOrders(t) {
		f.startPayment(t, o)
		if _, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No); err != nil {
			t.Fatal(err)
		}
		orderNos = append(orderNos, o.No)
	}
	f.advance(fulfillment.TransferResubmitGrace + time.Minute)
	payments := &pageRecordingPayments{Module: f.payments}
	svc := f.pagingService(t, payments)
	checkSweepPaging(t, svc.ResubmitPaymentCommands, payments, orderNos)
}

func TestTransferResubmitSweepWalksEveryPageNewestFirst(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	orderNos := f.completedOrderNos(t)
	payments := &pageRecordingPayments{Module: f.payments}
	svc := f.pagingService(t, payments)
	checkSweepPaging(t, svc.ResubmitUnreleasedTransfers, payments, orderNos)
}

var errRefusedEnqueue = errors.New("enqueue refused")

type refusingJobs struct {
	jobs.Enqueuer
	refuse river.JobArgs
}

func (r refusingJobs) Enqueue(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) error {
	if args == r.refuse {
		return errRefusedEnqueue
	}
	return r.Enqueuer.Enqueue(ctx, args, opts)
}

func (f *lifecycleFixture) serviceRefusing(t *testing.T, payments fulfillment.Payments, args river.JobArgs) *fulfillment.Service {
	t.Helper()
	deps := f.fulfillmentDeps(t, payments)
	deps.SweepBatchSize = 2
	deps.Jobs = refusingJobs{Enqueuer: deps.Jobs, refuse: args}
	return fulfillment.New(deps)
}

func TestAPaymentCommandPageWithAFailedOrderStillNamesTheNextPage(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	orders := f.cancelledPendingOrders(t)
	f.startPayment(t, orders[2])
	for _, o := range orders {
		if _, err := f.ordering.CancelOrder(ctx, o.Owner.BuyerID, o.No); err != nil {
			t.Fatal(err)
		}
	}
	f.advance(fulfillment.TransferResubmitGrace + time.Minute)
	f.dropJobs(t, lifecycle.KindClosePayment)
	svc := f.serviceRefusing(t, f.payments, lifecycle.ClosePaymentArgs{OrderNo: orders[2].No})
	next, err := svc.ResubmitPaymentCommands(ctx, uuid.Nil())
	if !errors.Is(err, errRefusedEnqueue) {
		t.Fatalf("the failed order must be reported, got %v", err)
	}
	if next == nil {
		t.Fatal("a full page with a failed order must still name the next page")
	}
}

func TestATransferPageWithAFailedOrderStillNamesTheNextPage(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	orderNos := f.completedOrderNos(t)
	f.dropJobs(t, fulfillment.KindSubmitTransfer)
	svc := f.serviceRefusing(t, &releaseTrackingPayments{Module: f.payments, released: map[string]bool{}}, fulfillment.SubmitTransferArgs{OrderNo: orderNos[2]})
	next, err := svc.ResubmitUnreleasedTransfers(ctx, uuid.Nil())
	if !errors.Is(err, errRefusedEnqueue) {
		t.Fatalf("the failed order must be reported, got %v", err)
	}
	if next == nil {
		t.Fatal("a full page with a failed order must still name the next page")
	}
}
