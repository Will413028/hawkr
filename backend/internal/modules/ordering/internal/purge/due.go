package purge

import (
	"context"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type facts struct {
	openAfterSale bool
	openPayment   bool
	afterSaleEnds []time.Time
	refunds       []model.OrderRefund
	closure       payment.OrderRefundClosure
	dispute       payment.OrderDisputes
}

func settledAt(o store.OrderingOrder, f facts) (time.Time, bool) {
	var ended *time.Time
	switch model.Status(o.Status) {
	case model.StatusCompleted:
		ended = o.CompletedAt
	case model.StatusCancelled:
		ended = o.CancelledAt
	case model.StatusPendingPayment, model.StatusPaid, model.StatusShipped:
		return time.Time{}, false
	}
	if ended == nil {
		return time.Time{}, false
	}
	if f.openAfterSale {
		return time.Time{}, false
	}
	if f.openPayment {
		return time.Time{}, false
	}
	if slices.ContainsFunc(f.refunds, func(r model.OrderRefund) bool {
		return r.State != model.RefundStateRefunded && r.State != model.RefundStateRevoked
	}) {
		return time.Time{}, false
	}
	if f.closure.HasOpen {
		return time.Time{}, false
	}
	if f.dispute.HasOpen {
		return time.Time{}, false
	}
	at := *ended
	later := func(t *time.Time) {
		if t != nil && t.After(at) {
			at = *t
		}
	}
	later(o.PaidAt)
	for _, t := range f.afterSaleEnds {
		later(&t)
	}
	later(f.closure.LastClosedAt)
	later(f.dispute.LastClosedAt)
	return at, true
}

func paymentEnded(status payment.PaymentStatus) bool {
	switch status {
	case payment.PaymentSucceeded, payment.PaymentCanceled, payment.PaymentCreateFailed:
		return true
	case payment.PaymentCreating, payment.PaymentAwaitingPayment, payment.PaymentProcessing, payment.PaymentAnomaly:
		return false
	}
	return false
}

func (s *Service) due(ctx context.Context, rows []store.OrderingOrder) ([]store.OrderingOrder, error) {
	all, err := s.facts(ctx, rows)
	if err != nil {
		return nil, err
	}
	erasable, err := s.erasableBuyers(ctx, rows)
	if err != nil {
		return nil, err
	}
	now := s.d.Now().UTC()
	var out []store.OrderingOrder
	for _, o := range rows {
		if o.PersonalDataClearedAt != nil {
			continue
		}
		at, ok := settledAt(o, all[o.ID])
		if ok && (erasable[o.BuyerID] || !now.Before(at.Add(Retention))) {
			out = append(out, o)
		}
	}
	return out, nil
}

func (s *Service) erasableBuyers(ctx context.Context, rows []store.OrderingOrder) (map[ids.BuyerID]bool, error) {
	buyerIDs := make([]ids.BuyerID, len(rows))
	for i, o := range rows {
		buyerIDs[i] = o.BuyerID
	}
	erasable, err := s.q(ctx).ListErasableBuyersAmong(ctx, ids.UUIDs(buyerIDs))
	if err != nil {
		return nil, err
	}
	out := make(map[ids.BuyerID]bool, len(erasable))
	for _, id := range erasable {
		out[ids.From[ids.BuyerID](id)] = true
	}
	return out, nil
}

func (s *Service) facts(ctx context.Context, rows []store.OrderingOrder) (map[ids.OrderID]facts, error) {
	orderIDs := make([]ids.OrderID, len(rows))
	orderNos := make([]string, len(rows))
	orders := make([]model.Order, len(rows))
	idByNo := make(map[string]ids.OrderID, len(rows))
	for i, o := range rows {
		orderIDs[i], orderNos[i], idByNo[o.OrderNo] = o.ID, o.OrderNo, o.ID
		orders[i] = model.Order{
			ID: o.ID, OrderNo: o.OrderNo, Status: model.Status(o.Status), Currency: o.Currency, PayableAmount: o.PayableAmount,
			PaidAt: o.PaidAt, CancelledAt: o.CancelledAt,
		}
	}
	out := make(map[ids.OrderID]facts, len(rows))
	update := func(id ids.OrderID, change func(*facts)) {
		f := out[id]
		change(&f)
		out[id] = f
	}
	ended := func(id ids.OrderID, at *time.Time) {
		if at != nil {
			update(id, func(f *facts) { f.afterSaleEnds = append(f.afterSaleEnds, *at) })
		}
	}
	q := s.q(ctx)
	open, err := q.ListOrderIDsWithOpenAfterSale(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	for _, id := range open {
		update(id, func(f *facts) { f.openAfterSale = true })
	}
	returns, err := q.ListOrderReturnRequests(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	for _, r := range returns {
		ended(r.OrderID, r.ClosedAt)
	}
	reports, err := q.ListOrderNotReceivedReports(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	for _, r := range reports {
		ended(r.OrderID, r.ClosedAt)
	}
	sellerRefunds, err := q.ListOrderSellerRefunds(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	for _, r := range sellerRefunds {
		ended(r.OrderID, &r.CreatedAt)
	}
	refunds, err := s.d.Refunds.OrderRefunds(ctx, orders)
	if err != nil {
		return nil, err
	}
	for id, states := range refunds {
		update(id, func(f *facts) { f.refunds = states })
	}
	payments, err := s.d.Payments.PaymentsByOrderNos(ctx, orderNos)
	if err != nil {
		return nil, err
	}
	for _, p := range payments {
		if !paymentEnded(p.Status) {
			update(idByNo[p.Order.OrderNo], func(f *facts) { f.openPayment = true })
		}
	}
	closures, err := s.d.Payments.RefundClosureByOrderNos(ctx, orderNos)
	if err != nil {
		return nil, err
	}
	for _, c := range closures {
		update(idByNo[c.OrderNo], func(f *facts) { f.closure = c })
	}
	disputes, err := s.d.Payments.DisputesByOrderNos(ctx, orderNos)
	if err != nil {
		return nil, err
	}
	for _, d := range disputes {
		update(idByNo[d.OrderNo], func(f *facts) { f.dispute = d })
	}
	return out, nil
}
