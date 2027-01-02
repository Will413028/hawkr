package request

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const pendingBatchSize int32 = 100

const advanceMaxAttempts = 5

func (s *Service) EnqueuePendingAccounts(ctx context.Context) error {
	var cursor ids.AccountID
	var failures []error
	for {
		accounts, err := store.New(s.d.DB.Conn(ctx)).PendingBatch(ctx, store.PendingBatchParams{AccountID: cursor, Limit: pendingBatchSize})
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		for _, accountID := range accounts {
			args := CompleteAccountArgs{AccountID: accountID}
			opts := args.InsertOpts()
			if err := s.d.Jobs.Enqueue(ctx, args, &opts); err != nil {
				failures = append(failures, fmt.Errorf("帳號 %s：%w", accountID, err))
			}
			cursor = accountID
		}
		if len(accounts) < int(pendingBatchSize) {
			return errors.Join(failures...)
		}
	}
}

func (s *Service) CompletePendingAccount(ctx context.Context, accountID ids.AccountID) error {
	_, err := store.New(s.d.DB.Conn(ctx)).PendingRequest(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.CompletePending(ctx, accountID)
	return err
}

type ReconcileArgs struct{}

func (ReconcileArgs) Kind() string { return "offboarding.reconcile" }

func (ReconcileArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(time.Hour)
}

type CompleteAccountArgs struct {
	AccountID ids.AccountID `json:"account_id" river:"unique"`
}

func (CompleteAccountArgs) Kind() string { return "offboarding.complete_account" }

func (CompleteAccountArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(advanceMaxAttempts)
}

type AdvanceStoreArgs struct {
	StoreID uuid.UUID `json:"store_id" river:"unique"`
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
	return errors.Join(worker.service.EnqueueClosingStores(ctx), worker.service.EnqueuePendingAccounts(ctx))
}

func (worker *reconcileWorker) Timeout(*river.Job[ReconcileArgs]) time.Duration {
	return 5 * time.Minute
}

type completeAccountWorker struct {
	river.WorkerDefaults[CompleteAccountArgs]
	service *Service
}

func (worker *completeAccountWorker) Work(ctx context.Context, job *river.Job[CompleteAccountArgs]) error {
	return worker.service.CompletePendingAccount(ctx, job.Args.AccountID)
}

func (worker *completeAccountWorker) Timeout(*river.Job[CompleteAccountArgs]) time.Duration {
	return 5 * time.Minute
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
	river.AddWorker(workers, &completeAccountWorker{service: s})
	river.AddWorker(workers, &advanceStoreWorker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return ReconcileArgs{}, nil },
			&river.PeriodicJobOpts{ID: "offboarding.reconcile", RunOnStart: true},
		),
	}
}
