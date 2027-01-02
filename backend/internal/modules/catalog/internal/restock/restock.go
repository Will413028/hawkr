package restock

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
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

	buyerPurgeAttempts = 10

	OrphanSweepInterval = 24 * time.Hour

	BuyerPurgeSweepInterval = 15 * time.Minute

	buyerSweepBatch = 500

	scanBatch = 500

	slowScan = 5 * time.Second

	FailedRetryAfter = 24 * time.Hour
)

var queueConfig = workqueue.Config{
	Name: "catalog：補貨佇列", Interval: Interval, Lease: Lease, MaxRun: runTimeout, ItemTimeout: itemTimeout,
	BatchSize: BatchSize, MaxAttempts: MaxAttempts, BackoffBase: backoffBase, BackoffMax: backoffMax,
	StopMargin: stopMargin, FailTimeout: failTimeout,
}

var (
	deletedSKUHolds = retention.Policy[ids.BuyerID]{Job: "catalog.restock_orphan_sweep", Buyers: retention.Self[ids.BuyerID]}
	buyerPurgeHolds = retention.Policy[ids.BuyerID]{Job: "catalog.restock_purge_buyer", Buyers: retention.Self[ids.BuyerID]}
)

var errNoRestockProgress = errors.New("補貨通知這一批沒有進展")

func Backoff(attempts int32) time.Duration { return queueConfig.Backoff(attempts) }

type Deps struct {
	DB             *db.DB
	Now            func() time.Time
	NewID          func() uuid.UUID
	Logger         *slog.Logger
	Jobs           jobs.Enqueuer
	Events         *events.Bus
	BuyerAccounts  func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error)
	BuyerNotClosed func(context.Context, ids.BuyerID) error
	Preservation   *preservation.Module
}

type Service struct {
	d     Deps
	queue *workqueue.Queue[ids.SkuID]
	gate  retention.Gate
}

func New(d Deps) *Service {
	required.Deps("restock.New", map[string]bool{"Logger": d.Logger == nil})
	if d.NewID == nil {
		d.NewID = uuid.NewV7
	}
	s := &Service{d: d}
	s.queue = workqueue.New(queueConfig, workqueue.Deps[ids.SkuID]{
		Store: queueStore{db: d.DB}, Now: d.Now, NewID: d.NewID, Logger: d.Logger,
	})
	if d.BuyerAccounts != nil {
		s.gate = retention.NewBuyerGate(d.Preservation, d.BuyerAccounts)
	}
	return s
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) Run(ctx context.Context) error {
	err := s.queue.Drain(ctx, s.handle)
	if ctx.Err() != nil {
		return err
	}
	return errors.Join(err, s.enqueuePurchasable(ctx))
}

func (s *Service) warnSlowScan(ctx context.Context, start time.Time) {
	if took := s.d.Now().Sub(start); took > slowScan {
		s.d.Logger.WarnContext(ctx, "catalog.restock_scan_slow", "duration_ms", took.Milliseconds())
	}
}

func (s *Service) enqueuePurchasable(ctx context.Context) error {
	now := s.d.Now()
	defer s.warnSlowScan(ctx, now)
	var after ids.SkuID
	for {
		skuIDs, err := s.q(ctx).ListSubscribedRestockSkus(ctx, store.ListSubscribedRestockSkusParams{AfterSkuID: after.UUID(), MaxRows: scanBatch})
		if err != nil {
			return err
		}
		if len(skuIDs) == 0 {
			return nil
		}
		states, err := s.q(ctx).ListSkuRestockStates(ctx, store.ListSkuRestockStatesParams{SkuIds: ids.UUIDs(skuIDs), At: now})
		if err != nil {
			return err
		}
		var purchasable, unavailable []ids.SkuID
		for _, st := range states {
			if st.Purchasable {
				purchasable = append(purchasable, st.SkuID)
			} else {
				unavailable = append(unavailable, st.SkuID)
			}
		}
		if len(unavailable) > 0 {
			if err := s.q(ctx).ForgetFailedRestocks(ctx, ids.UUIDs(unavailable)); err != nil {
				return err
			}
		}
		if len(purchasable) > 0 {
			if err := s.q(ctx).EnqueueRestocks(ctx, store.EnqueueRestocksParams{SkuIds: ids.UUIDs(purchasable), DueAt: now.Add(Delay), FailedBefore: now.Add(-FailedRetryAfter)}); err != nil {
				return err
			}
		}
		if len(skuIDs) < scanBatch {
			return nil
		}
		after = skuIDs[len(skuIDs)-1]
	}
}

