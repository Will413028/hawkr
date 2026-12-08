package outbox

import (
	"context"
	"fmt"
	"time"
)

type Row interface {
	OutboxID() int64
	OutboxAttemptCount() int
}

type Repository[T Row] interface {
	FetchPendingDue(ctx context.Context, now time.Time, limit int) ([]T, error)
	Claim(ctx context.Context, id int64, leaseUntil, claimableBefore time.Time) (int64, error)
	MarkDone(ctx context.Context, id int64, now time.Time) error
	MarkFailed(ctx context.Context, id int64, lastErr string, now time.Time) error
	UpdateAttempt(ctx context.Context, id int64, attemptCount int, nextAttemptAt time.Time, lastError string) error
}

type ProcessFunc[T Row] func(ctx context.Context, row T) (result any, err error)

type Hooks[T Row] struct {
	OnDone func(ctx context.Context, row T, result any)

	OnAttemptFailed func(ctx context.Context, row T, cause string, err error)

	OnTerminalFailed func(ctx context.Context, row T, newAttempt int, lastErr string, markFailedErr error)
}

type Config struct {
	MaxAttempts int

	BaseBackoff time.Duration

	MaxBackoff time.Duration

	FetchBatch int

	ClaimLease time.Duration
}

type Worker[T Row] struct {
	repo    Repository[T]
	process ProcessFunc[T]
	cfg     Config
	hooks   Hooks[T]
}

func New[T Row](repo Repository[T], process ProcessFunc[T], cfg Config, hooks Hooks[T]) *Worker[T] {
	return &Worker[T]{repo: repo, process: process, cfg: cfg, hooks: hooks}
}

func (w *Worker[T]) RunOnce(ctx context.Context) error {
	now := time.Now()
	rows, err := w.repo.FetchPendingDue(ctx, now, w.cfg.FetchBatch)
	if err != nil {
		return fmt.Errorf("fetch pending: %w", err)
	}
	for _, row := range rows {
		w.processRow(ctx, row, now)
	}
	return nil
}

func (w *Worker[T]) processRow(ctx context.Context, row T, tickNow time.Time) {
	claimed, err := w.repo.Claim(ctx, row.OutboxID(), time.Now().Add(w.cfg.ClaimLease), tickNow)
	if err != nil {
		w.fireAttemptFailed(ctx, row, "claim", err)
		return
	}
	if claimed == 0 {
		return
	}

	result, err := w.process(ctx, row)
	if err != nil {
		w.bumpAttempt(ctx, row, "process", err)
		return
	}

	if err := w.repo.MarkDone(ctx, row.OutboxID(), time.Now()); err != nil {
		w.bumpAttempt(ctx, row, "mark_done", err)
		return
	}
	if w.hooks.OnDone != nil {
		w.hooks.OnDone(ctx, row, result)
	}
}

func (w *Worker[T]) bumpAttempt(ctx context.Context, row T, cause string, causeErr error) {
	lastErr := causeErr.Error()
	if cause == "mark_done" {
		lastErr = "mark_done: " + lastErr
	}
	w.fireAttemptFailed(ctx, row, cause, causeErr)

	newAttempt := row.OutboxAttemptCount() + 1
	now := time.Now()

	if newAttempt >= w.cfg.MaxAttempts {
		markErr := w.repo.MarkFailed(ctx, row.OutboxID(), lastErr, now)
		if w.hooks.OnTerminalFailed != nil {
			w.hooks.OnTerminalFailed(ctx, row, newAttempt, lastErr, markErr)
		}
		return
	}

	delay := backoffFor(newAttempt, w.cfg.BaseBackoff, w.cfg.MaxBackoff)
	if err := w.repo.UpdateAttempt(ctx, row.OutboxID(), newAttempt, now.Add(delay), lastErr); err != nil {
		w.fireAttemptFailed(ctx, row, "update_attempt", err)
	}
}

func (w *Worker[T]) fireAttemptFailed(ctx context.Context, row T, cause string, err error) {
	if w.hooks.OnAttemptFailed != nil {
		w.hooks.OnAttemptFailed(ctx, row, cause, err)
	}
}

func backoffFor(attempt int, base, max time.Duration) time.Duration {
	d := base
	for i := 0; i < attempt; i++ {
		d *= 2
		if d >= max {
			return max
		}
	}
	return d
}
