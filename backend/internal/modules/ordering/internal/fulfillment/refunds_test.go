package fulfillment

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestRefundStatesFollowThePaymentStatusAndStayInProgressWhenPaymentHasNoRecord(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		status payment.PaymentRefundStatus
		found  bool
		want   model.RefundState
	}{
		"not found":            {found: false, want: model.RefundStateInProgress},
		"pending":              {status: payment.RefundPending, found: true, want: model.RefundStateInProgress},
		"refunding":            {status: payment.RefundRefunding, found: true, want: model.RefundStateInProgress},
		"succeeded":            {status: payment.RefundSucceeded, found: true, want: model.RefundStateRefunded},
		"needs action":         {status: payment.RefundNeedsAction, found: true, want: model.RefundStateNotCompleted},
		"anomaly":              {status: payment.RefundAnomaly, found: true, want: model.RefundStateNotCompleted},
		"refunded externally":  {status: payment.RefundRefundedExternally, found: true, want: model.RefundStateRefunded},
		"recovered by dispute": {status: payment.RefundRecoveredByDispute, found: true, want: model.RefundStateRefunded},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			order := ids.New[ids.OrderID](uuid.NewV7)
			var refunds []payment.PaymentRefund
			if tc.found {
				refunds = append(refunds, payment.PaymentRefund{RequestKey: "cancel:a", Status: tc.status, Amount: 660})
			}
			got := refundStates([]refundSubject{{orderID: order, requestKey: "cancel:a", amount: 660}}, refunds)[order]
			if len(got) != 1 || got[0].State != tc.want || got[0].Amount != 660 {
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
			_, err := (&Service{}).CancelSellerOrder(context.Background(), SellerCancelInput{StoreID: idfixture.Store(1), OrderNo: "O1", Remark: tc.remark})
			var e *apperr.Error
			if apperr.KindOf(err) != apperr.KindInvalidInput || !errors.As(err, &e) || e.Reason != tc.reason {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

type readPayments struct {
	Payments
	payments []payment.OrderPayment
	refunds  []payment.PaymentRefund
	reads    int
}

func (p *readPayments) PaymentsByOrderNos(context.Context, []string) ([]payment.OrderPayment, error) {
	p.reads++
	return p.payments, nil
}

func (p *readPayments) RefundsByRequestKeys(context.Context, []string) ([]payment.PaymentRefund, error) {
	p.reads++
	return p.refunds, nil
}

func TestOrderRefundsCoverAPaymentThatArrivedAfterAnUnpaidCancellation(t *testing.T) {
	t.Parallel()
	paymentID := ids.New[ids.PaymentID](uuid.NewV7)
	const key = "O-LATE"
	lateKey := "late_pay:" + paymentID.String() + ":" + key
	for name, tc := range map[string]struct {
		status payment.PaymentStatus
		refund []payment.PaymentRefund
		want   *model.OrderRefund
	}{
		"no successful payment": {status: payment.PaymentCanceled},
		"paid without a refund yet": {
			status: payment.PaymentSucceeded,
			want:   &model.OrderRefund{State: model.RefundStateInProgress, Amount: 640},
		},
		"refunded": {
			status: payment.PaymentSucceeded,
			refund: []payment.PaymentRefund{{RequestKey: lateKey, Status: payment.RefundSucceeded, Amount: 630}},
			want:   &model.OrderRefund{State: model.RefundStateRefunded, Amount: 630},
		},
		"refund recorded on a payment no longer successful": {
			status: payment.PaymentAnomaly,
			refund: []payment.PaymentRefund{{RequestKey: lateKey, Status: payment.RefundNeedsAction, Amount: 640}},
			want:   &model.OrderRefund{State: model.RefundStateNotCompleted, Amount: 640},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cancelled := model.Order{ID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: key, Status: model.StatusCancelled, PayableAmount: 660}
			fake := &readPayments{
				payments: []payment.OrderPayment{{
					Payment: payment.Payment{ID: paymentID, Status: tc.status},
					Order:   payment.PaymentOrderReceivable{OrderNo: key, Amount: 640},
				}},
				refunds: tc.refund,
			}
			got, err := (&Service{d: Deps{Logger: slog.New(slog.DiscardHandler), Payments: fake}}).OrderRefunds(context.Background(), []model.Order{cancelled})
			if err != nil {
				t.Fatal(err)
			}
			refund, ok := got[cancelled.ID]
			if ok != (tc.want != nil) || tc.want != nil && (len(refund) != 1 || refund[0].State != tc.want.State || refund[0].Amount != tc.want.Amount) {
				t.Fatalf("refund = %+v (present %v), want %+v", refund, ok, tc.want)
			}
			if fake.reads > 2 {
				t.Fatalf("payment reads = %d, want one batch each", fake.reads)
			}
		})
	}
}

func TestAWaivedRefundIsReportedAsRevoked(t *testing.T) {
	t.Parallel()
	order := ids.New[ids.OrderID](uuid.NewV7)
	refunds := []payment.PaymentRefund{{RequestKey: "return:a", Status: payment.RefundWaived, Amount: 660}}
	got := refundStates([]refundSubject{{orderID: order, requestKey: "return:a", amount: 660}}, refunds)[order]
	want := []model.OrderRefund{{State: model.RefundStateRevoked, Amount: 660}}
	if !slices.Equal(got, want) {
		t.Fatalf("refunds = %+v, want %+v", got, want)
	}
}

func TestRefundStatesKeepEveryRefundOfAnOrderWithItsSource(t *testing.T) {
	t.Parallel()
	order, returned, lost, given := ids.New[ids.OrderID](uuid.NewV7), ids.New[ids.ReturnRequestID](uuid.NewV7), ids.New[ids.NotReceivedReportID](uuid.NewV7), ids.New[ids.SellerRefundID](uuid.NewV7)
	got := refundStates([]refundSubject{
		{orderID: order, sourceID: returned.UUID(), requestKey: model.ReturnRefundKey(returned), amount: 50},
		{orderID: order, sourceID: lost.UUID(), requestKey: model.NotReceivedRefundKey(lost), amount: 30},
		{orderID: order, sourceID: given.UUID(), requestKey: model.SellerRefundKey(given), amount: 20},
	}, []payment.PaymentRefund{
		{RequestKey: "notreceived:" + lost.String(), Status: payment.RefundNeedsAction, Amount: 30},
		{RequestKey: "return:" + returned.String(), Status: payment.RefundSucceeded, Amount: 50},
	})[order]
	want := []model.OrderRefund{
		{SourceID: returned.UUID(), State: model.RefundStateRefunded, Amount: 50},
		{SourceID: lost.UUID(), State: model.RefundStateNotCompleted, Amount: 30},
		{SourceID: given.UUID(), State: model.RefundStateInProgress, Amount: 20},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("refunds = %+v, want %+v", got, want)
	}
}
