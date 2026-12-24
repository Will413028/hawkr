package charge

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

const (
	failedThrottled       = "THROTTLED"
	failedPlatformBalance = "PLATFORM_BALANCE"
	failedMoveNotFound    = "NOT_FOUND"
	failedMoveRefused     = "PROVIDER_REFUSED"
	failedMoveExceeds     = "EXCEEDS_REMAINING"
)

type moveOutcome int

const (
	moveSucceeded moveOutcome = iota
	moveRefused
	moveThrottled
	movePlatformBalance
	moveUnknown
)

func classifyMovementCall(err error) (moveOutcome, string) {
	var refusal *RefusalError
	code := ""
	if errors.As(err, &refusal) {
		code = refusal.Code
	}
	switch {
	case err == nil:
		return moveSucceeded, ""
	case errors.Is(err, ErrPermanent):
		return moveRefused, code
	case errors.Is(err, ErrThrottled):
		return moveThrottled, code
	case errors.Is(err, ErrPlatformBalance):
		return movePlatformBalance, code
	}
	return moveUnknown, ""
}

type movementSnapshot struct {
	externalID string
	amount     int64
	currency   string
}

func (s *Service) SendMovement(ctx context.Context, movementID uuid.UUID, final bool) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	err := s.sendMovement(ctx, movementID)
	if err != nil && final && !errors.Is(err, ErrPermanent) {
		s.d.Logger.WarnContext(ctx, "payment：移動用完重試，留給週期掃描", "movement_id", movementID.String(), "err", err)
		return nil
	}
	return err
}

