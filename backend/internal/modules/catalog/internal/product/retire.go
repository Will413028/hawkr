package product

import (
	"context"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

const retireBatch = 200

const (
	RetiredSweepInterval = 24 * time.Hour

	retiredSweepBatch = 100
)

type PurgeRetiredStoreArgs struct {
	StoreID int64 `json:"store_id" river:"unique"`
}

func (PurgeRetiredStoreArgs) Kind() string { return "catalog.purge_retired_store" }

func (PurgeRetiredStoreArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

func EnqueueRetiredStore(ctx context.Context, jc jobs.Enqueuer, storeID int64) error {
	opts := PurgeRetiredStoreArgs{}.InsertOpts()
	return jc.Enqueue(ctx, PurgeRetiredStoreArgs{StoreID: storeID}, &opts)
}

var retiredStoreHolds = preservation.Policy[int64]{Job: "catalog.purge_retired_store", Stores: preservation.Self}

func (s *Service) PurgeRetiredStore(ctx context.Context, storeID int64) (int, error) {
	total := 0
	for {
		var n int
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := s.q(ctx)
			ids, err := q.LockLiveStoreProductBatch(ctx, store.LockLiveStoreProductBatchParams{StoreID: storeID, MaxRows: retireBatch})
			if err != nil {
				return fmt.Errorf("catalog：鎖定退場店家的商品：%w", err)
			}
			n = len(ids)
			if n == 0 {
				return nil
			}
			releasable, err := retiredStoreHolds.Releasable(ctx, s.d.Gate, storeID)
			if err != nil || !releasable {
				n = 0
				return err
			}
			skus, err := q.ListLiveSkuIDsOfProducts(ctx, ids)
			if err != nil {
				return err
			}
			assets, err := q.ListImageAssetsOfProducts(ctx, ids)
			if err != nil {
				return err
			}
			now := s.d.Now()
			if err := q.SoftDeleteLiveSkusOfProducts(ctx, store.SoftDeleteLiveSkusOfProductsParams{ProductIds: ids, Now: &now}); err != nil {
				return err
			}
			if err := q.SoftDeleteProducts(ctx, store.SoftDeleteProductsParams{ProductIds: ids, Now: &now}); err != nil {
				return err
			}
			if err := s.d.Restock.SkusDeleted(ctx, skus); err != nil {
				return err
			}
			if len(assets) == 0 {
				return nil
			}
			return s.d.Media.MarkDeleted(ctx, assets)
		})
		if err != nil {
			return total, err
		}
		total += n
		if n < retireBatch {
			return total, nil
		}
	}
}

func (s *Service) SweepRetiredStores(ctx context.Context) (int, error) {
	total, after := 0, int64(0)
	for {
		stores, err := s.q(ctx).ListRetiredStoresWithProducts(ctx, store.ListRetiredStoresWithProductsParams{AfterStoreID: after, MaxRows: retiredSweepBatch})
		if err != nil {
			return total, fmt.Errorf("catalog：找出還有商品的退場店家：%w", err)
		}
		for _, id := range stores {
			if err := EnqueueRetiredStore(ctx, s.d.Jobs, id); err != nil {
				return total, err
			}
			total++
		}
		if len(stores) < retiredSweepBatch {
			return total, nil
		}
		after = stores[len(stores)-1]
	}
}

type RetiredSweepArgs struct{}

func (RetiredSweepArgs) Kind() string { return "catalog.retired_store_sweep" }

func (RetiredSweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(RetiredSweepInterval)
	o.MaxAttempts = 3
	return o
}

type retiredSweepWorker struct {
	river.WorkerDefaults[RetiredSweepArgs]
	svc *Service
}

func (w *retiredSweepWorker) Work(ctx context.Context, _ *river.Job[RetiredSweepArgs]) error {
	_, err := w.svc.SweepRetiredStores(ctx)
	return err
}

type purgeRetiredStoreWorker struct {
	river.WorkerDefaults[PurgeRetiredStoreArgs]
	svc *Service
}

func (w *purgeRetiredStoreWorker) Work(ctx context.Context, job *river.Job[PurgeRetiredStoreArgs]) error {
	_, err := w.svc.PurgeRetiredStore(ctx, job.Args.StoreID)
	return err
}

func AddRetireWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &purgeRetiredStoreWorker{svc: s})
	river.AddWorker(workers, &retiredSweepWorker{svc: s})
}

func RetirePeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(RetiredSweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return RetiredSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "catalog.retired_store_sweep", RunOnStart: true},
		),
	}
}