func (s *Service) handle(ctx context.Context, it workqueue.Item[ids.SkuID]) error {
	now := s.d.Now()
	for {
		notified, more, err := s.notifyBatch(ctx, it.Key, now)
		if err != nil || !more {
			return err
		}
		if notified == 0 {
			return errNoRestockProgress
		}
	}
}

func (s *Service) notifyBatch(ctx context.Context, skuID ids.SkuID, now time.Time) (int, bool, error) {
	var (
		notified int
		more     bool
	)
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		notified, more = 0, false
		q := s.q(ctx)
		states, err := q.ListSkuRestockStates(ctx, store.ListSkuRestockStatesParams{SkuIds: []uuid.UUID{skuID.UUID()}, At: now})
		if err != nil || len(states) == 0 || !states[0].Purchasable {
			return err
		}
		st := states[0]
		buyerIDs, err := q.TakeRestockSubscribers(ctx, store.TakeRestockSubscribersParams{SkuID: skuID, BatchLimit: model.MaxRestockBatch})
		if err != nil {
			return err
		}
		notified = len(buyerIDs)
		for _, buyerID := range buyerIDs {
			targeted := model.RestockTargeted{
				EventID: uuid.NewV7(), OccurredAt: now.UTC(), BuyerID: buyerID,
				ProductID: st.ProductID, SKUID: skuID, ProductName: st.Title, ImageKey: st.CoverKey,
			}
			if err := events.Publish(ctx, s.d.Events, targeted); err != nil {
				return err
			}
		}
		more, err = q.HasRestockSubscriber(ctx, skuID)
		return err
	})
	if err != nil {
		return 0, false, err
	}
	return notified, more, nil
}

type queueStore struct{ db *db.DB }

func (s queueStore) q(ctx context.Context) *store.Queries { return store.New(s.db.Conn(ctx)) }

func (s queueStore) Claim(ctx context.Context, c workqueue.Claim) ([]workqueue.Item[ids.SkuID], error) {
	rows, err := s.q(ctx).ClaimRestock(ctx, store.ClaimRestockParams{Now: c.Now, LeaseUntil: c.LeaseUntil, ClaimToken: c.Token, MaxRows: c.Max})
	if err != nil {
		return nil, err
	}
	out := make([]workqueue.Item[ids.SkuID], len(rows))
	for i, r := range rows {
		out[i] = workqueue.Item[ids.SkuID]{Key: r.SkuID, Attempts: r.Attempts}
	}
	return out, nil
}

func (s queueStore) Start(ctx context.Context, it workqueue.Item[ids.SkuID], token uuid.UUID) (int64, error) {
	return s.q(ctx).StartRestock(ctx, store.StartRestockParams{SkuID: it.Key, ClaimToken: token})
}

func (s queueStore) Finish(ctx context.Context, it workqueue.Item[ids.SkuID], token uuid.UUID) (int64, error) {
	return s.q(ctx).FinishRestock(ctx, store.FinishRestockParams{SkuID: it.Key, ClaimToken: token})
}

func (s queueStore) Rearm(ctx context.Context, it workqueue.Item[ids.SkuID], token uuid.UUID, dueAt time.Time) (int64, error) {
	return s.q(ctx).RearmRestock(ctx, store.RearmRestockParams{SkuID: it.Key, ClaimToken: token, DueAt: dueAt, Attempts: it.Attempts})
}