func (s *Service) sendMovement(ctx context.Context, movementID uuid.UUID) error {
	if err := s.requireProvider(); err != nil {
		return err
	}
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.MovementByID(ctx, movementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if row.Status != string(model.MovementCalling) {
		return nil
	}
	pay, order, err := paymentOfOrder(ctx, q, row.PaymentOrderID)
	if err != nil {
		return err
	}
	target, exceeds, err := s.movementTarget(ctx, q, pay, row)
	if err != nil {
		return err
	}
	if exceeds {
		s.d.Logger.WarnContext(ctx, "payment：撤回金額超過轉帳剩餘額度，沒有呼叫 provider，這一列記為失敗，由對平重算", "movement_id", movementID.String(), "order_no", order.OrderNo)
		return s.failMovement(ctx, row.ID, failedMoveExceeds, "")
	}
	now := s.d.Now().UTC()
	if !inResendWindow(row.CalledAt, now) {
		return s.lookupMovement(ctx, row, pay, target, now)
	}
	called, err := s.markMovementCalled(ctx, movementID, now)
	if err != nil || called == nil {
		return err
	}
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	snap, err := s.callMovement(callCtx, *called, pay, target)
	outcome, code := classifyMovementCall(err)
	var rejected *AuthRejectedError
	if errors.As(err, &rejected) {
		s.d.Logger.ErrorContext(ctx, "payment：provider 拒絕認證或權限（金鑰或權限壞了，需要人修；結果視為不明，同鍵重送或查回）",
			"op", "movement", "provider", s.d.Provider.Name(), "http_status", rejected.Status, "provider_error_code", rejected.Code)
	}
	if outcome == moveSucceeded {
		return s.acceptMovement(ctx, *called, snap)
	}
	if outcome == moveUnknown {
		return err
	}
	if called.SendCount > 1 {
		s.d.Logger.WarnContext(ctx, "payment：重送移動被拒絕，但這把鍵之前的呼叫結果不明，不下結論，改用鍵查回", "movement_id", movementID.String(), "order_no", order.OrderNo, "err", err)
		if lerr := s.lookupMovement(ctx, *called, pay, target, now); lerr != nil {
			return errors.Join(err, lerr)
		}
		return nil
	}
	switch outcome {
	case moveRefused:
		s.d.Logger.ErrorContext(ctx, "payment：provider 永久拒絕移動，不自動重試，等後台重新嘗試", "movement_id", movementID.String(), "order_no", order.OrderNo, "kind", row.Kind, "provider_error_code", code, "err", err)
		return s.failMovement(ctx, row.ID, failedMoveRefused, code)
	case moveThrottled:
		s.d.Logger.WarnContext(ctx, "payment：provider 限流，移動沒有執行，延後重送", "movement_id", movementID.String(), "order_no", order.OrderNo, "err", err)
		return s.failMovement(ctx, row.ID, failedThrottled, code)
	case movePlatformBalance:
		s.d.Logger.WarnContext(ctx, "payment：平台餘額不足，移動沒有執行，延後重送", "movement_id", movementID.String(), "order_no", order.OrderNo, "err", err)
		return s.failMovement(ctx, row.ID, failedPlatformBalance, code)
	case moveSucceeded, moveUnknown:
	}
	return err
}

type movementTarget struct {
	externalID string
	remaining  int64
}

func (s *Service) movementTarget(ctx context.Context, q *store.Queries, pay store.PaymentPayment, row store.PaymentMovement) (movementTarget, bool, error) {
	if row.Kind == string(model.MovementTransfer) {
		return movementTarget{externalID: *pay.ExternalChargeID}, false, nil
	}
	t, err := q.MovementByID(ctx, *row.TargetMovementID)
	if err != nil {
		return movementTarget{}, false, err
	}
	remaining, err := q.TransferRemaining(ctx, t.ID)
	if err != nil {
		return movementTarget{}, false, err
	}
	if row.Amount > remaining {
		return movementTarget{}, true, nil
	}
	return movementTarget{externalID: *t.ExternalID, remaining: remaining}, false, nil
}

func (s *Service) callMovement(ctx context.Context, row store.PaymentMovement, pay store.PaymentPayment, target movementTarget) (movementSnapshot, error) {
	if row.Kind == string(model.MovementTransfer) {
		snap, err := s.d.Provider.CreateTransfer(ctx, TransferInput{
			Amount: row.Amount, Currency: row.Currency, SourceChargeID: target.externalID, DestinationAccountID: derefString(row.DestinationAccountID),
			TransferGroup: TransferGroupOf(pay.ID), IdempotencyKey: row.ID.String(),
		})
		return movementSnapshot{externalID: snap.ExternalID, amount: snap.Amount, currency: snap.Currency}, err
	}
	snap, err := s.d.Provider.ReverseTransfer(ctx, ReversalInput{ExternalTransferID: target.externalID, Amount: row.Amount, Currency: row.Currency, IdempotencyKey: row.ID.String()})
	return movementSnapshot{externalID: snap.ExternalID, amount: snap.Amount, currency: snap.Currency}, err
}

func (s *Service) lookupMovement(ctx context.Context, row store.PaymentMovement, pay store.PaymentPayment, target movementTarget, now time.Time) error {
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	var snap movementSnapshot
	var found bool
	var err error
	if row.Kind == string(model.MovementTransfer) {
		var t TransferSnapshot
		t, found, err = s.d.Provider.FindTransfer(callCtx, TransferGroupOf(pay.ID), row.ID.String(), lookupLowerBound(row.CalledAt, row.CreatedAt))
		snap = movementSnapshot{externalID: t.ExternalID, amount: t.Amount, currency: t.Currency}
	} else {
		var r ReversalSnapshot
		r, found, err = s.d.Provider.FindReversal(callCtx, target.externalID, row.ID.String())
		snap = movementSnapshot{externalID: r.ExternalID, amount: r.Amount, currency: r.Currency}
	}
	if err != nil {
		return s.movementLookupFailed(ctx, row, err)
	}
	if err := s.clearMovementLookupFailures(ctx, row); err != nil {
		return err
	}
	if found {
		return s.acceptMovement(ctx, row, snap)
	}
	if row.CalledAt == nil || now.Sub(*row.CalledAt) < NotFoundAfter {
		return fmt.Errorf("%w：移動 %s", errNotFoundYet, row.ID)
	}
	s.d.Logger.WarnContext(ctx, "payment：查回證明 provider 沒有這次移動，進 FAILED", "movement_id", row.ID.String())
	return s.failMovement(ctx, row.ID, failedMoveNotFound, "")
}

func (s *Service) acceptMovement(ctx context.Context, row store.PaymentMovement, snap movementSnapshot) error {
	if snap.externalID == "" || snap.amount != row.Amount || snap.currency != row.Currency {
		return s.anomalyMovement(ctx, row, "REPLY_MISMATCH", snap.externalID)
	}
	wctx, cancelWrite := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancelWrite()
	late := false
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		late = false
		q := store.New(s.d.DB.Conn(ctx))
		_, order, err := lockOrder(ctx, q, row.PaymentOrderID)
		if err != nil {
			return err
		}
		now := s.d.Now().UTC()
		_, err = q.SucceedMovement(ctx, store.SucceedMovementParams{ID: row.ID, ExternalID: &snap.externalID, Now: now})
		if errors.Is(err, pgx.ErrNoRows) {
			cur, rerr := q.MovementByID(ctx, row.ID)
			if rerr != nil {
				return rerr
			}
			switch {
			case cur.Status == string(model.MovementSucceeded) && cur.ExternalID != nil && *cur.ExternalID == snap.externalID:
				return nil
			case cur.Status == string(model.MovementFailed) || cur.Status == string(model.MovementAnomaly):
				if _, err := q.SucceedLateMovement(ctx, store.SucceedLateMovementParams{ID: row.ID, ExternalID: &snap.externalID, Now: now}); err != nil {
					return err
				}
				late = true
				if err := s.publishTransferSucceeded(ctx, row, order, now); err != nil {
					return err
				}
				return s.requestSettleAfterMovement(ctx, q, row)
			}
			return fmt.Errorf("charge: 移動 %s 已有不同的結果 %s", row.ID, cur.Status)
		}
		if err != nil {
			return err
		}
		if err := s.publishTransferSucceeded(ctx, row, order, now); err != nil {
			return err
		}
		return s.requestSettleAfterMovement(ctx, q, row)
	})
	if err == nil && late {
		s.d.Logger.ErrorContext(ctx, "payment：provider 其實執行了這次移動，列已改記成功並排進對平",
			"movement_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "movement_external_id", snap.externalID)
	}
	return err
}

