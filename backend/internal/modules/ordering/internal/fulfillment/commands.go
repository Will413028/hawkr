package fulfillment

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const refundKeyBatchSize = 500

func (s *Service) ResubmitPaymentCommands(ctx context.Context, before uuid.UUID) (*uuid.UUID, error) {
	next, err := s.resubmitPaymentCommandsPage(ctx, before)
	if next != nil {
		return next, err
	}
	return nil, errors.Join(err, s.reportUnacceptedRefunds(ctx))
}

func (s *Service) reportUnacceptedRefunds(ctx context.Context) error {
	row, err := s.q(ctx).UnacceptedRefunds(ctx, s.d.Now().UTC().Add(-commandOverdueAfter))
	if err != nil || row.Total == 0 {
		return err
	}
	s.d.Logger.ErrorContext(ctx, "ordering.refund_command_overdue", "count", row.Total, "oldest_committed_at", row.Oldest)
	return nil
}

func (s *Service) resubmitPaymentCommandsPage(ctx context.Context, before uuid.UUID) (*uuid.UUID, error) {
	committedUntil := s.d.Now().UTC().Add(-TransferResubmitGrace)
	rows, err := s.q(ctx).ListPaymentCommandCandidates(ctx, store.ListPaymentCommandCandidatesParams{
		CommittedUntil: committedUntil, BeforeID: newestFirst(before), BatchSize: s.d.SweepBatchSize,
	})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	orders := make([]model.Order, len(rows))
	for i, r := range rows {
		orders[i] = model.Order{
			ID: r.ID, OrderNo: r.OrderNo, Status: model.Status(r.Status), Currency: r.Currency, PayableAmount: r.PayableAmount, PaidAt: r.PaidAt, CancelledAt: r.CancelledAt,
		}
	}
	return s.nextPage(len(rows), rows[len(rows)-1].ID.UUID()), s.resubmitPaymentCommands(ctx, orders, committedUntil)
}

func (s *Service) resubmitPaymentCommands(ctx context.Context, orders []model.Order, committedUntil time.Time) error {
	paid, unpaid, shipped := refundOrders(orders)
	subjects, err := s.cancellationRefunds(ctx, paid)
	if err != nil {
		return err
	}
	payments, err := s.paymentsByOrderNo(ctx, unpaid)
	if err != nil {
		return err
	}
	afterSales, err := s.afterSaleRefunds(ctx, shipped)
	if err != nil {
		return err
	}
	afterSales, err = s.unacceptedSubjects(ctx, shipped, afterSales)
	if err != nil {
		return err
	}
	subjects = append(append(subjects, latePaymentSubjects(unpaid, payments)...), afterSales...)
	keys := make([]string, len(subjects))
	for i, sub := range subjects {
		keys[i] = sub.requestKey
	}
	refunds, err := s.refundsByRequestKeys(ctx, keys)
	if err != nil {
		return err
	}
	var errs []error
	for _, sub := range recordedSubjects(subjects, refunds) {
		if err := s.markRefundAccepted(ctx, sub.requestKey, sub.orderNo); err != nil {
			errs = append(errs, fmt.Errorf("order %s: %w", sub.orderNo, err))
		}
	}
	for _, args := range dueRefundCommands(subjects, refunds, committedUntil) {
		if err := s.enqueue(ctx, args, args.InsertOpts()); err != nil {
			errs = append(errs, fmt.Errorf("order %s: %w", args.OrderNo, err))
		}
	}
	for _, o := range unpaid {
		p, ok := payments[o.OrderNo]
		switch {
		case !ok || paymentFailed(p.Status):
			if err := s.markUnpaidCancellationClosed(ctx, o); err != nil {
				errs = append(errs, fmt.Errorf("order %s: %w", o.OrderNo, err))
			}
		case paymentOpen(p.Status):
			args := lifecycle.ClosePaymentArgs{OrderNo: o.OrderNo}
			if err := s.enqueue(ctx, args, args.InsertOpts()); err != nil {
				errs = append(errs, fmt.Errorf("order %s: %w", o.OrderNo, err))
			}
		}
	}
	return errors.Join(errs...)
}

func (s *Service) unacceptedSubjects(ctx context.Context, orders []model.Order, subjects []refundSubject) ([]refundSubject, error) {
	if len(subjects) == 0 {
		return nil, nil
	}
	orderIDs := make([]ids.OrderID, len(orders))
	for i, o := range orders {
		orderIDs[i] = o.ID
	}
	sources, err := s.q(ctx).ListUnacceptedRefundSources(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(subjects, func(sub refundSubject) bool { return !slices.Contains(sources, sub.sourceID) }), nil
}

func recordedSubjects(subjects []refundSubject, refunds []payment.PaymentRefund) []refundSubject {
	recorded := make(map[string]bool, len(refunds))
	for _, r := range refunds {
		recorded[r.RequestKey] = true
	}
	var out []refundSubject
	for _, sub := range subjects {
		if recorded[sub.requestKey] {
			out = append(out, sub)
		}
	}
	return out
}

func (s *Service) markRefundAccepted(ctx context.Context, requestKey, orderNo string) error {
	kind, id := model.RefundCommandSource(requestKey)
	return s.q(ctx).MarkRefundAccepted(ctx, store.MarkRefundAcceptedParams{AcceptedAt: s.d.Now().UTC(), Kind: kind, ID: id, OrderNo: orderNo})
}

func (s *Service) markUnpaidCancellationClosed(ctx context.Context, o model.Order) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.q(ctx).GetOrderForUpdateByOrderNo(ctx, o.OrderNo); err != nil {
			return err
		}
		payments, err := s.paymentsByOrderNo(ctx, []model.Order{o})
		if err != nil {
			return err
		}
		if p, ok := payments[o.OrderNo]; ok && !paymentFailed(p.Status) {
			return nil
		}
		return s.q(ctx).MarkCancellationClosed(ctx, store.MarkCancellationClosedParams{AcceptedAt: s.d.Now().UTC(), OrderID: o.ID})
	})
}

func newestFirst(before uuid.UUID) uuid.UUID {
	if before == uuid.Nil() {
		return uuid.Max()
	}
	return before
}

func (s *Service) nextPage(listed int, last uuid.UUID) *uuid.UUID {
	if listed < int(s.d.SweepBatchSize) {
		return nil
	}
	return &last
}

func (s *Service) enqueue(ctx context.Context, args river.JobArgs, opts river.InsertOpts) error {
	return s.d.Jobs.Enqueue(ctx, args, &opts)
}

func paymentFailed(status payment.PaymentStatus) bool {
	switch status {
	case payment.PaymentCanceled, payment.PaymentCreateFailed:
		return true
	case payment.PaymentCreating, payment.PaymentAwaitingPayment, payment.PaymentProcessing, payment.PaymentSucceeded, payment.PaymentAnomaly:
		return false
	}
	return false
}

func paymentOpen(status payment.PaymentStatus) bool {
	switch status {
	case payment.PaymentCreating, payment.PaymentAwaitingPayment:
		return true
	case payment.PaymentProcessing, payment.PaymentSucceeded, payment.PaymentCanceled, payment.PaymentCreateFailed, payment.PaymentAnomaly:
		return false
	}
	return false
}
