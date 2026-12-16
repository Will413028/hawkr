package ranking

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	recomputeID = "discovery.recompute_seller_scores"

	RecomputeInterval = 15 * time.Minute
	recomputeTimeout  = 10 * time.Minute
	recomputeAttempts = 3
)

type RecomputeArgs struct{}

func (RecomputeArgs) Kind() string { return recomputeID }

func (RecomputeArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(RecomputeInterval)
	o.MaxAttempts = recomputeAttempts
	return o
}

type recomputeWorker struct {
	river.WorkerDefaults[RecomputeArgs]
	service *Service
}

func (*recomputeWorker) Timeout(*river.Job[RecomputeArgs]) time.Duration { return recomputeTimeout }

func (w *recomputeWorker) Work(ctx context.Context, _ *river.Job[RecomputeArgs]) error {
	_, err := w.service.Recompute(ctx)
	return err
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &recomputeWorker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(RecomputeInterval),
			func() (river.JobArgs, *river.InsertOpts) { return RecomputeArgs{}, nil },
			&river.PeriodicJobOpts{ID: recomputeID, RunOnStart: true},
		),
	}
}