func (s *Service) publishTransferSucceeded(ctx context.Context, row store.PaymentMovement, order store.PaymentPaymentOrder, at time.Time) error {
	if row.Kind != string(model.MovementTransfer) {
		return nil
	}
	return events.Publish(ctx, s.d.Events, model.TransferSucceeded{
		OccurredAt: at,
		TransferID: row.ID,
		StoreID:    order.StoreID,
		OrderNo:    order.OrderNo,
		Amount:     row.Amount,
		Currency:   row.Currency,
	})
}

func (s *Service) requestSettleAfterMovement(ctx context.Context, q *store.Queries, row store.PaymentMovement) error {
	if row.Kind == string(model.MovementReversal) {
		return s.requestSettleWithSiblings(ctx, q, row.PaymentOrderID)
	}
	return s.requestSettle(ctx, q, row.PaymentOrderID)
}

func (s *Service) markMovementCalled(ctx context.Context, id uuid.UUID, now time.Time) (*store.PaymentMovement, error) {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	var row *store.PaymentMovement
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		row = nil
		r, err := store.New(s.d.DB.Conn(ctx)).MarkMovementCalled(ctx, store.MarkMovementCalledParams{ID: id, Now: now})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		row = &r
		return err
	})
	return row, err
}

func (s *Service) movementLookupFailed(ctx context.Context, row store.PaymentMovement, cause error) error {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	var n int32
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		var err error
		n, err = store.New(s.d.DB.Conn(ctx)).BumpMovementLookupFailures(ctx, store.BumpMovementLookupFailuresParams{ID: row.ID, Now: s.d.Now().UTC()})
		if errors.Is(err, pgx.ErrNoRows) {
			n = 0
			return nil
		}
		return err
	})
	if err != nil {
		return errors.Join(cause, err)
	}
	if n >= LookupFailureLimit {
		return s.anomalyMovement(ctx, row, "LOOKUP_FAILED", "")
	}
	return fmt.Errorf("charge: 移動 %s 查回失敗：%w", row.ID, cause)
}

func (s *Service) clearMovementLookupFailures(ctx context.Context, row store.PaymentMovement) error {
	if row.LookupFailures == 0 {
		return nil
	}
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		return store.New(s.d.DB.Conn(ctx)).ClearMovementLookupFailures(ctx, row.ID)
	})
}

func (s *Service) anomalyMovement(ctx context.Context, row store.PaymentMovement, reason, detail string) error {
	s.d.Logger.ErrorContext(ctx, "payment：移動進 ANOMALY，待人工核對 provider", "movement_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "kind", row.Kind, "reason", reason, "external_id", detail)
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if _, _, err := lockOrder(ctx, q, row.PaymentOrderID); err != nil {
			return err
		}
		_, err := q.AnomalyMovement(ctx, store.AnomalyMovementParams{ID: row.ID, Reason: &reason, Now: s.d.Now().UTC()})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
}

func (s *Service) failMovement(ctx context.Context, id uuid.UUID, reason, code string) error {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		cur, err := q.MovementByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, _, err := lockOrder(ctx, q, cur.PaymentOrderID); err != nil {
			return err
		}
		var codePtr *string
		if code != "" {
			codePtr = &code
		}
		_, err = q.FailMovement(ctx, store.FailMovementParams{ID: id, FailureReason: &reason, ProviderErrorCode: codePtr, Now: s.d.Now().UTC()})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if cur.Kind == string(model.MovementTransfer) {
			return s.requestSettleWithSiblings(ctx, q, cur.PaymentOrderID)
		}
		return s.requestSettle(ctx, q, cur.PaymentOrderID)
	})
}
