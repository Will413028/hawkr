package worker

import (
	"context"
	"fmt"
	"sort"
	"time"

	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"github.com/Will413028/hawkr/go-pkg/outbox"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"go.uber.org/zap"
)

type inboxRow struct{ ev domain.InboxEvent }

func (r inboxRow) OutboxID() int64         { return r.ev.ID }
func (r inboxRow) OutboxAttemptCount() int { return int(r.ev.AttemptCount) }

type InboxOrderPaidReprocessor interface {
	ReprocessFromInbox(ctx context.Context, ev domain.InboxEvent) error
}

type InboxRefundReprocessor interface {
	ReprocessFromInbox(ctx context.Context, ev domain.InboxEvent) error
}

type deadlineInboxRepo struct {
	repo         domain.InboxRepository
	parkInterval time.Duration
	log          *zap.Logger
}

var _ outbox.Repository[inboxRow] = (*deadlineInboxRepo)(nil)

func (r *deadlineInboxRepo) FetchPendingDue(ctx context.Context, now time.Time, limit int) ([]inboxRow, error) {
	paid, err := r.repo.FetchDueByType(ctx, string(pkgmq.EventTypeOrderPaid), now, int32(limit)) //nolint:gosec // limit 是常數
	if err != nil {
		return nil, err
	}
	refunds, err := r.repo.FetchDueActionableByType(ctx, string(pkgmq.EventTypeOrderRefundFinalized), now, int32(limit)) //nolint:gosec // limit 是常數
	if err != nil {
		return nil, err
	}

	evs := make([]domain.InboxEvent, 0, len(paid)+len(refunds))
	evs = append(evs, paid...)
	evs = append(evs, refunds...)
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].NextAttemptAt.Before(evs[j].NextAttemptAt) })
	if len(evs) > limit {
		evs = evs[:limit]
	}

	rows := make([]inboxRow, 0, len(evs))
	for _, ev := range evs {
		rows = append(rows, inboxRow{ev: ev})
	}
	return rows, nil
}

func (r *deadlineInboxRepo) Claim(ctx context.Context, id int64, leaseUntil, claimableBefore time.Time) (int64, error) {
	ok, err := r.repo.Claim(ctx, id, leaseUntil, claimableBefore)
	if err != nil || !ok {
		return 0, err
	}
	return 1, nil
}

func (r *deadlineInboxRepo) MarkDone(ctx context.Context, id int64, now time.Time) error {
	ok, err := r.repo.MarkProcessed(ctx, id, now)
	if err != nil {
		return err
	}
	if !ok {
		r.log.Info("invoice.dl.inbox_already_marked", zap.Int64("inbox_id", id))
	}
	return nil
}

func (r *deadlineInboxRepo) MarkFailed(ctx context.Context, id int64, lastErr string, now time.Time) error {
	_, err := r.repo.MarkFailed(ctx, id, lastErr, now.Add(r.parkInterval))
	return err
}

func (r *deadlineInboxRepo) UpdateAttempt(ctx context.Context, id int64, attemptCount int, nextAttemptAt time.Time, lastError string) error {
	var le *string
	if lastError != "" {
		le = &lastError
	}
	_, err := r.repo.UpdateAttempt(ctx, id, int32(attemptCount), nextAttemptAt, le) //nolint:gosec // attemptCount 上界是 MaxAttempts
	return err
}

type DeadlineWorker struct {
	w         *outbox.Worker[inboxRow]
	uc        InboxOrderPaidReprocessor
	refund    InboxRefundReprocessor
	log       *zap.Logger
	obs       *outbox.Metrics
	overdue   OverdueComplaintSweeper
	statutory StatutoryDeadlineSweeper
}

func (w *DeadlineWorker) WithStatutorySweeper(s StatutoryDeadlineSweeper) *DeadlineWorker {
	w.statutory = s
	return w
}

type OverdueComplaintSweeper interface {
	SweepOverdueComplaints(ctx context.Context, now time.Time) (int, error)

	EscalateOverdueComplaints(ctx context.Context, now time.Time) (int, error)

	ResolveExpiredBuyerReviews(ctx context.Context, now time.Time) (int, error)
}

type StatutoryDeadlineSweeper interface {
	SweepOverdueStatutoryDeadlines(ctx context.Context, now time.Time) (int, error)
}

