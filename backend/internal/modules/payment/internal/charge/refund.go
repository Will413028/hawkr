package charge

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

const (
	requestKeyMax  = 128
	failedProvider = "provider_failed"
)

var errUnknownRefundState = errors.New("charge: provider 回了不認得的退款狀態")

func refundTarget(state RefundState) (model.RefundStatus, bool) {
	switch state {
	case RefundPending:
		return model.RefundRefunding, true
	case RefundSucceeded:
		return model.RefundSucceeded, true
	case RefundFailed:
		return model.RefundFailed, true
	case RefundUnknown:
		return "", false
	}
	return "", false
}

func refundSettled(cur store.PaymentRefund, externalID string, target model.RefundStatus) bool {
	if cur.ExternalRefundID == nil || *cur.ExternalRefundID != externalID {
		return false
	}
	if cur.Status == string(target) {
		return true
	}
	terminal := cur.Status == string(model.RefundSucceeded) || cur.Status == string(model.RefundFailed)
	return terminal && target == model.RefundRefunding
}

func providerFailureReason(code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return failedProvider
	}
	r := failedProvider + ":" + code
	if utf8.RuneCountInString(r) > 200 {
		r = string([]rune(r)[:200])
	}
	return r
}

func (s *Service) CreateRefund(ctx context.Context, in model.RefundRequest) (model.Refund, error) {
	if err := s.requireProvider(); err != nil {
		return model.Refund{}, err
	}
	if _, ok := db.TxFrom(ctx); ok {
		return model.Refund{}, errInTransaction
	}
	orderNo, key := strings.TrimSpace(in.OrderNo), strings.TrimSpace(in.RequestKey)
	if n := utf8.RuneCountInString(orderNo); n < 1 || n > 64 {
		return model.Refund{}, apperr.InvalidInput("訂單編號長度不合")
	}
	if n := utf8.RuneCountInString(key); n < 1 || n > requestKeyMax {
		return model.Refund{}, apperr.InvalidInput("退款冪等鍵長度不合")
	}
	if in.Amount <= 0 {
		return model.Refund{}, apperr.InvalidInput("退款金額必須大於零")
	}
	var out store.PaymentRefund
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
		existing, err := q.RefundByRequestKey(ctx, store.RefundByRequestKeyParams{PaymentOrderID: order.ID, RequestKey: key})
		if err == nil {
			if existing.Amount != in.Amount || existing.Auto != in.Auto {
				return apperr.FailedPrecondition("這把退款冪等鍵已用於內容不同的退款")
			}
			out = existing
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if pay.Status != string(model.PaymentSucceeded) {
			return apperr.FailedPrecondition("付款尚未入帳，不能退款")
		}
		totals, err := q.RefundTotals(ctx, order.ID)
		if err != nil {
			return err
		}
		if in.Amount > order.Amount-totals.NonFailed {
			return apperr.FailedPrecondition("退款總額超過這張訂單的應收金額")
		}
		if !s.refundable(pay) {
			return apperr.FailedPrecondition("付款目前不能退款（沒有外部付款或屬於別的付款服務）")
		}
		insert := store.InsertRefundParams{
			ID: s.d.NewID(), PaymentOrderID: order.ID, RequestKey: key, Amount: in.Amount, Currency: order.Currency, Auto: in.Auto, Now: s.d.Now().UTC(),
		}
		if order.SettlementCurrency != nil && *order.SettlementCurrency == order.Currency {
			one, err := numericOf("1")
			if err != nil {
				return err
			}
			insert.SettlementCurrency, insert.SettlementAmount, insert.ExchangeRate = order.SettlementCurrency, &in.Amount, one
		}
		row, err := q.InsertRefund(ctx, insert)
		if err != nil {
			return err
		}
		if _, err := q.InsertRefundAttempt(ctx, store.InsertRefundAttemptParams{ID: s.d.NewID(), RefundID: row.ID, Now: insert.Now}); err != nil {
			return err
		}
		out = row
		if err := s.requestSettle(ctx, q, order.ID); err != nil {
			return err
		}
		return enqueueRefund(ctx, s.d.Jobs, row.ID)
	})
	if err != nil {
		return model.Refund{}, err
	}
	view := toRefund(out)
	view.OrderNo = orderNo
	return view, nil
}

