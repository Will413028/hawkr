package fulfillment

import (
	"log/slog"
	"reflect"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestDueRefundCommandsKeepOnlyCommittedSourcesWithoutARefundRow(t *testing.T) {
	t.Parallel()
	until := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	before, after := until.Add(-time.Second), until.Add(time.Second)
	subject := func(key string, committedAt time.Time) refundSubject {
		return refundSubject{orderNo: "O-" + key, requestKey: key, amount: 660, committedAt: committedAt}
	}
	late := subject("late", before)
	late.auto = true
	unpaid := subject("unpaid", before)
	unpaid.onlyWhenRefunded = true
	subjects := []refundSubject{subject("due", until), late, subject("recent", after), subject("pending", before), subject("failed", before), unpaid}
	refunds := []payment.PaymentRefund{
		{RequestKey: "pending", Status: payment.RefundPending},
		{RequestKey: "failed", Status: payment.RefundNeedsAction},
	}

	got := dueRefundCommands(subjects, refunds, until)
	want := []lifecycle.SubmitRefundArgs{
		{OrderNo: "O-due", Amount: 660, RequestKey: "due"},
		{OrderNo: "O-late", Amount: 660, RequestKey: "late", Auto: true},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("commands = %+v, want %+v", got, want)
	}
}

func TestLatePaymentSubjectsCarryTheOriginalRefundCommand(t *testing.T) {
	t.Parallel()
	cancelled := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	paidAt := cancelled.Add(time.Hour)
	order := model.Order{ID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: "O1", PayableAmount: 660, Currency: "TWD", CancelledAt: &cancelled}
	paymentID := ids.New[ids.PaymentID](uuid.NewV7)
	byOrderNo := map[string]payment.OrderPayment{"O1": {
		Payment: payment.Payment{ID: paymentID, Status: payment.PaymentSucceeded, PaidAt: &paidAt},
		Order:   payment.PaymentOrderReceivable{OrderNo: "O1", Amount: 660, Currency: "TWD"},
	}}

	got := latePaymentSubjects([]model.Order{order}, byOrderNo)
	want := refundSubject{
		orderID: order.ID, sourceID: paymentID.UUID(), orderNo: "O1", requestKey: model.LatePaymentRefundKey(paymentID, "O1"),
		amount: 660, auto: true, committedAt: paidAt,
	}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("subjects = %+v, want %+v", got, want)
	}
}

func TestAMismatchedPaymentThatArrivedBeforeTheCancellationIsResubmitted(t *testing.T) {
	t.Parallel()
	cancelled := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	paidAt := cancelled.Add(-time.Minute)
	order := model.Order{ID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: "O1", PayableAmount: 660, Currency: "TWD", CancelledAt: &cancelled}
	for name, receivable := range map[string]payment.PaymentOrderReceivable{
		"amount":   {OrderNo: "O1", Amount: 600, Currency: "TWD"},
		"currency": {OrderNo: "O1", Amount: 660, Currency: "USD"},
	} {
		p := payment.Payment{ID: ids.New[ids.PaymentID](uuid.NewV7), Status: payment.PaymentSucceeded, PaidAt: &paidAt}
		byOrderNo := map[string]payment.OrderPayment{"O1": {Payment: p, Order: receivable}}
		got := dueRefundCommands(latePaymentSubjects([]model.Order{order}, byOrderNo), nil, cancelled.Add(time.Hour))
		want := []lifecycle.SubmitRefundArgs{{OrderNo: "O1", Amount: receivable.Amount, RequestKey: model.LatePaymentRefundKey(p.ID, "O1"), Auto: true}}
		if !slices.Equal(got, want) {
			t.Errorf("%s mismatch: commands = %+v, want %+v", name, got, want)
		}
	}
}

func TestAMismatchedPaymentThatArrivedAfterTheCancellationIsRefundedInFull(t *testing.T) {
	t.Parallel()
	cancelled := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	paidAt := cancelled.Add(time.Minute)
	order := model.Order{ID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: "O1", PayableAmount: 660, Currency: "TWD", CancelledAt: &cancelled}
	p := payment.Payment{ID: ids.New[ids.PaymentID](uuid.NewV7), Status: payment.PaymentSucceeded, PaidAt: &paidAt}
	byOrderNo := map[string]payment.OrderPayment{"O1": {Payment: p, Order: payment.PaymentOrderReceivable{OrderNo: "O1", Amount: 600, Currency: "TWD"}}}
	got := dueRefundCommands(latePaymentSubjects([]model.Order{order}, byOrderNo), nil, cancelled.Add(time.Hour))
	want := []lifecycle.SubmitRefundArgs{{OrderNo: "O1", Amount: 600, RequestKey: model.LatePaymentRefundKey(p.ID, "O1"), Auto: true}}
	if !slices.Equal(got, want) {
		t.Fatalf("commands = %+v, want %+v", got, want)
	}
}

func TestOnlyAPaymentThatCanStillBePaidNeedsClosing(t *testing.T) {
	t.Parallel()
	for _, status := range []payment.PaymentStatus{
		payment.PaymentCreating, payment.PaymentAwaitingPayment, payment.PaymentProcessing, payment.PaymentSucceeded,
		payment.PaymentCanceled, payment.PaymentCreateFailed, payment.PaymentAnomaly,
	} {
		want := status == payment.PaymentCreating || status == payment.PaymentAwaitingPayment
		if got := paymentOpen(status); got != want {
			t.Errorf("paymentOpen(%s) = %v, want %v", status, got, want)
		}
	}
}

func TestASweepHasANextPageOnlyAfterAFullOne(t *testing.T) {
	t.Parallel()
	last := uuid.NewV7()
	s := &Service{d: Deps{Logger: slog.New(slog.DiscardHandler), SweepBatchSize: 2}}
	for listed, want := range map[int]bool{0: false, 1: false, 2: true} {
		next := s.nextPage(listed, last)
		if (next != nil) != want || next != nil && *next != last {
			t.Errorf("listed %d: next page = %v, want one: %v", listed, next, want)
		}
	}
}

func TestResubmitSweepsRunOnePassAtATimeWithFewAttempts(t *testing.T) {
	t.Parallel()
	for _, args := range []river.JobArgsWithInsertOpts{ResubmitTransfersArgs{}, ResubmitPaymentCommandsArgs{}} {
		got := args.InsertOpts()
		if !reflect.DeepEqual(got, jobs.OneAtATime(3)) {
			t.Errorf("%T opts = %+v, want one unfinished pass and 3 attempts", args, got)
		}
	}
}
