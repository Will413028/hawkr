package purge

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const jobID = "seller.purge_pii"

type Args struct{}

func (Args) Kind() string { return jobID }

func (Args) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(time.Hour)
}

type worker struct {
	river.WorkerDefaults[Args]
	service *Service
}

func (w *worker) Work(ctx context.Context, _ *river.Job[Args]) error {
	_, err := w.service.Run(ctx)
	return err
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &worker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return Args{}, nil },
			&river.PeriodicJobOpts{ID: jobID, RunOnStart: true},
		),
	}
}
