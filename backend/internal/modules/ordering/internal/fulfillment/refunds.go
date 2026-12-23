package fulfillment

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
)

type refundSubject struct {
	orderID    uuid.UUID
	requestKey string
	amount     int64
}

func cancelRefundKey(cancellationID uuid.UUID) string { return "cancel:" + cancellationID.String() }

func (s *Service) OrderRefunds(ctx context.Context, orders []model.Order) (map[uuid.UUID]model.OrderRefund, error) {
	amounts := make(map[uuid.UUID]int64)
	var ids []uuid.UUID
	for _, o := range orders {
		if o.Status == model.StatusCancelled && o.PaidAt != nil && o.PayableAmount > 0 {
			amounts[o.ID] = o.PayableAmount
			ids = append(ids, o.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.q(ctx).ListCancellationIDsByOrderIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	subjects := make([]refundSubject, len(rows))
	for i, r := range rows {
		subjects[i] = refundSubject{orderID: r.OrderID, requestKey: cancelRefundKey(r.ID), amount: amounts[r.OrderID]}
	}
	return s.refundOutcomes(ctx, subjects)
}

func (s *Service) refundOutcomes(ctx context.Context, subjects []refundSubject) (map[uuid.UUID]model.OrderRefund, error) {
	if len(subjects) == 0 {
		return nil, nil
	}
	keys := make([]string, len(subjects))
	for i, sub := range subjects {
		keys[i] = sub.requestKey
	}
	refunds, err := s.d.Payments.RefundsByRequestKeys(ctx, keys)
	if err != nil {
		return nil, err
	}
	return refundStates(subjects, refunds), nil
}

func refundStates(subjects []refundSubject, refunds []payment.PaymentRefund) map[uuid.UUID]model.OrderRefund {
	byKey := make(map[string]payment.PaymentRefund, len(refunds))
	for _, r := range refunds {
		byKey[r.RequestKey] = r
	}
	out := make(map[uuid.UUID]model.OrderRefund, len(subjects))
	for _, sub := range subjects {
		state := model.RefundStateInProgress
		switch byKey[sub.requestKey].Status {
		case payment.RefundSucceeded:
			state = model.RefundStateRefunded
		case payment.RefundFailed, payment.RefundAnomaly:
			state = model.RefundStateNotCompleted
		}
		out[sub.orderID] = model.OrderRefund{State: state, Amount: sub.amount}
	}
	return out
}
