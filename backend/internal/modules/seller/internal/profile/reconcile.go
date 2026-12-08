package profile

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	reconcileJobID    = "seller.reconcile_exposure"
	reconcileInterval = 15 * time.Minute
	reconcileBatch    = 100
)

type ReconcileArgs struct{}

func (ReconcileArgs) Kind() string { return reconcileJobID }

func (ReconcileArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(reconcileInterval)
}

func (s *Service) ReconcileExposure(ctx context.Context) (int, error) {
	scanned := 0
	var after int64
	for {
		var ids []int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := store.New(s.d.DB.Conn(ctx))
			var err error
			ids, err = q.ExposureReconcileCandidates(ctx, store.ExposureReconcileCandidatesParams{AfterStoreID: after, BatchSize: reconcileBatch})
			if err != nil || len(ids) == 0 {
				return err
			}
			return s.d.Exposure.Announce(ctx, q, s.d.Now().UTC(), ids...)
		})
		if err != nil {
			return scanned, err
		}
		scanned += len(ids)
		if len(ids) < reconcileBatch {
			return scanned, nil
		}
		after = ids[len(ids)-1]
	}
}

func (s *Service) ReannounceExposures(ctx context.Context) (int, error) {
	announced := 0
	var after int64
	for {
		var ids []int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := store.New(s.d.DB.Conn(ctx))
			var err error
			ids, err = q.ExposureStoreIDs(ctx, store.ExposureStoreIDsParams{AfterStoreID: after, BatchSize: reconcileBatch})
			if err != nil || len(ids) == 0 {
				return err
			}
			return s.d.Exposure.Reannounce(ctx, q, s.d.Now().UTC(), ids...)
		})
		if err != nil {
			return announced, err
		}
		announced += len(ids)
		if len(ids) < reconcileBatch {
			return announced, nil
		}
		after = ids[len(ids)-1]
	}
}

type reconcileWorker struct {
	river.WorkerDefaults[ReconcileArgs]
	service *Service
}

func (w *reconcileWorker) Work(ctx context.Context, _ *river.Job[ReconcileArgs]) error {
	_, err := w.service.ReconcileExposure(ctx)
	return err
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &reconcileWorker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(reconcileInterval),
			func() (river.JobArgs, *river.InsertOpts) { return ReconcileArgs{}, nil },
			&river.PeriodicJobOpts{ID: reconcileJobID, RunOnStart: true},
		),
	}
}
