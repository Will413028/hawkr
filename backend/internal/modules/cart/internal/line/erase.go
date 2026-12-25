package line

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

const (
	sweepBatch         = 100
	PurgeSweepInterval = 15 * time.Minute
)

type PurgeBuyerArgs struct {
	BuyerID int64 `json:"buyer_id" river:"unique"`
}

func (PurgeBuyerArgs) Kind() string { return "cart.purge_buyer" }

func (PurgeBuyerArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

func (s *Service) EnqueuePurge(ctx context.Context, buyerID int64) error {
	if buyerID <= 0 {
		return fmt.Errorf("cart：可清除的買家 %d 不合法", buyerID)
	}
	opts := PurgeBuyerArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, PurgeBuyerArgs{BuyerID: buyerID}, &opts)
}

func (s *Service) unheld(ctx context.Context, buyerIDs []int64) ([]int64, error) {
	held, err := s.pres.HeldParties(ctx, preservation.PartyAccounts{Buyer: s.d.Buyers.AccountIDByBuyerID}, buyerIDs, nil, s.d.Now().UTC())
	if err != nil {
		return nil, fmt.Errorf("cart：讀取依法保留：%w", err)
	}
	return slices.DeleteFunc(slices.Clone(buyerIDs), func(id int64) bool { return held.Buyers[id] }), nil
}

func (s *Service) Purge(ctx context.Context, buyerID int64) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		locked, err := q.LockCart(ctx, buyerID)
		if err != nil || len(locked) == 0 {
			return err
		}
		free, err := s.unheld(ctx, []int64{buyerID})
		if err != nil || len(free) == 0 {
			return err
		}
		_, err = q.DeleteCarts(ctx, free)
		return err
	})
}

func (s *Service) SweepPurge(ctx context.Context) (int, error) {
	total := 0
	var after int64
	for {
		var ids []int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			ids, err = s.q(ctx).ListErasableBuyersWithCarts(ctx, store.ListErasableBuyersWithCartsParams{AfterBuyerID: after, MaxRows: sweepBatch})
			if err != nil {
				return err
			}
			for _, id := range ids {
				if err := s.EnqueuePurge(ctx, id); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += len(ids)
		if len(ids) < sweepBatch {
			return total, nil
		}
		after = ids[len(ids)-1]
	}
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
