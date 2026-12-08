package deletion

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type CleanupArgs struct{}

func (CleanupArgs) Kind() string { return "buyer.cleanup_pii" }

type cleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	service *Service
}

func (worker *cleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	return worker.service.CleanupPII(ctx)
}

func (service *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &cleanupWorker{service: service})
}

func (service *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil },
			&river.PeriodicJobOpts{ID: "buyer.cleanup_pii", RunOnStart: true},
		),
	}
}

func (CleanupArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(time.Hour)
}
