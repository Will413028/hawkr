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
	after := int64(0)
	for {
		buyers, err := s.q(ctx).ListExpiredBuyers(ctx, store.ListExpiredBuyersParams{AfterBuyerID: after, Cutoff: cutoff, MaxRows: expireBatch})
		if err != nil {
			return total, err
		}
		for _, buyerID := range buyers {
			var n int64
			err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
				q := s.q(ctx)
				if err := q.LockBuyerCart(ctx, buyerID); err != nil {
					return err
				}
				var err error
				n, err = q.DeleteExpiredBuyerLines(ctx, store.DeleteExpiredBuyerLinesParams{BuyerID: buyerID, Cutoff: cutoff})
				return err
			})
			if err != nil {
				return total, err
			}
			if n > 0 {
				total++
			}
		}
		if len(buyers) < expireBatch {
			return total, nil
		}
		after = buyers[len(buyers)-1]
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
