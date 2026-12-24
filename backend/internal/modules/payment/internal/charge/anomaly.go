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
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

const failedResolved = "admin_resolved"

const evidenceMax = 255

func (s *Service) ResolveAnomaly(ctx context.Context, actor adminaudit.Actor, kind model.AnomalyKind, id uuid.UUID, outcome model.AnomalyOutcome, reason model.AnomalyResolutionReason, note, evidence string) error {
	return s.resolve(ctx, actor, kind, id, uuid.Nil(), outcome, reason, note, evidence)
}

func (s *Service) resolve(ctx context.Context, actor adminaudit.Actor, kind model.AnomalyKind, id, attemptID uuid.UUID, outcome model.AnomalyOutcome, reason model.AnomalyResolutionReason, note, evidence string) error {
	if err := s.requireProvider(); err != nil {
		return err
	}
	evidence = strings.TrimSpace(evidence)
	if len(evidence) > evidenceMax {
		return apperr.InvalidInput("provider 物件 ID 過長")
	}
	if outcome != model.AnomalySucceeded && outcome != model.AnomalyFailed {
		return apperr.InvalidInput("結案結果不合")
	}
	if outcome == model.AnomalySucceeded && evidence == "" {
		return apperr.InvalidInput("結案成成功需要 provider 物件 ID 作為證據")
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
		if attemptID != uuid.Nil() {
			callCtx, cancel := context.WithTimeout(ctx, callTimeout)
			defer cancel()
			proof, err = s.verifyRefundEvidence(ctx, store.New(s.d.DB.Conn(ctx)), callCtx, id, attemptID, evidence)
		} else {
			proof, err = s.verifyEvidence(ctx, kind, id, evidence)
		}
		if err != nil {
			return err
		}
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		var anomalyReason string
		var err error
		switch kind {
		case model.AnomalyPayment:
			anomalyReason, err = s.resolvePayment(ctx, q, id, outcome, evidence, proof)
		case model.AnomalyRefund:
			anomalyReason, err = s.resolveRefund(ctx, q, id, attemptID, outcome, evidence, proof)
		case model.AnomalyMovement:
			anomalyReason, err = s.resolveMovement(ctx, q, id, outcome, evidence, proof)
		default:
			return apperr.InvalidInput("不認得的物件種類")
		}
		if err != nil {
			return err
		}
		detail := map[string]any{"outcome": string(outcome), "anomaly_reason": anomalyReason, "resolution_reason": string(reason), "note": note}
		if evidence != "" {
			detail["evidence_external_id"] = evidence
		}
		return s.d.Audit.Record(ctx, adminaudit.Entry{Actor: actor, TargetType: "payment_" + string(kind), TargetID: id.String(), Detail: detail})
	})
}

func (s *Service) ResolveRefundAttemptAnomaly(ctx context.Context, actor adminaudit.Actor, refundID, attemptID uuid.UUID, outcome model.AnomalyOutcome, reason model.AnomalyResolutionReason, note, evidence string) error {
	if attemptID == uuid.Nil() {
		return apperr.InvalidInput("嘗試識別碼必填")
	}
	return s.resolve(ctx, actor, model.AnomalyRefund, refundID, attemptID, outcome, reason, note, evidence)
}

func validateResolution(outcome model.AnomalyOutcome, reason model.AnomalyResolutionReason, note string) (string, error) {
	if !slices.Contains(model.AnomalyResolutionReasonValues(), reason) {
		return "", apperr.InvalidInputOn([]string{"Reason"}, "結案原因必填")
	}
	if (reason == model.ResolutionProviderExecutedNotRecorded && outcome != model.AnomalySucceeded) ||
		(reason == model.ResolutionProviderNotExecuted && outcome != model.AnomalyFailed) {
		return "", apperr.InvalidInputOn([]string{"Reason"}, "結案原因與結果不相容")
	}
	note = trimtext.Trim(note)
	if n := utf8.RuneCountInString(note); n < 1 || n > model.ResolutionNoteMaxRunes {
		return "", apperr.InvalidInputOn([]string{"Note"}, "結案備註必填，且不得超過 255 個字元")
	}
	return note, nil
}

var errNotAnomaly = apperr.FailedPrecondition("這筆不在 ANOMALY，不能人工結案")

