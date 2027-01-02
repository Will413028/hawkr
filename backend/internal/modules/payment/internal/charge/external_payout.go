package charge

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) externalPayable(ctx context.Context, q *store.Queries, order store.PaymentPaymentOrder) (int64, error) {
	if order.ReleasedAt == nil || order.SettleBlockedReason == nil || *order.SettleBlockedReason != string(model.SettleAccountInactive) {
		return 0, nil
	}
	if _, err := q.UnsettledMovementByOrder(ctx, order.ID); err == nil {
		return 0, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	outstanding, err := outstandingOf(ctx, q, order)
	if err != nil || outstanding == nil {
		return 0, err
	}
	return max(*outstanding, 0), nil
}

func (s *Service) RecordExternalPayout(ctx context.Context, actor adminActor, paymentOrderID ids.PaymentOrderID, in model.ExternalPayout) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	reference, err := closureText(in.Reference, "Reference", text.PaymentReferenceInvalid(text.PaymentReferenceInvalidArgs{Max: closureTextMax}))
	if err != nil {
		return err
	}
	if in.TransferredOn.IsZero() {
		return apperr.ForUser(apperr.KindInvalidInput, text.PaymentPayoutDateRequired()).On("TransferredOn")
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		_, order, err := lockOrder(ctx, q, paymentOrderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.PaymentOrderReceivableMissing())
		}
		if err != nil {
			return err
		}
		if _, err := q.LockClosedStoreShared(ctx, order.StoreID.UUID()); errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentStoreNotClosed())
		} else if err != nil {
			return fmt.Errorf("charge：確認店家是否已關閉：%w", err)
		}
		payable, err := s.externalPayable(ctx, q, order)
		if err != nil {
			return err
		}
		if payable == 0 {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentNothingUnpaid())
		}
		if in.ExpectedAmount != payable || in.Currency != *order.SettlementCurrency {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentUnpaidChanged())
		}
		if err := q.InsertExternalPayout(ctx, store.InsertExternalPayoutParams{
			ID: ids.New[ids.ExternalPayoutID](s.d.NewID), PaymentOrderID: order.ID, Amount: payable, Currency: in.Currency, TransferredOn: in.TransferredOn, Reference: reference, AdminID: actor.AdminID, Now: s.d.Now().UTC(),
		}); err != nil {
			return err
		}
		if err := s.requestSettle(ctx, q, order.ID); err != nil {
			return err
		}
		return s.recordAudit(ctx, actor, "payment_order", order.ID.String(), map[string]any{
			"external_payout_amount": payable, "currency": in.Currency, "reference": reference, "transferred_on": in.TransferredOn.Format(time.DateOnly),
		})
	})
}
