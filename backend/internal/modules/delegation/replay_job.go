package delegation

import (
	"context"
	"time"

	"github.com/riverqueue/river"
)

const replaySweepInterval = 15 * time.Minute

type DeleteReplaysArgs struct{}

func (DeleteReplaysArgs) Kind() string { return "delegation.delete_ended_replays" }

type deleteReplaysWorker struct {
	river.WorkerDefaults[DeleteReplaysArgs]
	m *Module
}

func (w *deleteReplaysWorker) Work(ctx context.Context, _ *river.Job[DeleteReplaysArgs]) error {
	_, err := w.m.DeleteEndedSessionReplays(ctx)
	return err
}

func (m *Module) DeleteEndedSessionReplays(ctx context.Context) (int64, error) {
	return m.audit.DeleteEndedSessionReplays(ctx)
}

func (m *Module) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &deleteReplaysWorker{m: m})
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(replaySweepInterval),
			func() (river.JobArgs, *river.InsertOpts) {
				return DeleteReplaysArgs{}, &river.InsertOpts{MaxAttempts: 1}
			},
			&river.PeriodicJobOpts{ID: "delegation.delete_ended_replays", RunOnStart: true},
		),
	}
}
