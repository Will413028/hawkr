package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres/gen"
)

type IdempotencyRepository struct{ baseRepo }

func NewIdempotencyRepository(pool *pgxpool.Pool) *IdempotencyRepository {
	return &IdempotencyRepository{baseRepo: baseRepo{pool: pool}}
}

var _ domain.IdempotencyRepository = (*IdempotencyRepository)(nil)

func (r *IdempotencyRepository) Claim(ctx context.Context, in domain.ClaimIdempotency) (domain.IdempotencyRecord, bool, error) {
	row, err := r.q(ctx).ClaimIdempotencyKey(ctx, gen.ClaimIdempotencyKeyParams{
		Scope:       in.Scope,
		ActorID:     in.ActorID,
		IdemKey:     in.Key,
		RequestHash: in.RequestHash,
		Now:         ts(in.Now),
	})
	if err != nil {
		return domain.IdempotencyRecord{}, false, err
	}
	rec := domain.IdempotencyRecord{
		Scope:       row.Scope,
		ActorID:     row.ActorID,
		Key:         row.IdemKey,
		RequestHash: row.RequestHash,
		ResultRef:   row.ResultRef,
	}
	return rec, row.Claimed, nil
}

func (r *IdempotencyRepository) SetResult(ctx context.Context, scope string, actorID int64, key string, resultRef int64) error {
	_, err := r.q(ctx).SetIdempotencyResult(ctx, gen.SetIdempotencyResultParams{
		ResultRef: &resultRef,
		Scope:     scope,
		ActorID:   actorID,
		IdemKey:   key,
	})
	return err
}
