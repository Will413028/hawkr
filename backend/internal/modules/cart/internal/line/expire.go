package line

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/preservation"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	expireBatch    = 500
	ExpireInterval = 24 * time.Hour
)

var expireHolds = preservation.Policy[int64]{Job: "cart.expire", Buyers: preservation.Self}

func (s *Service) Expire(ctx context.Context) (int, error) {
	cutoff := s.d.Now().Add(-model.ExpireAfter)
	total := 0
	after := store.ListExpiredCartsRow{}
	for {
		var listed int
		var next store.ListExpiredCartsRow
		var deleted int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			next, deleted = store.ListExpiredCartsRow{}, 0
			q := s.q(ctx)
			rows, err := q.ListExpiredCarts(ctx, store.ListExpiredCartsParams{Cutoff: cutoff, AfterUpdatedAt: after.UpdatedAt, AfterBuyerID: after.BuyerID, MaxRows: expireBatch})
			if err != nil {
				return err
			}
			if listed = len(rows); listed == 0 {
				return nil
			}
			next = rows[listed-1]
			buyerIDs := make([]int64, listed)
			for i, r := range rows {
				buyerIDs[i] = r.BuyerID
			}
			free, _, err := expireHolds.Split(ctx, s.gate, buyerIDs)
			if err != nil || len(free) == 0 {
				return err
			}
			deleted, err = q.DeleteCarts(ctx, free)
			return err
		})
		if err != nil {
			return total, err
		}
		total += int(deleted)
		if listed < expireBatch {
			return total, nil
		}
		after = next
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
