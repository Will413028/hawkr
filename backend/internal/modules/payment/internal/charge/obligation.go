package charge

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const closureTextMax = 255

var errNotNeedsAction = apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentRefundNotNeedsAction())

var errDisputeOpen = apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentDisputeOpen())

func deriveRefundStatus(closure model.RefundClosureKind, attempts []store.PaymentRefundAttempt) model.RefundStatus {
	if closure != "" {
		return model.RefundStatus(closure)
	}
	has := func(state string) bool {
		return slices.ContainsFunc(attempts, func(a store.PaymentRefundAttempt) bool { return derefString(a.State) == state })
	}
	switch {
	case has(stateSucceeded):
		return model.RefundSucceeded
	case has(stateAnomaly):
		return model.RefundAnomaly
	case has(stateRefunding):
		return model.RefundRefunding
	case slices.ContainsFunc(attempts, func(a store.PaymentRefundAttempt) bool { return a.ClosedAt == nil }):
		return model.RefundPending
	}
	return model.RefundNeedsAction
}

func revivable(a store.PaymentRefundAttempt) bool {
	reason := derefString(a.FailureReason)
	return derefString(a.State) == stateFailed && (reason == failedNotFound || reason == failedResolved)
}

func activeClosure(ctx context.Context, q *store.Queries, refundID ids.RefundID) (*store.PaymentRefundClosure, error) {
	c, err := q.ActiveRefundClosure(ctx, refundID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Service) recompute(ctx context.Context, q *store.Queries, refundID ids.RefundID) (store.PaymentRefund, error) {
	attempts, err := q.RefundAttempts(ctx, refundID)
	if err != nil {
		return store.PaymentRefund{}, err
	}
	closure, err := activeClosure(ctx, q, refundID)
	if err != nil {
		return store.PaymentRefund{}, err
	}
	var kind model.RefundClosureKind
	if closure != nil {
		kind = model.RefundClosureKind(closure.Kind)
	}
	status := deriveRefundStatus(kind, attempts)
	now := s.d.Now().UTC()
	if status != model.RefundPending && status != model.RefundAnomaly {
		for _, a := range attempts {
			if a.ClosedAt != nil || a.CalledAt != nil || a.State != nil {
				continue
			}
			if _, err := q.CloseRefundAttempt(ctx, store.CloseRefundAttemptParams{ID: a.ID, RefundID: refundID, Now: &now}); err != nil {
				return store.PaymentRefund{}, err
			}
		}
	}
	if err := withdrawDuplicates(ctx, q, refundID, kind, attempts); err != nil {
		return store.PaymentRefund{}, err
	}
	return q.SetRefundStatus(ctx, store.SetRefundStatusParams{ID: refundID, Status: string(status), Now: now})
}

func withdrawDuplicates(ctx context.Context, q *store.Queries, refundID ids.RefundID, closure model.RefundClosureKind, attempts []store.PaymentRefundAttempt) error {
	rows, err := q.RefundDuplicates(ctx, refundID)
	if err != nil {
		return err
	}
	for _, id := range staleDuplicates(closure, attempts, rows) {
		if err := q.DeleteOpenRefundDuplicate(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func staleDuplicates(closure model.RefundClosureKind, attempts []store.PaymentRefundAttempt, rows []store.PaymentRefundDuplicate) []ids.RefundDuplicateID {
	succeeded := map[ids.RefundAttemptID]bool{}
	for _, a := range attempts {
		if derefString(a.State) == stateSucceeded {
			succeeded[a.ID] = true
		}
	}
	surplus := -len(succeeded)
	if closure == "" || closure == model.ClosureWaived {
		surplus++
	}
	for _, d := range rows {
		if succeeded[d.AttemptID] {
			surplus++
		}
	}
	var out []ids.RefundDuplicateID
	for _, d := range rows {
		if d.Resolution != nil {
			continue
		}
		if !succeeded[d.AttemptID] {
			out = append(out, d.ID)
			continue
		}
		if surplus > 0 {
			out = append(out, d.ID)
			surplus--
		}
	}
	return out
}

func (s *Service) recordLateSuccess(ctx context.Context, q *store.Queries, refundID ids.RefundID, attemptID ids.RefundAttemptID, now time.Time) (voided, duplicated bool, err error) {
	closure, err := activeClosure(ctx, q, refundID)
	if err != nil {
		return false, false, err
	}
	if closure != nil && closure.Kind == string(model.ClosureWaived) {
		return true, false, q.VoidRefundClosure(ctx, store.VoidRefundClosureParams{ID: closure.ID, Now: now})
	}
	attempts, err := q.RefundAttempts(ctx, refundID)
	if err != nil {
		return false, false, err
	}
	other := slices.ContainsFunc(attempts, func(a store.PaymentRefundAttempt) bool {
		return a.ID != attemptID && derefString(a.State) == stateSucceeded
	})
	if closure == nil && !other {
		return false, false, nil
	}
	return false, true, q.InsertRefundDuplicate(ctx, store.InsertRefundDuplicateParams{ID: ids.New[ids.RefundDuplicateID](s.d.NewID), RefundID: refundID, AttemptID: attemptID, Now: now})
}

func (s *Service) publishWaiverVoided(ctx context.Context, q *store.Queries, r store.PaymentRefund) error {
	pay, order, err := paymentOfOrder(ctx, q, r.PaymentOrderID)
	if err != nil {
		return err
	}
	return events.Publish(ctx, s.d.Events, model.RefundWaiverVoided{
		OccurredAt: r.UpdatedAt, RefundID: r.ID, PaymentID: pay.ID, OrderNo: order.OrderNo, StoreID: order.StoreID, BuyerID: pay.BuyerID, Amount: r.Amount, RequestKey: r.RequestKey,
	})
}

type obligation struct {
	refund store.PaymentRefund
	pay    store.PaymentPayment
	order  store.PaymentPaymentOrder
}

func lockObligation(ctx context.Context, q *store.Queries, refundID ids.RefundID) (obligation, error) {
	r, err := q.RefundByID(ctx, refundID)
	if errors.Is(err, pgx.ErrNoRows) {
		return obligation{}, apperr.ForUser(apperr.KindNotFound, text.PaymentAdminRefundMissing())
	}
	if err != nil {
		return obligation{}, err
	}
	pay, order, err := lockOrder(ctx, q, r.PaymentOrderID)
	if err != nil {
		return obligation{}, err
	}
	locked, err := q.LockRefund(ctx, refundID)
	if err != nil {
		return obligation{}, err
	}
	if locked.Status != string(model.RefundNeedsAction) {
		return obligation{}, errNotNeedsAction
	}
	return obligation{refund: locked, pay: pay, order: order}, nil
}

func closureText(value, field string, message uitext.Message) (string, error) {
	value = trimtext.Trim(value)
	if n := utf8.RuneCountInString(value); n < 1 || n > closureTextMax {
		return "", apperr.ForUser(apperr.KindInvalidInput, message).On(field)
	}
	return value, nil
}

func rejectOpenDispute(ctx context.Context, q *store.Queries, paymentID ids.PaymentID) error {
	open, err := q.PaymentHasOpenDispute(ctx, paymentID)
	if err != nil {
		return err
	}
	if open {
		return errDisputeOpen
	}
	return nil
}

func (s *Service) close(ctx context.Context, q *store.Queries, actor adminActor, o obligation, row store.InsertRefundClosureParams, detail map[string]any) error {
	row.ID, row.RefundID, row.AdminID, row.Now = ids.New[ids.RefundClosureID](s.d.NewID), o.refund.ID, actor.AdminID, s.d.Now().UTC()
	if err := q.InsertRefundClosure(ctx, row); err != nil {
		return err
	}
	if _, err := s.recompute(ctx, q, o.refund.ID); err != nil {
		return err
	}
	if err := s.moneyChanged(ctx, q, o.pay.ID); err != nil {
		return err
	}
	detail["closure"] = row.Kind
	return s.recordAudit(ctx, actor, "payment_refund", o.refund.ID.String(), detail)
}

func (s *Service) RetryRefund(ctx context.Context, actor adminActor, refundID ids.RefundID, confirmedAtProvider bool, note string) error {
	if err := s.requireProvider(ctx); err != nil {
		return err
	}
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	note, err := validateNote(note)
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		o, err := lockObligation(ctx, q, refundID)
		if err != nil {
			return err
		}
		if err := rejectOpenDispute(ctx, q, o.pay.ID); err != nil {
			return err
		}
		attempts, err := q.RefundAttempts(ctx, refundID)
		if err != nil {
			return err
		}
		var last store.PaymentRefundAttempt
		for _, a := range attempts {
			if derefString(a.State) == stateFailed {
				last = a
			}
		}
		if revivable(last) && !confirmedAtProvider {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentPreviousAttemptMayHaveSucceeded())
		}
		if !s.refundable(o.pay) {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentRefundUnavailable())
		}
		now := s.d.Now().UTC()
		attempt, err := q.InsertRefundAttempt(ctx, store.InsertRefundAttemptParams{ID: ids.New[ids.RefundAttemptID](s.d.NewID), RefundID: refundID, Now: now})
		if err != nil {
			return err
		}
		if _, err := s.recompute(ctx, q, refundID); err != nil {
			return err
		}
		if err := s.moneyChanged(ctx, q, o.pay.ID); err != nil {
			return err
		}
		if err := enqueueRefund(ctx, s.d.Jobs, refundID); err != nil {
			return err
		}
		return s.recordAudit(ctx, actor, "payment_refund", refundID.String(), map[string]any{"attempt_id": attempt.ID.String(), "confirmed_at_provider": confirmedAtProvider, "note": note})
	})
}

