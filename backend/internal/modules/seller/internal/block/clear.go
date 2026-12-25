package block

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

const SweepInterval = time.Hour

const sweepBatch int32 = 100

type ClearArgs struct {
	BuyerID int64 `json:"buyer_id" river:"unique"`
}

func (ClearArgs) Kind() string { return "seller.clear_buyer_blocks" }

func (ClearArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

type SweepArgs struct{}

func (SweepArgs) Kind() string { return "seller.clear_buyer_blocks_sweep" }

func (SweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(SweepInterval)
	o.MaxAttempts = 1
	return o
}

type blockedStore struct{ buyerID, storeID int64 }

var clearHolds = preservation.Policy[blockedStore]{
	Job:    "seller.clear_buyer_blocks",
	Buyers: func(b blockedStore) []int64 { return preservation.Self(b.buyerID) },
	Stores: func(b blockedStore) []int64 { return preservation.Self(b.storeID) },
}

func (s *Service) EnqueueClear(ctx context.Context, buyerID int64) error {
	if err := model.Positive(buyerID); err != nil {
		return err
	}
	if s.d.Jobs == nil {
		return errors.New("seller：清除封鎖需要 Jobs")
	}
	opts := ClearArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, ClearArgs{BuyerID: buyerID}, &opts)
}

func (s *Service) Clear(ctx context.Context, buyerID int64) error {
	if err := model.Positive(buyerID); err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		storeIDs, err := q.LockStoreBlocksAgainstBuyer(ctx, buyerID)
		if err != nil {
			return fmt.Errorf("seller：鎖定對買家 %d 的封鎖：%w", buyerID, err)
		}
		rows := make([]blockedStore, len(storeIDs))
		for i, id := range storeIDs {
			rows[i] = blockedStore{buyerID: buyerID, storeID: id}
		}
		free, _, err := clearHolds.Split(ctx, s.gate, rows)
		if err != nil || len(free) == 0 {
			return err
		}
		releasable := make([]int64, len(free))
		for i, row := range free {
			releasable[i] = row.storeID
		}
		return q.DeleteStoreBlocksOfStores(ctx, store.DeleteStoreBlocksOfStoresParams{BuyerID: buyerID, StoreIds: releasable})
	})
}

func (s *Service) Sweep(ctx context.Context) error {
	if s.d.ErasableBuyers == nil {
		return errors.New("seller：封鎖補清需要 ErasableBuyers")
	}
	var cursor int64
	var failures []error
	for {
		buyerIDs, err := store.New(s.d.DB.Conn(ctx)).ListBlockedBuyerIDs(ctx, store.ListBlockedBuyerIDsParams{AfterBuyerID: cursor, MaxRows: sweepBatch})
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		if len(buyerIDs) == 0 {
			return errors.Join(failures...)
		}
		cursor = buyerIDs[len(buyerIDs)-1]
		erasable, err := s.d.ErasableBuyers(ctx, buyerIDs)
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		for _, buyerID := range erasable {
			if err := s.Clear(ctx, buyerID); err != nil {
				failures = append(failures, fmt.Errorf("買家 %d：%w", buyerID, err))
			}
		}
		if len(buyerIDs) < int(sweepBatch) {
			return errors.Join(failures...)
		}
	}
}

type clearWorker struct {
	river.WorkerDefaults[ClearArgs]
	svc *Service
}

func (w *clearWorker) Work(ctx context.Context, job *river.Job[ClearArgs]) error {
	return w.svc.Clear(ctx, job.Args.BuyerID)
}

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	svc *Service
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	return w.svc.Sweep(ctx)
}

func (w *sweepWorker) Timeout(*river.Job[SweepArgs]) time.Duration { return 10 * time.Minute }

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &clearWorker{svc: s})
	river.AddWorker(workers, &sweepWorker{svc: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(SweepInterval),
		func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
		&river.PeriodicJobOpts{ID: "seller.clear_buyer_blocks_sweep", RunOnStart: true},
	)}
}