var (
	errEvidenceMismatch = apperr.FailedPrecondition("provider 上查到的物件與證據或這筆紀錄對不起來，不能結案成成功")
	errEvidenceChanged  = apperr.FailedPrecondition("核對 provider 之後這筆紀錄又變動了，請重新核對")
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
		row, err := q.PaymentByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return evidenceProof{}, apperr.NotFound("找不到這筆付款")
		}
		if err != nil {
			return evidenceProof{}, err
		}
		if row.Status != string(model.PaymentAnomaly) || row.ExternalPaymentID != nil {
			return evidenceProof{}, errNotAnomaly
		}
		if row.Provider != s.d.Provider.Name() {
			return evidenceProof{}, apperr.FailedPrecondition("這筆付款屬於已無法查回的 provider，不能結案成成功")
		}
		attempt, err := q.EffectiveAttempt(ctx, id)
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
		return evidenceProof{key: attempt.ID}, nil
	case model.AnomalyRefund:
		return s.verifyRefundEvidence(ctx, q, callCtx, id, uuid.Nil(), evidence)
	case model.AnomalyMovement:
		return s.verifyMovementEvidence(ctx, q, callCtx, id, evidence)
	}
	return evidenceProof{}, apperr.InvalidInput("不認得的物件種類")
}

func anomalyAttempt(ctx context.Context, q *store.Queries, refundID, attemptID uuid.UUID) (store.PaymentRefundAttempt, error) {
	attempts, err := q.RefundAttempts(ctx, refundID)
	if err != nil {
		return store.PaymentRefundAttempt{}, err
	}
	var found *store.PaymentRefundAttempt
	for i, a := range attempts {
		if derefString(a.State) != stateAnomaly || (attemptID != uuid.Nil() && a.ID != attemptID) {
			continue
		}
		if found == nil || a.ClosedAt == nil {
			found = &attempts[i]
		}
	}
	if found == nil {
		return store.PaymentRefundAttempt{}, errNotAnomaly
	}
	return *found, nil
}

func (s *Service) verifyRefundEvidence(ctx context.Context, q *store.Queries, callCtx context.Context, id, attemptID uuid.UUID, evidence string) (evidenceProof, error) {
	r, err := q.RefundByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return evidenceProof{}, apperr.NotFound("找不到這筆退款")
	}
	if err != nil {
		return evidenceProof{}, err
	}
	attempt, err := anomalyAttempt(ctx, q, id, attemptID)
	if err != nil {
		return evidenceProof{}, err
	}
	pay, _, err := paymentOfOrder(ctx, q, r.PaymentOrderID)
	if err != nil {
		return evidenceProof{}, err
	}
	if pay.ExternalPaymentID == nil || pay.Provider != s.d.Provider.Name() {
		return evidenceProof{}, apperr.FailedPrecondition("付款沒有可查回的 provider 付款，不能結案成成功")
	}
	snap, found, err := s.d.Provider.FindRefund(callCtx, *pay.ExternalPaymentID, attempt.ID.String(), lookupLowerBound(attempt.CalledAt, attempt.CreatedAt))
	if err != nil {
		return evidenceProof{}, fmt.Errorf("charge: 核對退款 %s 的證據失敗：%w", id, err)
	}
	if !found || snap.ExternalID != evidence || snap.Amount != r.Amount || snap.Currency != r.Currency {
		return evidenceProof{}, errEvidenceMismatch
	}
	return evidenceProof{key: attempt.ID, parent: *pay.ExternalPaymentID}, nil
}

func conflictOrErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return apperr.AlreadyExists("這個 provider 物件 ID 已對應到別的紀錄")
	}
	return err
}

func (s *Service) resolvePayment(ctx context.Context, q *store.Queries, id uuid.UUID, outcome model.AnomalyOutcome, evidence string, proof evidenceProof) (string, error) {
	row, err := q.LockPayment(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.NotFound("找不到這筆付款")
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
		_, err = q.ResolvePaymentFailed(ctx, store.ResolvePaymentFailedParams{ID: id, FailureReason: &failed, Now: now})
		return reason, err
	}
	if row.ExternalPaymentID != nil {
		return "", errNotAnomaly
	}
	current, err := q.EffectiveAttempt(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNotAnomaly
	}
	if err != nil {
		return "", err
	}
	if current.ID != proof.key {
		return "", errEvidenceChanged
	}
	if _, err := q.LinkEffectiveAttempt(ctx, store.LinkEffectiveAttemptParams{PaymentID: id, ExternalPaymentID: &evidence, Now: now}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errNotAnomaly
		}
		return "", conflictOrErr(err)
	}
	if _, err := q.ResolvePaymentLinked(ctx, store.ResolvePaymentLinkedParams{ID: id, ExternalPaymentID: &evidence, Now: now}); err != nil {
		return "", conflictOrErr(err)
	}
	return reason, enqueueSync(ctx, s.d.Jobs, id)
}

