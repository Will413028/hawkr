package line

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	expireBatch    = 500
	ExpireInterval = 24 * time.Hour
)

func (s *Service) Expire(ctx context.Context) (int, error) {
	cutoff := s.d.Now().Add(-model.ExpireAfter)
	total := 0
	for {
		n, err := s.q(ctx).DeleteExpiredCarts(ctx, store.DeleteExpiredCartsParams{Cutoff: cutoff, MaxRows: expireBatch})
		if err != nil {
			return total, err
		}
		total += int(n)
		if n < expireBatch {
			return total, nil
		}
	}
}

type ExpireArgs struct{}

func (ExpireArgs) Kind() string { return "cart.expire" }

func (ExpireArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(ExpireInterval)
	o.MaxAttempts = 1
	return o
}

type expireWorker struct {
	river.WorkerDefaults[ExpireArgs]
	svc *Service
}

func (w *expireWorker) Work(ctx context.Context, _ *river.Job[ExpireArgs]) error {
	_, err := w.svc.Expire(ctx)
	return err
}

func (w *expireWorker) Timeout(*river.Job[ExpireArgs]) time.Duration { return 10 * time.Minute }

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &expireWorker{svc: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(ExpireInterval),
			func() (river.JobArgs, *river.InsertOpts) { return ExpireArgs{}, nil },
			&river.PeriodicJobOpts{ID: "cart.expire", RunOnStart: true},
		),
	}
}
