package restock

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/workqueue"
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
	itemTimeout = 30 * time.Second
	stopMargin  = 15 * time.Second
	failTimeout = 10 * time.Second

	purgeAttempts = 10

	OrphanSweepInterval = 24 * time.Hour

	orphanBatch = 100
)

var queueConfig = workqueue.Config{
	Name: "catalog：補貨佇列", Interval: Interval, Lease: Lease, MaxRun: runTimeout, ItemTimeout: itemTimeout,
	BatchSize: BatchSize, MaxAttempts: MaxAttempts, BackoffBase: backoffBase, BackoffMax: backoffMax,
	StopMargin: stopMargin, FailTimeout: failTimeout, RerunDelay: Delay,
}

func Backoff(attempts int32) time.Duration { return queueConfig.Backoff(attempts) }

type Deps struct {
	DB       *db.DB
	Now      func() time.Time
	NewID    func() uuid.UUID
	Logger   *slog.Logger
	Jobs     jobs.Enqueuer
	Notifier model.RestockNotifier
	Gate     preservation.Gate
}

type Service struct {
	d     Deps
	queue *workqueue.Queue[uuid.UUID]
}

func New(d Deps) *Service {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.NewID == nil {
		d.NewID = uuid.NewV7
	}
	s := &Service{d: d}
	s.queue = workqueue.New(queueConfig, workqueue.Deps[uuid.UUID]{
		Store: queueStore{db: d.DB}, Now: d.Now, NewID: d.NewID, Logger: d.Logger,
	})
	return s
}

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
		return s.q(ctx).EnqueueRestock(ctx, store.EnqueueRestockParams{SkuID: skuID, DueAt: now.Add(Delay)})
	})
}

func (s *Service) ProductActivated(ctx context.Context, productID uuid.UUID) error {
	now := s.d.Now()
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		return s.q(ctx).EnqueueRestockOfProduct(ctx, store.EnqueueRestockOfProductParams{ProductID: productID, DueAt: now.Add(Delay)})
	})
}

