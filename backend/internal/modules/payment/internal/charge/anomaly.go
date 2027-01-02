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
	"github.com/jackc/pgx/v5/pgconn"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

const failedResolved = "admin_resolved"

const evidenceMax = 255

func (s *Service) ResolveAnomaly(ctx context.Context, actor adminaudit.Actor, kind model.AnomalyKind, id uuid.UUID, outcome model.AnomalyOutcome, reason model.AnomalyResolutionReason, note, evidence string) error {
	if err := s.requireProvider(ctx); err != nil {
		return err
	}
	evidence = strings.TrimSpace(evidence)
	if len(evidence) > evidenceMax {
		return apperr.ForUser(apperr.KindInvalidInput, text.PaymentProviderObjectIdTooLong())
	}
	if outcome != model.AnomalySucceeded && outcome != model.AnomalyFailed {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid resolution outcome")
	}
	if outcome == model.AnomalySucceeded && evidence == "" {
		return apperr.ForUser(apperr.KindInvalidInput, text.PaymentAnomalyEvidenceRequired())
	}
	note, err := validateResolution(outcome, reason, note)
	if err != nil {
		return err
	}
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	var proof evidenceProof
	if outcome == model.AnomalySucceeded {
		var err error
		proof, err = s.verifyEvidence(ctx, kind, id, evidence)
		if err != nil {
			return err
		}
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		var anomalyReason string
		var err error
		target := id
		detail := map[string]any{}
		switch kind {
		case model.AnomalyPayment:
			anomalyReason, err = s.resolvePayment(ctx, q, id, outcome, evidence, proof)
		case model.AnomalyRefund:
			anomalyReason, target, err = s.resolveRefund(ctx, q, ids.From[ids.RefundAttemptID](id), outcome, evidence, proof)
			detail["attempt_id"] = id.String()
		case model.AnomalyMovement:
			anomalyReason, err = s.resolveMovement(ctx, q, id, outcome, evidence, proof)
		default:
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "unknown object kind")
		}
		if err != nil {
			return err
		}
		detail["outcome"], detail["anomaly_reason"], detail["resolution_reason"], detail["note"] = string(outcome), anomalyReason, string(reason), note
		if evidence != "" {
			detail["evidence_external_id"] = evidence
		}
		return s.d.Audit.Record(ctx, adminaudit.Entry{Actor: actor, TargetType: "payment_" + string(kind), TargetID: target.String(), Detail: detail})
	})
}

func validateResolution(outcome model.AnomalyOutcome, reason model.AnomalyResolutionReason, note string) (string, error) {
	if !slices.Contains(model.AnomalyResolutionReasonValues(), reason) {
		return "", apperr.ForUser(apperr.KindInvalidInput, text.PaymentAnomalyReasonRequired()).On("Reason")
	}
	if (reason == model.ResolutionProviderExecutedNotRecorded && outcome != model.AnomalySucceeded) ||
		(reason == model.ResolutionProviderNotExecuted && outcome != model.AnomalyFailed) {
		return "", apperr.ForUser(apperr.KindInvalidInput, text.PaymentAnomalyReasonMismatch()).On("Reason")
	}
	note = trimtext.Trim(note)
	if n := utf8.RuneCountInString(note); n < 1 || n > model.ResolutionNoteMaxRunes {
		return "", apperr.ForUser(apperr.KindInvalidInput, text.PaymentAnomalyNoteInvalid(text.PaymentAnomalyNoteInvalidArgs{Max: model.ResolutionNoteMaxRunes})).On("Note")
	}
	return note, nil
}

var errNotAnomaly = apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentNotAnomaly())

var (
	errEvidenceMismatch = apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentEvidenceMismatch())
	errEvidenceChanged  = apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentEvidenceChanged())
)

type evidenceProof struct {
	key       uuid.UUID
	parent    string
	reversals []ReversalSnapshot
}