func (s *Service) refundable(pay store.PaymentPayment) bool {
	return pay.ExternalPaymentID != nil && pay.Status == string(model.PaymentSucceeded) && pay.Provider == s.d.Provider.Name()
}

func toRefund(r store.PaymentRefund) model.Refund {
	out := model.Refund{
		ID: r.ID, PaymentOrderID: r.PaymentOrderID, RequestKey: r.RequestKey, Amount: r.Amount, Currency: r.Currency, Auto: r.Auto,
		Status: model.RefundStatus(r.Status), CreatedAt: r.CreatedAt,
	}
	if r.FailureReason != nil {
		out.FailureReason = *r.FailureReason
	}
	return out
}

func (s *Service) Refund(ctx context.Context, refundID uuid.UUID, final bool) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	err := s.refund(ctx, refundID)
	if err != nil && final && !errors.Is(err, ErrPermanent) {
		s.d.Logger.WarnContext(ctx, "payment：退款用完重試，留給週期掃描", "refund_id", refundID.String(), "err", err)
		return nil
	}
	return err
}

func (s *Service) refund(ctx context.Context, refundID uuid.UUID) error {
	if err := s.requireProvider(); err != nil {
		return err
	}
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.RefundByID(ctx, refundID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if row.Status != string(model.RefundPending) {
		return nil
	}
	pay, order, err := paymentOfOrder(ctx, q, row.PaymentOrderID)
	if err != nil {
		return err
	}
	if !s.refundable(pay) {
		return s.anomalyRefund(ctx, row, "payment_not_refundable", "")
	}
	now := s.d.Now().UTC()
	current, err := q.OpenRefundAttempt(ctx, refundID)
	if err != nil {
		return fmt.Errorf("charge: 退款 %s 待呼叫卻沒有開著的嘗試：%w", refundID, err)
	}
	if !inResendWindow(current.CalledAt, now) {
		return s.lookupRefund(ctx, row, current, pay, order, now)
	}
	called, err := s.markRefundCalled(ctx, refundID, now)
	if err != nil || called == nil {
		return err
	}
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	snap, err := s.d.Provider.CreateRefund(callCtx, RefundInput{ExternalPaymentID: *pay.ExternalPaymentID, Amount: row.Amount, Currency: row.Currency, IdempotencyKey: called.ID.String()})
	switch s.classify(ctx, "create_refund", err) {
	case callRefused:
		s.d.Logger.WarnContext(ctx, "payment：provider 永久拒絕建立退款", "refund_id", refundID.String(), "order_no", order.OrderNo, "err", err)
		return s.failRefund(ctx, refundID, failedRefused)
	case callRetryable:
		if !firstCall(current.CalledAt, called.CalledAt, now) {
			s.d.Logger.WarnContext(ctx, "payment：重送退款被拒絕，但這把鍵之前的呼叫結果不明，不換鍵", "refund_id", refundID.String(), "order_no", order.OrderNo, "err", err)
			return err
		}
		s.d.Logger.WarnContext(ctx, "payment：provider 拒絕建立退款、沒有執行，換新冪等鍵重試", "refund_id", refundID.String(), "order_no", order.OrderNo, "err", err)
		if rerr := s.rotateRefundAttempt(ctx, refundID, called.ID, now); rerr != nil {
			return errors.Join(err, rerr)
		}
		return err
	case callThrottled:
		s.d.Logger.WarnContext(ctx, "payment：provider 對建立退款限流，沒有執行，同一把鍵稍後重送", "refund_id", refundID.String(), "order_no", order.OrderNo, "err", err)
		return err
	case callUnknown:
		return err
	case callSucceeded:
	}
	return s.acceptRefund(ctx, row, snap)
}

func (s *Service) lookupRefund(ctx context.Context, row store.PaymentRefund, attempt store.PaymentRefundAttempt, pay store.PaymentPayment, order store.PaymentPaymentOrder, now time.Time) error {
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	snap, found, err := s.d.Provider.FindRefund(callCtx, *pay.ExternalPaymentID, attempt.ID.String(), lookupLowerBound(attempt.CalledAt, attempt.CreatedAt))
	if err != nil {
		return s.refundLookupFailed(ctx, row, err)
	}
	if err := s.clearRefundLookupFailures(ctx, row, attempt); err != nil {
		return err
	}
	if found {
		return s.acceptRefund(ctx, row, snap)
	}
	if now.Sub(*attempt.CalledAt) < NotFoundAfter {
		return fmt.Errorf("%w：退款 %s", errNotFoundYet, row.ID)
	}
	s.d.Logger.WarnContext(ctx, "payment：查回證明 provider 沒有這筆退款，進 FAILED", "refund_id", row.ID.String(), "order_no", order.OrderNo)
	return s.failRefund(ctx, row.ID, failedNotFound)
}

func (s *Service) acceptRefund(ctx context.Context, row store.PaymentRefund, snap RefundSnapshot) error {
	if snap.ExternalID == "" || snap.Amount != row.Amount || snap.Currency != row.Currency || (row.ExternalRefundID != nil && *row.ExternalRefundID != snap.ExternalID) {
		return s.anomalyRefund(ctx, row, "reply_mismatch", snap.ExternalID)
	}
	target, ok := refundTarget(snap.State)
	if !ok {
		return fmt.Errorf("%w：退款 %s", errUnknownRefundState, row.ID)
	}
	var reason *string
	if target == model.RefundFailed {
		r := providerFailureReason(snap.FailureReason)
		reason = &r
	}
	wctx, cancelWrite := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancelWrite()
	orphan, late, reversed := false, false, false
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		reversed, orphan, late = false, false, false
		q := store.New(s.d.DB.Conn(ctx))
		_, order, err := lockOrder(ctx, q, row.PaymentOrderID)
		if err != nil {
			return err
		}
		locked, err := q.LockRefund(ctx, row.ID)
		if err != nil {
			return err
		}
		now := s.d.Now().UTC()
		recordSettlement := func(r store.PaymentRefund) error {
			if target == model.RefundFailed {
				return nil
			}
			ok, err := s.recordRefundSettlement(ctx, q, r, order, snap)
			if err != nil || !ok {
				return err
			}
			return s.requestSettleOfPayment(ctx, q, order.PaymentID)
		}
		written, err := q.ApplyRefundSnapshot(ctx, store.ApplyRefundSnapshotParams{
			ID: row.ID, Status: string(target), ExternalRefundID: &snap.ExternalID, FailureReason: reason, Now: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			if refundSettled(locked, snap.ExternalID, target) {
				return recordSettlement(locked)
			}
			if target == model.RefundFailed {
				written, err = q.FailSucceededRefund(ctx, store.FailSucceededRefundParams{ID: row.ID, FailureReason: reason, ExternalRefundID: &snap.ExternalID, Now: now})
				if errors.Is(err, pgx.ErrNoRows) {
					attached, err := q.AttachFailedRefundExternalID(ctx, store.AttachFailedRefundExternalIDParams{ID: row.ID, ExternalRefundID: &snap.ExternalID})
					if err != nil || attached == 0 {
						return err
					}
					return q.SettleRefundAttempt(ctx, store.SettleRefundAttemptParams{RefundID: row.ID, Now: now, ExternalRefundID: &snap.ExternalID, State: ptr(string(target))})
				}
				if err != nil {
					return err
				}
				reversed = true
			} else {
				written, err = q.ReviveRefund(ctx, store.ReviveRefundParams{ID: row.ID, Status: string(target), ExternalRefundID: &snap.ExternalID, FailureReason: reason, Now: now})
				if errors.Is(err, pgx.ErrNoRows) {
					orphan = true
					return nil
				}
				if err != nil {
					return err
				}
				late = true
			}
		} else if err != nil {
			return err
		}
		if err := q.SettleRefundAttempt(ctx, store.SettleRefundAttemptParams{RefundID: row.ID, Now: now, ExternalRefundID: &snap.ExternalID, State: ptr(string(target))}); err != nil {
			return err
		}
		if target == model.RefundFailed {
			err = s.requestSettleWithSiblings(ctx, q, row.PaymentOrderID)
		} else {
			err = s.requestSettle(ctx, q, row.PaymentOrderID)
		}
		if err != nil {
			return err
		}
		if err := recordSettlement(written); err != nil {
			return err
		}
		if target == model.RefundRefunding {
			return nil
		}
		return s.publishRefundResult(ctx, q, written, model.RefundStatus(locked.Status))
	})
	if err == nil && orphan {
		s.d.Logger.ErrorContext(ctx, "payment：provider 已建立退款，退款列卻不在可接收的狀態，待人工核對",
			"refund_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "refund_external_id", snap.ExternalID)
	}
	if err == nil && reversed {
		s.d.Logger.ErrorContext(ctx, "payment：已成功的退款後來被 provider 回報失敗，列已改記成失敗並排進對平",
			"refund_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "refund_external_id", snap.ExternalID)
	}
	if err == nil && late {
		s.d.Logger.ErrorContext(ctx, "payment：provider 其實執行了這筆退款，列已改記成接受並排進對平",
			"refund_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "refund_external_id", snap.ExternalID)
	}
	return err
}

func (s *Service) publishRefundResult(ctx context.Context, q *store.Queries, r store.PaymentRefund, previous model.RefundStatus) error {
	pay, order, err := paymentOfOrder(ctx, q, r.PaymentOrderID)
	if err != nil {
		return err
	}
	if err := events.Publish(ctx, s.d.Events, model.RefundChanged{
		OccurredAt: r.UpdatedAt, RefundID: r.ID, PaymentID: pay.ID, OrderNo: order.OrderNo, StoreID: order.StoreID, BuyerID: pay.BuyerID, Amount: r.Amount, Currency: r.Currency,
		Auto: r.Auto, RequestKey: r.RequestKey, Status: model.RefundStatus(r.Status), Previous: previous, FailureReason: derefString(r.FailureReason),
	}); err != nil {
		return err
	}
	if r.Auto && r.Status == string(model.RefundSucceeded) {
		return events.Publish(ctx, s.d.Events, model.AutoRefundCompleted{
			OccurredAt: r.UpdatedAt, RefundID: r.ID, PaymentID: pay.ID, OrderNo: order.OrderNo, StoreID: order.StoreID, BuyerID: pay.BuyerID, Amount: r.Amount,
		})
	}
	return nil
}

func (s *Service) SyncRefund(ctx context.Context, refundID uuid.UUID) (again bool, err error) {
	if s.d.Provider == nil {
		return false, nil
	}
	if _, ok := db.TxFrom(ctx); ok {
		return false, errInTransaction
	}
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.RefundByID(ctx, refundID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if row.ExternalRefundID == nil {
		return false, nil
	}
	pay, _, err := paymentOfOrder(ctx, q, row.PaymentOrderID)
	if err != nil {
		return false, err
	}
	if pay.Provider != s.d.Provider.Name() {
		return false, nil
	}
	external, p := *row.ExternalRefundID, s.d.Provider
	startedAt := s.d.Now().UTC()
	if row.Status == string(model.RefundRefunding) || row.Status == string(model.RefundSucceeded) {
		callCtx, cancel := context.WithTimeout(ctx, callTimeout)
		snap, err := p.GetRefund(callCtx, external)
		cancel()
		switch {
		case errors.Is(err, ErrPermanent) && row.Status == string(model.RefundSucceeded):
			s.d.Logger.ErrorContext(ctx, "payment：已成功的退款在 provider 查不到，待人工核對", "refund_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "external_id", external)
		case errors.Is(err, ErrPermanent):
			if aerr := s.anomalyRefund(ctx, row, "refund_missing_at_provider", external); aerr != nil {
				return false, aerr
			}
		case err != nil:
			return false, err
		default:
			if err := s.acceptRefund(ctx, row, snap); err != nil {
				return false, err
			}
		}
	}
	if err := s.markEventsProcessed(ctx, p.Name(), external, startedAt); err != nil {
		return false, err
	}
	return s.d.Inbox.RoutePending(ctx, p.Name(), external)
}

func (s *Service) markRefundCalled(ctx context.Context, refundID uuid.UUID, now time.Time) (*store.PaymentRefundAttempt, error) {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	var row *store.PaymentRefundAttempt
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		row = nil
		r, err := store.New(s.d.DB.Conn(ctx)).MarkRefundCalled(ctx, store.MarkRefundCalledParams{RefundID: refundID, Now: now})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		row = &r
		return err
	})
	return row, err
}

func (s *Service) rotateRefundAttempt(ctx context.Context, refundID, attemptID uuid.UUID, now time.Time) error {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, err := q.LockRefund(ctx, refundID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if locked.Status != string(model.RefundPending) {
			return nil
		}
		if _, err := q.CloseRefundAttempt(ctx, store.CloseRefundAttemptParams{ID: attemptID, RefundID: refundID, Now: &now}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		if _, err := q.InsertRefundAttempt(ctx, store.InsertRefundAttemptParams{ID: s.d.NewID(), RefundID: refundID, Now: now}); err != nil {
			return err
		}
		return q.TouchPendingRefund(ctx, store.TouchPendingRefundParams{ID: refundID, Now: now})
	})
}

func (s *Service) refundLookupFailed(ctx context.Context, row store.PaymentRefund, cause error) error {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	var n int32
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		var err error
		n, err = store.New(s.d.DB.Conn(ctx)).BumpRefundLookupFailures(ctx, store.BumpRefundLookupFailuresParams{RefundID: row.ID, Now: s.d.Now().UTC()})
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
		return s.anomalyRefund(ctx, row, "lookup_failed", "")
	}
	return fmt.Errorf("charge: 退款 %s 查回失敗：%w", row.ID, cause)
}

func (s *Service) clearRefundLookupFailures(ctx context.Context, row store.PaymentRefund, attempt store.PaymentRefundAttempt) error {
	if attempt.LookupFailures == 0 {
		return nil
	}
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		return store.New(s.d.DB.Conn(ctx)).ClearRefundLookupFailures(ctx, row.ID)
	})
}