func (s queueStore) Fail(ctx context.Context, it workqueue.Item[ids.SkuID], f workqueue.Failure) (int64, error) {
	return s.q(ctx).FailRestock(ctx, store.FailRestockParams{SkuID: it.Key, ClaimToken: f.Token, DueAt: f.DueAt, LastError: &f.Message, FailedAt: f.FailedAt})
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
	total, afterBuyer := 0, ids.BuyerID{}
	var afterSKU ids.SkuID
	for {
		var (
			batch   []store.LockDeletedSkuSubscriptionsRow
			deleted int64
		)
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			deleted = 0
			q := s.q(ctx)
			rows, err := q.LockDeletedSkuSubscriptions(ctx, store.LockDeletedSkuSubscriptionsParams{AfterSkuID: afterSKU.UUID(), AfterBuyerID: afterBuyer.UUID(), MaxRows: model.MaxRestockBatch})
			if err != nil {
				return err
			}
			batch = rows
			if len(rows) == 0 {
				return nil
			}
			skuIDs, buyerIDs := make([]ids.SkuID, len(rows)), make([]ids.BuyerID, len(rows))
			for i, row := range rows {
				skuIDs[i], buyerIDs[i] = row.SkuID, row.BuyerID
			}
			slices.SortFunc(buyerIDs, ids.BuyerID.Compare)
			free, _, err := deletedSKUHolds.Split(ctx, s.gate, slices.Compact(buyerIDs))
			if err != nil || len(free) == 0 {
				return err
			}
			deleted, err = q.DeleteRestockSubscriptionsOfSkus(ctx, store.DeleteRestockSubscriptionsOfSkusParams{SkuIds: ids.UUIDs(skuIDs), BuyerIds: ids.UUIDs(free)})
			return err
		})
		if err != nil {
			return total, err
		}
		total += int(deleted)
		if len(batch) < model.MaxRestockBatch {
			return total, nil
		}
		last := batch[len(batch)-1]
		afterSKU, afterBuyer = last.SkuID, last.BuyerID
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

type PurgeBuyerArgs struct {
	BuyerID ids.BuyerID `json:"buyer_id" river:"unique"`
}

func (PurgeBuyerArgs) Kind() string { return "catalog.restock_purge_buyer" }

func (PurgeBuyerArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(buyerPurgeAttempts) }

type purgeBuyerWorker struct {
	river.WorkerDefaults[PurgeBuyerArgs]
	svc *Service
}

func (w *purgeBuyerWorker) Work(ctx context.Context, job *river.Job[PurgeBuyerArgs]) error {
	return w.svc.PurgeBuyer(ctx, job.Args.BuyerID)
}

type BuyerPurgeSweepArgs struct{}

func (BuyerPurgeSweepArgs) Kind() string { return "catalog.restock_buyer_purge_sweep" }

func (BuyerPurgeSweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(BuyerPurgeSweepInterval)
	o.MaxAttempts = 1
	return o
}

type buyerPurgeSweepWorker struct {
	river.WorkerDefaults[BuyerPurgeSweepArgs]
	svc *Service
}

func (w *buyerPurgeSweepWorker) Work(ctx context.Context, _ *river.Job[BuyerPurgeSweepArgs]) error {
	_, err := w.svc.SweepBuyerPurge(ctx)
	return err
}

func (w *buyerPurgeSweepWorker) Timeout(*river.Job[BuyerPurgeSweepArgs]) time.Duration {
	return time.Minute
}

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &runWorker{svc: s})
	river.AddWorker(workers, &purgeBuyerWorker{svc: s})
	river.AddWorker(workers, &buyerPurgeSweepWorker{svc: s})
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
		river.NewPeriodicJob(
			river.PeriodicInterval(BuyerPurgeSweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return BuyerPurgeSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "catalog.restock_buyer_purge_sweep", RunOnStart: true},
		),
	}
}