func (s *Service) verifyEvidence(ctx context.Context, kind model.AnomalyKind, id uuid.UUID, evidence string) (evidenceProof, error) {
	q := store.New(s.d.DB.Conn(ctx))
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	switch kind {
	case model.AnomalyPayment:
		row, err := q.PaymentByID(ctx, ids.From[ids.PaymentID](id))
		if errors.Is(err, pgx.ErrNoRows) {
			return evidenceProof{}, apperr.ForUser(apperr.KindNotFound, text.PaymentAdminPaymentMissing())
		}
		if err != nil {
			return evidenceProof{}, err
		}
		if row.Status != string(model.PaymentAnomaly) || row.ExternalPaymentID != nil {
			return evidenceProof{}, errNotAnomaly
		}
		if row.Provider != s.d.Provider.Name() {
			return evidenceProof{}, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentProviderGone())
		}
		attempt, err := q.EffectiveAttempt(ctx, ids.From[ids.PaymentID](id))
		if err != nil {
			return evidenceProof{}, fmt.Errorf("charge: 付款 %s 在 ANOMALY 卻沒有有效的嘗試：%w", id, err)
		}
		snap, found, err := s.d.Provider.FindPayment(callCtx, attempt.ID.String(), lookupLowerBound(attempt.CalledAt, attempt.CreatedAt))
		if err != nil {
			return evidenceProof{}, fmt.Errorf("charge: 核對付款 %s 的證據失敗：%w", id, err)
		}
		if !found || snap.ExternalID != evidence || snap.Amount != row.Amount {
			return evidenceProof{}, errEvidenceMismatch
		}
		return evidenceProof{key: attempt.ID.UUID()}, nil
	case model.AnomalyRefund:
		return s.verifyRefundEvidence(ctx, q, callCtx, ids.From[ids.RefundAttemptID](id), evidence)
	case model.AnomalyMovement:
		return s.verifyMovementEvidence(ctx, q, callCtx, id, evidence)
	}
	return evidenceProof{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "unknown object kind")
}

func anomalyAttempt(ctx context.Context, q *store.Queries, attemptID ids.RefundAttemptID) (store.PaymentRefundAttempt, error) {
	attempt, err := q.RefundAttemptByID(ctx, attemptID)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.PaymentRefundAttempt{}, apperr.ForUser(apperr.KindNotFound, text.PaymentAdminRefundMissing())
	}
	if err != nil {
		return store.PaymentRefundAttempt{}, err
	}
	if derefString(attempt.State) != stateAnomaly {
		return store.PaymentRefundAttempt{}, errNotAnomaly
	}
	return attempt, nil
}

func (s *Service) verifyRefundEvidence(ctx context.Context, q *store.Queries, callCtx context.Context, attemptID ids.RefundAttemptID, evidence string) (evidenceProof, error) {
	attempt, err := anomalyAttempt(ctx, q, attemptID)
	if err != nil {
		return evidenceProof{}, err
	}
	r, err := q.RefundByID(ctx, attempt.RefundID)
	if err != nil {
		return evidenceProof{}, err
	}
	pay, _, err := paymentOfOrder(ctx, q, r.PaymentOrderID)
	if err != nil {
		return evidenceProof{}, err
	}
	if pay.ExternalPaymentID == nil || pay.Provider != s.d.Provider.Name() {
		return evidenceProof{}, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentNoProviderPayment())
	}
	snap, found, err := s.d.Provider.FindRefund(callCtx, *pay.ExternalPaymentID, attempt.ID.String(), lookupLowerBound(attempt.CalledAt, attempt.CreatedAt))
	if err != nil {
		return evidenceProof{}, fmt.Errorf("charge: 核對退款 %s 的證據失敗：%w", r.ID, err)
	}
	if !found || snap.ExternalID != evidence || snap.Amount != r.Amount || snap.Currency != r.Currency {
		return evidenceProof{}, errEvidenceMismatch
	}
	return evidenceProof{key: attempt.ID.UUID(), parent: *pay.ExternalPaymentID}, nil
}

func conflictOrErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return apperr.ForUser(apperr.KindAlreadyExists, text.PaymentProviderObjectTaken())
	}
	return err
}

func (s *Service) resolvePayment(ctx context.Context, q *store.Queries, id uuid.UUID, outcome model.AnomalyOutcome, evidence string, proof evidenceProof) (string, error) {
	row, err := q.LockPayment(ctx, ids.From[ids.PaymentID](id))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.ForUser(apperr.KindNotFound, text.PaymentAdminPaymentMissing())
	}
	if err != nil {
		return "", err
	}
	if row.Status != string(model.PaymentAnomaly) {
		return "", errNotAnomaly
	}
	reason := derefString(row.FailureReason)
	now := s.d.Now().UTC()
	if outcome == model.AnomalyFailed {
		failed := failedResolved
		_, err = q.ResolvePaymentFailed(ctx, store.ResolvePaymentFailedParams{ID: ids.From[ids.PaymentID](id), FailureReason: &failed, Now: now})
		return reason, err
	}
	if row.ExternalPaymentID != nil {
		return "", errNotAnomaly
	}
	current, err := q.EffectiveAttempt(ctx, ids.From[ids.PaymentID](id))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNotAnomaly
	}
	if err != nil {
		return "", err
	}
	if current.ID.UUID() != proof.key {
		return "", errEvidenceChanged
	}
	if _, err := q.LinkEffectiveAttempt(ctx, store.LinkEffectiveAttemptParams{PaymentID: ids.From[ids.PaymentID](id), ExternalPaymentID: &evidence, Now: now}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errNotAnomaly
		}
		return "", conflictOrErr(err)
	}
	if _, err := q.ResolvePaymentLinked(ctx, store.ResolvePaymentLinkedParams{ID: ids.From[ids.PaymentID](id), ExternalPaymentID: &evidence, Now: now}); err != nil {
		return "", conflictOrErr(err)
	}
	return reason, enqueueSync(ctx, s.d.Jobs, ids.From[ids.PaymentID](id))
}

func (s *Service) resolveRefund(ctx context.Context, q *store.Queries, attemptID ids.RefundAttemptID, outcome model.AnomalyOutcome, evidence string, proof evidenceProof) (string, uuid.UUID, error) {
	found, err := anomalyAttempt(ctx, q, attemptID)
	if err != nil {
		return "", uuid.Nil(), err
	}
	id := found.RefundID
	r, err := q.RefundByID(ctx, id)
	if err != nil {
		return "", id.UUID(), err
	}
	pay, _, err := lockOrder(ctx, q, r.PaymentOrderID)
	if err != nil {
		return "", id.UUID(), err
	}
	if _, err := q.LockRefund(ctx, id); err != nil {
		return "", id.UUID(), err
	}
	target, err := anomalyAttempt(ctx, q, attemptID)
	if err != nil {
		return "", id.UUID(), err
	}
	reason := derefString(target.FailureReason)
	now := s.d.Now().UTC()
	if outcome == model.AnomalyFailed {
		failed, state := failedResolved, stateFailed
		if _, err := q.SetRefundAttemptResult(ctx, store.SetRefundAttemptResultParams{ID: target.ID, State: &state, FailureReason: &failed, ClosedAt: &now}); err != nil {
			return reason, id.UUID(), err
		}
		if _, err := s.recompute(ctx, q, id); err != nil {
			return reason, id.UUID(), err
		}
		return reason, id.UUID(), s.moneyChanged(ctx, q, pay.ID)
	}
	if target.ID.UUID() != proof.key || proof.parent == "" || pay.ExternalPaymentID == nil || *pay.ExternalPaymentID != proof.parent {
		return "", id.UUID(), errEvidenceChanged
	}
	if target.ExternalRefundID != nil && *target.ExternalRefundID != evidence {
		return "", id.UUID(), errEvidenceChanged
	}
	state := stateRefunding
	if _, err := q.SetRefundAttemptResult(ctx, store.SetRefundAttemptResultParams{ID: target.ID, CalledAt: &now, ExternalRefundID: &evidence, State: &state}); err != nil {
		return "", id.UUID(), conflictOrErr(err)
	}
	if _, err := s.recompute(ctx, q, id); err != nil {
		return "", id.UUID(), err
	}
	if err := s.moneyChanged(ctx, q, pay.ID); err != nil {
		return "", id.UUID(), err
	}
	return reason, id.UUID(), enqueueRefundSync(ctx, s.d.Jobs, id)
}

