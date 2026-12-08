package rating

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
)

const (
	Interval = 30 * time.Second

	ReconcileInterval = time.Hour

	Lease = 5 * time.Minute

	MaxAttempts = 5

	BatchSize = 100

	ReconcileBatch = 500

	backoffBase = time.Minute
	backoffMax  = time.Hour
	runTimeout  = 4 * time.Minute
	stopMargin  = 15 * time.Second
	failTimeout = 10 * time.Second
)

func Backoff(attempts int32) time.Duration {
	d := backoffBase
	for i := int32(1); i < attempts && d < backoffMax; i++ {
		d *= 2
	}
	return min(d, backoffMax)
}

type Deps struct {
	DB      *db.DB
	Jobs    jobs.Enqueuer
	Catalog model.Catalog

	Stores Stores

	NewID  func() uuid.UUID
	Now    func() time.Time
	Logger *slog.Logger
}

type Stores interface {
	Store(ctx context.Context, storeID int64) (seller.Store, error)
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

type claimed struct {
	productID uuid.UUID
	seq       int64
	attempts  int32
	token     uuid.UUID
}

func (s *Service) Run(ctx context.Context) error {
	var errs []error
	for !s.stopping(ctx) {
		now := s.d.Now()
		token := s.d.NewID()
		rows, err := s.q(ctx).ClaimRatingRecompute(ctx, store.ClaimRatingRecomputeParams{Now: now, LeaseUntil: now.Add(Lease), ClaimToken: token, MaxRows: BatchSize})
		if err != nil {
			errs = append(errs, fmt.Errorf("review：認領評分重算：%w", err))
			break
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			if ctx.Err() != nil {
				break
			}
			c := claimed{productID: r.ProductID, seq: r.Seq, attempts: r.Attempts, token: token}
			if err := s.process(ctx, c); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func (s *Service) stopping(ctx context.Context) bool {
	if ctx.Err() != nil {
		return true
	}
	dl, ok := ctx.Deadline()
	return ok && time.Until(dl) < stopMargin
}

func (s *Service) process(ctx context.Context, c claimed) error {
	procErr := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.project(ctx, c.productID); err != nil {
			if !errors.Is(err, catalog.ErrProductNotFound) {
				return err
			}
			s.d.Logger.WarnContext(ctx, "review：評分重算的商品不存在，略過", "product_id", c.productID)
		}
		return s.settle(ctx, c)
	})
	if procErr == nil {
		return nil
	}
	return s.fail(ctx, c, procErr)
}

func (s *Service) project(ctx context.Context, productID uuid.UUID) error {
	cur, err := s.d.Catalog.LockProduct(ctx, productID)
	if err != nil {
		return err
	}
	st, err := s.q(ctx).ProductStats(ctx, productID)
	if err != nil {
		return err
	}
	count := int32(st.TotalCount) //nolint:gosec // 單一商品的評價則數不會超過 int32 上限
	if cur.Average == st.AvgRating && cur.Count == count {
		return nil
	}
	if err := s.d.Catalog.SetRating(ctx, productID, st.AvgRating, count); err != nil {
		return err
	}
	return s.bust(ctx, cur.StoreID, productID)
}

func (s *Service) bust(ctx context.Context, storeID int64, productID uuid.UUID) error {
	tags := []string{revalidate.ProductTag(productID)}
	st, err := s.d.Stores.Store(ctx, storeID)
	switch {
	case err == nil:
		tags = append(tags, revalidate.StoreTags(st.StoreID, st.StoreCode)...)
	case apperr.KindOf(err) == apperr.KindNotFound:
	default:
		return err
	}
	return s.d.Jobs.Enqueue(ctx, revalidate.Args{Tags: tags}, nil)
}

func (s *Service) settle(ctx context.Context, c claimed) error {
	n, err := s.q(ctx).FinishRatingRecompute(ctx, store.FinishRatingRecomputeParams{ProductID: c.productID, Seq: c.seq, ClaimToken: c.token})
	if err != nil {
		return err
	}
	if n == 0 {
		return s.rearm(ctx, c, s.d.Now())
	}
	return nil
}

func (s *Service) rearm(ctx context.Context, c claimed, due time.Time) error {
	n, err := s.q(ctx).RearmRatingRecompute(ctx, store.RearmRatingRecomputeParams{ProductID: c.productID, DueAt: due, ClaimToken: c.token})
	if err != nil {
		return err
	}
	if n == 0 {
		s.d.Logger.WarnContext(ctx, "review：評分重算的租約已被接手，不動該列", "product_id", c.productID)
	}
	return nil
}

func (s *Service) fail(ctx context.Context, c claimed, procErr error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), failTimeout)
	defer cancel()
	now := s.d.Now()
	var failedAt *time.Time
	if c.attempts+1 >= MaxAttempts {
		failedAt = &now
	}
	msg := procErr.Error()
	n, err := s.q(ctx).FailRatingRecompute(ctx, store.FailRatingRecomputeParams{
		ProductID: c.productID, Seq: c.seq, ClaimToken: c.token, DueAt: now.Add(Backoff(c.attempts + 1)), LastError: &msg, FailedAt: failedAt,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return s.rearm(ctx, c, now)
	}
	s.d.Logger.WarnContext(ctx, "review：評分重算失敗", "product_id", c.productID, "attempts", c.attempts+1, "error", procErr)
	return nil
}

func (s *Service) Reconcile(ctx context.Context) (int, error) {
	total := 0
	after := uuid.Nil()
	for {
		var ids []uuid.UUID
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			ids, err = s.q(ctx).RequestRatingReconcileBatch(ctx, store.RequestRatingReconcileBatchParams{AfterID: after, MaxRows: ReconcileBatch, Now: s.d.Now()})
			return err
		})
		if err != nil {
			return total, fmt.Errorf("review：評分對帳：%w", err)
		}
		total += len(ids)
		if len(ids) < ReconcileBatch {
			return total, nil
		}
		for _, id := range ids {
			if id.Compare(after) > 0 {
				after = id
			}
		}
	}
}

type RunArgs struct{}

func (RunArgs) Kind() string { return "review.rating_run" }

type runWorker struct {
	river.WorkerDefaults[RunArgs]
	svc *Service
}

func (w *runWorker) Work(ctx context.Context, _ *river.Job[RunArgs]) error { return w.svc.Run(ctx) }

func (w *runWorker) Timeout(*river.Job[RunArgs]) time.Duration { return runTimeout }

type ReconcileArgs struct{}

func (ReconcileArgs) Kind() string { return "review.rating_reconcile" }

func (ReconcileArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(ReconcileInterval)
	o.MaxAttempts = 1
	return o
}

type reconcileWorker struct {
	river.WorkerDefaults[ReconcileArgs]
	svc *Service
}

func (w *reconcileWorker) Work(ctx context.Context, _ *river.Job[ReconcileArgs]) error {
	_, err := w.svc.Reconcile(ctx)
	return err
}

func (w *reconcileWorker) Timeout(*river.Job[ReconcileArgs]) time.Duration { return 10 * time.Minute }

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &runWorker{svc: s})
	river.AddWorker(workers, &reconcileWorker{svc: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(Interval),
			func() (river.JobArgs, *river.InsertOpts) { return RunArgs{}, &river.InsertOpts{MaxAttempts: 1} },
			&river.PeriodicJobOpts{ID: "review.rating_run", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(ReconcileInterval),
			func() (river.JobArgs, *river.InsertOpts) { return ReconcileArgs{}, nil },
			&river.PeriodicJobOpts{ID: "review.rating_reconcile", RunOnStart: true},
		),
	}
}
