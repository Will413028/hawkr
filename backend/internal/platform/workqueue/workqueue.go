package workqueue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"
)

type Item[K comparable] struct {
	Key      K
	Seq      int64
	Attempts int32
}

type Claim struct {
	Now        time.Time
	LeaseUntil time.Time
	Token      uuid.UUID
	Max        int32
}

type Failure struct {
	Token    uuid.UUID
	DueAt    time.Time
	Message  string
	FailedAt *time.Time
}

type Store[K comparable] interface {
	Claim(ctx context.Context, c Claim) ([]Item[K], error)
	Start(ctx context.Context, it Item[K], token uuid.UUID) (int64, error)
	Finish(ctx context.Context, it Item[K], token uuid.UUID) (int64, error)
	Rearm(ctx context.Context, it Item[K], token uuid.UUID, dueAt time.Time) (int64, error)
	Fail(ctx context.Context, it Item[K], f Failure) (int64, error)
}

type Tx interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type Config struct {
	Name        string
	Interval    time.Duration
	Lease       time.Duration
	MaxRun      time.Duration
	ItemTimeout time.Duration
	BatchSize   int32
	MaxAttempts int32
	BackoffBase time.Duration
	BackoffMax  time.Duration
	StopMargin  time.Duration
	FailTimeout time.Duration
	RerunDelay  time.Duration
}

func (c Config) validate() error {
	switch {
	case c.Name == "":
		return errors.New("name is required")
	case c.Interval <= 0 || c.BatchSize <= 0 || c.MaxAttempts <= 0:
		return errors.New("interval, batch size and max attempts must be positive")
	case c.BackoffBase <= 0 || c.BackoffMax < c.BackoffBase:
		return errors.New("backoff base must be positive and not above backoff max")
	case c.StopMargin < 0 || c.FailTimeout <= 0 || c.RerunDelay < 0:
		return errors.New("stop margin and rerun delay must not be negative and fail timeout must be positive")
	case c.MaxRun <= 0 || c.Lease <= c.MaxRun:
		return errors.New("lease must be longer than max run")
	case c.ItemTimeout <= 0 || c.ItemTimeout >= c.Lease:
		return errors.New("item timeout must be positive and shorter than the lease")
	}
	return nil
}

func (c Config) Backoff(attempts int32) time.Duration {
	d := c.BackoffBase
	for i := int32(1); i < attempts && d < c.BackoffMax; i++ {
		d *= 2
	}
	return min(d, c.BackoffMax)
}

type Deps[K comparable] struct {
	Store  Store[K]
	Tx     Tx
	Now    func() time.Time
	NewID  func() uuid.UUID
	Logger *slog.Logger
}

type Queue[K comparable] struct {
	cfg Config
	d   Deps[K]
}

func New[K comparable](cfg Config, d Deps[K]) *Queue[K] {
	if err := cfg.validate(); err != nil {
		panic(fmt.Sprintf("workqueue %q: %v", cfg.Name, err))
	}
	if d.Store == nil || d.Now == nil || d.NewID == nil || d.Logger == nil {
		panic(fmt.Sprintf("workqueue %q: Store, Now, NewID and Logger are required", cfg.Name))
	}
	return &Queue[K]{cfg: cfg, d: d}
}

var errClaimLost = errors.New("租約已被接手")

func (q *Queue[K]) Config() Config { return q.cfg }