func (s *Service) verifyMovementEvidence(ctx context.Context, q *store.Queries, callCtx context.Context, id uuid.UUID, evidence string) (evidenceProof, error) {
	m, err := q.MovementByID(ctx, ids.From[ids.MovementID](id))
	if errors.Is(err, pgx.ErrNoRows) {
		return evidenceProof{}, apperr.ForUser(apperr.KindNotFound, text.PaymentMovementNotFound())
	}
	if err != nil {
		return evidenceProof{}, err
	}
	if m.Status != string(model.MovementAnomaly) {
		return evidenceProof{}, errNotAnomaly
	}
	if m.Kind == string(model.MovementTransfer) {
		pay, _, err := paymentOfOrder(ctx, q, m.PaymentOrderID)
		if err != nil {
			return evidenceProof{}, err
		}
		snap, found, err := s.d.Provider.FindTransfer(callCtx, TransferGroupOf(pay.ID), m.ID.String(), lookupLowerBound(m.CalledAt, m.CreatedAt))
		if err != nil {
			return evidenceProof{}, fmt.Errorf("charge: 核對移動 %s 的證據失敗：%w", id, err)
		}
		if !found || snap.ExternalID != evidence || snap.Amount != m.Amount || snap.Currency != m.Currency {
			return evidenceProof{}, errEvidenceMismatch
		}
		reversals, err := s.d.Provider.ListReversals(callCtx, snap.ExternalID)
		if err != nil {
			return evidenceProof{}, fmt.Errorf("charge: 列出轉帳 %s 的撤回失敗：%w", snap.ExternalID, err)
		}
		var sum int64
		for _, r := range reversals {
			sum += r.Amount
		}
		if sum != snap.ReversedAmount {
			return evidenceProof{}, errReversalsMismatch
		}
		return evidenceProof{key: m.ID.UUID(), reversals: reversals}, nil
	}
	if m.TargetMovementID == nil {
		return evidenceProof{}, errEvidenceMismatch
	}
	target, err := q.MovementByID(ctx, *m.TargetMovementID)
	if err != nil {
		return evidenceProof{}, err
	}
	if target.ExternalID == nil {
		return evidenceProof{}, errEvidenceMismatch
	}
	snap, found, err := s.d.Provider.FindReversal(callCtx, *target.ExternalID, m.ID.String())
	if err != nil {
		return evidenceProof{}, fmt.Errorf("charge: 核對移動 %s 的證據失敗：%w", id, err)
	}
	if !found || snap.ExternalID != evidence || snap.Amount != m.Amount || snap.Currency != m.Currency {
		return evidenceProof{}, errEvidenceMismatch
	}
	return evidenceProof{key: m.ID.UUID(), parent: *target.ExternalID}, nil
}

var errReversalsMismatch = apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentReversalsMismatch())

