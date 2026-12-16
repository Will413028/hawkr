package charge

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func (s *Service) RequestTransfer(ctx context.Context, orderNo string) (model.Transfer, error) {
	if err := s.requireProvider(); err != nil {
		return model.Transfer{}, err
	}
	if _, ok := db.TxFrom(ctx); ok {
		return model.Transfer{}, errInTransaction
	}
	orderNo = strings.TrimSpace(orderNo)
	var out store.PaymentTransfer
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		pay, err := q.LockPaymentByOrderNo(ctx, orderNo)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("找不到這筆付款")
		}
		if err != nil {
			return err
		}
		order, err := q.LockPaymentOrderByOrderNo(ctx, orderNo)
		if err != nil {
			return err
		}
		existing, err := q.ActiveTransferByOrder(ctx, order.ID)
		if err == nil {
			out = existing
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		now := s.d.Now().UTC()
		terms, refusal, err := s.transferTerms(ctx, q, pay, order)
		if err != nil {
			return err
		}
		if refusal == nil {
			n, err := q.InsertTransfer(ctx, store.InsertTransferParams{ID: s.d.NewID(), PaymentOrderID: order.ID, StoreID: order.StoreID, Amount: terms.amount, DestinationAccountID: terms.destination, Now: now})
			if err != nil {
				return err
			}
			if n == 1 {
				t, err := q.ActiveTransferByOrder(ctx, order.ID)
				if err != nil {
					return err
				}
				out = t
				return enqueueTransfer(ctx, s.d.Jobs, t.ID)
			}
		}
		t, err := q.ActiveTransferByOrder(ctx, order.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			if refusal != nil {
				return refusal
			}
			return fmt.Errorf("charge: 訂單應收 %s 寫轉帳沒有成功卻也沒有有效的轉帳", order.ID)
		}
		out = t
		return err
	})
	if err != nil {
		return model.Transfer{}, err
	}
	return toTransfer(out), nil
}

type transferTermsResult struct {
	amount      int64
	destination string
}

func (s *Service) transferTerms(ctx context.Context, q *store.Queries, pay store.PaymentPayment, order store.PaymentPaymentOrder) (terms transferTermsResult, refusal error, err error) {
	if pay.Status != string(model.PaymentSucceeded) {
		return terms, apperr.FailedPrecondition("付款尚未入帳，不能轉帳"), nil
	}
	acct, err := q.PaymentAccountByStore(ctx, order.StoreID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return terms, nil, err
	}
	if errors.Is(err, pgx.ErrNoRows) || !acct.TransfersActive || acct.ExternalAccountID == nil {
		return terms, apperr.FailedPrecondition("賣家的收款帳戶尚未開通"), nil
	}
	refunded, err := q.NonFailedRefundTotal(ctx, order.ID)
	if err != nil {
		return terms, nil, err
	}
	amount := order.Amount - refunded
	if amount <= 0 {
		inFlight, err := q.InFlightRefundTotal(ctx, order.ID)
		if err != nil {
			return terms, nil, err
		}
		if inFlight <= 0 {
			return terms, apperr.FailedPrecondition("付款已全額退款，沒有可轉的金額"), nil
		}
		amount = inFlight
	}
	return transferTermsResult{amount: amount, destination: *acct.ExternalAccountID}, nil, nil
}

func toTransfer(r store.PaymentTransfer) model.Transfer {
	t := model.Transfer{
		ID: r.ID, PaymentOrderID: r.PaymentOrderID, StoreID: r.StoreID, Amount: r.Amount, ReversedAmount: r.ReversedAmount,
		Status: model.TransferStatus(r.Status), CreatedAt: r.CreatedAt,
	}
	if r.FailureReason != nil {
		t.FailureReason = *r.FailureReason
	}
	return t
}

func (s *Service) Transfer(ctx context.Context, transferID uuid.UUID, final bool) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	err := s.transfer(ctx, transferID)
	var waiting *refundsInFlightError
	if errors.As(err, &waiting) {
		ids := make([]string, len(waiting.refundIDs))
		for i, id := range waiting.refundIDs {
			ids[i] = id.String()
		}
		s.d.Logger.WarnContext(ctx, "payment：轉帳等進行中的退款終局", "transfer_id", transferID.String(), "refund_ids", ids)
		return err
	}
	if err != nil && final && !errors.Is(err, ErrPermanent) {
		s.d.Logger.WarnContext(ctx, "payment：轉帳用完重試，留給週期掃描", "transfer_id", transferID.String(), "err", err)
		return nil
	}
	return err
}