func (s *Service) anomalyRefund(ctx context.Context, row store.PaymentRefund, reason, detail string) error {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		_, err := store.New(s.d.DB.Conn(ctx)).AnomalyRefund(ctx, store.AnomalyRefundParams{ID: row.ID, Reason: &reason, Now: s.d.Now().UTC()})
		if errors.Is(err, pgx.ErrNoRows) {
			s.d.Logger.ErrorContext(ctx, "payment：退款與 provider 對不起來，但列不在可進 ANOMALY 的狀態，列不變，待人工核對 provider", "refund_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "reason", reason, "external_id", detail)
			return nil
		}
		if err == nil {
			s.d.Logger.ErrorContext(ctx, "payment：退款進 ANOMALY，待人工核對 provider", "refund_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "reason", reason, "external_id", detail)
		}
		return err
	})
}

func (s *Service) failRefund(ctx context.Context, refundID uuid.UUID, reason string) error {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		prev, err := q.RefundByID(ctx, refundID)
		if err != nil {
			return err
		}
		if _, _, err := lockOrder(ctx, q, prev.PaymentOrderID); err != nil {
			return err
		}
		if _, err := q.LockRefund(ctx, refundID); err != nil {
			return err
		}
		r, err := q.FailRefundCall(ctx, store.FailRefundCallParams{ID: refundID, FailureReason: &reason, Now: s.d.Now().UTC()})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := s.requestSettleWithSiblings(ctx, q, prev.PaymentOrderID); err != nil {
			return err
		}
		return s.publishRefundResult(ctx, q, r, model.RefundStatus(prev.Status))
	})
}
