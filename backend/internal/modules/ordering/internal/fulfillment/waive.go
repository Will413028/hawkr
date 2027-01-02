package fulfillment

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

var errNotRevocable = apperr.ForUser(apperr.KindFailedPrecondition, text.OrderingRefundWaiveNotRevocable())

var errBasisChanged = apperr.ForUser(apperr.KindFailedPrecondition, text.OrderingRefundWaiveBasisChanged())

func (s *Service) WaiveRefund(ctx context.Context, actor adminaudit.Actor, refundID ids.RefundID, reason string) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		refund, err := s.d.Payments.RefundByID(ctx, refundID)
		if err != nil {
			return err
		}
		kind, id, ok := model.ParseRefundBasis(refund.RequestKey)
		if !ok {
			return errNotRevocable
		}
		if err := s.checkRefundBasis(ctx, kind, id, refund); err != nil {
			return err
		}
		if err := s.d.Payments.WaiveRefund(ctx, actor, refundID, reason); err != nil {
			return err
		}
		if err := s.revokeRefundBasis(ctx, kind, id, refund.Amount); err != nil {
			return err
		}
		return s.q(ctx).ReopenTransfer(ctx, refund.OrderNo)
	})
}

func (s *Service) checkRefundBasis(ctx context.Context, kind model.RefundBasisKind, id uuid.UUID, refund payment.PaymentRefund) error {
	basis, err := s.q(ctx).RefundBasis(ctx, store.RefundBasisParams{Kind: string(kind), ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return errBasisChanged
	}
	if err != nil {
		return err
	}
	if basis.OrderNo != refund.OrderNo || basis.Amount != refund.Amount {
		return errBasisChanged
	}
	return nil
}

func (s *Service) revokeRefundBasis(ctx context.Context, kind model.RefundBasisKind, id uuid.UUID, amount int64) error {
	q, now := s.q(ctx), s.d.Now().UTC()
	var n int64
	var err error
	switch kind {
	case model.RefundBasisReturn:
		n, err = q.RevokeReturnRefund(ctx, store.RevokeReturnRefundParams{ID: ids.From[ids.ReturnRequestID](id), Amount: amount, RevokedAt: now})
	case model.RefundBasisNotReceived:
		n, err = q.RevokeNotReceivedRefund(ctx, store.RevokeNotReceivedRefundParams{ID: ids.From[ids.NotReceivedReportID](id), Amount: amount, RevokedAt: now})
	case model.RefundBasisSellerRefund:
		n, err = q.RevokeSellerRefund(ctx, store.RevokeSellerRefundParams{ID: ids.From[ids.SellerRefundID](id), Amount: amount, RevokedAt: now})
	}
	if err != nil {
		return err
	}
	if n != 1 {
		return errBasisChanged
	}
	return nil
}

func (s *Service) RestoreRefundBasis(ctx context.Context, requestKey string) error {
	kind, id, ok := model.ParseRefundBasis(requestKey)
	if !ok {
		return nil
	}
	switch kind {
	case model.RefundBasisReturn:
		return s.q(ctx).RestoreReturnRefund(ctx, ids.From[ids.ReturnRequestID](id))
	case model.RefundBasisNotReceived:
		return s.q(ctx).RestoreNotReceivedRefund(ctx, ids.From[ids.NotReceivedReportID](id))
	case model.RefundBasisSellerRefund:
		return s.q(ctx).RestoreSellerRefund(ctx, ids.From[ids.SellerRefundID](id))
	}
	return nil
}