func NewDeadlineWorker(
	repo domain.InboxRepository,
	uc InboxOrderPaidReprocessor,
	refund InboxRefundReprocessor,
	cfg outbox.Config,
	parkInterval time.Duration,
	overdue OverdueComplaintSweeper,
	obs *outbox.Metrics,
	log *zap.Logger,
) *DeadlineWorker {
	l := orNopLogger(log)
	dw := &DeadlineWorker{uc: uc, refund: refund, log: l, obs: obs, overdue: overdue}
	dw.w = outbox.New[inboxRow](
		&deadlineInboxRepo{repo: repo, parkInterval: parkInterval, log: l},
		dw.process, cfg, outbox.Hooks[inboxRow]{
			OnAttemptFailed: func(_ context.Context, row inboxRow, cause string, err error) {
				obs.AttemptFailedTotal(cause).Inc()
				l.Error("invoice.dl.attempt_failed",
					zap.Int64("inbox_id", row.ev.ID),
					zap.String("event_type", row.ev.EventType),
					zap.Stringp("order_no", row.ev.AggregateRef),
					zap.String("cause", cause), zap.Error(err))
			},
			OnTerminalFailed: func(_ context.Context, row inboxRow, attempt int, lastErr string, markErr error) {
				if markErr == nil {
					obs.FailedTotal().Inc()
				}
				l.Error("invoice.dl.parked",
					zap.Int64("inbox_id", row.ev.ID),
					zap.Stringp("order_no", row.ev.AggregateRef),
					zap.Int("attempt", attempt),
					zap.String("last_error", lastErr), zap.Error(markErr))
			},
		})
	return dw
}

func (w *DeadlineWorker) RunOnce(ctx context.Context) error {
	inboxErr := w.w.RunOnce(ctx)

	var sweepErr error
	if w.overdue != nil {
		n, err := w.overdue.SweepOverdueComplaints(ctx, time.Now().UTC())
		switch {
		case err != nil:
			w.log.Error("invoice.dl.overdue_sweep_failed", zap.Error(err))
			sweepErr = err
		case n > 0:
			w.log.Info("invoice.dl.overdue_swept", zap.Int("count", n))
		}

		m, eerr := w.overdue.EscalateOverdueComplaints(ctx, time.Now().UTC())
		switch {
		case eerr != nil:
			w.log.Error("invoice.dl.overdue_escalate_failed", zap.Error(eerr))
			if sweepErr == nil {
				sweepErr = eerr
			}
		case m > 0:
			w.log.Info("invoice.dl.overdue_escalated", zap.Int("count", m))
		}

		k, rerr := w.overdue.ResolveExpiredBuyerReviews(ctx, time.Now().UTC())
		switch {
		case rerr != nil:
			w.log.Error("invoice.dl.buyer_review_resolve_failed", zap.Error(rerr))
			if sweepErr == nil {
				sweepErr = rerr
			}
		case k > 0:
			w.log.Info("invoice.dl.buyer_reviews_resolved", zap.Int("count", k))
		}
	}

	if w.statutory != nil {
		n, serr := w.statutory.SweepOverdueStatutoryDeadlines(ctx, time.Now().UTC())
		switch {
		case serr != nil:
			w.log.Error("invoice.dl.statutory_sweep_failed", zap.Error(serr))
			if sweepErr == nil {
				sweepErr = serr
			}
		case n > 0:
			w.log.Info("invoice.dl.statutory_overdue_swept", zap.Int("count", n))
		}
	}

	if inboxErr != nil {
		return inboxErr
	}
	return sweepErr
}

func (w *DeadlineWorker) process(ctx context.Context, row inboxRow) (any, error) {
	switch row.ev.EventType {
	case string(pkgmq.EventTypeOrderPaid):
		if err := w.uc.ReprocessFromInbox(ctx, row.ev); err != nil {
			return nil, err
		}
	case string(pkgmq.EventTypeOrderRefundFinalized):
		if err := w.refund.ReprocessFromInbox(ctx, row.ev); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("invoice: dl has no reprocessor for event_type=%s (inbox_id=%d)",
			row.ev.EventType, row.ev.ID)
	}
	return row.ev.EventType, nil
}
