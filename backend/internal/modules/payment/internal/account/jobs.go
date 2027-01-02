package account

import (
	"context"
	"errors"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type EnsureArgs struct {
	StoreID ids.StoreID `json:"store_id" river:"unique"`
}

func (EnsureArgs) Kind() string { return "payment.account_ensure" }

func (EnsureArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(maxAttempts)
}

func enqueueEnsure(ctx context.Context, jc jobs.Enqueuer, storeID ids.StoreID) error {
	args := EnsureArgs{StoreID: storeID}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type ResolveArgs struct {
	StoreID ids.StoreID `json:"store_id" river:"unique"`
	Replay  bool        `json:"replay,omitempty" river:"unique"`
}

func (ResolveArgs) Kind() string { return "payment.account_resolve" }

func (ResolveArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(maxAttempts)
}

func enqueueResolve(ctx context.Context, jc jobs.Enqueuer, storeID ids.StoreID) error {
	args := ResolveArgs{StoreID: storeID}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

func enqueueReplay(ctx context.Context, jc jobs.Enqueuer, storeID ids.StoreID) error {
	args := ResolveArgs{StoreID: storeID, Replay: true}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type SyncArgs struct {
	StoreID ids.StoreID `json:"store_id" river:"unique"`
}

func (SyncArgs) Kind() string { return "payment.account_sync" }

func (SyncArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(maxAttempts)
}

func enqueueSync(ctx context.Context, jc jobs.Enqueuer, storeID ids.StoreID) error {
	args := SyncArgs{StoreID: storeID}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type SweepArgs struct{}

func (SweepArgs) Kind() string { return "payment.account_sweep" }

func (SweepArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(10 * time.Minute)
}

const resyncDelay = 2 * time.Second

const pollInterval = 15 * time.Minute

func jobError(err error) error {
	if errors.Is(err, ErrPermanent) {
		return river.JobCancel(err)
	}
	return err
}

type ensureWorker struct {
	river.WorkerDefaults[EnsureArgs]
	service *Service
}

func (w *ensureWorker) Work(ctx context.Context, job *river.Job[EnsureArgs]) error {
	return w.service.Ensure(ctx, job.Args.StoreID, job.Attempt >= job.MaxAttempts)
}

func (w *ensureWorker) Timeout(*river.Job[EnsureArgs]) time.Duration { return jobTimeout }

type resolveWorker struct {
	river.WorkerDefaults[ResolveArgs]
	service *Service
}

func (w *resolveWorker) Work(ctx context.Context, job *river.Job[ResolveArgs]) error {
	final := job.Attempt >= job.MaxAttempts
	if job.Args.Replay {
		return w.service.Replay(ctx, job.Args.StoreID, final)
	}
	return w.service.Resolve(ctx, job.Args.StoreID, final)
}

func (w *resolveWorker) Timeout(*river.Job[ResolveArgs]) time.Duration { return jobTimeout }

type syncWorker struct {
	river.WorkerDefaults[SyncArgs]
	service *Service
}

func (w *syncWorker) Work(ctx context.Context, job *river.Job[SyncArgs]) error {
	again, err := w.service.Sync(ctx, job.Args.StoreID)
	if err != nil {
		return jobError(err)
	}
	if again {
		return river.JobSnooze(resyncDelay)
	}
	return nil
}

func (w *syncWorker) Timeout(*river.Job[SyncArgs]) time.Duration { return jobTimeout }

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	service *Service
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	_, _, err := w.service.Sweep(ctx)
	return err
}

func (w *sweepWorker) Timeout(*river.Job[SweepArgs]) time.Duration { return 5 * time.Minute }

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &ensureWorker{service: s})
	river.AddWorker(workers, &resolveWorker{service: s})
	river.AddWorker(workers, &syncWorker{service: s})
	river.AddWorker(workers, &sweepWorker{service: s})
	river.AddWorker(workers, &purgeWorker{service: s})
	river.AddWorker(workers, &deadlineScanWorker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(pollInterval),
			func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "payment.account_sweep", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(deadlineScanInterval),
			func() (river.JobArgs, *river.InsertOpts) { return DeadlineScanArgs{}, nil },
			&river.PeriodicJobOpts{ID: "payment.deadline_scan", RunOnStart: true},
		),
	}
}

type PurgeArgs struct {
	StoreID ids.StoreID `json:"store_id" river:"unique"`
}

func (PurgeArgs) Kind() string { return "payment.account_purge" }

func (PurgeArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(maxAttempts)
}

func enqueuePurge(ctx context.Context, jc jobs.Enqueuer, storeID ids.StoreID) error {
	args := PurgeArgs{StoreID: storeID}
	opts := args.InsertOpts()
	return jc.Enqueue(ctx, args, &opts)
}

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	service *Service
}

