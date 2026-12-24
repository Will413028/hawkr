package charge

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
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

func (s *Service) RecordExternalPayout(ctx context.Context, actor adminActor, orderID uuid.UUID, in model.ExternalPayout) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	reference, err := closureText(in.Reference, "Reference", "參考編號必填，且不得超過 255 個字元")
	if err != nil {
		return err
	}
	if in.TransferredOn.IsZero() {
		return apperr.InvalidInputOn([]string{"TransferredOn"}, "匯款日期必填")
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		_, order, err := lockOrder(ctx, q, orderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("找不到這張訂單應收")
		}
		if err != nil {
			return err
		}
		if _, err := q.LockClosedStoreShared(ctx, order.StoreID); errors.Is(err, pgx.ErrNoRows) {
			return apperr.FailedPrecondition("店家還沒關閉，不能登記已用其他方式撥付")
		} else if err != nil {
			return fmt.Errorf("charge：確認店家是否已關閉：%w", err)
		}
		payable, err := s.externalPayable(ctx, q, order)
		if err != nil {
			return err
		}
		if payable == 0 {
			return apperr.FailedPrecondition("這張訂單應收沒有可以登記的未撥金額")
		}
		if in.ExpectedAmount != payable || in.Currency != *order.SettlementCurrency {
			return apperr.FailedPrecondition("未撥金額已經改變，請重新整理後再登記")
		}
		if err := q.InsertExternalPayout(ctx, store.InsertExternalPayoutParams{
			ID: s.d.NewID(), PaymentOrderID: order.ID, Amount: payable, Currency: in.Currency, TransferredOn: in.TransferredOn, Reference: reference, AdminID: actor.AdminID, Now: s.d.Now().UTC(),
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