func (s *Service) resolveRefund(ctx context.Context, q *store.Queries, id, attemptID uuid.UUID, outcome model.AnomalyOutcome, evidence string, proof evidenceProof) (string, error) {
	r, err := q.RefundByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.NotFound("找不到這筆退款")
	}
	if err != nil {
		return "", err
	}
	pay, _, err := lockOrder(ctx, q, r.PaymentOrderID)
	if err != nil {
		return "", err
	}
	locked, err := q.LockRefund(ctx, id)
	if err != nil {
		return "", err
	}
	if attemptID == uuid.Nil() && locked.Status != string(model.RefundAnomaly) {
		return "", errNotAnomaly
	}
	target, err := anomalyAttempt(ctx, q, id, attemptID)
	if err != nil {
		return "", err
	}
	reason := derefString(target.FailureReason)
	now := s.d.Now().UTC()
	if outcome == model.AnomalyFailed {
		failed, state := failedResolved, stateFailed
		if _, err := q.SetRefundAttemptResult(ctx, store.SetRefundAttemptResultParams{ID: target.ID, State: &state, FailureReason: &failed, ClosedAt: &now}); err != nil {
			return reason, err
		}
		if _, err := s.recompute(ctx, q, id); err != nil {
			return reason, err
		}
		return reason, s.requestSettleWithSiblings(ctx, q, r.PaymentOrderID)
	}
	if target.ID != proof.key || proof.parent == "" || pay.ExternalPaymentID == nil || *pay.ExternalPaymentID != proof.parent {
		return "", errEvidenceChanged
	}
	if target.ExternalRefundID != nil && *target.ExternalRefundID != evidence {
		return "", errEvidenceChanged
	}
	state := stateRefunding
	if _, err := q.SetRefundAttemptResult(ctx, store.SetRefundAttemptResultParams{ID: target.ID, CalledAt: &now, ExternalRefundID: &evidence, State: &state}); err != nil {
		return "", conflictOrErr(err)
	}
	if _, err := s.recompute(ctx, q, id); err != nil {
		return "", err
	}
	if err := s.requestSettle(ctx, q, r.PaymentOrderID); err != nil {
		return "", err
	}
	return reason, enqueueRefundSync(ctx, s.d.Jobs, id)
}

func (s *Service) verifyMovementEvidence(ctx context.Context, q *store.Queries, callCtx context.Context, id uuid.UUID, evidence string) (evidenceProof, error) {
	m, err := q.MovementByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return evidenceProof{}, apperr.NotFound("找不到這筆移動")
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
		return evidenceProof{key: m.ID, reversals: reversals}, nil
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
	return evidenceProof{key: m.ID, parent: *target.ExternalID}, nil
}

var errReversalsMismatch = apperr.FailedPrecondition("provider 上這筆轉帳的撤回列表合計與轉帳已撤金額對不起來，不能結案成成功")

func (s *Service) resolveMovement(ctx context.Context, q *store.Queries, id uuid.UUID, outcome model.AnomalyOutcome, evidence string, proof evidenceProof) (string, error) {
	m, err := q.MovementByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.NotFound("找不到這筆移動")
	}
	if err != nil {
		return "", err
	}
	_, order, err := lockOrder(ctx, q, m.PaymentOrderID)
	if err != nil {
		return "", err
	}
	locked, err := q.LockMovement(ctx, id)
	if err != nil {
		return "", err
	}
	if locked.Status != string(model.MovementAnomaly) {
		return "", errNotAnomaly
	}
	reason := derefString(locked.FailureReason)
	now := s.d.Now().UTC()
	if outcome == model.AnomalyFailed {
		if _, err := q.ResolveMovementFailed(ctx, store.ResolveMovementFailedParams{ID: id, Now: now}); err != nil {
			return reason, err
		}
		return reason, s.requestSettleWithSiblings(ctx, q, m.PaymentOrderID)
	}
	if locked.ID != proof.key {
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
			return "", apperr.FailedPrecondition("收回金額超過目標轉帳的剩餘可撤金額")
		}
	}
	if _, err := q.ResolveMovementSucceeded(ctx, store.ResolveMovementSucceededParams{ID: id, ExternalID: &evidence, Now: now}); err != nil {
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
	ids := make([]string, len(reversals))
	for i, r := range reversals {
		ids[i] = r.ExternalID
	}
	known, err := q.ReversalExternalIDs(ctx, ids)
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
			ID: s.d.NewID(), PaymentOrderID: transfer.PaymentOrderID, TargetMovementID: &transfer.ID, Amount: r.Amount, Currency: transfer.Currency, ExternalID: &ext, Now: now,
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
		return "", apperr.InvalidInputOn([]string{"Note"}, "備註必填，且不得超過 255 個字元")
	}
	return note, nil
}

func trimOrderNo(orderNo string) string { return strings.TrimSpace(orderNo) }
