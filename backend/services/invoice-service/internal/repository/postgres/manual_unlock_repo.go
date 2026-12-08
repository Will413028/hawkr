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

type ManualUnlockRepository struct {
	baseRepo
}

func NewManualUnlockRepository(pool *pgxpool.Pool) *ManualUnlockRepository {
	return &ManualUnlockRepository{baseRepo: baseRepo{pool: pool}}
}

var _ domain.ManualUnlockRepository = (*ManualUnlockRepository)(nil)

func (r *ManualUnlockRepository) ExpireStale(ctx context.Context, operationID int64, now time.Time) (int64, error) {
	return r.q(ctx).ExpireStaleManualUnlocks(ctx, gen.ExpireStaleManualUnlocksParams{
		OperationID: operationID,
		Now:         ts(now),
	})
}

func (r *ManualUnlockRepository) Create(ctx context.Context, in domain.NewManualUnlock) (domain.ManualUnlock, bool, error) {
	row, err := r.q(ctx).InsertManualUnlock(ctx, gen.InsertManualUnlockParams{
		ID:                      in.ID,
		OperationID:             in.OperationID,
		RequestedByAccountID:    in.RequestedByAccountID,
		RequestReason:           in.RequestReason,
		ProviderCheckEvidence:   in.ProviderCheckEvidence,
		ProviderCheckedAt:       ts(in.ProviderCheckedAt),
		Now:                     ts(in.Now),
		ExpiresAt:               ts(in.ExpiresAt),
		CancelEvidenceKind:      in.CancelEvidenceKind,
		CancelEvidenceObjectKey: in.CancelEvidenceObjectKey,
	})
	if err != nil {
		if isUniqueViolation(err) {
			return domain.ManualUnlock{}, true, nil
		}
		return domain.ManualUnlock{}, false, err
	}
	return toManualUnlock(row), false, nil
}

func (r *ManualUnlockRepository) GetByID(ctx context.Context, id int64) (domain.ManualUnlock, error) {
	row, err := r.q(ctx).GetManualUnlockByID(ctx, id)
	if err != nil {
		return domain.ManualUnlock{}, notFound(err, bizcode.InvoiceJobNotFound)
	}
	return toManualUnlock(row), nil
}

func (r *ManualUnlockRepository) GetOpen(ctx context.Context, operationID int64, now time.Time) (domain.ManualUnlock, bool, error) {
	row, err := r.q(ctx).GetOpenManualUnlockByOperation(ctx, gen.GetOpenManualUnlockByOperationParams{
		OperationID: operationID,
		Now:         ts(now),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ManualUnlock{}, false, nil
	}
	if err != nil {
		return domain.ManualUnlock{}, false, err
	}
	return toManualUnlock(row), true, nil
}

func (r *ManualUnlockRepository) GetLatest(ctx context.Context, operationID int64) (domain.ManualUnlock, bool, error) {
	row, err := r.q(ctx).GetLatestManualUnlockByOperation(ctx, operationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ManualUnlock{}, false, nil
	}
	if err != nil {
		return domain.ManualUnlock{}, false, err
	}
	return toManualUnlock(row), true, nil
}

func (r *ManualUnlockRepository) Decide(ctx context.Context, in domain.DecideManualUnlock) (bool, error) {
	approver := in.ApprovedByAccountID
	now := in.Now
	rows, err := r.q(ctx).DecideManualUnlock(ctx, gen.DecideManualUnlockParams{
		NextStatus:          in.NextStatus,
		ApprovedByAccountID: &approver,
		DecisionReason:      nilIfBlank(in.DecisionReason),
		Now:                 &now,
		ID:                  in.ID,
		OperationID:         in.OperationID,
		ExpectedVersion:     in.ExpectedVersion,
	})
	return rows > 0, err
}

func toManualUnlock(row gen.InvoiceManualUnlock) domain.ManualUnlock {
	return domain.ManualUnlock{
		ID:                      row.ID,
		OperationID:             row.OperationID,
		Status:                  row.Status,
		RequestedByAccountID:    row.RequestedByAccountID,
		RequestReason:           row.RequestReason,
		ProviderCheckEvidence:   row.ProviderCheckEvidence,
		ProviderCheckedAt:       row.ProviderCheckedAt.Time,
		RequestedAt:             row.RequestedAt.Time,
		ExpiresAt:               row.ExpiresAt.Time,
		CancelEvidenceKind:      row.CancelEvidenceKind,
		CancelEvidenceObjectKey: row.CancelEvidenceObjectKey,
		ApprovedByAccountID:     row.ApprovedByAccountID,
		DecisionReason:          row.DecisionReason,
		DecidedAt:               row.DecidedAt,
		Version:                 row.Version,
	}
}
