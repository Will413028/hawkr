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
	"github.com/Will413028/hawkr/backend/internal/platform/workqueue"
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
	itemTimeout = 30 * time.Second
	stopMargin  = 15 * time.Second
	failTimeout = 10 * time.Second
)

var queueConfig = workqueue.Config{
	Name: "review：評分重算", Interval: Interval, Lease: Lease, MaxRun: runTimeout, ItemTimeout: itemTimeout,
	BatchSize: BatchSize, MaxAttempts: MaxAttempts, BackoffBase: backoffBase, BackoffMax: backoffMax,
	StopMargin: stopMargin, FailTimeout: failTimeout,
}

func Backoff(attempts int32) time.Duration { return queueConfig.Backoff(attempts) }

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

type Service struct {
	d     Deps
	queue *workqueue.Queue[uuid.UUID]
}

func New(d Deps) *Service {
	s := &Service{d: d}
	s.queue = workqueue.New(queueConfig, workqueue.Deps[uuid.UUID]{
		Store: queueStore{db: d.DB}, Tx: d.DB, Now: d.Now, NewID: d.NewID, Logger: d.Logger,
	})
	return s
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) Run(ctx context.Context) error { return s.queue.Drain(ctx, s.handle) }

func (s *Service) handle(ctx context.Context, it workqueue.Item[uuid.UUID]) error {
	if err := s.project(ctx, it.Key); err != nil {
		if !errors.Is(err, catalog.ErrProductNotFound) {
			return err
		}
		s.d.Logger.WarnContext(ctx, "review：評分重算的商品不存在，略過", "product_id", it.Key)
	}
	return nil
}

type queueStore struct{ db *db.DB }

func (s queueStore) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func (s queueStore) Claim(ctx context.Context, c workqueue.Claim) ([]workqueue.Item[uuid.UUID], error) {
	rows, err := s.q(ctx).ClaimRatingRecompute(ctx, store.ClaimRatingRecomputeParams{Now: c.Now, LeaseUntil: c.LeaseUntil, ClaimToken: c.Token, MaxRows: c.Max})
	if err != nil {
		return nil, err
	}
	out := make([]workqueue.Item[uuid.UUID], len(rows))
	for i, r := range rows {
		out[i] = workqueue.Item[uuid.UUID]{Key: r.ProductID, Seq: r.Seq, Attempts: r.Attempts}
	}
	return out, nil
}

func (s queueStore) Start(ctx context.Context, it workqueue.Item[uuid.UUID], token uuid.UUID) (int64, error) {
	return s.q(ctx).StartRatingRecompute(ctx, store.StartRatingRecomputeParams{ProductID: it.Key, ClaimToken: token})
}

func (s queueStore) Finish(ctx context.Context, it workqueue.Item[uuid.UUID], token uuid.UUID) (int64, error) {
	return s.q(ctx).FinishRatingRecompute(ctx, store.FinishRatingRecomputeParams{ProductID: it.Key, Seq: it.Seq, ClaimToken: token})
}

func (s queueStore) Rearm(ctx context.Context, it workqueue.Item[uuid.UUID], token uuid.UUID, dueAt time.Time) (int64, error) {
	return s.q(ctx).RearmRatingRecompute(ctx, store.RearmRatingRecomputeParams{ProductID: it.Key, DueAt: dueAt, Attempts: it.Attempts, ClaimToken: token})
}

func (s queueStore) Fail(ctx context.Context, it workqueue.Item[uuid.UUID], f workqueue.Failure) (int64, error) {
	return s.q(ctx).FailRatingRecompute(ctx, store.FailRatingRecomputeParams{
		ProductID: it.Key, Seq: it.Seq, ClaimToken: f.Token, DueAt: f.DueAt, LastError: &f.Message, FailedAt: f.FailedAt,
	})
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

func (RunArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(1) }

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
			func() (river.JobArgs, *river.InsertOpts) { return RunArgs{}, nil },
			&river.PeriodicJobOpts{ID: "review.rating_run", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(ReconcileInterval),
			func() (river.JobArgs, *river.InsertOpts) { return ReconcileArgs{}, nil },
			&river.PeriodicJobOpts{ID: "review.rating_reconcile", RunOnStart: true},
		),
	}
}
