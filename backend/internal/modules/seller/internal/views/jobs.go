package views

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	rollupID       = "seller.product_views_rollup"
	purgeID        = "seller.product_views_purge"
	rollupInterval = 5 * time.Minute
	purgeInterval  = time.Hour
)

type RollupArgs struct{}

func (RollupArgs) Kind() string { return rollupID }

func (RollupArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(rollupInterval)
}

type PurgeArgs struct{}

func (PurgeArgs) Kind() string { return purgeID }

func (PurgeArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(purgeInterval)
}

type rollupWorker struct {
	river.WorkerDefaults[RollupArgs]
	service *Service
}

func (w *rollupWorker) Work(ctx context.Context, _ *river.Job[RollupArgs]) error {
	_, err := w.service.Rollup(ctx)
	return err
}

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	service *Service
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	_, err := w.service.Purge(ctx)
	return err
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &rollupWorker{service: s})
	river.AddWorker(workers, &purgeWorker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(rollupInterval),
			func() (river.JobArgs, *river.InsertOpts) { return RollupArgs{}, nil },
			&river.PeriodicJobOpts{ID: rollupID, RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(purgeInterval),
			func() (river.JobArgs, *river.InsertOpts) { return PurgeArgs{}, nil },
			&river.PeriodicJobOpts{ID: purgeID, RunOnStart: true},
		),
	}
}
