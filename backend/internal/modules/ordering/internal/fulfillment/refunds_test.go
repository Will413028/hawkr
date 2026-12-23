package fulfillment

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestRefundStatesFollowThePaymentStatusAndStayInProgressWhenPaymentHasNoRecord(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		status payment.PaymentRefundStatus
		found  bool
		want   model.RefundState
	}{
		"not found": {found: false, want: model.RefundStateInProgress},
		"pending":   {status: payment.RefundPending, found: true, want: model.RefundStateInProgress},
		"refunding": {status: payment.RefundRefunding, found: true, want: model.RefundStateInProgress},
		"succeeded": {status: payment.RefundSucceeded, found: true, want: model.RefundStateRefunded},
		"failed":    {status: payment.RefundFailed, found: true, want: model.RefundStateNotCompleted},
		"anomaly":   {status: payment.RefundAnomaly, found: true, want: model.RefundStateNotCompleted},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			order := uuid.NewV7()
			var refunds []payment.PaymentRefund
			if tc.found {
				refunds = append(refunds, payment.PaymentRefund{RequestKey: "cancel:a", Status: tc.status})
			}
			got := refundStates([]refundSubject{{orderID: order, requestKey: "cancel:a", amount: 660}}, refunds)[order]
			if got.State != tc.want || got.Amount != 660 {
				t.Fatalf("refund = %+v, want %s 660", got, tc.want)
			}
		})
	}
}

func TestCancelSellerOrderRequiresAReasonWithinTheLimit(t *testing.T) {
	t.Parallel()
	long := make([]rune, model.MaxCancelSellerOrderRequestRemarkRunes+1)
	for i := range long {
		long[i] = '缺'
	}
	for name, tc := range map[string]struct {
		remark string
		reason apperr.Reason
	}{
		"blank":    {remark: " 　\n", reason: apperr.ReasonCancelReasonRequired},
		"too long": {remark: string(long)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := (&Service{}).CancelSellerOrder(context.Background(), SellerCancelInput{StoreID: 1, OrderNo: "O1", Remark: tc.remark})
			var e *apperr.Error
			if apperr.KindOf(err) != apperr.KindInvalidInput || !errors.As(err, &e) || e.Reason != tc.reason {
				t.Fatalf("err = %v", err)
			}
		})
	}
}
