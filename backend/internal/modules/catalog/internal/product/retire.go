package product

import (
	"context"
	"fmt"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const retireBatch = 200

type PurgeRetiredStoreArgs struct {
	StoreID int64 `json:"store_id" river:"unique"`
}

func (PurgeRetiredStoreArgs) Kind() string { return "catalog.purge_retired_store" }

func (PurgeRetiredStoreArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

func EnqueueRetiredStore(ctx context.Context, jc jobs.Enqueuer, storeID int64) error {
	opts := PurgeRetiredStoreArgs{}.InsertOpts()
	return jc.Enqueue(ctx, PurgeRetiredStoreArgs{StoreID: storeID}, &opts)
}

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
}
