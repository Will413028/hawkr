package charge

import (
	"context"
	"errors"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type callOutcome int

const (
	callSucceeded callOutcome = iota
	callRefused
	callRetryable
	callThrottled
	callUnknown
)

func (s *Service) classify(ctx context.Context, op string, err error) callOutcome {
	var rejected *AuthRejectedError
	if errors.As(err, &rejected) {
		s.d.Logger.ErrorContext(ctx, "payment.provider_auth_rejected",
			"operation", op, "provider", s.d.Provider.Name(), "http_status", rejected.Status, "provider_error_code", rejected.Code)
	}
	return classifyCall(err)
}

func classifyCall(err error) callOutcome {
	switch {
	case err == nil:
		return callSucceeded
	case errors.Is(err, ErrPermanent):
		return callRefused
	case errors.Is(err, ErrRetryableRefusal):
		return callRetryable
	case errors.Is(err, ErrThrottled):
		return callThrottled
	}
	return callUnknown
}

var errNotFoundYet = errors.New("charge: 查回查無，但還沒過最短等待時間")

func inResendWindow(calledAt *time.Time, now time.Time) bool {
	return calledAt == nil || now.Sub(*calledAt) < ResendWindow
}

func firstCall(before, after *time.Time, now time.Time) bool {
	return before == nil && after != nil && after.Sub(now).Abs() < 2*time.Microsecond
}

func withDetail(reason, detail string) string {
	if detail == "" {
		return reason
	}
	return reason + ":" + detail
}

func TransferGroupOf(paymentID ids.PaymentID) string { return paymentID.String() }

const ListClockSkew = 5 * time.Minute

func createdLowerBound(calledAt time.Time) time.Time { return calledAt.Add(-ListClockSkew).UTC() }

func lookupLowerBound(calledAt *time.Time, createdAt time.Time) time.Time {
	if calledAt != nil {
		return createdLowerBound(*calledAt)
	}
	return createdLowerBound(createdAt)
}

func paymentOfOrder(ctx context.Context, q *store.Queries, paymentOrderID ids.PaymentOrderID) (store.PaymentPayment, store.PaymentPaymentOrder, error) {
	order, err := q.PaymentOrderByID(ctx, paymentOrderID)
	if err != nil {
		return store.PaymentPayment{}, store.PaymentPaymentOrder{}, err
	}
	pay, err := q.PaymentByID(ctx, order.PaymentID)
	if err != nil {
		return store.PaymentPayment{}, store.PaymentPaymentOrder{}, err
	}
	return pay, order, nil
}

func lockOrder(ctx context.Context, q *store.Queries, paymentOrderID ids.PaymentOrderID) (store.PaymentPayment, store.PaymentPaymentOrder, error) {
	order, err := q.PaymentOrderByID(ctx, paymentOrderID)
	if err != nil {
		return store.PaymentPayment{}, store.PaymentPaymentOrder{}, err
	}
	pay, err := q.LockPayment(ctx, order.PaymentID)
	if err != nil {
		return store.PaymentPayment{}, store.PaymentPaymentOrder{}, err
	}
	locked, err := q.LockPaymentOrder(ctx, paymentOrderID)
	if err != nil {
		return store.PaymentPayment{}, store.PaymentPaymentOrder{}, err
	}
	return pay, locked, nil
}
