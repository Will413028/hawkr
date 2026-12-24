package views

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
)

const (
	batchSize   int32 = 100
	maxBatches        = 50
	portTimeout       = 10 * time.Second
	purgeBatch  int32 = 1000
)

func (s *Service) Rollup(ctx context.Context) (int, error) {
	total := 0
	for range maxBatches {
		read, applied, err := s.rollupBatch(ctx)
		total += applied
		if err != nil {
			return total, err
		}
		if read < int(batchSize) {
			return total, nil
		}
	}
	return total, nil
}

func (s *Service) rollupBatch(ctx context.Context) (int, int, error) {
	pending, err := store.New(s.d.DB.Conn(ctx)).PendingProductViewEvents(ctx, batchSize)
	if err != nil || len(pending) == 0 {
		return 0, 0, err
	}
	productIDs := make([]uuid.UUID, 0, len(pending))
	for _, e := range pending {
		productIDs = append(productIDs, e.ProductID)
	}
	slices.SortFunc(productIDs, uuid.UUID.Compare)
	productIDs = slices.Compact(productIDs)
	portCtx, cancel := context.WithTimeout(ctx, portTimeout)
	stores, err := s.d.ProductStores.StoreIDs(portCtx, productIDs)
	cancel()
	if err != nil {
		return 0, 0, fmt.Errorf("views：解析商品所屬的店家：%w", err)
	}
	applied := 0
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		applied = 0
		q := store.New(s.d.DB.Conn(ctx))
		if err := q.LockProductViewMaintenance(ctx); err != nil {
			return err
		}
		locked, err := q.LockPendingProductViewEvents(ctx, idsOf(pending))
		if err != nil {
			return err
		}
		eventIDs := make([]uuid.UUID, 0, len(locked))
		storeIDs := make([]int64, 0, len(locked))
		for _, e := range locked {
			eventIDs = append(eventIDs, e.EventID)
			storeIDs = append(storeIDs, max(stores[e.ProductID], 0))
		}
		if len(eventIDs) == 0 {
			return nil
		}
		marked, err := q.ApplyProductViewResolutions(ctx, store.ApplyProductViewResolutionsParams{
			EventIds: eventIDs, StoreIds: storeIDs, ProcessedAt: s.d.Now().UTC(),
		})
		applied = int(marked)
		return err
	})
	return len(pending), applied, err
}

func idsOf(events []store.PendingProductViewEventsRow) []uuid.UUID {
	ids := make([]uuid.UUID, len(events))
	for i, e := range events {
		ids[i] = e.EventID
	}
	return ids
}

func (s *Service) Rebuild(ctx context.Context, from, to time.Time) error {
	from, to, err := model.ViewRebuildRange(s.d.Now(), from, to)
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if err := q.LockProductViewRebuild(ctx); err != nil {
			return err
		}
		if err := q.DeleteProductViewsDaily(ctx, store.DeleteProductViewsDailyParams{FromDay: from, ToDay: to}); err != nil {
			return err
		}
		return q.InsertRebuiltProductViewsDaily(ctx, store.InsertRebuiltProductViewsDailyParams{FromDay: from, ToDay: to})
	})
}

func (s *Service) Purge(ctx context.Context) (int, error) {
	total := 0
	for {
		var n int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := store.New(s.d.DB.Conn(ctx))
			if err := q.LockProductViewRebuild(ctx); err != nil {
				return err
			}
			var err error
			n, err = q.PurgeProcessedProductViewEvents(ctx, store.PurgeProcessedProductViewEventsParams{
				Cutoff: s.d.Now().Add(-model.ViewEventRetention).UTC(), BatchLimit: purgeBatch,
			})
			return err
		})
		total += int(n)
		if err != nil || n < int64(purgeBatch) {
			return total, err
		}
	}
}
