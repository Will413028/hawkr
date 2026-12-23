package fulfillment

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
)

type refundSubject struct {
	orderID          uuid.UUID
	requestKey       string
	amount           int64
	onlyWhenRefunded bool
}

func cancelRefundKey(cancellationID uuid.UUID) string { return "cancel:" + cancellationID.String() }

func (s *Service) OrderRefunds(ctx context.Context, orders []model.Order) (map[uuid.UUID]model.OrderRefund, error) {
	var paid, unpaid []model.Order
	for _, o := range orders {
		switch {
		case o.Status != model.StatusCancelled || o.PayableAmount <= 0:
		case o.PaidAt != nil:
			paid = append(paid, o)
		default:
			unpaid = append(unpaid, o)
		}
	}
	subjects, err := s.cancellationRefunds(ctx, paid)
	if err != nil {
		return nil, err
	}
	late, err := s.latePaymentRefunds(ctx, unpaid)
	if err != nil {
		return nil, err
	}
	return s.refundOutcomes(ctx, append(subjects, late...))
}

func (s *Service) cancellationRefunds(ctx context.Context, orders []model.Order) ([]refundSubject, error) {
	if len(orders) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(orders))
	amounts := make(map[uuid.UUID]int64, len(orders))
	for i, o := range orders {
		ids[i] = o.ID
		amounts[o.ID] = o.PayableAmount
	}
	rows, err := s.q(ctx).ListCancellationIDsByOrderIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	subjects := make([]refundSubject, len(rows))
	for i, r := range rows {
		subjects[i] = refundSubject{orderID: r.OrderID, requestKey: cancelRefundKey(r.ID), amount: amounts[r.OrderID]}
	}
	return subjects, nil
}

func (s *Service) latePaymentRefunds(ctx context.Context, orders []model.Order) ([]refundSubject, error) {
	if len(orders) == 0 {
		return nil, nil
	}
	orderNos := make([]string, len(orders))
	for i, o := range orders {
		orderNos[i] = o.OrderNo
	}
	payments, err := s.d.Payments.PaymentsByOrderNos(ctx, orderNos)
	if err != nil {
		return nil, err
	}
	byOrderNo := make(map[string]payment.OrderPayment, len(payments))
	for _, p := range payments {
		byOrderNo[p.Order.OrderNo] = p
	}
	var subjects []refundSubject
	for _, o := range orders {
		p, ok := byOrderNo[o.OrderNo]
		if !ok {
			continue
		}
		subjects = append(subjects, refundSubject{
			orderID:          o.ID,
			requestKey:       model.LatePaymentRefundKey(p.ID, o.OrderNo),
			amount:           p.Order.Amount,
			onlyWhenRefunded: p.Status != payment.PaymentSucceeded,
		})
	}
	return subjects, nil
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
		refund, found := byKey[sub.requestKey]
		if !found && sub.onlyWhenRefunded {
			continue
		}
		amount := sub.amount
		if found {
			amount = refund.Amount
		}
		state := model.RefundStateInProgress
		switch refund.Status {
		case payment.RefundPending, payment.RefundRefunding:
		case payment.RefundSucceeded:
			state = model.RefundStateRefunded
		case payment.RefundFailed, payment.RefundAnomaly:
			state = model.RefundStateNotCompleted
		}
		out[sub.orderID] = model.OrderRefund{State: state, Amount: amount}
	}
	return out
}