func (s *Service) resolveMovement(ctx context.Context, q *store.Queries, id uuid.UUID, outcome model.AnomalyOutcome, evidence string, proof evidenceProof) (string, error) {
	m, err := q.MovementByID(ctx, ids.From[ids.MovementID](id))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.ForUser(apperr.KindNotFound, text.PaymentMovementNotFound())
	}
	if err != nil {
		return "", err
	}
	_, order, err := lockOrder(ctx, q, m.PaymentOrderID)
	if err != nil {
		return "", err
	}
	locked, err := q.LockMovement(ctx, ids.From[ids.MovementID](id))
	if err != nil {
		return "", err
	}
	if locked.Status != string(model.MovementAnomaly) {
		return "", errNotAnomaly
	}
	reason := derefString(locked.FailureReason)
	now := s.d.Now().UTC()
	if outcome == model.AnomalyFailed {
		if _, err := q.ResolveMovementFailed(ctx, store.ResolveMovementFailedParams{ID: ids.From[ids.MovementID](id), Now: now}); err != nil {
			return reason, err
		}
		return reason, s.requestSettleWithSiblings(ctx, q, m.PaymentOrderID)
	}
	if locked.ID.UUID() != proof.key {
		return "", errEvidenceChanged
	}
	if locked.Kind == string(model.MovementReversal) {
		if locked.TargetMovementID == nil {
			return "", errEvidenceChanged
		}
		target, err := q.MovementByID(ctx, *locked.TargetMovementID)
		if err != nil {
			return "", err
		}
		if target.ExternalID == nil || *target.ExternalID != proof.parent {
			return "", errEvidenceChanged
		}
		remaining, err := q.TransferRemaining(ctx, target.ID)
		if err != nil {
			return "", err
		}
		if locked.Amount > remaining {
			return "", apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentReversalExceeds())
		}
	}
	if _, err := q.ResolveMovementSucceeded(ctx, store.ResolveMovementSucceededParams{ID: ids.From[ids.MovementID](id), ExternalID: &evidence, Now: now}); err != nil {
		return "", conflictOrErr(err)
	}
	if locked.Kind == string(model.MovementTransfer) {
		if err := s.adoptReversals(ctx, q, locked, proof.reversals, now); err != nil {
			return "", err
		}
		if err := s.publishTransferSucceeded(ctx, locked, order, now); err != nil {
			return "", err
		}
	}
	return reason, s.requestSettleAfterMovement(ctx, q, locked)
}

func (s *Service) adoptReversals(ctx context.Context, q *store.Queries, transfer store.PaymentMovement, reversals []ReversalSnapshot, now time.Time) error {
	if len(reversals) == 0 {
		return nil
	}
	externalIDs := make([]string, len(reversals))
	for i, r := range reversals {
		externalIDs[i] = r.ExternalID
	}
	known, err := q.ReversalExternalIDs(ctx, externalIDs)
	if err != nil {
		return err
	}
	have := make(map[string]struct{}, len(known))
	for _, k := range known {
		if k != nil {
			have[*k] = struct{}{}
		}
	}
	for _, r := range reversals {
		if _, ok := have[r.ExternalID]; ok {
			continue
		}
		ext := r.ExternalID
		if _, err := q.InsertAdoptedReversal(ctx, store.InsertAdoptedReversalParams{
			ID: ids.New[ids.MovementID](s.d.NewID), PaymentOrderID: transfer.PaymentOrderID, TargetMovementID: &transfer.ID, Amount: r.Amount, Currency: transfer.Currency, ExternalID: &ext, Now: now,
		}); err != nil {
			return conflictOrErr(err)
		}
	}
	return nil
}

func (s *Service) recordAudit(ctx context.Context, actor adminaudit.Actor, targetType, targetID string, detail map[string]any) error {
	return s.d.Audit.Record(ctx, adminaudit.Entry{Actor: actor, TargetType: targetType, TargetID: targetID, Detail: detail})
}

type adminActor = adminaudit.Actor

func validateNote(note string) (string, error) {
	note = trimtext.Trim(note)
	if n := utf8.RuneCountInString(note); n < 1 || n > model.ResolutionNoteMaxRunes {
		return "", apperr.ForUser(apperr.KindInvalidInput, text.PaymentNoteInvalid(text.PaymentNoteInvalidArgs{Max: model.ResolutionNoteMaxRunes})).On("Note")
	}
	return note, nil
}

func trimOrderNo(orderNo string) string { return strings.TrimSpace(orderNo) }
