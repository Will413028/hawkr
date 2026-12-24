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
)

const refundKeyBatchSize = 500

func (s *Service) ResubmitPaymentCommands(ctx context.Context, before uuid.UUID) (*uuid.UUID, error) {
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
	return s.nextPage(len(rows), rows[len(rows)-1].ID), s.resubmitPaymentCommands(ctx, orders, committedUntil)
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
	subjects = append(append(subjects, latePaymentSubjects(unpaid, payments)...), afterSales...)
	keys := make([]string, len(subjects))
	for i, sub := range subjects {
		keys[i] = sub.requestKey
	}
	var refunds []payment.PaymentRefund
	for batch := range slices.Chunk(keys, refundKeyBatchSize) {
		found, err := s.d.Payments.RefundsByRequestKeys(ctx, batch)
		if err != nil {
			return err
		}
		refunds = append(refunds, found...)
	}
	var errs []error
	for _, args := range dueRefundCommands(subjects, refunds, committedUntil) {
		if err := s.enqueue(ctx, args, args.InsertOpts()); err != nil {
			errs = append(errs, fmt.Errorf("order %s: %w", args.OrderNo, err))
		}
	}
	for _, o := range unpaid {
		p, ok := payments[o.OrderNo]
		if !ok || !paymentOpen(p.Status) {
			continue
		}
		args := lifecycle.ClosePaymentArgs{OrderNo: o.OrderNo}
		if err := s.enqueue(ctx, args, args.InsertOpts()); err != nil {
			errs = append(errs, fmt.Errorf("order %s: %w", o.OrderNo, err))
		}
	}
	return errors.Join(errs...)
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

func paymentOpen(status payment.PaymentStatus) bool {
	switch status {
	case payment.PaymentCreating, payment.PaymentAwaitingPayment:
		return true
	case payment.PaymentProcessing, payment.PaymentSucceeded, payment.PaymentCanceled, payment.PaymentCreateFailed, payment.PaymentAnomaly:
		return false
	}
	return false
}
