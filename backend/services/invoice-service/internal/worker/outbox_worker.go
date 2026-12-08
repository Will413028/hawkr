package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/outbox"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/notifyrouting"
	"go.uber.org/zap"
)

type outboxRow struct{ ev domain.OutboxEvent }

func (r outboxRow) OutboxID() int64         { return r.ev.ID }
func (r outboxRow) OutboxAttemptCount() int { return int(r.ev.AttemptCount) }

type RawPublisher interface {
	PublishRaw(ctx context.Context, exchange, routingKey string, body []byte) error
}

type SellerAccountResolver interface {
	ResolveSellerAccountID(ctx context.Context, storeID int64) (int64, error)
}

type UnresolvedSellerAccountResolver struct{}

func (UnresolvedSellerAccountResolver) ResolveSellerAccountID(context.Context, int64) (int64, error) {
	return 0, fmt.Errorf("invoice: seller account resolver is not wired yet (see 58 §6.2)")
}

type outboxRepo struct {
	repo         domain.OutboxRepository
	parkInterval time.Duration
	log          *zap.Logger
}

var _ outbox.Repository[outboxRow] = (*outboxRepo)(nil)

func (r *outboxRepo) FetchPendingDue(ctx context.Context, now time.Time, limit int) ([]outboxRow, error) {
	evs, err := r.repo.FetchPending(ctx, now, int32(limit)) //nolint:gosec // limit 來自 config
	if err != nil {
		return nil, err
	}
	rows := make([]outboxRow, 0, len(evs))
	for _, ev := range evs {
		rows = append(rows, outboxRow{ev: ev})
	}
	return rows, nil
}

func (r *outboxRepo) Claim(ctx context.Context, id int64, leaseUntil, claimableBefore time.Time) (int64, error) {
	ok, err := r.repo.Claim(ctx, id, leaseUntil, claimableBefore)
	if err != nil || !ok {
		return 0, err
	}
	return 1, nil
}

func (r *outboxRepo) MarkDone(ctx context.Context, id int64, now time.Time) error {
	return r.repo.MarkDone(ctx, id, now)
}

func (r *outboxRepo) MarkFailed(ctx context.Context, id int64, lastErr string, now time.Time) error {
	parked, err := r.repo.Park(ctx, id, now.Add(r.parkInterval), lastErr)
	if err != nil {
		return err
	}
	if !parked {
		r.log.Warn("invoice.ob.park_skipped_row_not_pending", zap.Int64("outbox_id", id))
	}
	return nil
}

func (r *outboxRepo) UpdateAttempt(ctx context.Context, id int64, attemptCount int, nextAttemptAt time.Time, lastError string) error {
	var le *string
	if lastError != "" {
		le = &lastError
	}
	return r.repo.UpdateAttempt(ctx, id, int32(attemptCount), nextAttemptAt, le) //nolint:gosec // attemptCount 上界是 MaxAttempts
}

type OutboxWorker struct {
	w        *outbox.Worker[outboxRow]
	pub      RawPublisher
	sellers  SellerAccountResolver
	log      *zap.Logger
	obs      *outbox.Metrics
	monitorR outbox.MonitorRepo
}

func NewOutboxWorker(
	repo domain.OutboxRepository,
	pub RawPublisher,
	sellers SellerAccountResolver,
	cfg outbox.Config,
	parkInterval time.Duration,
	obs *outbox.Metrics,
	log *zap.Logger,
) *OutboxWorker {
	l := orNopLogger(log)
	ow := &OutboxWorker{pub: pub, sellers: sellers, log: l, obs: obs, monitorR: &outboxMonitor{repo: repo}}
	ow.w = outbox.New[outboxRow](
		&outboxRepo{repo: repo, parkInterval: parkInterval, log: l},
		ow.process, cfg, outbox.Hooks[outboxRow]{
			OnAttemptFailed: func(_ context.Context, row outboxRow, cause string, err error) {
				obs.AttemptFailedTotal(cause).Inc()
				l.Error("invoice.ob.attempt_failed",
					zap.Int64("outbox_id", row.ev.ID), zap.String("routing_key", row.ev.RoutingKey),
					zap.String("cause", cause), zap.Error(err))
			},
			OnTerminalFailed: func(_ context.Context, row outboxRow, attempt int, lastErr string, markErr error) {
				if markErr == nil {
					obs.FailedTotal().Inc()
				}
				l.Error("invoice.ob.parked",
					zap.Int64("outbox_id", row.ev.ID), zap.String("routing_key", row.ev.RoutingKey),
					zap.Int("attempt", attempt), zap.String("last_error", lastErr), zap.Error(markErr))
			},
		})
	return ow
}

func (w *OutboxWorker) RunOnce(ctx context.Context) error { return w.w.RunOnce(ctx) }

func (w *OutboxWorker) RefreshMetrics(ctx context.Context) error {
	return w.obs.Refresh(ctx, w.monitorR, time.Now().UTC())
}

func (w *OutboxWorker) process(ctx context.Context, row outboxRow) (any, error) {
	body, err := w.withNotifyRouting(ctx, row.ev)
	if err != nil {
		return nil, err
	}
	if err := w.pub.PublishRaw(ctx, row.ev.Exchange, row.ev.RoutingKey, body); err != nil {
		return nil, fmt.Errorf("publish %s/%s: %w", row.ev.Exchange, row.ev.RoutingKey, err)
	}
	w.log.Info("invoice.ob.published",
		zap.Int64("outbox_id", row.ev.ID),
		zap.String("exchange", row.ev.Exchange),
		zap.String("routing_key", row.ev.RoutingKey),
		zap.String("event_type", row.ev.EventType))
	return row.ev.RoutingKey, nil
}

func (w *OutboxWorker) withNotifyRouting(ctx context.Context, ev domain.OutboxEvent) ([]byte, error) {
	body, err := notifyrouting.Apply(ctx, ev.Payload, w.sellers, w.log.With(zap.Int64("outbox_id", ev.ID)))
	if err != nil {
		return nil, fmt.Errorf("outbox %d: %w", ev.ID, err)
	}
	return body, nil
}

type outboxMonitor struct{ repo domain.OutboxRepository }

func (m *outboxMonitor) CountPending(ctx context.Context) (int, error) {
	n, err := m.repo.CountPending(ctx)
	return int(n), err
}

func (m *outboxMonitor) OldestPendingAge(ctx context.Context, now time.Time) (time.Duration, bool, error) {
	oldest, err := m.repo.OldestPendingCreatedAt(ctx)
	if err != nil || oldest == nil {
		return 0, false, err
	}
	return now.Sub(*oldest), true, nil
}

func (m *outboxMonitor) DeleteDoneBefore(ctx context.Context, cutoff time.Time, limit int) (int, error) {
	n, err := m.repo.DeleteDoneBefore(ctx, cutoff, int32(limit)) //nolint:gosec // limit 是常數
	return int(n), err
}
