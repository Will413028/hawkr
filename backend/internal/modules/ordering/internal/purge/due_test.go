package purge

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
)

var (
	base  = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	later = base.Add(10 * 24 * time.Hour)
)

func completed(at time.Time) store.OrderingOrder {
	paid := base
	return store.OrderingOrder{Status: string(model.StatusCompleted), PaidAt: &paid, CompletedAt: &at}
}

func TestSettledAtTakesTheLatestEnd(t *testing.T) {
	cancelled := store.OrderingOrder{Status: string(model.StatusCancelled), CancelledAt: &later, PaidAt: &base}
	paidLate := store.OrderingOrder{Status: string(model.StatusCancelled), CancelledAt: &base, PaidAt: &later}
	for name, c := range map[string]struct {
		order store.OrderingOrder
		facts facts
	}{
		"completed":            {order: completed(later)},
		"cancelled":            {order: cancelled},
		"paid":                 {order: paidLate},
		"after sale":           {order: completed(base), facts: facts{afterSaleEnds: []time.Time{base, later}}},
		"refund closed":        {order: completed(base), facts: facts{closure: payment.OrderRefundClosure{LastClosedAt: &later}}},
		"dispute closed":       {order: completed(base), facts: facts{dispute: payment.OrderDisputes{LastClosedAt: &later}}},
		"earlier facts ignore": {order: completed(later), facts: facts{afterSaleEnds: []time.Time{base}, closure: payment.OrderRefundClosure{LastClosedAt: &base}, dispute: payment.OrderDisputes{LastClosedAt: &base}}},
	} {
		at, ok := settledAt(c.order, c.facts)
		if !ok || !at.Equal(later) {
			t.Errorf("%s: settled at %v, %v, want %v", name, at, ok, later)
		}
	}
}

func TestSettledAtBlocksOnAnythingUnfinished(t *testing.T) {
	refunded := []model.OrderRefund{{State: model.RefundStateRefunded}}
	if _, ok := settledAt(completed(base), facts{refunds: refunded}); !ok {
		t.Fatal("a refunded order must settle")
	}
	if _, ok := settledAt(completed(base), facts{refunds: []model.OrderRefund{{State: model.RefundStateRevoked}}}); !ok {
		t.Fatal("a revoked refund must not hold the order")
	}
	at := base
	for name, c := range map[string]struct {
		order store.OrderingOrder
		facts facts
	}{
		"pending payment":   {order: store.OrderingOrder{Status: string(model.StatusPendingPayment), CompletedAt: &at, CancelledAt: &at}},
		"paid":              {order: store.OrderingOrder{Status: string(model.StatusPaid), CompletedAt: &at, CancelledAt: &at}},
		"shipped":           {order: store.OrderingOrder{Status: string(model.StatusShipped), CompletedAt: &at, CancelledAt: &at}},
		"unknown status":    {order: store.OrderingOrder{Status: "", CompletedAt: &at, CancelledAt: &at}},
		"no completed time": {order: store.OrderingOrder{Status: string(model.StatusCompleted)}},
		"no cancelled time": {order: store.OrderingOrder{Status: string(model.StatusCancelled)}},
		"open after sale":   {order: completed(base), facts: facts{openAfterSale: true}},
		"refund in progress": {order: completed(base), facts: facts{refunds: append([]model.OrderRefund{}, refunded[0],
			model.OrderRefund{State: model.RefundStateInProgress})}},
		"refund not completed": {order: completed(base), facts: facts{refunds: []model.OrderRefund{{State: model.RefundStateNotCompleted}}}},
		"open payment":         {order: store.OrderingOrder{Status: string(model.StatusCancelled), CancelledAt: &at}, facts: facts{openPayment: true}},
		"open refund row":      {order: completed(base), facts: facts{closure: payment.OrderRefundClosure{HasOpen: true}}},
		"open dispute":         {order: completed(base), facts: facts{dispute: payment.OrderDisputes{HasOpen: true}}},
	} {
		if at, ok := settledAt(c.order, c.facts); ok {
			t.Errorf("%s: settled at %v", name, at)
		}
	}
}

func TestOnlyFinalPaymentStatusesCountAsEnded(t *testing.T) {
	for status, want := range map[payment.PaymentStatus]bool{
		payment.PaymentSucceeded: true, payment.PaymentCanceled: true, payment.PaymentCreateFailed: true,
		payment.PaymentCreating: false, payment.PaymentAwaitingPayment: false, payment.PaymentProcessing: false, payment.PaymentAnomaly: false,
		"": false, "SOMETHING_NEW": false,
	} {
		if paymentEnded(status) != want {
			t.Errorf("%q: ended = %v, want %v", status, !want, want)
		}
	}
}
