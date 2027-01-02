package charge

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	requestKeyMax  = 128
	failedProvider = "provider_failed"

	stateRefunding = "REFUNDING"
	stateSucceeded = "SUCCEEDED"
	stateFailed    = "FAILED"
	stateAnomaly   = "ANOMALY"
)

var errUnknownRefundState = errors.New("charge: provider 回了不認得的退款狀態")

func refundTarget(state RefundState) (string, bool) {
	switch state {
	case RefundPending:
		return stateRefunding, true
	case RefundSucceeded:
		return stateSucceeded, true
	case RefundFailed:
		return stateFailed, true
	case RefundUnknown:
		return "", false
	}
	return "", false
}

type transition int

const (
	transitionWrite transition = iota
	transitionSettled
	transitionLate
	transitionReversed
	transitionAttach
	transitionOrphan
	transitionIgnore
)

func transitionOf(a store.PaymentRefundAttempt, target string) transition {
	current, linked := derefString(a.State), a.ExternalRefundID != nil
	switch {
	case current == target && linked:
		return transitionSettled
	case revivable(a) && target != stateFailed:
		return transitionLate
	case (current == stateSucceeded || current == stateFailed) && target == stateRefunding && linked:
		return transitionSettled
	case current == stateFailed && target == stateFailed:
		return transitionAttach
	case current == stateFailed:
		return transitionOrphan
	case current == stateAnomaly && target == stateFailed:
		return transitionIgnore
	case current == stateAnomaly:
		return transitionOrphan
	case current == stateSucceeded && target == stateFailed:
		return transitionReversed
	}
	return transitionWrite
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
	if err := s.requireProvider(ctx); err != nil {
		return model.Refund{}, err
	}
	if _, ok := db.TxFrom(ctx); ok {
		return model.Refund{}, errInTransaction
	}
	orderNo, key := strings.TrimSpace(in.OrderNo), strings.TrimSpace(in.RequestKey)
	if n := utf8.RuneCountInString(orderNo); n < 1 || n > 64 {
		return model.Refund{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid order number length")
	}
	if n := utf8.RuneCountInString(key); n < 1 || n > requestKeyMax {
		return model.Refund{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid refund request key length")
	}
	if in.Amount <= 0 {
		return model.Refund{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "the refund amount must be positive")
	}
	var out store.PaymentRefund
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		pay, err := q.LockPaymentByOrderNo(ctx, orderNo)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.DeveloperOnly(apperr.KindNotFound, "payment not found")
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
				return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the refund request key was used for a different refund")
			}
			out = existing
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if pay.Status != string(model.PaymentSucceeded) {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the payment has not been captured and cannot be refunded")
		}
		withheld, err := q.WithheldRefundAmount(ctx, order.ID)
		if err != nil {
			return err
		}
		if in.Amount > order.Amount-withheld {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the refund total exceeds the order receivable")
		}
		if !s.refundable(pay) {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the payment cannot be refunded by the current provider")
		}
		insert := store.InsertRefundParams{
			ID: ids.New[ids.RefundID](s.d.NewID), PaymentOrderID: order.ID, RequestKey: key, Amount: in.Amount, Currency: order.Currency, Auto: in.Auto, Now: s.d.Now().UTC(),
		}
		row, err := q.InsertRefund(ctx, insert)
		if err != nil {
			return err
		}
		if _, err := q.InsertRefundAttempt(ctx, store.InsertRefundAttemptParams{ID: ids.New[ids.RefundAttemptID](s.d.NewID), RefundID: row.ID, Now: insert.Now}); err != nil {
			return err
		}
		out = row
		if err := s.moneyChanged(ctx, q, order.PaymentID); err != nil {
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

const refundRoutePrefix = "refund/"

func refundRouteKey(externalID string) string { return refundRoutePrefix + externalID }

func refundOfRoute(routeKey string) (externalID string, ok bool) {
	return strings.CutPrefix(routeKey, refundRoutePrefix)
}

func (s *Service) refundable(pay store.PaymentPayment) bool {
	return pay.ExternalPaymentID != nil && pay.Status == string(model.PaymentSucceeded) && pay.Provider == s.d.Provider.Name()
}

func toRefund(r store.PaymentRefund) model.Refund {
	return model.Refund{
		ID: r.ID, PaymentOrderID: r.PaymentOrderID, RequestKey: r.RequestKey, Amount: r.Amount, Currency: r.Currency, Auto: r.Auto,
		Status: model.RefundStatus(r.Status), CreatedAt: r.CreatedAt,
	}
}

func (s *Service) Refund(ctx context.Context, refundID ids.RefundID, final bool) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	err := s.refund(ctx, refundID)
	if err != nil && final && !errors.Is(err, ErrPermanent) {
		s.d.Logger.WarnContext(ctx, "payment.refund_retries_exhausted", "refund_id", refundID.String(), "error", err)
		return nil
	}
	return err
}

func (s *Service) refund(ctx context.Context, refundID ids.RefundID) error {
	if err := s.requireProvider(ctx); err != nil {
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
	pending := row.Status == string(model.RefundPending)
	current, err := q.OpenRefundAttempt(ctx, refundID)
	if errors.Is(err, pgx.ErrNoRows) {
		if pending {
			return fmt.Errorf("charge: 退款 %s 待呼叫卻沒有開著的嘗試：%w", refundID, err)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if current.State != nil || (!pending && current.CalledAt == nil) {
		return nil
	}
	pay, order, err := paymentOfOrder(ctx, q, row.PaymentOrderID)
	if err != nil {
		return err
	}
	if !s.refundable(pay) {
		return s.anomalyRefund(ctx, row.ID, current.ID, "payment_not_refundable", "")
	}
	now := s.d.Now().UTC()
	if !pending || !inResendWindow(current.CalledAt, now) {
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
		s.d.Logger.WarnContext(ctx, "payment.refund_refused", "refund_id", refundID.String(), "order_no", order.OrderNo, "error", err)
		return s.failRefund(ctx, refundID, called.ID, failedRefused)
	case callRetryable:
		if !firstCall(current.CalledAt, called.CalledAt, now) {
			s.d.Logger.WarnContext(ctx, "payment.refund_retry_refused_outcome_unknown", "refund_id", refundID.String(), "order_no", order.OrderNo, "error", err)
			return err
		}
		s.d.Logger.WarnContext(ctx, "payment.refund_rejected_key_rotated", "refund_id", refundID.String(), "order_no", order.OrderNo, "error", err)
		if rerr := s.rotateRefundAttempt(ctx, refundID, called.ID, now); rerr != nil {
			return errors.Join(err, rerr)
		}
		return err
	case callThrottled:
		s.d.Logger.WarnContext(ctx, "payment.refund_throttled", "refund_id", refundID.String(), "order_no", order.OrderNo, "error", err)
		return err
	case callUnknown:
		return err
	case callSucceeded:
	}
	return s.acceptRefund(ctx, row, called.ID, snap)
}

func (s *Service) lookupRefund(ctx context.Context, row store.PaymentRefund, attempt store.PaymentRefundAttempt, pay store.PaymentPayment, order store.PaymentPaymentOrder, now time.Time) error {
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	snap, found, err := s.d.Provider.FindRefund(callCtx, *pay.ExternalPaymentID, attempt.ID.String(), lookupLowerBound(attempt.CalledAt, attempt.CreatedAt))
	if err != nil {
		return s.refundLookupFailed(ctx, row, attempt, err)
	}
	if err := s.clearRefundLookupFailures(ctx, attempt); err != nil {
		return err
	}
	if found {
		return s.acceptRefund(ctx, row, attempt.ID, snap)
	}
	if now.Sub(*attempt.CalledAt) < NotFoundAfter {
		return fmt.Errorf("%w：退款 %s", errNotFoundYet, row.ID)
	}
	s.d.Logger.WarnContext(ctx, "payment.refund_absent_at_provider", "refund_id", row.ID.String(), "order_no", order.OrderNo)
	return s.failRefund(ctx, row.ID, attempt.ID, failedNotFound)
}

func (s *Service) acceptRefund(ctx context.Context, row store.PaymentRefund, attemptID ids.RefundAttemptID, snap RefundSnapshot) error {
	if snap.ExternalID == "" || snap.Amount != row.Amount || snap.Currency != row.Currency {
		return s.anomalyRefund(ctx, row.ID, attemptID, "reply_mismatch", snap.ExternalID)
	}
	target, ok := refundTarget(snap.State)
	if !ok {
		return fmt.Errorf("%w：退款 %s", errUnknownRefundState, row.ID)
	}
	var reason string
	if target == stateFailed {
		reason = providerFailureReason(snap.FailureReason)
	}
	wctx, cancelWrite := detachedWrite(ctx)
	defer cancelWrite()
	mismatch, orphan, late, reversed, duplicated := false, false, false, false, false
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		mismatch, orphan, late, reversed, duplicated = false, false, false, false, false
		q := store.New(s.d.DB.Conn(ctx))
		_, order, err := lockOrder(ctx, q, row.PaymentOrderID)
		if err != nil {
			return err
		}
		locked, err := q.LockRefund(ctx, row.ID)
		if err != nil {
			return err
		}
		attempt, err := q.RefundAttemptByID(ctx, attemptID)
		if err != nil {
			return err
		}
		if attempt.ExternalRefundID != nil && *attempt.ExternalRefundID != snap.ExternalID {
			mismatch = true
			return nil
		}
		now := s.d.Now().UTC()
		recordSettlement := func() (bool, error) {
			if target == stateFailed {
				return false, nil
			}
			return s.recordRefundSettlement(ctx, q, row.Currency, attempt, order, snap)
		}
		switch transitionOf(attempt, target) {
		case transitionSettled:
			recorded, err := recordSettlement()
			if err != nil || !recorded {
				return err
			}
			return s.moneyChanged(ctx, q, order.PaymentID)
		case transitionAttach:
			_, err = q.SetRefundAttemptResult(ctx, store.SetRefundAttemptResultParams{
				ID: attempt.ID, CalledAt: &now, ExternalRefundID: &snap.ExternalID, State: attempt.State, FailureReason: attempt.FailureReason, ClosedAt: &now,
			})
			return err
		case transitionOrphan:
			orphan = true
			return nil
		case transitionIgnore:
			return nil
		case transitionLate:
			late = true
		case transitionReversed:
			reversed = true
		case transitionWrite:
		}
		write := store.SetRefundAttemptResultParams{ID: attempt.ID, CalledAt: &now, ExternalRefundID: &snap.ExternalID, State: &target}
		if target != stateRefunding {
			write.ClosedAt = &now
		}
		if target == stateFailed {
			write.FailureReason = &reason
		}
		if _, err := q.SetRefundAttemptResult(ctx, write); err != nil {
			return conflictOrErr(err)
		}
		voided := false
		if target == stateSucceeded {
			voided, duplicated, err = s.recordLateSuccess(ctx, q, row.ID, attempt.ID, now)
			if err != nil {
				return err
			}
		}
		updated, err := s.recompute(ctx, q, row.ID)
		if err != nil {
			return err
		}
		if _, err := recordSettlement(); err != nil {
			return err
		}
		if err := s.moneyChanged(ctx, q, order.PaymentID); err != nil {
			return err
		}
		if voided {
			if err := s.publishWaiverVoided(ctx, q, updated); err != nil {
				return err
			}
		}
		status := model.RefundStatus(updated.Status)
		if updated.Status == locked.Status || (status != model.RefundSucceeded && status != model.RefundNeedsAction) {
			return nil
		}
		return s.publishRefundResult(ctx, q, updated, model.RefundStatus(locked.Status), reason)
	})
	if err == nil && mismatch {
		return s.anomalyRefund(ctx, row.ID, attemptID, "reply_mismatch", snap.ExternalID)
	}
	if err == nil && orphan {
		s.d.Logger.ErrorContext(ctx, "payment.refund_unexpected_state",
			"refund_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "refund_external_id", snap.ExternalID)
	}
	if err == nil && reversed {
		s.d.Logger.ErrorContext(ctx, "payment.refund_failed_after_success",
			"refund_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "refund_external_id", snap.ExternalID)
	}
	if err == nil && late {
		s.d.Logger.ErrorContext(ctx, "payment.refund_executed_after_failure",
			"refund_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "refund_external_id", snap.ExternalID)
	}
	if err == nil && duplicated {
		s.d.Logger.ErrorContext(ctx, "payment.duplicate_refund",
			"refund_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "refund_external_id", snap.ExternalID)
	}
	return err
}

func (s *Service) publishRefundResult(ctx context.Context, q *store.Queries, r store.PaymentRefund, previous model.RefundStatus, failureReason string) error {
	pay, order, err := paymentOfOrder(ctx, q, r.PaymentOrderID)
	if err != nil {
		return err
	}
	if err := events.Publish(ctx, s.d.Events, model.RefundChanged{
		OccurredAt: r.UpdatedAt, RefundID: r.ID, PaymentID: pay.ID, OrderNo: order.OrderNo, StoreID: order.StoreID, BuyerID: pay.BuyerID, Amount: r.Amount, Currency: r.Currency,
		Auto: r.Auto, RequestKey: r.RequestKey, Status: model.RefundStatus(r.Status), Previous: previous, FailureReason: failureReason,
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

func (s *Service) SyncRefund(ctx context.Context, refundID ids.RefundID) (again bool, err error) {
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
	attempts, err := q.RefundAttempts(ctx, refundID)
	if err != nil {
		return false, err
	}
	attempts = slices.DeleteFunc(attempts, func(a store.PaymentRefundAttempt) bool { return a.ExternalRefundID == nil })
	if len(attempts) == 0 {
		return false, nil
	}
	pay, _, err := paymentOfOrder(ctx, q, row.PaymentOrderID)
	if err != nil {
		return false, err
	}
	p := s.d.Provider
	if pay.Provider != p.Name() {
		return false, nil
	}
	startedAt := s.d.Now().UTC()
	for _, a := range attempts {
		if err := s.syncRefundAttempt(ctx, row, a); err != nil {
			return false, err
		}
	}
	for _, a := range attempts {
		if err := s.markEventsProcessed(ctx, p.Name(), refundRouteKey(*a.ExternalRefundID), startedAt); err != nil {
			return false, err
		}
		pending, err := s.d.Inbox.RoutePending(ctx, p.Name(), refundRouteKey(*a.ExternalRefundID))
		if err != nil {
			return false, err
		}
		again = again || pending
	}
	return again, nil
}

func (s *Service) syncRefundAttempt(ctx context.Context, row store.PaymentRefund, a store.PaymentRefundAttempt) error {
	state := derefString(a.State)
	if state != stateRefunding && state != stateSucceeded && !revivable(a) {
		return nil
	}
	external := *a.ExternalRefundID
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	snap, err := s.d.Provider.GetRefund(callCtx, external)
	cancel()
	switch {
	case errors.Is(err, ErrPermanent) && state == stateRefunding:
		return s.anomalyRefund(ctx, row.ID, a.ID, "refund_missing_at_provider", external)
	case errors.Is(err, ErrPermanent):
		s.d.Logger.ErrorContext(ctx, "payment.refund_missing_at_provider", "refund_id", row.ID.String(), "payment_order_id", row.PaymentOrderID.String(), "external_id", external)
		return nil
	case err != nil:
		return err
	}
	return s.acceptRefund(ctx, row, a.ID, snap)
}

func (s *Service) AdoptRefund(ctx context.Context, externalID string) error {
	if s.d.Provider == nil {
		return nil
	}
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	p := s.d.Provider
	startedAt := s.d.Now().UTC()
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	snap, err := p.GetRefund(callCtx, externalID)
	if errors.Is(err, ErrPermanent) {
		return s.markEventsProcessed(ctx, p.Name(), refundRouteKey(externalID), startedAt)
	}
	if err != nil {
		return err
	}
	attemptID, err := uuid.Parse(snap.AttemptID)
	if err != nil {
		return s.markEventsProcessed(ctx, p.Name(), refundRouteKey(externalID), startedAt)
	}
	q := store.New(s.d.DB.Conn(ctx))
	attempt, err := q.RefundAttemptByID(ctx, ids.From[ids.RefundAttemptID](attemptID))
	if errors.Is(err, pgx.ErrNoRows) {
		return s.markEventsProcessed(ctx, p.Name(), refundRouteKey(externalID), startedAt)
	}
	if err != nil {
		return err
	}
	row, err := q.RefundByID(ctx, attempt.RefundID)
	if err != nil {
		return err
	}
	pay, _, err := paymentOfOrder(ctx, q, row.PaymentOrderID)
	if err != nil {
		return err
	}
	if pay.Provider == p.Name() {
		if err := s.acceptRefund(ctx, row, attempt.ID, snap); err != nil {
			return err
		}
	}
	return s.markEventsProcessed(ctx, p.Name(), refundRouteKey(externalID), startedAt)
}

func (s *Service) markRefundCalled(ctx context.Context, refundID ids.RefundID, now time.Time) (*store.PaymentRefundAttempt, error) {
	wctx, cancel := detachedWrite(ctx)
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

func (s *Service) rotateRefundAttempt(ctx context.Context, refundID ids.RefundID, attemptID ids.RefundAttemptID, now time.Time) error {
	wctx, cancel := detachedWrite(ctx)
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
		if _, err := q.InsertRefundAttempt(ctx, store.InsertRefundAttemptParams{ID: ids.New[ids.RefundAttemptID](s.d.NewID), RefundID: refundID, Now: now}); err != nil {
			return err
		}
		return q.TouchPendingRefund(ctx, store.TouchPendingRefundParams{ID: refundID, Now: now})
	})
}

func (s *Service) refundLookupFailed(ctx context.Context, row store.PaymentRefund, attempt store.PaymentRefundAttempt, cause error) error {
	wctx, cancel := detachedWrite(ctx)
	defer cancel()
	var n int32
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		var err error
		n, err = store.New(s.d.DB.Conn(ctx)).BumpRefundLookupFailures(ctx, store.BumpRefundLookupFailuresParams{RefundID: row.ID, AttemptID: attempt.ID, Now: s.d.Now().UTC()})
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
		return s.anomalyRefund(ctx, row.ID, attempt.ID, "lookup_failed", "")
	}
	return fmt.Errorf("charge: 退款 %s 查回失敗：%w", row.ID, cause)
}

func (s *Service) clearRefundLookupFailures(ctx context.Context, attempt store.PaymentRefundAttempt) error {
	if attempt.LookupFailures == 0 {
		return nil
	}
	wctx, cancel := detachedWrite(ctx)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		return store.New(s.d.DB.Conn(ctx)).ClearRefundLookupFailures(ctx, attempt.ID)
	})
}

func (s *Service) anomalyRefund(ctx context.Context, refundID ids.RefundID, attemptID ids.RefundAttemptID, reason, detail string) error {
	wctx, cancel := detachedWrite(ctx)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		prev, err := q.RefundByID(ctx, refundID)
		if err != nil {
			return err
		}
		pay, _, err := lockOrder(ctx, q, prev.PaymentOrderID)
		if err != nil {
			return err
		}
		locked, err := q.LockRefund(ctx, refundID)
		if err != nil {
			return err
		}
		attempt, err := q.RefundAttemptByID(ctx, attemptID)
		if err != nil {
			return err
		}
		if current := derefString(attempt.State); current != "" && current != stateRefunding {
			s.d.Logger.ErrorContext(ctx, "payment.refund_mismatch", "refund_id", refundID.String(), "payment_order_id", locked.PaymentOrderID.String(), "reason", reason, "external_id", detail)
			return nil
		}
		state := stateAnomaly
		if _, err := q.SetRefundAttemptResult(ctx, store.SetRefundAttemptResultParams{ID: attemptID, State: &state, FailureReason: &reason}); err != nil {
			return err
		}
		if _, err := s.recompute(ctx, q, refundID); err != nil {
			return err
		}
		if err := s.moneyChanged(ctx, q, pay.ID); err != nil {
			return err
		}
		s.d.Logger.ErrorContext(ctx, "payment.refund_anomaly", "refund_id", refundID.String(), "payment_order_id", locked.PaymentOrderID.String(), "reason", reason, "external_id", detail)
		return nil
	})
}

func (s *Service) failRefund(ctx context.Context, refundID ids.RefundID, attemptID ids.RefundAttemptID, reason string) error {
	wctx, cancel := detachedWrite(ctx)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		prev, err := q.RefundByID(ctx, refundID)
		if err != nil {
			return err
		}
		pay, _, err := lockOrder(ctx, q, prev.PaymentOrderID)
		if err != nil {
			return err
		}
		locked, err := q.LockRefund(ctx, refundID)
		if err != nil {
			return err
		}
		attempt, err := q.RefundAttemptByID(ctx, attemptID)
		if err != nil {
			return err
		}
		if attempt.State != nil {
			return nil
		}
		now := s.d.Now().UTC()
		state := stateFailed
		if _, err := q.SetRefundAttemptResult(ctx, store.SetRefundAttemptResultParams{ID: attemptID, State: &state, FailureReason: &reason, ClosedAt: &now}); err != nil {
			return err
		}
		updated, err := s.recompute(ctx, q, refundID)
		if err != nil {
			return err
		}
		if err := s.moneyChanged(ctx, q, pay.ID); err != nil {
			return err
		}
		if updated.Status == locked.Status || updated.Status != string(model.RefundNeedsAction) {
			return nil
		}
		return s.publishRefundResult(ctx, q, updated, model.RefundStatus(locked.Status), reason)
	})
}