func (q *Queue[K]) Drain(ctx context.Context, handle func(ctx context.Context, it Item[K]) error) error {
	var errs []error
	for !q.stopping(ctx) {
		now := q.d.Now()
		token := q.d.NewID()
		items, err := q.d.Store.Claim(ctx, Claim{Now: now, LeaseUntil: now.Add(q.cfg.Lease), Token: token, Max: q.cfg.BatchSize})
		if err != nil {
			errs = append(errs, fmt.Errorf("%s：認領：%w", q.cfg.Name, err))
			break
		}
		if len(items) == 0 {
			break
		}
		for i, it := range items {
			if q.stopping(ctx) {
				errs = append(errs, q.release(ctx, items[i:], token)...)
				break
			}
			if err := q.process(ctx, it, token, handle); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func (q *Queue[K]) stopping(ctx context.Context) bool {
	if ctx.Err() != nil {
		return true
	}
	dl, ok := ctx.Deadline()
	return ok && dl.Sub(q.d.Now()) < q.cfg.ItemTimeout+q.cfg.StopMargin
}

func (q *Queue[K]) process(parent context.Context, it Item[K], token uuid.UUID, handle func(ctx context.Context, it Item[K]) error) error {
	n, err := q.d.Store.Start(parent, it, token)
	if err != nil {
		if parent.Err() != nil {
			return errors.Join(q.release(parent, []Item[K]{it}, token)...)
		}
		return fmt.Errorf("%s：開始處理：%w", q.cfg.Name, err)
	}
	if n == 0 {
		q.d.Logger.WarnContext(parent, "workqueue.lease_lost_skipped", "queue", q.cfg.Name, "item_key", it.Key)
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, q.cfg.ItemTimeout)
	defer cancel()
	run := func(ctx context.Context) error {
		if err := handle(ctx, it); err != nil {
			return err
		}
		return q.settle(ctx, it, token)
	}
	if q.d.Tx != nil {
		err = q.d.Tx.InTx(ctx, run)
	} else {
		err = run(ctx)
	}
	if err == nil {
		return nil
	}
	if errors.Is(err, errClaimLost) {
		q.d.Logger.WarnContext(parent, "workqueue.lease_lost_released", "queue", q.cfg.Name, "item_key", it.Key)
		return nil
	}
	if parent.Err() != nil {
		return errors.Join(q.release(parent, []Item[K]{it}, token)...)
	}
	return q.fail(parent, it, token, err)
}

func (q *Queue[K]) release(ctx context.Context, items []Item[K], token uuid.UUID) []error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), q.cfg.FailTimeout)
	defer cancel()
	var errs []error
	for _, it := range items {
		if err := q.rearm(ctx, it, token, q.d.Now()); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

func (q *Queue[K]) settle(ctx context.Context, it Item[K], token uuid.UUID) error {
	n, err := q.d.Store.Finish(ctx, it, token)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	n, err = q.d.Store.Rearm(ctx, it, token, q.d.Now().Add(q.cfg.RerunDelay))
	if err != nil {
		return err
	}
	if n == 0 {
		return errClaimLost
	}
	return nil
}

func (q *Queue[K]) rearm(ctx context.Context, it Item[K], token uuid.UUID, due time.Time) error {
	n, err := q.d.Store.Rearm(ctx, it, token, due)
	if err != nil {
		return err
	}
	if n == 0 {
		q.d.Logger.WarnContext(ctx, "workqueue.lease_lost_untouched", "queue", q.cfg.Name, "item_key", it.Key)
	}
	return nil
}

func (q *Queue[K]) fail(ctx context.Context, it Item[K], token uuid.UUID, procErr error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), q.cfg.FailTimeout)
	defer cancel()
	now := q.d.Now()
	var failedAt *time.Time
	if it.Attempts+1 >= q.cfg.MaxAttempts {
		failedAt = &now
	}
	n, err := q.d.Store.Fail(ctx, it, Failure{Token: token, DueAt: now.Add(q.cfg.Backoff(it.Attempts + 1)), Message: procErr.Error(), FailedAt: failedAt})
	if err != nil {
		return err
	}
	if n == 0 {
		return q.rearm(ctx, it, token, now.Add(q.cfg.RerunDelay))
	}
	q.d.Logger.WarnContext(ctx, "workqueue.item_failed", "queue", q.cfg.Name, "item_key", it.Key, "attempts", it.Attempts+1, "error", procErr)
	return nil
}
