package deletion

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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

const eraseMaxAttempts = 5

type EraseArgs struct {
	BuyerID ids.BuyerID `json:"buyer_id" river:"unique"`
}

func (EraseArgs) Kind() string { return "buyer.erase" }

func (EraseArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(eraseMaxAttempts) }

type eraseWorker struct {
	river.WorkerDefaults[EraseArgs]
	service *Service
}

func (worker *eraseWorker) Work(ctx context.Context, job *river.Job[EraseArgs]) error {
	return worker.service.Erase(ctx, job.Args.BuyerID)
}

func (service *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &cleanupWorker{service: service})
	river.AddWorker(workers, &eraseWorker{service: service})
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
