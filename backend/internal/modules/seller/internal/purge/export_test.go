package purge

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) RetireBatchForTest(ctx context.Context) (done, candidates int, last *ids.StoreID, err error) {
	return s.retireBatch(ctx, nil)
}

func (s *Service) PurgeBatchForTest(ctx context.Context) (done, candidates int, last *ids.StoreID, err error) {
	return s.purgeBatch(ctx, nil)
}

func (s *Service) ExpireIdentityHashBatchForTest(ctx context.Context) (done, candidates int, last *ids.StoreID, err error) {
	return s.expireIdentityHashBatch(ctx, nil)
}
