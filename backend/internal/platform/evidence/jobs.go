package evidence

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	CleanupInterval = 24 * time.Hour
	CleanupTimeout  = 30 * time.Minute
	cleanupUnique   = 12 * time.Hour
)

func CleanupInsertOpts() river.InsertOpts { return jobs.SweepOpts(cleanupUnique) }

type cleanupWorker[A river.JobArgs] struct {
	river.WorkerDefaults[A]
	cleanup func(context.Context) (int64, error)
}

func (w *cleanupWorker[A]) Work(ctx context.Context, _ *river.Job[A]) error {
	_, err := w.cleanup(ctx)
	return err
}

func (w *cleanupWorker[A]) Timeout(*river.Job[A]) time.Duration { return CleanupTimeout }

func CleanupWorker[A river.JobArgs](cleanup func(context.Context) (int64, error)) river.Worker[A] {
	return &cleanupWorker[A]{cleanup: cleanup}
}

func CleanupPeriodicJobs(args river.JobArgs) []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(CleanupInterval),
		func() (river.JobArgs, *river.InsertOpts) { return args, nil },
		&river.PeriodicJobOpts{ID: args.Kind(), RunOnStart: true},
	)}
}
