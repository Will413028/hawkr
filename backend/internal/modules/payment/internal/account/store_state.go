package account

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func (s *Service) StoreClosed(ctx context.Context, storeID uuid.UUID, closedAt time.Time) error {
	q, err := s.storeStateQueries(ctx)
	if err != nil {
		return err
	}
	return q.MarkStoreClosed(ctx, store.MarkStoreClosedParams{StoreID: storeID, ClosedAt: closedAt.UTC()})
}

func (s *Service) StoreReopened(ctx context.Context, storeID uuid.UUID) error {
	q, err := s.storeStateQueries(ctx)
	if err != nil {
		return err
	}
	return q.DeleteClosedStore(ctx, storeID)
}

func (s *Service) LockStoreClosures(ctx context.Context, storeIDs []uuid.UUID) error {
	q, err := s.storeStateQueries(ctx)
	if err != nil {
		return err
	}
	_, err = q.LockClosedStores(ctx, storeIDs)
	return err
}

func (s *Service) storeStateQueries(ctx context.Context) (*store.Queries, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return nil, errors.New("payment：店家關閉狀態必須在 transaction 內讀寫")
	}
	return store.New(s.d.DB.Conn(ctx)), nil
}
