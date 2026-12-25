package retention

import (
	"context"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	KindPurgeSweep    = "procurement.purge_sweep"
	KindHideSweep     = "procurement.hide_sweep"
	ErasureSweepEvery = 15 * time.Minute
	eraseSweepBatch   = 100
)

type EraseBuyerArgs struct {
	BuyerID int64 `json:"buyer_id" river:"unique"`
}

func (EraseBuyerArgs) Kind() string { return "procurement.purge_buyer" }

func (EraseBuyerArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

func (s *Service) EnqueueErase(ctx context.Context, buyerID int64) error {
	if buyerID <= 0 {
		return fmt.Errorf("retention：可清除的買家 %d 不合法", buyerID)
	}
	opts := EraseBuyerArgs{}.InsertOpts()
	return s.jobs.Enqueue(ctx, EraseBuyerArgs{BuyerID: buyerID}, &opts)
}

func (s *Service) SweepErase(ctx context.Context) (int, error) {
	total := 0
	var after int64
	for {
		var ids []int64
		err := s.db.InTx(ctx, func(ctx context.Context) error {
			var err error
			ids, err = store.New(s.db.Conn(ctx)).ListErasableBuyersWithProcurementData(ctx, store.ListErasableBuyersWithProcurementDataParams{AfterID: after, MaxRows: eraseSweepBatch})
			if err != nil {
				return err
			}
			for _, id := range ids {
				if err := s.EnqueueErase(ctx, id); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, fmt.Errorf("retention：補清代購資料：%w", err)
		}
		total += len(ids)
		if len(ids) < eraseSweepBatch {
			return total, nil
		}
		after = ids[len(ids)-1]
	}
}

type eraseBuyerWorker struct {
	river.WorkerDefaults[EraseBuyerArgs]
	s *Service
}

func (w *eraseBuyerWorker) Work(ctx context.Context, job *river.Job[EraseBuyerArgs]) error {
	return w.s.Erase(ctx, job.Args.BuyerID)
}

type PurgeSweepArgs struct{}

func (PurgeSweepArgs) Kind() string { return KindPurgeSweep }

func (PurgeSweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(ErasureSweepEvery)
	o.MaxAttempts = 1
	return o
}

type purgeSweepWorker struct {
	river.WorkerDefaults[PurgeSweepArgs]
	s *Service
}

func (w *purgeSweepWorker) Work(ctx context.Context, _ *river.Job[PurgeSweepArgs]) error {
	_, err := w.s.SweepErase(ctx)
	return err
}

func (w *purgeSweepWorker) Timeout(*river.Job[PurgeSweepArgs]) time.Duration { return time.Minute }
