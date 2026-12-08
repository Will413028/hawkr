package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres/gen"
)

type OutboxRepository struct {
	baseRepo
}

func NewOutboxRepository(pool *pgxpool.Pool) *OutboxRepository {
	return &OutboxRepository{baseRepo: baseRepo{pool: pool}}
}

var _ domain.OutboxRepository = (*OutboxRepository)(nil)

func (r *OutboxRepository) Insert(ctx context.Context, in domain.NewOutboxEvent) (domain.OutboxEvent, error) {
	row, err := r.q(ctx).InsertInvoiceOutboxEvent(ctx, gen.InsertInvoiceOutboxEventParams{
		AggregateType: in.AggregateType,
		AggregateID:   in.AggregateID,
		EventType:     in.EventType,
		Exchange:      in.Exchange,
		RoutingKey:    in.RoutingKey,
		Payload:       in.Payload,
		NextAttemptAt: ts(in.NextAttemptAt),
		Now:           ts(in.Now),
	})
	if err != nil {
		return domain.OutboxEvent{}, err
	}
	return toOutboxEvent(row), nil
}

func (r *OutboxRepository) FetchPending(ctx context.Context, now time.Time, limit int32) ([]domain.OutboxEvent, error) {
	rows, err := r.q(ctx).FetchPendingInvoiceOutboxEvents(ctx, gen.FetchPendingInvoiceOutboxEventsParams{
		Now:      ts(now),
		RowLimit: limit,
	})
	if err != nil {
		return nil, err
	}
	return toOutboxEvents(rows), nil
}

func (r *OutboxRepository) Claim(ctx context.Context, id int64, leaseUntil, claimableBefore time.Time) (bool, error) {
	rows, err := r.q(ctx).ClaimInvoiceOutboxEvents(ctx, gen.ClaimInvoiceOutboxEventsParams{
		LeaseUntil:      ts(leaseUntil),
		ID:              id,
		ClaimableBefore: ts(claimableBefore),
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *OutboxRepository) MarkDone(ctx context.Context, id int64, now time.Time) error {
	return r.q(ctx).MarkDoneInvoiceOutboxEvents(ctx, gen.MarkDoneInvoiceOutboxEventsParams{
		Now: tp(now),
		ID:  id,
	})
}

func (r *OutboxRepository) Park(ctx context.Context, id int64, parkUntil time.Time, lastError string) (bool, error) {
	rows, err := r.q(ctx).ParkInvoiceOutboxEvents(ctx, gen.ParkInvoiceOutboxEventsParams{
		ParkUntil: ts(parkUntil),
		LastError: sp(lastError),
		ID:        id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *OutboxRepository) UpdateAttempt(ctx context.Context, id int64, attemptCount int32, nextAttemptAt time.Time, lastError *string) error {
	return r.q(ctx).UpdateAttemptInvoiceOutboxEvents(ctx, gen.UpdateAttemptInvoiceOutboxEventsParams{
		AttemptCount:  attemptCount,
		NextAttemptAt: ts(nextAttemptAt),
		LastError:     lastError,
		ID:            id,
	})
}

func (r *OutboxRepository) CountPending(ctx context.Context) (int64, error) {
	return r.q(ctx).CountPendingInvoiceOutboxEvents(ctx)
}

func (r *OutboxRepository) OldestPendingCreatedAt(ctx context.Context) (*time.Time, error) {
	v, err := r.q(ctx).OldestPendingInvoiceOutboxEventsCreatedAt(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !v.Valid {
		return nil, nil
	}
	t := v.Time
	return &t, nil
}

func (r *OutboxRepository) DeleteDoneBefore(ctx context.Context, cutoff time.Time, limit int32) (int64, error) {
	return r.q(ctx).DeleteDoneInvoiceOutboxEventsBefore(ctx, gen.DeleteDoneInvoiceOutboxEventsBeforeParams{
		Cutoff:   tp(cutoff),
		RowLimit: limit,
	})
}
