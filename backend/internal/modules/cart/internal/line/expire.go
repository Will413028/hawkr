package line

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	expireBatch    = 500
	ExpireInterval = 24 * time.Hour
)

var expireHolds = retention.Policy[store.ListExpiredCartsRow]{
	Job:    "cart.expire",
	Buyers: func(r store.ListExpiredCartsRow) []ids.BuyerID { return retention.Self(r.BuyerID) },
}

func (s *Service) Expire(ctx context.Context) (int, error) {
	cutoff := s.d.Now().Add(-model.ExpireAfter)
	done, err := retention.Drain(ctx, s.d.DB, s.gate, expireHolds, expireBatch,
		func(ctx context.Context, after store.ListExpiredCartsRow) ([]store.ListExpiredCartsRow, error) {
			return s.q(ctx).ListExpiredCarts(ctx, store.ListExpiredCartsParams{Cutoff: cutoff, AfterUpdatedAt: after.UpdatedAt, AfterBuyerID: after.BuyerID.UUID(), MaxRows: expireBatch})
		},
		func(r store.ListExpiredCartsRow) store.ListExpiredCartsRow { return r },
		func(ctx context.Context, free, _ []store.ListExpiredCartsRow) (int64, error) {
			if len(free) == 0 {
				return 0, nil
			}
			buyerIDs := make([]ids.BuyerID, len(free))
			for i, r := range free {
				buyerIDs[i] = r.BuyerID
			}
			return s.q(ctx).DeleteCarts(ctx, ids.UUIDs(buyerIDs))
		})
	return int(done.Cleared), err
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
	river.AddWorker(workers, &purgeBuyerWorker{svc: s})
	river.AddWorker(workers, &purgeSweepWorker{svc: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(ExpireInterval),
			func() (river.JobArgs, *river.InsertOpts) { return ExpireArgs{}, nil },
			&river.PeriodicJobOpts{ID: "cart.expire", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(PurgeSweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return PurgeSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "cart.purge_sweep", RunOnStart: true},
		),
	}
}
