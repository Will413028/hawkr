package profile

import (
	"context"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	firstExposedJobID    = "seller.stamp_first_exposed"
	firstExposedInterval = 15 * time.Minute
	firstExposedBatch    = 100
)

type StampFirstExposedArgs struct{}

func (StampFirstExposedArgs) Kind() string { return firstExposedJobID }

func (StampFirstExposedArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(firstExposedInterval)
}

func (s *Service) StampFirstExposed(ctx context.Context) (int, error) {
	stamped := 0
	var after uuid.UUID
	for {
		var ids []uuid.UUID
		var n int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			n = 0
			q := store.New(s.d.DB.Conn(ctx))
			now := s.d.Now().UTC()
			var err error
			ids, err = q.FirstExposedCandidates(ctx, store.FirstExposedCandidatesParams{AfterStoreID: after, At: now, BatchSize: firstExposedBatch})
			if err != nil || len(ids) == 0 {
				return err
			}
			n, err = q.StampFirstExposed(ctx, store.StampFirstExposedParams{Now: &now, StoreIds: ids})
			return err
		})
		if err != nil {
			return stamped, err
		}
		stamped += int(n)
		if len(ids) < firstExposedBatch {
			return stamped, nil
		}
		after = ids[len(ids)-1]
	}
}

type firstExposedWorker struct {
	river.WorkerDefaults[StampFirstExposedArgs]
	service *Service
}

func (w *firstExposedWorker) Work(ctx context.Context, _ *river.Job[StampFirstExposedArgs]) error {
	_, err := w.service.StampFirstExposed(ctx)
	return err
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &firstExposedWorker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(firstExposedInterval),
			func() (river.JobArgs, *river.InsertOpts) { return StampFirstExposedArgs{}, nil },
			&river.PeriodicJobOpts{ID: firstExposedJobID, RunOnStart: true},
		),
	}
}