func (s *Service) RecordExternalRefund(ctx context.Context, actor adminActor, refundID ids.RefundID, transferredOn time.Time, reference string) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	reference, err := closureText(reference, "Reference", text.PaymentReferenceInvalid(text.PaymentReferenceInvalidArgs{Max: closureTextMax}))
	if err != nil {
		return err
	}
	if transferredOn.IsZero() {
		return apperr.ForUser(apperr.KindInvalidInput, text.PaymentRefundDateRequired()).On("TransferredOn")
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		o, err := lockObligation(ctx, q, refundID)
		if err != nil {
			return err
		}
		if err := rejectOpenDispute(ctx, q, o.pay.ID); err != nil {
			return err
		}
		return s.close(ctx, q, actor, o, store.InsertRefundClosureParams{Kind: string(model.ClosureExternal), Reference: &reference, TransferredOn: &transferredOn},
			map[string]any{"reference": reference, "transferred_on": transferredOn.Format(time.DateOnly)})
	})
}

func (s *Service) RecordDisputeRecovery(ctx context.Context, actor adminActor, refundID ids.RefundID, externalDisputeID string) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	reference := strings.TrimSpace(externalDisputeID)
	if n := utf8.RuneCountInString(reference); n < 1 || n > closureTextMax {
		return apperr.ForUser(apperr.KindInvalidInput, text.PaymentDisputeIdRequired()).On("DisputeID")
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		o, err := lockObligation(ctx, q, refundID)
		if err != nil {
			return err
		}
		dispute, err := q.DisputeByExternal(ctx, store.DisputeByExternalParams{Provider: o.pay.Provider, ExternalDisputeID: reference})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && dispute.PaymentID != o.pay.ID) {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentDisputeOtherPayment())
		}
		if err != nil {
			return err
		}
		state, err := q.DisputeState(ctx, dispute.ID)
		if err != nil {
			return err
		}
		if model.DisputeOutcome(state.Outcome) != model.DisputeOutcomeLost {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentDisputeNotWon())
		}
		return s.close(ctx, q, actor, o, store.InsertRefundClosureParams{Kind: string(model.ClosureDispute), DisputeID: &dispute.ID}, map[string]any{"dispute_id": reference})
	})
}

