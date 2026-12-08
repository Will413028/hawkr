package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres/gen"
)

type InboxRepository struct {
	baseRepo
}

func NewInboxRepository(pool *pgxpool.Pool) *InboxRepository {
	return &InboxRepository{baseRepo: baseRepo{pool: pool}}
}

var _ domain.InboxRepository = (*InboxRepository)(nil)

func (r *InboxRepository) Insert(ctx context.Context, in domain.NewInboxEvent) (int64, bool, error) {
	rows, err := r.q(ctx).InsertInboxEvent(ctx, gen.InsertInboxEventParams{
		EventID:          in.EventID,
		EventType:        in.EventType,
		RoutingKey:       in.RoutingKey,
		Exchange:         in.Exchange,
		BusinessDedupKey: in.BusinessDedupKey,
		AggregateRef:     in.AggregateRef,
		Payload:          in.Payload,
		Status:           in.Status,
		DeferredUntil:    in.DeferredUntil,
		NextAttemptAt:    ts(in.NextAttemptAt),
		OccurredAt:       ts(in.OccurredAt),
		Now:              ts(in.Now),
	})
	if err != nil {
		return 0, false, err
	}
	if len(rows) == 0 {
		return 0, false, nil
	}
	return rows[0], true, nil
}

func (r *InboxRepository) FetchDue(ctx context.Context, now time.Time, limit int32) ([]domain.InboxEvent, error) {
	rows, err := r.q(ctx).FetchDueInboxEvents(ctx, gen.FetchDueInboxEventsParams{
		Now:      ts(now),
		RowLimit: limit,
	})
	if err != nil {
		return nil, err
	}
	return toInboxEvents(rows), nil
}

func (r *InboxRepository) FetchDueByType(ctx context.Context, eventType string, now time.Time, limit int32) ([]domain.InboxEvent, error) {
	rows, err := r.q(ctx).FetchDueInboxEventsByType(ctx, gen.FetchDueInboxEventsByTypeParams{
		EventType: eventType,
		Now:       ts(now),
		RowLimit:  limit,
	})
	if err != nil {
		return nil, err
	}
	return toInboxEvents(rows), nil
}

func (r *InboxRepository) FetchDueActionableByType(
	ctx context.Context, eventType string, now time.Time, limit int32,
) ([]domain.InboxEvent, error) {
	rows, err := r.q(ctx).FetchDueActionableInboxEventsByType(ctx, gen.FetchDueActionableInboxEventsByTypeParams{
		EventType: eventType,
		Now:       ts(now),
		RowLimit:  limit,
	})
	if err != nil {
		return nil, err
	}
	return toInboxEvents(rows), nil
}

func (r *InboxRepository) UpdateAttempt(ctx context.Context, id int64, attemptCount int32, nextAttemptAt time.Time, lastError *string) (bool, error) {
	rows, err := r.q(ctx).UpdateInboxEventAttempt(ctx, gen.UpdateInboxEventAttemptParams{
		AttemptCount:  attemptCount,
		NextAttemptAt: ts(nextAttemptAt),
		LastError:     lastError,
		ID:            id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *InboxRepository) Claim(ctx context.Context, id int64, leaseUntil, claimableBefore time.Time) (bool, error) {
	rows, err := r.q(ctx).ClaimInboxEvent(ctx, gen.ClaimInboxEventParams{
		LeaseUntil:      ts(leaseUntil),
		ID:              id,
		ClaimableBefore: ts(claimableBefore),
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *InboxRepository) MarkProcessed(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInboxEventProcessed(ctx, gen.MarkInboxEventProcessedParams{
		Now: tp(now),
		ID:  id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *InboxRepository) MarkSkipped(ctx context.Context, id int64, disposition, reason string, now time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInboxEventSkipped(ctx, gen.MarkInboxEventSkippedParams{
		Disposition:       sp(disposition),
		DispositionReason: sp(reason),
		Now:               tp(now),
		ID:                id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *InboxRepository) MarkDeferred(ctx context.Context, id int64, deferredUntil time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInboxEventDeferred(ctx, gen.MarkInboxEventDeferredParams{
		DeferredUntil: tp(deferredUntil),
		ID:            id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *InboxRepository) MarkFailed(ctx context.Context, id int64, lastError string, nextAttemptAt time.Time) (bool, error) {
	rows, err := r.q(ctx).MarkInboxEventFailed(ctx, gen.MarkInboxEventFailedParams{
		LastError:     sp(lastError),
		NextAttemptAt: ts(nextAttemptAt),
		ID:            id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *InboxRepository) ListDeferredByAggregateRef(ctx context.Context, aggregateRef string) ([]domain.InboxEvent, error) {
	rows, err := r.q(ctx).ListDeferredInboxEventsByAggregateRef(ctx, sp(aggregateRef))
	if err != nil {
		return nil, err
	}
	return toInboxEvents(rows), nil
}

func (r *InboxRepository) CountStaleDeferred(ctx context.Context, cutoff time.Time) (int64, error) {
	return r.q(ctx).CountStaleDeferredInboxEvents(ctx, ts(cutoff))
}

func (r *InboxRepository) PurgeProcessedPayloads(ctx context.Context, now, cutoff time.Time, limit int32) (int64, error) {
	return r.q(ctx).PurgeProcessedInboxPayloads(ctx, gen.PurgeProcessedInboxPayloadsParams{
		Now:      tp(now),
		Cutoff:   tp(cutoff),
		RowLimit: limit,
	})
}