func (s *Service) transfer(ctx context.Context, transferID uuid.UUID) error {
	if err := s.requireProvider(); err != nil {
		return err
	}
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.TransferByID(ctx, transferID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if row.Status != string(model.TransferPending) {
		return nil
	}
	pay, order, err := paymentOfOrder(ctx, q, row.PaymentOrderID)
	if err != nil {
		return err
	}
	if pay.ExternalChargeID == nil {
		return s.anomalyTransfer(ctx, row, "payment_without_charge", "")
	}
	now := s.d.Now().UTC()
	if !inResendWindow(row.CalledAt, now) {
		return s.lookupTransfer(ctx, row, pay, order, now)
	}
	called, err := s.claimTransfer(ctx, transferID, now)
	if err != nil || called == nil {
		return err
	}
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	snap, err := s.d.Provider.CreateTransfer(callCtx, TransferInput{
		Amount: called.Amount, SourceChargeID: *pay.ExternalChargeID, DestinationAccountID: called.DestinationAccountID,
		TransferGroup: TransferGroupOf(pay.ID), IdempotencyKey: called.IdempotencyKey.String(),
	})
	switch s.classify(ctx, "create_transfer", err) {
	case callRefused:
		s.d.Logger.WarnContext(ctx, "payment：provider 永久拒絕建立轉帳", "transfer_id", transferID.String(), "order_no", order.OrderNo, "err", err)
		return s.failTransfer(ctx, transferID, failedRefused)
	case callRetryable:
		if !firstCall(row.CalledAt, called.CalledAt, now) {
			s.d.Logger.WarnContext(ctx, "payment：重送轉帳被拒絕，但這把鍵之前的呼叫結果不明，不換鍵", "transfer_id", transferID.String(), "order_no", order.OrderNo, "err", err)
			return err
		}
		s.d.Logger.WarnContext(ctx, "payment：provider 拒絕建立轉帳、沒有執行，換新冪等鍵重試", "transfer_id", transferID.String(), "order_no", order.OrderNo, "err", err)
		if rerr := s.rotateTransferKey(ctx, transferID, called.IdempotencyKey, now); rerr != nil {
			return errors.Join(err, rerr)
		}
		return err
	case callUnknown:
		return err
	case callSucceeded:
	}
	return s.acceptTransfer(ctx, *called, snap)
}

func (s *Service) lookupTransfer(ctx context.Context, row store.PaymentTransfer, pay store.PaymentPayment, order store.PaymentPaymentOrder, now time.Time) error {
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	snap, found, err := s.d.Provider.FindTransfer(callCtx, TransferGroupOf(pay.ID), row.IdempotencyKey.String(), lookupLowerBound(row.CalledAt, row.CreatedAt))
	if err != nil {
		return s.transferLookupFailed(ctx, row, err)
	}
	if err := s.clearTransferLookupFailures(ctx, row); err != nil {
		return err
	}
	if found {
		return s.acceptTransfer(ctx, row, snap)
	}
	if now.Sub(*row.CalledAt) < NotFoundAfter {
		return fmt.Errorf("%w：轉帳 %s", errNotFoundYet, row.ID)
	}
	s.d.Logger.WarnContext(ctx, "payment：查回證明 provider 沒有這筆轉帳，進 FAILED", "transfer_id", row.ID.String(), "order_no", order.OrderNo)
	return s.failTransfer(ctx, row.ID, failedNotFound)
}

func (s *Service) acceptTransfer(ctx context.Context, row store.PaymentTransfer, snap TransferSnapshot) error {
	if snap.ExternalID == "" || snap.Amount != row.Amount {
		return s.anomalyTransfer(ctx, row, "reply_mismatch", snap.ExternalID)
	}
	wctx, cancelWrite := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancelWrite()
	orphan := false
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if _, _, err := lockOrder(ctx, q, row.PaymentOrderID); err != nil {
			return err
		}
		_, err := q.SucceedTransfer(ctx, store.SucceedTransferParams{ID: row.ID, ExternalTransferID: &snap.ExternalID, Now: s.d.Now().UTC()})
		if err == nil {
			if err := s.startReversals(ctx, q, row.PaymentOrderID); err != nil {
				return err
			}
			return s.startTopups(ctx, q, row.PaymentOrderID)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			cur, rerr := q.TransferByID(ctx, row.ID)
			if rerr != nil {
				return rerr
			}
			if cur.Status == string(model.TransferSucceeded) && cur.ExternalTransferID != nil && *cur.ExternalTransferID == snap.ExternalID {
				return nil
			}
			orphan = true
			return s.publishOrderAnomaly(ctx, model.AnomalyTransfer, row.ID, row.PaymentOrderID, withDetail("transferred_but_transfer_"+cur.Status, snap.ExternalID))
		}
		return err
	})
	if err == nil && orphan {
		s.d.Logger.ErrorContext(ctx, "payment：provider 已建立轉帳，轉帳列卻已不在 PENDING，待人工核對",
			"transfer_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "transfer_external_id", snap.ExternalID)
	}
	return err
}

