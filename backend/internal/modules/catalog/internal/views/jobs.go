package views

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	purgeID       = "catalog.product_views_purge"
	PurgeInterval = 24 * time.Hour
)

type PurgeArgs struct{}

func (PurgeArgs) Kind() string { return purgeID }

func (PurgeArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(PurgeInterval) }

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	service *Service
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	_, err := w.service.Purge(ctx)
	return err
}

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &purgeWorker{service: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(PurgeInterval),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeArgs{}, nil },
		&river.PeriodicJobOpts{ID: purgeID, RunOnStart: true},
	)}
}