func (s *Service) LockSkuForSubscription(ctx context.Context, productID, skuID uuid.UUID) (bool, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return false, errors.New("catalog：鎖定 SKU 必須在 transaction 內")
	}
	_, err := s.q(ctx).LockSkuForSubscription(ctx, store.LockSkuForSubscriptionParams{SkuID: skuID, ProductID: productID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) SkusDeleted(ctx context.Context, skuIDs []uuid.UUID) error {
	if len(skuIDs) == 0 {
		return nil
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		opts := PurgeSKUArgs{}.InsertOpts()
		for _, id := range skuIDs {
			if err := s.d.Jobs.Enqueue(ctx, PurgeSKUArgs{SkuID: id}, &opts); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) Run(ctx context.Context) error { return s.queue.Drain(ctx, s.handle) }

func (s *Service) handle(ctx context.Context, it workqueue.Item[uuid.UUID]) error {
	now := s.d.Now()
	st, err := s.q(ctx).GetSkuRestockState(ctx, store.GetSkuRestockStateParams{ID: it.Key, At: now})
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
		ProductID: st.ProductID, SKUID: it.Key, StoreID: st.StoreID, Name: st.Title, ImageKey: st.CoverKey, OccurredAt: now,
	})
}

var purgeSKUHolds = preservation.Policy[int64]{Job: "catalog.restock_purge_sku", Buyers: preservation.Self}

func (s *Service) release(ctx context.Context, buyerIDs []int64) ([]int64, error) {
	free, _, err := purgeSKUHolds.Split(ctx, s.d.Gate, buyerIDs)
	return free, err
}

func (s *Service) PurgeSKU(ctx context.Context, skuID uuid.UUID) error {
	return s.d.Notifier.PurgeSKUSubscriptions(ctx, []uuid.UUID{skuID}, s.release)
}

type queueStore struct{ db *db.DB }

func (s queueStore) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func (s queueStore) Claim(ctx context.Context, c workqueue.Claim) ([]workqueue.Item[uuid.UUID], error) {
	rows, err := s.q(ctx).ClaimRestock(ctx, store.ClaimRestockParams{Now: c.Now, LeaseUntil: c.LeaseUntil, ClaimToken: c.Token, MaxRows: c.Max})
	if err != nil {
		return nil, err
	}
	out := make([]workqueue.Item[uuid.UUID], len(rows))
	for i, r := range rows {
		out[i] = workqueue.Item[uuid.UUID]{Key: r.SkuID, Seq: r.Seq, Attempts: r.Attempts}
	}
	return out, nil
}

func (s queueStore) Start(ctx context.Context, it workqueue.Item[uuid.UUID], token uuid.UUID) (int64, error) {
	return s.q(ctx).StartRestock(ctx, store.StartRestockParams{SkuID: it.Key, ClaimToken: token})
}

func (s queueStore) Finish(ctx context.Context, it workqueue.Item[uuid.UUID], token uuid.UUID) (int64, error) {
	return s.q(ctx).FinishRestock(ctx, store.FinishRestockParams{SkuID: it.Key, Seq: it.Seq, ClaimToken: token})
}

func (s queueStore) Rearm(ctx context.Context, it workqueue.Item[uuid.UUID], token uuid.UUID, dueAt time.Time) (int64, error) {
	return s.q(ctx).RearmRestock(ctx, store.RearmRestockParams{SkuID: it.Key, ClaimToken: token, DueAt: dueAt, Attempts: it.Attempts})
}

func (s queueStore) Fail(ctx context.Context, it workqueue.Item[uuid.UUID], f workqueue.Failure) (int64, error) {
	return s.q(ctx).FailRestock(ctx, store.FailRestockParams{SkuID: it.Key, Seq: it.Seq, ClaimToken: f.Token, DueAt: f.DueAt, LastError: &f.Message, FailedAt: f.FailedAt})
}

type RunArgs struct{}

func (RunArgs) Kind() string { return "catalog.restock_run" }

func (RunArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(1) }

type runWorker struct {
	river.WorkerDefaults[RunArgs]
	svc *Service
}

func (w *runWorker) Work(ctx context.Context, _ *river.Job[RunArgs]) error { return w.svc.Run(ctx) }

func (w *runWorker) Timeout(*river.Job[RunArgs]) time.Duration { return runTimeout }

func (s *Service) SweepDeletedSKUs(ctx context.Context) (int, error) {
	total, after := 0, uuid.Nil()
	for {
		subscribed, err := s.d.Notifier.SubscribedSKUs(ctx, after, orphanBatch)
		if err != nil {
			return total, err
		}
		if len(subscribed) == 0 {
			return total, nil
		}
		deleted, err := s.q(ctx).ListDeletedSkuIDs(ctx, subscribed)
		if err != nil {
			return total, err
		}
		opts := PurgeSKUArgs{}.InsertOpts()
		for _, sku := range deleted {
			if err := s.d.Jobs.Enqueue(ctx, PurgeSKUArgs{SkuID: sku}, &opts); err != nil {
				return total, err
			}
			total++
		}
		if len(subscribed) < orphanBatch {
			return total, nil
		}
		after = subscribed[len(subscribed)-1]
	}
}

type OrphanSweepArgs struct{}

func (OrphanSweepArgs) Kind() string { return "catalog.restock_orphan_sweep" }

func (OrphanSweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(OrphanSweepInterval)
	o.MaxAttempts = 3
	return o
}

type orphanSweepWorker struct {
	river.WorkerDefaults[OrphanSweepArgs]
	svc *Service
}

func (w *orphanSweepWorker) Work(ctx context.Context, _ *river.Job[OrphanSweepArgs]) error {
	_, err := w.svc.SweepDeletedSKUs(ctx)
	return err
}

func (w *orphanSweepWorker) Timeout(*river.Job[OrphanSweepArgs]) time.Duration { return runTimeout }

type PurgeSKUArgs struct {
	SkuID uuid.UUID `json:"sku_id" river:"unique"`
}

func (PurgeSKUArgs) Kind() string { return "catalog.restock_purge_sku" }

func (PurgeSKUArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(purgeAttempts) }

type purgeWorker struct {
	river.WorkerDefaults[PurgeSKUArgs]
	svc *Service
}

func (w *purgeWorker) Work(ctx context.Context, job *river.Job[PurgeSKUArgs]) error {
	return w.svc.PurgeSKU(ctx, job.Args.SkuID)
}

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &runWorker{svc: s})
	river.AddWorker(workers, &purgeWorker{svc: s})
	river.AddWorker(workers, &orphanSweepWorker{svc: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(Interval),
			func() (river.JobArgs, *river.InsertOpts) { return RunArgs{}, nil },
			&river.PeriodicJobOpts{ID: "catalog.restock_run", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(OrphanSweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return OrphanSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "catalog.restock_orphan_sweep", RunOnStart: true},
		),
	}
}
