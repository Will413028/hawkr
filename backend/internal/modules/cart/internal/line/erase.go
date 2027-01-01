package line

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const (
	sweepBatch         = 100
	PurgeSweepInterval = 15 * time.Minute
)

type PurgeBuyerArgs struct {
	BuyerID ids.BuyerID `json:"buyer_id" river:"unique"`
}

func (PurgeBuyerArgs) Kind() string { return "cart.purge_buyer" }

func (PurgeBuyerArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

func (s *Service) EnqueuePurge(ctx context.Context, buyerID ids.BuyerID) error {
	if buyerID.IsZero() {
		return fmt.Errorf("cart：可清除的買家 %s 不合法", buyerID)
	}
	opts := PurgeBuyerArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, PurgeBuyerArgs{BuyerID: buyerID}, &opts)
}

var purgeHolds = retention.Policy[ids.BuyerID]{Job: "cart.purge_buyer", Buyers: retention.Self[ids.BuyerID]}

func (s *Service) Purge(ctx context.Context, buyerID ids.BuyerID) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		locked, err := q.LockCart(ctx, buyerID)
		if err != nil || len(locked) == 0 {
			return err
		}
		releasable, err := purgeHolds.Releasable(ctx, s.gate, buyerID)
		if err != nil || !releasable {
			return err
		}
		_, err = q.DeleteCarts(ctx, []uuid.UUID{buyerID.UUID()})
		return err
	})
}

func (s *Service) SweepPurge(ctx context.Context) (int, error) {
	return jobs.EnqueuePages(ctx, s.d.DB, sweepBatch, func(ctx context.Context, after ids.BuyerID) ([]ids.BuyerID, error) {
		return s.q(ctx).ListErasableBuyersWithCarts(ctx, store.ListErasableBuyersWithCartsParams{AfterBuyerID: after.UUID(), MaxRows: sweepBatch})
	}, s.EnqueuePurge)
}

type purgeBuyerWorker struct {
	river.WorkerDefaults[PurgeBuyerArgs]
	svc *Service
}

func (w *purgeBuyerWorker) Work(ctx context.Context, job *river.Job[PurgeBuyerArgs]) error {
	return w.svc.Purge(ctx, job.Args.BuyerID)
}

type PurgeSweepArgs struct{}

func (PurgeSweepArgs) Kind() string { return "cart.purge_sweep" }

func (PurgeSweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(PurgeSweepInterval)
	o.MaxAttempts = 1
	return o
}

type purgeSweepWorker struct {
	river.WorkerDefaults[PurgeSweepArgs]
	svc *Service
}

func (w *purgeSweepWorker) Work(ctx context.Context, _ *river.Job[PurgeSweepArgs]) error {
	_, err := w.svc.SweepPurge(ctx)
	return err
}

func (w *purgeSweepWorker) Timeout(*river.Job[PurgeSweepArgs]) time.Duration { return time.Minute }
