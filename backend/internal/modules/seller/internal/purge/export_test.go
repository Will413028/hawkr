package purge

import "context"

func (s *Service) RetireBatchForTest(ctx context.Context) (done, candidates int, last *int64, err error) {
	return s.retireBatch(ctx, nil)
}

func (s *Service) PurgeBatchForTest(ctx context.Context) (done, candidates int, last *int64, err error) {
	return s.purgeBatch(ctx, nil)
}

func (s *Service) ExpireIdentityHashBatchForTest(ctx context.Context) (done, candidates int, last *int64, err error) {
	return s.expireIdentityHashBatch(ctx, nil)
}
