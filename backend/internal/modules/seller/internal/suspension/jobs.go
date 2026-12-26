package suspension

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

type ExpiryArgs struct {
	MeasureID uuid.UUID `json:"measure_id"`
	EndsAt    time.Time `json:"ends_at"`
}

func (ExpiryArgs) Kind() string { return "seller.measure_expiry" }

func ScheduleExpiry(ctx context.Context, enqueuer jobs.Enqueuer, measureID uuid.UUID, endsAt time.Time) error {
	return enqueuer.Enqueue(ctx, ExpiryArgs{MeasureID: measureID, EndsAt: endsAt.UTC()}, &river.InsertOpts{
		ScheduledAt: endsAt,
		UniqueOpts:  river.UniqueOpts{ByArgs: true},
	})
}

var expiryIdentityHolds = preservation.Policy[identitySnapshots]{
	Job:      "seller.measure_expiry",
	Accounts: func(o identitySnapshots) []int64 { return preservation.Self(o.accountID) },
	Stores:   func(o identitySnapshots) []int64 { return o.storeIDs },
}

var reconcileIdentityHolds = preservation.Policy[identitySnapshots]{
	Job:      "seller.reconcile_suspensions",
	Accounts: func(o identitySnapshots) []int64 { return preservation.Self(o.accountID) },
	Stores:   func(o identitySnapshots) []int64 { return o.storeIDs },
}

func (s *Service) Expire(ctx context.Context, measureID uuid.UUID, endsAt time.Time) error {
	accountID, err := store.New(s.d.DB.Conn(ctx)).RestrictionAccount(ctx, store.RestrictionAccountParams{SourceKind: string(model.RestrictionFromMeasure), SourceID: measureID.String()})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if err := stint.LockAccounts(ctx, q, []int64{accountID}); err != nil {
			return err
		}
		at := s.d.Now().UTC()
		if endsAt.After(at) {
			at = endsAt.UTC()
		}
		return s.recompute(ctx, expiryIdentityHolds, accountID, at)
	})
}

type ReconcileArgs struct{}

func (ReconcileArgs) Kind() string { return "seller.reconcile_suspensions" }

func (ReconcileArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(time.Hour)
}

const reconcileBatch = 100

func (s *Service) Reconcile(ctx context.Context) (int, error) {
	var errs []error
	if err := s.pruneLapsedIdentities(ctx); err != nil {
		errs = append(errs, err)
	}
	effective, err := stint.SuspendedAccounts(ctx, store.New(s.d.DB.Conn(ctx)), s.d.Now().UTC())
	if err != nil {
		return 0, errors.Join(append(errs, err)...)
	}
	scanned := 0
	var after int64
	for {
		ids, err := s.accountsToReconcile(ctx, effective, after)
		if err != nil {
			return scanned, errors.Join(append(errs, err)...)
		}
		for _, id := range ids {
			err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
				return s.Recompute(ctx, id, s.d.Now().UTC())
			})
			after = id
			if err != nil {
				errs = append(errs, fmt.Errorf("account %d: %w", id, err))
				continue
			}
			scanned++
		}
		if len(ids) < reconcileBatch {
			return scanned, errors.Join(errs...)
		}
	}
}

func (s *Service) accountsToReconcile(ctx context.Context, effective []int64, after int64) ([]int64, error) {
	q := store.New(s.d.DB.Conn(ctx))
	marked, err := q.AccountsWithSuspension(ctx, store.AccountsWithSuspensionParams{AfterAccountID: after, BatchSize: reconcileBatch})
	if err != nil {
		return nil, err
	}
	start, _ := slices.BinarySearch(effective, after+1)
	merged := slices.Concat(marked, effective[start:min(start+reconcileBatch, len(effective))])
	slices.Sort(merged)
	merged = slices.Compact(merged)
	if len(merged) > reconcileBatch {
		merged = merged[:reconcileBatch]
	}
	return merged, nil
}

type expiryWorker struct {
	river.WorkerDefaults[ExpiryArgs]
	service *Service
}

func (w *expiryWorker) Work(ctx context.Context, job *river.Job[ExpiryArgs]) error {
	return w.service.Expire(ctx, job.Args.MeasureID, job.Args.EndsAt)
}

func (w *expiryWorker) Timeout(*river.Job[ExpiryArgs]) time.Duration { return 30 * time.Second }

type reconcileWorker struct {
	river.WorkerDefaults[ReconcileArgs]
	service *Service
}

func (w *reconcileWorker) Work(ctx context.Context, _ *river.Job[ReconcileArgs]) error {
	_, err := w.service.Reconcile(ctx)
	return err
}

func (w *reconcileWorker) Timeout(*river.Job[ReconcileArgs]) time.Duration { return 5 * time.Minute }

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &expiryWorker{service: s})
	river.AddWorker(workers, &reconcileWorker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return ReconcileArgs{}, nil },
		&river.PeriodicJobOpts{ID: "seller.reconcile_suspensions", RunOnStart: true},
	)}
}

func (s *Service) pruneLapsedIdentities(ctx context.Context) error {
	accounts, err := store.New(s.d.DB.Conn(ctx)).AccountsWithMeasureSnapshots(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range accounts {
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := store.New(s.d.DB.Conn(ctx))
			stores, err := q.LockAccountStores(ctx, id)
			if err != nil {
				return err
			}
			return s.pruneIdentities(ctx, q, reconcileIdentityHolds, stores, id, s.d.Now().UTC())
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("account %d: %w", id, err))
		}
	}
	return errors.Join(errs...)
}