func (s *Service) WaiveRefund(ctx context.Context, actor adminActor, refundID ids.RefundID, reason string) error {
	reason, err := closureText(reason, "Reason", text.PaymentReasonInvalid(text.PaymentReasonInvalidArgs{Max: closureTextMax}))
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		o, err := lockObligation(ctx, q, refundID)
		if err != nil {
			return err
		}
		return s.close(ctx, q, actor, o, store.InsertRefundClosureParams{Kind: string(model.ClosureWaived), Reason: &reason}, map[string]any{"reason": reason})
	})
}

func (s *Service) ResolveDuplicateRefund(ctx context.Context, actor adminActor, duplicateID ids.RefundDuplicateID, resolution model.DuplicateResolution, note string) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	if resolution != model.DuplicateRecovered && resolution != model.DuplicateAbsorbed {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid resolution").On("Resolution")
	}
	note, err := validateNote(note)
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		row, err := q.ResolveRefundDuplicate(ctx, store.ResolveRefundDuplicateParams{ID: duplicateID, Resolution: string(resolution), Now: s.d.Now().UTC()})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentDuplicateRefundMissing())
		}
		if err != nil {
			return err
		}
		return s.recordAudit(ctx, actor, "payment_refund_duplicate", row.ID.String(), map[string]any{"refund_id": row.RefundID.String(), "resolution": string(resolution), "note": note})
	})
}

func (s *Service) voidDisputeClosures(ctx context.Context, q *store.Queries, dispute store.PaymentDispute) error {
	ids, err := q.RefundIDsClosedByDispute(ctx, dispute.ID.UUID())
	if err != nil {
		return err
	}
	for _, id := range ids {
		r, err := q.RefundByID(ctx, id)
		if err != nil {
			return err
		}
		if _, _, err := lockOrder(ctx, q, r.PaymentOrderID); err != nil {
			return err
		}
		if _, err := q.LockRefund(ctx, id); err != nil {
			return err
		}
		closure, err := activeClosure(ctx, q, id)
		if err != nil {
			return err
		}
		if closure == nil || closure.DisputeID == nil || *closure.DisputeID != dispute.ID {
			continue
		}
		if err := q.VoidRefundClosure(ctx, store.VoidRefundClosureParams{ID: closure.ID, Now: s.d.Now().UTC()}); err != nil {
			return err
		}
		if _, err := s.recompute(ctx, q, id); err != nil {
			return err
		}
		s.d.Logger.ErrorContext(ctx, "payment.dispute_reversed_refund_voided", "refund_id", id.String(), "dispute_id", dispute.ExternalDisputeID)
	}
	return nil
}