func (w *purgeWorker) Work(ctx context.Context, job *river.Job[PurgeArgs]) error {
	return w.service.Purge(ctx, job.Args.StoreID, job.Attempt >= job.MaxAttempts)
}

func (w *purgeWorker) Timeout(*river.Job[PurgeArgs]) time.Duration { return jobTimeout }

func (s *Service) Sweep(ctx context.Context) (synced, ensured int, err error) {
	p := s.d.Provider
	if p == nil {
		return 0, 0, s.sweepPurge(ctx)
	}
	queueSync := func(id ids.StoreID) error {
		return s.d.DB.InTx(ctx, func(ctx context.Context) error { return enqueueSync(ctx, s.d.Jobs, id) })
	}
	var after ids.StoreID
	for {
		ids, err := s.pollable(ctx, after)
		if err != nil {
			return synced, ensured, err
		}
		for _, id := range ids {
			if err := queueSync(id); err != nil {
				return synced, ensured, err
			}
			synced++
			after = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	route := ""
	for {
		ids, next, err := s.staleEventStores(ctx, p.Name(), route)
		if err != nil {
			return synced, ensured, err
		}
		for _, id := range ids {
			if err := queueSync(id); err != nil {
				return synced, ensured, err
			}
			synced++
		}
		if next == "" {
			break
		}
		route = next
	}
	if err := s.sweepPurge(ctx); err != nil {
		return synced, ensured, err
	}
	if err := s.sweepUnresolved(ctx); err != nil {
		return synced, ensured, err
	}
	after = ids.StoreID{}
	for {
		ids, err := s.stale(ctx, after)
		if err != nil {
			return synced, ensured, err
		}
		for _, id := range ids {
			after = id
			active, err := s.served(ctx, id)
			if err != nil {
				return synced, ensured, err
			}
			if !active {
				continue
			}
			if err := s.d.DB.InTx(ctx, func(ctx context.Context) error { return enqueueEnsure(ctx, s.d.Jobs, id) }); err != nil {
				return synced, ensured, err
			}
			ensured++
		}
		if len(ids) < sweepBatch {
			return synced, ensured, nil
		}
	}
}

func (s *Service) sweepUnresolved(ctx context.Context) error {
	return s.enqueueAll(ctx, s.unresolved, enqueueResolve)
}

func (s *Service) sweepPurge(ctx context.Context) error {
	return s.enqueueAll(ctx, s.purgePending, enqueuePurge)
}

func (s *Service) enqueueAll(ctx context.Context, list func(ctx context.Context, after ids.StoreID) ([]ids.StoreID, error), enqueue func(context.Context, jobs.Enqueuer, ids.StoreID) error) error {
	var after ids.StoreID
	for {
		ids, err := list(ctx, after)
		if err != nil {
			return err
		}
		for _, id := range ids {
			after = id
			if err := s.d.DB.InTx(ctx, func(ctx context.Context) error { return enqueue(ctx, s.d.Jobs, id) }); err != nil {
				return err
			}
		}
		if len(ids) < sweepBatch {
			return nil
		}
	}
}
