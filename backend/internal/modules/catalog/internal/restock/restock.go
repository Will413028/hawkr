package restock

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

const (
	Delay = 5 * time.Minute

	Interval = 30 * time.Second

	Lease = 5 * time.Minute

	MaxAttempts = 5

	BatchSize = 100

	backoffBase = time.Minute
	backoffMax  = time.Hour
	runTimeout  = 4 * time.Minute
)

func Backoff(attempts int32) time.Duration {
	d := backoffBase
	for i := int32(1); i < attempts && d < backoffMax; i++ {
		d *= 2
	}
	return min(d, backoffMax)
}

type Deps struct {
	DB       *db.DB
	Now      func() time.Time
	Notifier model.RestockNotifier
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) StockIncreased(ctx context.Context, skuID uuid.UUID, added int32) error {
	if added <= 0 {
		return nil
	}
	now := s.d.Now()
	st, err := s.q(ctx).GetSkuRestockState(ctx, store.GetSkuRestockStateParams{ID: skuID, At: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if st.StockQty != added || !st.Purchasable {
		return nil
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		return s.q(ctx).EnqueueRestock(ctx, store.EnqueueRestockParams{SkuID: skuID, DueAt: now.Add(Delay), Now: now})
	})
}

func (s *Service) Purchasable(ctx context.Context, skuID uuid.UUID) (bool, error) {
	st, err := s.q(ctx).GetSkuRestockState(ctx, store.GetSkuRestockStateParams{ID: skuID, At: s.d.Now()})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return st.Purchasable, nil
}

func (s *Service) ProductActivated(ctx context.Context, productID uuid.UUID) error {
	now := s.d.Now()
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		return s.q(ctx).EnqueueRestockOfProduct(ctx, store.EnqueueRestockOfProductParams{ProductID: productID, DueAt: now.Add(Delay), Now: now})
	})
}

func (s *Service) SkusDeleted(ctx context.Context, skuIDs []uuid.UUID) error {
	if len(skuIDs) == 0 {
		return nil
	}
	now := s.d.Now()
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		for _, id := range skuIDs {
			if err := q.EnqueuePurge(ctx, store.EnqueuePurgeParams{SkuID: id, DueAt: now, Now: now}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) Run(ctx context.Context) error {
	return errors.Join(s.runRestock(ctx), s.runPurge(ctx))
}

type claimed struct {
	skuID       uuid.UUID
	requestedAt time.Time
	attempts    int32
}

func (s *Service) runRestock(ctx context.Context) error {
	now := s.d.Now()
	rows, err := s.q(ctx).ClaimRestock(ctx, store.ClaimRestockParams{Now: now, LeaseUntil: now.Add(Lease), MaxRows: BatchSize})
	if err != nil {
		return fmt.Errorf("restock：認領：%w", err)
	}
	var errs []error
	for _, r := range rows {
		c := claimed{skuID: r.SkuID, requestedAt: r.RequestedAt, attempts: r.Attempts}
		if err := s.settle(ctx, c, s.notify(ctx, c.skuID), s.finishRestock, s.failRestock, s.rearmRestock); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) notify(ctx context.Context, skuID uuid.UUID) error {
	now := s.d.Now()
	st, err := s.q(ctx).GetSkuRestockState(ctx, store.GetSkuRestockStateParams{ID: skuID, At: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !st.Purchasable {
		return nil
	}
	return s.d.Notifier.NotifyRestocked(ctx, model.RestockedSKU{
		ProductID: st.ProductID, SKUID: skuID, StoreID: st.StoreID, Name: st.Title, ImageKey: st.CoverKey, OccurredAt: now,
	})
}

func (s *Service) runPurge(ctx context.Context) error {
	now := s.d.Now()
	rows, err := s.q(ctx).ClaimPurge(ctx, store.ClaimPurgeParams{Now: now, LeaseUntil: now.Add(Lease), MaxRows: BatchSize})
	if err != nil {
		return fmt.Errorf("restock：認領清訂閱：%w", err)
	}
	if len(rows) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.SkuID
	}
	callErr := s.d.Notifier.PurgeSKUSubscriptions(ctx, ids)
	var errs []error
	for _, r := range rows {
		c := claimed{skuID: r.SkuID, requestedAt: r.RequestedAt, attempts: r.Attempts}
		if err := s.settle(ctx, c, callErr, s.finishPurge, s.failPurge, s.rearmPurge); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) settle(ctx context.Context, c claimed, procErr error,
	finish func(context.Context, claimed) (int64, error),
	fail func(context.Context, claimed, time.Time, string, *time.Time) (int64, error),
	rearm func(context.Context, claimed, time.Time) error,
) error {
	now := s.d.Now()
	if procErr == nil {
		n, err := finish(ctx, c)
		if err != nil {
			return err
		}
		if n == 0 {
			return rearm(ctx, c, now.Add(Delay))
		}
		return nil
	}
	var failedAt *time.Time
	if c.attempts+1 >= MaxAttempts {
		failedAt = &now
	}
	n, err := fail(ctx, c, now.Add(Backoff(c.attempts+1)), procErr.Error(), failedAt)
	if err != nil {
		return err
	}
	if n == 0 {
		return rearm(ctx, c, now.Add(Delay))
	}
	return nil
}

func (s *Service) finishRestock(ctx context.Context, c claimed) (int64, error) {
	return s.q(ctx).FinishRestock(ctx, store.FinishRestockParams{SkuID: c.skuID, RequestedAt: c.requestedAt})
}

func (s *Service) failRestock(ctx context.Context, c claimed, due time.Time, msg string, failedAt *time.Time) (int64, error) {
	return s.q(ctx).FailRestock(ctx, store.FailRestockParams{SkuID: c.skuID, RequestedAt: c.requestedAt, DueAt: due, LastError: &msg, FailedAt: failedAt})
}

func (s *Service) rearmRestock(ctx context.Context, c claimed, due time.Time) error {
	return s.q(ctx).RearmRestock(ctx, store.RearmRestockParams{SkuID: c.skuID, DueAt: due})
}

func (s *Service) finishPurge(ctx context.Context, c claimed) (int64, error) {
	return s.q(ctx).FinishPurge(ctx, store.FinishPurgeParams{SkuID: c.skuID, RequestedAt: c.requestedAt})
}

func (s *Service) failPurge(ctx context.Context, c claimed, due time.Time, msg string, failedAt *time.Time) (int64, error) {
	return s.q(ctx).FailPurge(ctx, store.FailPurgeParams{SkuID: c.skuID, RequestedAt: c.requestedAt, DueAt: due, LastError: &msg, FailedAt: failedAt})
}

func (s *Service) rearmPurge(ctx context.Context, c claimed, due time.Time) error {
	return s.q(ctx).RearmPurge(ctx, store.RearmPurgeParams{SkuID: c.skuID, DueAt: due})
}

type RunArgs struct{}

func (RunArgs) Kind() string { return "catalog.restock_run" }

type runWorker struct {
	river.WorkerDefaults[RunArgs]
	svc *Service
}

func (w *runWorker) Work(ctx context.Context, _ *river.Job[RunArgs]) error { return w.svc.Run(ctx) }

func (w *runWorker) Timeout(*river.Job[RunArgs]) time.Duration { return runTimeout }

func AddWorkers(workers *river.Workers, s *Service) { river.AddWorker(workers, &runWorker{svc: s}) }

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(Interval),
			func() (river.JobArgs, *river.InsertOpts) { return RunArgs{}, &river.InsertOpts{MaxAttempts: 1} },
			&river.PeriodicJobOpts{ID: "catalog.restock_run", RunOnStart: true},
		),
	}
}
