package live

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const PresenceSweepInterval = 15 * time.Minute

type PresenceSweepArgs struct{}

func (PresenceSweepArgs) Kind() string { return "im.presence_sweep" }

func (PresenceSweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(PresenceSweepInterval)
	o.MaxAttempts = 1
	return o
}

type presenceSweepWorker struct {
	river.WorkerDefaults[PresenceSweepArgs]
	streams DBStreams
}

func (w *presenceSweepWorker) Work(ctx context.Context, _ *river.Job[PresenceSweepArgs]) error {
	_, err := w.streams.Sweep(ctx)
	return err
}

func (w *presenceSweepWorker) Timeout(*river.Job[PresenceSweepArgs]) time.Duration {
	return time.Minute
}

func AddWorkers(workers *river.Workers, s DBStreams) {
	river.AddWorker(workers, &presenceSweepWorker{streams: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(PresenceSweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return PresenceSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "im.presence_sweep", RunOnStart: true},
		),
	}
}
