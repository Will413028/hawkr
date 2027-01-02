package fulfillment

import (
	"context"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type refundSubject struct {
	orderID          ids.OrderID
	sourceID         uuid.UUID
	orderNo          string
	requestKey       string
	amount           int64
	auto             bool
	committedAt      time.Time
	onlyWhenRefunded bool
}

func (s *Service) OrderRefunds(ctx context.Context, orders []model.Order) (map[ids.OrderID][]model.OrderRefund, error) {
	paid, unpaid, shipped := refundOrders(orders)
	subjects, err := s.cancellationRefunds(ctx, paid)
	if err != nil {
		return nil, err
	}
	payments, err := s.paymentsByOrderNo(ctx, unpaid)
	if err != nil {
		return nil, err
	}
	afterSales, err := s.afterSaleRefunds(ctx, shipped)
	if err != nil {
		return nil, err
	}
	return s.refundOutcomes(ctx, append(append(subjects, latePaymentSubjects(unpaid, payments)...), afterSales...))
}

func refundOrders(orders []model.Order) (paid, unpaid, shipped []model.Order) {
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
	return paid, unpaid, shipped
}

func (s *Service) afterSaleRefunds(ctx context.Context, orders []model.Order) ([]refundSubject, error) {
	if len(orders) == 0 {
		return nil, nil
	}
	orderIDs := make([]ids.OrderID, len(orders))
	orderNos := make(map[ids.OrderID]string, len(orders))
	for i, o := range orders {
		orderIDs[i] = o.ID
		orderNos[o.ID] = o.OrderNo
	}
	q := s.q(ctx)
	returns, err := q.ListOrderReturnRequests(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	reports, err := q.ListOrderNotReceivedReports(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	sellerRefunds, err := q.ListOrderSellerRefunds(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	var subjects []refundSubject
	add := func(orderID ids.OrderID, sourceID uuid.UUID, key string, amount *int64, committedAt *time.Time) {
		if amount != nil && *amount > 0 {
			subjects = append(subjects, refundSubject{
				orderID: orderID, sourceID: sourceID, orderNo: orderNos[orderID], requestKey: key, amount: *amount, committedAt: timeOf(committedAt),
			})
		}
	}
	for _, r := range returns {
		if model.ReturnStatus(r.Status) == model.ReturnReceived {
			add(r.OrderID, r.ID.UUID(), model.ReturnRefundKey(r.ID), r.RefundAmount, r.ReceivedAt)
		}
	}
	for _, r := range reports {
		if model.NotReceivedStatus(r.Status) == model.NotReceivedApproved {
			add(r.OrderID, r.ID.UUID(), model.NotReceivedRefundKey(r.ID), r.RefundAmount, r.ClosedAt)
		}
	}
	for _, r := range sellerRefunds {
		add(r.OrderID, r.ID.UUID(), model.SellerRefundKey(r.ID), &r.Amount, &r.CreatedAt)
	}
	return subjects, nil
}

func (s *Service) cancellationRefunds(ctx context.Context, orders []model.Order) ([]refundSubject, error) {
	if len(orders) == 0 {
		return nil, nil
	}
	orderIDs := make([]ids.OrderID, len(orders))
	byID := make(map[ids.OrderID]model.Order, len(orders))
	for i, o := range orders {
		orderIDs[i] = o.ID
		byID[o.ID] = o
	}
	rows, err := s.q(ctx).ListCancellationIDsByOrderIDs(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	subjects := make([]refundSubject, len(rows))
	for i, r := range rows {
		o := byID[r.OrderID]
		subjects[i] = refundSubject{
			orderID: r.OrderID, sourceID: r.ID.UUID(), orderNo: o.OrderNo, requestKey: model.CancellationRefundKey(r.ID), amount: o.PayableAmount, committedAt: timeOf(o.CancelledAt),
		}
	}
	return subjects, nil
}

func (s *Service) paymentsByOrderNo(ctx context.Context, orders []model.Order) (map[string]payment.OrderPayment, error) {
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
	return byOrderNo, nil
}

func latePaymentSubjects(orders []model.Order, byOrderNo map[string]payment.OrderPayment) []refundSubject {
	var subjects []refundSubject
	for _, o := range orders {
		p, ok := byOrderNo[o.OrderNo]
		if !ok {
			continue
		}
		committedAt := timeOf(o.CancelledAt)
		paidAt := timeOf(p.PaidAt)
		if paidAt.After(committedAt) {
			committedAt = paidAt
		}
		subjects = append(subjects, refundSubject{
			orderID:          o.ID,
			sourceID:         p.ID.UUID(),
			orderNo:          o.OrderNo,
			requestKey:       model.LatePaymentRefundKey(p.ID, o.OrderNo),
			amount:           p.Order.Amount,
			auto:             true,
			committedAt:      committedAt,
			onlyWhenRefunded: p.Status != payment.PaymentSucceeded,
		})
	}
	return subjects
}

func timeOf(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func dueRefundCommands(subjects []refundSubject, refunds []payment.PaymentRefund, committedUntil time.Time) []lifecycle.SubmitRefundArgs {
	recorded := make(map[string]bool, len(refunds))
	for _, r := range refunds {
		recorded[r.RequestKey] = true
	}
	var out []lifecycle.SubmitRefundArgs
	for _, sub := range subjects {
		if sub.onlyWhenRefunded || sub.committedAt.After(committedUntil) || recorded[sub.requestKey] {
			continue
		}
		out = append(out, lifecycle.SubmitRefundArgs{OrderNo: sub.orderNo, Amount: sub.amount, RequestKey: sub.requestKey, Auto: sub.auto})
	}
	return out
}

func (s *Service) refundOutcomes(ctx context.Context, subjects []refundSubject) (map[ids.OrderID][]model.OrderRefund, error) {
	if len(subjects) == 0 {
		return nil, nil
	}
	keys := make([]string, len(subjects))
	for i, sub := range subjects {
		keys[i] = sub.requestKey
	}
	refunds, err := s.refundsByRequestKeys(ctx, keys)
	if err != nil {
		return nil, err
	}
	return refundStates(subjects, refunds), nil
}

func (s *Service) refundsByRequestKeys(ctx context.Context, keys []string) ([]payment.PaymentRefund, error) {
	var refunds []payment.PaymentRefund
	for batch := range slices.Chunk(keys, refundKeyBatchSize) {
		found, err := s.d.Payments.RefundsByRequestKeys(ctx, batch)
		if err != nil {
			return nil, err
		}
		refunds = append(refunds, found...)
	}
	return refunds, nil
}

func refundStates(subjects []refundSubject, refunds []payment.PaymentRefund) map[ids.OrderID][]model.OrderRefund {
	byKey := make(map[string]payment.PaymentRefund, len(refunds))
	for _, r := range refunds {
		byKey[r.RequestKey] = r
	}
	out := make(map[ids.OrderID][]model.OrderRefund, len(subjects))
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
		case payment.RefundWaived:
			state = model.RefundStateRevoked
		case payment.RefundSucceeded, payment.RefundRefundedExternally, payment.RefundRecoveredByDispute:
			state = model.RefundStateRefunded
		case payment.RefundNeedsAction, payment.RefundAnomaly:
			state = model.RefundStateNotCompleted
		}
		out[sub.orderID] = append(out[sub.orderID], model.OrderRefund{SourceID: sub.sourceID, State: state, Amount: amount})
	}
	return out
}
