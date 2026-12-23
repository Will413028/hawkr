package fulfillment

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
)

type refundSubject struct {
	orderID          uuid.UUID
	sourceID         uuid.UUID
	requestKey       string
	amount           int64
	onlyWhenRefunded bool
}

func cancelRefundKey(cancellationID uuid.UUID) string { return "cancel:" + cancellationID.String() }

func (s *Service) OrderRefunds(ctx context.Context, orders []model.Order) (map[uuid.UUID][]model.OrderRefund, error) {
	var paid, unpaid, shipped []model.Order
	for _, o := range orders {
		switch {
		case o.PayableAmount <= 0:
		case o.Status == model.StatusShipped || o.Status == model.StatusCompleted:
			shipped = append(shipped, o)
		case o.Status != model.StatusCancelled:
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
	afterSales, err := s.afterSaleRefunds(ctx, shipped)
	if err != nil {
		return nil, err
	}
	return s.refundOutcomes(ctx, append(append(subjects, late...), afterSales...))
}

func (s *Service) afterSaleRefunds(ctx context.Context, orders []model.Order) ([]refundSubject, error) {
	if len(orders) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(orders))
	for i, o := range orders {
		ids[i] = o.ID
	}
	q := s.q(ctx)
	returns, err := q.ListOrderReturnRequests(ctx, ids)
	if err != nil {
		return nil, err
	}
	reports, err := q.ListOrderNotReceivedReports(ctx, ids)
	if err != nil {
		return nil, err
	}
	sellerRefunds, err := q.ListOrderSellerRefunds(ctx, ids)
	if err != nil {
		return nil, err
	}
	var subjects []refundSubject
	add := func(orderID, sourceID uuid.UUID, key string, amount *int64) {
		if amount != nil && *amount > 0 {
			subjects = append(subjects, refundSubject{orderID: orderID, sourceID: sourceID, requestKey: key, amount: *amount})
		}
	}
	for _, r := range returns {
		if model.ReturnStatus(r.Status) == model.ReturnReceived {
			add(r.OrderID, r.ID, model.ReturnRefundKey(r.ID), r.RefundAmount)
		}
	}
	for _, r := range reports {
		if model.NotReceivedStatus(r.Status) == model.NotReceivedApproved {
			add(r.OrderID, r.ID, model.NotReceivedRefundKey(r.ID), r.RefundAmount)
		}
	}
	for _, r := range sellerRefunds {
		add(r.OrderID, r.ID, model.SellerRefundKey(r.ID), &r.Amount)
	}
	return subjects, nil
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
		subjects[i] = refundSubject{orderID: r.OrderID, sourceID: r.ID, requestKey: cancelRefundKey(r.ID), amount: amounts[r.OrderID]}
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
			sourceID:         p.ID,
			requestKey:       model.LatePaymentRefundKey(p.ID, o.OrderNo),
			amount:           p.Order.Amount,
			onlyWhenRefunded: p.Status != payment.PaymentSucceeded,
		})
	}
	return subjects, nil
}

func (s *Service) refundOutcomes(ctx context.Context, subjects []refundSubject) (map[uuid.UUID][]model.OrderRefund, error) {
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

func refundStates(subjects []refundSubject, refunds []payment.PaymentRefund) map[uuid.UUID][]model.OrderRefund {
	byKey := make(map[string]payment.PaymentRefund, len(refunds))
	for _, r := range refunds {
		byKey[r.RequestKey] = r
	}
	out := make(map[uuid.UUID][]model.OrderRefund, len(subjects))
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
		out[sub.orderID] = append(out[sub.orderID], model.OrderRefund{SourceID: sub.sourceID, State: state, Amount: amount})
	}
	return out
}
