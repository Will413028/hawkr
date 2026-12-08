package profile

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	stampFirstExposedJobID    = "seller.stamp_first_exposed"
	stampFirstExposedInterval = 15 * time.Minute
)

type StampFirstExposedArgs struct{}

func (StampFirstExposedArgs) Kind() string { return stampFirstExposedJobID }

func (StampFirstExposedArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(stampFirstExposedInterval)
}

func (s *Service) StampFirstExposed(ctx context.Context) (int64, error) {
	return store.New(s.d.DB.Conn(ctx)).StampFirstExposed(ctx, store.StampFirstExposedParams{At: s.d.Now().UTC()})
}

type stampFirstExposedWorker struct {
	river.WorkerDefaults[StampFirstExposedArgs]
	service *Service
}

func (w *stampFirstExposedWorker) Work(ctx context.Context, _ *river.Job[StampFirstExposedArgs]) error {
	_, err := w.service.StampFirstExposed(ctx)
	return err
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &stampFirstExposedWorker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(stampFirstExposedInterval),
			func() (river.JobArgs, *river.InsertOpts) { return StampFirstExposedArgs{}, nil },
			&river.PeriodicJobOpts{ID: stampFirstExposedJobID, RunOnStart: true},
		),
	}
}
