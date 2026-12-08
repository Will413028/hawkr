package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres/gen"
)

type OperationRepository struct {
	baseRepo
}

func NewOperationRepository(pool *pgxpool.Pool) *OperationRepository {
	return &OperationRepository{baseRepo: baseRepo{pool: pool}}
}

var _ domain.OperationRepository = (*OperationRepository)(nil)

func (r *OperationRepository) FetchDue(ctx context.Context, now time.Time, limit int32) ([]domain.Operation, error) {
	rows, err := r.q(ctx).FetchDueInvoiceOperations(ctx, gen.FetchDueInvoiceOperationsParams{
		Now:      ts(now),
		RowLimit: limit,
	})
	if err != nil {
		return nil, err
	}
	return toOperations(rows), nil
}

func (r *OperationRepository) Claim(ctx context.Context, id int64, now, leaseUntil time.Time) (bool, error) {
	rows, err := r.q(ctx).ClaimInvoiceOperation(ctx, gen.ClaimInvoiceOperationParams{
		LeaseUntil:      ts(leaseUntil),
		Now:             ts(now),
		ID:              id,
		ClaimableBefore: ts(now),
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *OperationRepository) MarkDone(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceOperationDone(ctx, gen.MarkInvoiceOperationDoneParams{
		Now: tp(now),
		ID:  id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *OperationRepository) MarkFailed(ctx context.Context, id int64, lastError string, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceOperationFailed(ctx, gen.MarkInvoiceOperationFailedParams{
		LastError: sp(lastError),
		Now:       tp(now),
		ID:        id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *OperationRepository) UpdateAttempt(ctx context.Context, id int64, attemptCount int32, nextAttemptAt time.Time, lastError *string, now time.Time) error {
	return r.q(ctx).UpdateInvoiceOperationAttempt(ctx, gen.UpdateInvoiceOperationAttemptParams{
		AttemptCount:  attemptCount,
		NextAttemptAt: ts(nextAttemptAt),
		LastError:     lastError,
		Now:           ts(now),
		ID:            id,
	})
}

func (r *OperationRepository) FetchPendingRechecks(ctx context.Context, now time.Time, limit int32) ([]domain.Operation, error) {
	rows, err := r.q(ctx).FetchPendingInvoiceRechecks(ctx, gen.FetchPendingInvoiceRechecksParams{
		Now:      ts(now),
		RowLimit: limit,
	})
	if err != nil {
		return nil, err
	}
	return toOperations(rows), nil
}

func (r *OperationRepository) ClaimRecheck(ctx context.Context, id int64, now, leaseUntil time.Time) (bool, error) {
	rows, err := r.q(ctx).ClaimInvoiceRecheck(ctx, gen.ClaimInvoiceRecheckParams{
		LeaseUntil:      ts(leaseUntil),
		Now:             ts(now),
		ID:              id,
		ClaimableBefore: ts(now),
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *OperationRepository) MarkRecheckResolved(ctx context.Context, in domain.MarkRecheckResult) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceRecheckResolved(ctx, gen.MarkInvoiceRecheckResolvedParams{
		NextStatus:         in.NextStatus,
		NextAttemptAt:      ts(in.NextAttemptAt),
		ProviderCode:       in.ProviderCode,
		ProviderMessage:    in.ProviderMessage,
		CompletedAt:        in.CompletedAt,
		CancelEvidenceKind: in.CancelEvidenceKind,
		CancelConfirmedAt:  in.CancelConfirmedAt,
		Now:                ts(in.Now),
		ID:                 in.ID,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *OperationRepository) MarkRecheckUnresolved(ctx context.Context, in domain.MarkRecheckResult) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceRecheckUnresolved(ctx, gen.MarkInvoiceRecheckUnresolvedParams{
		NextStatus:      in.NextStatus,
		NextAttemptAt:   ts(in.NextAttemptAt),
		ProviderCode:    in.ProviderCode,
		ProviderMessage: in.ProviderMessage,
		LastError:       in.LastError,
		Now:             ts(in.Now),
		ID:              in.ID,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *OperationRepository) UpdateRecheckAttempt(ctx context.Context, in domain.UpdateRecheckAttempt) (bool, error) {
	rows, err := r.q(ctx).UpdateInvoiceRecheckAttempt(ctx, gen.UpdateInvoiceRecheckAttemptParams{
		NextStatus:      in.NextStatus,
		NextAttemptAt:   ts(in.NextAttemptAt),
		RecheckListPage: in.RecheckListPage,
		ProviderCode:    in.ProviderCode,
		ProviderMessage: in.ProviderMessage,
		Now:             ts(in.Now),
		ID:              in.ID,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *OperationRepository) ReleaseExpiredHolds(ctx context.Context, now time.Time) (int64, error) {
	return r.q(ctx).ReleaseExpiredInvoiceOperationHolds(ctx, ts(now))
}

func (r *OperationRepository) Hold(ctx context.Context, id int64, now, heldUntil time.Time) (bool, error) {
	rows, err := r.q(ctx).HoldInvoiceOperation(ctx, gen.HoldInvoiceOperationParams{
		HeldUntil: &heldUntil,
		Now:       ts(now),
		ID:        id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *OperationRepository) ReleaseHold(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).ReleaseInvoiceOperationHold(ctx, gen.ReleaseInvoiceOperationHoldParams{
		Now: ts(now),
		ID:  id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *OperationRepository) PromoteDueTriggers(ctx context.Context, now time.Time) (int64, error) {
	return r.q(ctx).PromoteDueInvoiceOperationTriggers(ctx, ts(now))
}

func (r *OperationRepository) PromoteSellerActionRequired(ctx context.Context, issuerID int64, now time.Time) (int64, error) {
	return r.q(ctx).PromoteSellerActionRequiredOperations(ctx,
		gen.PromoteSellerActionRequiredOperationsParams{Now: ts(now), IssuerID: issuerID})
}

func (r *OperationRepository) Create(ctx context.Context, in domain.NewOperation) (domain.Operation, bool, error) {
	row, err := r.q(ctx).InsertInvoiceOperation(ctx, gen.InsertInvoiceOperationParams{
		ID:                  in.ID,
		DocumentID:          in.DocumentID,
		AdjustmentID:        inp(in.AdjustmentID),
		OperationType:       in.OperationType,
		OperationKey:        in.OperationKey,
		ProviderRequestNo:   in.ProviderRequestNo,
		RequestSnapshotHash: in.RequestSnapshotHash,
		MaxAttempts:         in.MaxAttempts,
		NextAttemptAt:       ts(in.NextAttemptAt),
		StatutoryDeadlineAt: in.StatutoryDeadlineAt,
		Now:                 ts(in.Now),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Operation{}, false, nil
	}
	if err != nil {
		return domain.Operation{}, false, err
	}
	return toOperation(row), true, nil
}

func (r *OperationRepository) GetByID(ctx context.Context, id int64) (domain.Operation, error) {
	row, err := r.q(ctx).GetInvoiceOperationByID(ctx, id)
	if err != nil {
		return domain.Operation{}, notFound(err, bizcode.InvoiceJobNotFound)
	}
	return toOperation(row), nil
}

func (r *OperationRepository) GetByKey(ctx context.Context, operationKey string) (domain.Operation, error) {
	row, err := r.q(ctx).GetInvoiceOperationByKey(ctx, operationKey)
	if err != nil {
		return domain.Operation{}, notFound(err, bizcode.InvoiceJobNotFound)
	}
	return toOperation(row), nil
}

func (r *OperationRepository) Promote(ctx context.Context, id int64, nextStatus string, nextAttemptAt, now time.Time) (bool, error) {
	rows, err := r.q(ctx).PromoteCreatedInvoiceOperation(ctx, gen.PromoteCreatedInvoiceOperationParams{
		NextStatus:    nextStatus,
		NextAttemptAt: ts(nextAttemptAt),
		Now:           ts(now),
		ID:            id,
	})
	return rows > 0, err
}

func (r *OperationRepository) MarkWaitingConfirmation(ctx context.Context, in domain.MarkOperationUnknown) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceOperationWaitingConfirmation(ctx, gen.MarkInvoiceOperationWaitingConfirmationParams{
		Now:             ts(in.Now),
		NextAttemptAt:   ts(in.NextAttemptAt),
		ProviderCode:    snp(in.ProviderCode),
		ProviderMessage: snp(in.ProviderMessage),
		LastError:       snp(in.LastError),
		ID:              in.ID,
	})
	return rows > 0, err
}

func (r *OperationRepository) MarkRetryExhausted(ctx context.Context, id int64, lastError string, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceOperationRetryExhausted(ctx, gen.MarkInvoiceOperationRetryExhaustedParams{
		LastError: snp(lastError),
		Now:       tp(now),
		ID:        id,
	})
	return rows > 0, err
}

func (r *OperationRepository) MarkSellerActionRequired(ctx context.Context, in domain.MarkOperationProviderResult) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceOperationSellerActionRequired(ctx, gen.MarkInvoiceOperationSellerActionRequiredParams{
		ProviderCode:    snp(in.ProviderCode),
		ProviderMessage: snp(in.ProviderMessage),
		LastError:       snp(in.LastError),
		Now:             ts(in.Now),
		ID:              in.ID,
	})
	return rows > 0, err
}

func (r *OperationRepository) MarkFailedWithProviderResult(ctx context.Context, in domain.MarkOperationProviderResult) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceOperationFailedWithProviderResult(ctx,
		gen.MarkInvoiceOperationFailedWithProviderResultParams{
			LastError:       snp(in.LastError),
			ProviderCode:    snp(in.ProviderCode),
			ProviderMessage: snp(in.ProviderMessage),
			Now:             tp(in.Now),
			ID:              in.ID,
		})
	return rows > 0, err
}

func (r *OperationRepository) ConfirmCancel(ctx context.Context, in domain.ConfirmOperationCancel) (bool, error) {
	rows, err := r.q(ctx).ConfirmInvoiceOperationCancel(ctx, gen.ConfirmInvoiceOperationCancelParams{
		CancelConfirmedBy:       &in.ConfirmedBy,
		Now:                     tp(in.Now),
		CancelEvidenceKind:      &in.EvidenceKind,
		CancelEvidenceObjectKey: in.EvidenceObjectKey,
		ID:                      in.ID,
		ExpectedVersion:         in.ExpectedVersion,
	})
	return rows > 0, err
}

func (r *OperationRepository) ListByDocument(ctx context.Context, documentID int64) ([]domain.Operation, error) {
	rows, err := r.q(ctx).ListInvoiceOperationsByDocument(ctx, documentID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Operation, 0, len(rows))
	for _, row := range rows {
		out = append(out, toOperation(row))
	}
	return out, nil
}

func (r *OperationRepository) AdminRetryAfterFix(ctx context.Context, id, expectedVersion int64, requestSnapshotHash string, now time.Time) (bool, error) {
	rows, err := r.q(ctx).AdminRetryInvoiceOperationAfterFix(ctx, gen.AdminRetryInvoiceOperationAfterFixParams{
		RequestSnapshotHash: requestSnapshotHash,
		Now:                 ts(now),
		ID:                  id,
		ExpectedVersion:     expectedVersion,
	})
	return rows > 0, err
}

func (r *OperationRepository) AdminResetAttempts(ctx context.Context, id, expectedVersion int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).AdminResetInvoiceOperationAttempts(ctx, gen.AdminResetInvoiceOperationAttemptsParams{
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	return rows > 0, err
}

func (r *OperationRepository) RequestCancel(ctx context.Context, in domain.RequestOperationCancel) (bool, error) {
	rows, err := r.q(ctx).RequestInvoiceOperationCancel(ctx, gen.RequestInvoiceOperationCancelParams{
		CancelRequestedBy: &in.ActorAccountID,
		Now:               tp(in.Now),
		CancelReasonCode:  &in.ReasonCode,
		CancelReason:      snp(in.ReasonDetail),
		ID:                in.ID,
		ExpectedVersion:   in.ExpectedVersion,
	})
	return rows > 0, err
}

func (r *OperationRepository) MarkResolvedExternally(ctx context.Context, id, expectedVersion int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInvoiceOperationResolvedExternally(ctx, gen.MarkInvoiceOperationResolvedExternallyParams{
		Now:             tp(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	return rows > 0, err
}

func (r *OperationRepository) AllowManualProcess(ctx context.Context, id, expectedVersion, actorAccountID int64, now time.Time) (bool, error) {
	actor := actorAccountID
	rows, err := r.q(ctx).AllowInvoiceOperationManualProcess(ctx, gen.AllowInvoiceOperationManualProcessParams{
		Now:             ts(now),
		ID:              id,
		ActorAccountID:  &actor,
		ExpectedVersion: expectedVersion,
	})
	return rows > 0, err
}

func (r *OperationRepository) FailOpenForIssuer(ctx context.Context, in domain.FailOpenOperationsForIssuer) (int64, error) {
	return r.q(ctx).FailOpenInvoiceOperationsForIssuer(ctx, gen.FailOpenInvoiceOperationsForIssuerParams{
		CancelReasonCode: snp(in.CancelReasonCode),
		LastError:        snp(in.LastError),
		Now:              tp(in.Now),
		IssuerID:         in.IssuerID,
	})
}

func (r *OperationRepository) CountOpenForIssuer(ctx context.Context, issuerID int64) (int64, error) {
	return r.q(ctx).CountOpenInvoiceOperationsForIssuer(ctx, issuerID)
}

func (r *OperationRepository) CountCrossPeriodPending(ctx context.Context, now time.Time) (int64, error) {
	return r.q(ctx).CountCrossPeriodPending(ctx, ts(now))
}

func (r *OperationRepository) CancelBeforeIssue(ctx context.Context, id int64, reasonCode, reason string, now time.Time) (bool, error) {
	rows, err := r.q(ctx).CancelInvoiceOperationBeforeIssue(ctx, gen.CancelInvoiceOperationBeforeIssueParams{
		CancelReasonCode: &reasonCode,
		CancelReason:     nilIfBlank(reason),
		Now:              &now,
		ID:               id,
	})
	return rows > 0, err
}