func (s *Service) claimTransfer(ctx context.Context, transferID uuid.UUID, now time.Time) (*store.PaymentTransfer, error) {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	var row *store.PaymentTransfer
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		cur, err := q.TransferByID(ctx, transferID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if cur.Status != string(model.TransferPending) {
			return nil
		}
		_, order, err := lockOrder(ctx, q, cur.PaymentOrderID)
		if err != nil {
			return err
		}
		locked, err := q.LockTransfer(ctx, transferID)
		if err != nil {
			return err
		}
		if locked.Status != string(model.TransferPending) {
			return nil
		}
		amount := locked.Amount
		if locked.CalledAt == nil {
			refunded, err := q.NonFailedRefundTotal(ctx, order.ID)
			if err != nil {
				return err
			}
			amount = order.Amount - refunded
			if amount <= 0 {
				inFlight, err := q.InFlightRefundTotal(ctx, order.ID)
				if err != nil {
					return err
				}
				if inFlight > 0 {
					blocking, err := q.InFlightRefundIDs(ctx, order.ID)
					if err != nil {
						return err
					}
					return &refundsInFlightError{transferID: transferID, refundIDs: blocking}
				}
			}
			if err := s.releaseWaitingReversals(ctx, q, order.ID, reversalDeducted); err != nil {
				return err
			}
			if amount <= 0 {
				reason := failedFullyRefunded
				if _, err := q.FailTransfer(ctx, store.FailTransferParams{ID: transferID, FailureReason: &reason, Now: now}); err != nil {
					return err
				}
				return s.settleTopupsWithoutTransfer(ctx, q, order.ID)
			}
			if err := s.releaseWaitingTopups(ctx, q, order.ID, topupCountedInNewAmount); err != nil {
				return err
			}
			if err := q.MarkRefundsDeducted(ctx, order.ID); err != nil {
				return err
			}
		}
		r, err := q.ClaimTransfer(ctx, store.ClaimTransferParams{ID: transferID, Amount: amount, Now: now})
		if err != nil {
			return err
		}
		row = &r
		return nil
	})
	return row, err
}

func (s *Service) rotateTransferKey(ctx context.Context, transferID, oldKey uuid.UUID, now time.Time) error {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		_, err := store.New(s.d.DB.Conn(ctx)).RotateTransferKey(ctx, store.RotateTransferKeyParams{ID: transferID, OldKey: oldKey, Now: now})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
}

func (s *Service) transferLookupFailed(ctx context.Context, row store.PaymentTransfer, cause error) error {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	var n int32
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		var err error
		n, err = store.New(s.d.DB.Conn(ctx)).BumpTransferLookupFailures(ctx, store.BumpTransferLookupFailuresParams{ID: row.ID, Now: s.d.Now().UTC()})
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
		return s.anomalyTransfer(ctx, row, "lookup_failed", "")
	}
	return fmt.Errorf("charge: 轉帳 %s 查回失敗：%w", row.ID, cause)
}

func (s *Service) clearTransferLookupFailures(ctx context.Context, row store.PaymentTransfer) error {
	if row.LookupFailures == 0 {
		return nil
	}
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		return store.New(s.d.DB.Conn(ctx)).ClearTransferLookupFailures(ctx, row.ID)
	})
}

func (s *Service) anomalyTransfer(ctx context.Context, row store.PaymentTransfer, reason, detail string) error {
	s.d.Logger.ErrorContext(ctx, "payment：轉帳進 ANOMALY，待人工核對 provider", "transfer_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "reason", reason, "external_id", detail)
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		now := s.d.Now().UTC()
		t, err := store.New(s.d.DB.Conn(ctx)).AnomalyTransfer(ctx, store.AnomalyTransferParams{ID: row.ID, Reason: &reason, Now: now})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return s.publishOrderAnomaly(ctx, model.AnomalyTransfer, t.ID, t.PaymentOrderID, withDetail(reason, detail))
	})
}

func (s *Service) failTransfer(ctx context.Context, transferID uuid.UUID, reason string) error {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		cur, err := q.TransferByID(ctx, transferID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, _, err := lockOrder(ctx, q, cur.PaymentOrderID); err != nil {
			return err
		}
		_, err = q.FailTransfer(ctx, store.FailTransferParams{ID: transferID, FailureReason: &reason, Now: s.d.Now().UTC()})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := s.releaseWaitingReversals(ctx, q, cur.PaymentOrderID, reversalTransferFailed); err != nil {
			return err
		}
		return s.settleTopupsWithoutTransfer(ctx, q, cur.PaymentOrderID)
	})
}
