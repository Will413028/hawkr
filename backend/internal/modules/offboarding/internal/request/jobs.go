package request

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const pendingBatchSize int32 = 100

const advanceMaxAttempts = 5

func (s *Service) CompletePendingAccounts(ctx context.Context) error {
	var cursor int64
	var failures []error
	for {
		accounts, err := store.New(s.d.DB.Conn(ctx)).PendingBatch(ctx, store.PendingBatchParams{AccountID: cursor, Limit: pendingBatchSize})
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		for _, accountID := range accounts {
			if _, err := s.CompletePending(ctx, accountID); err != nil {
				failures = append(failures, fmt.Errorf("帳號 %d：%w", accountID, err))
			}
			cursor = accountID
		}
		if len(accounts) < int(pendingBatchSize) {
			return errors.Join(failures...)
		}
	}
}

type ReconcileArgs struct{}

func (ReconcileArgs) Kind() string { return "offboarding.reconcile" }

func (ReconcileArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(time.Hour)
}

type CompletePendingArgs struct{}

func (CompletePendingArgs) Kind() string { return "offboarding.complete_pending" }

func (CompletePendingArgs) InsertOpts() river.InsertOpts {
	return jobs.OneAtATime(advanceMaxAttempts)
}

type AdvanceStoreArgs struct {
	StoreID int64 `json:"store_id" river:"unique"`
}

func (AdvanceStoreArgs) Kind() string { return "offboarding.advance_closing_store" }

func (AdvanceStoreArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(advanceMaxAttempts)
}

type reconcileWorker struct {
	river.WorkerDefaults[ReconcileArgs]
	service *Service
}

func (worker *reconcileWorker) Work(ctx context.Context, _ *river.Job[ReconcileArgs]) error {
	return worker.service.EnqueueClosingStores(ctx)
}

func (worker *reconcileWorker) Timeout(*river.Job[ReconcileArgs]) time.Duration {
	return 5 * time.Minute
}

type completePendingWorker struct {
	river.WorkerDefaults[CompletePendingArgs]
	service *Service
}

func (worker *completePendingWorker) Work(ctx context.Context, _ *river.Job[CompletePendingArgs]) error {
	return worker.service.CompletePendingAccounts(ctx)
}

func (worker *completePendingWorker) Timeout(*river.Job[CompletePendingArgs]) time.Duration {
	return 10 * time.Minute
}

type advanceStoreWorker struct {
	river.WorkerDefaults[AdvanceStoreArgs]
	service *Service
}

func (worker *advanceStoreWorker) Work(ctx context.Context, job *river.Job[AdvanceStoreArgs]) error {
	return worker.service.AdvanceClosingStore(ctx, job.Args.StoreID)
}

func (worker *advanceStoreWorker) Timeout(*river.Job[AdvanceStoreArgs]) time.Duration {
	return 5 * time.Minute
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &reconcileWorker{service: s})
	river.AddWorker(workers, &completePendingWorker{service: s})
	river.AddWorker(workers, &advanceStoreWorker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return ReconcileArgs{}, nil },
			&river.PeriodicJobOpts{ID: "offboarding.reconcile", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) {
				args := CompletePendingArgs{}
				opts := args.InsertOpts()
				return args, &opts
			},
			&river.PeriodicJobOpts{ID: "offboarding.complete_pending", RunOnStart: true},
		),
	}
}
