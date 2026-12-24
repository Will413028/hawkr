package purge

import "context"

func (s *Service) PurgeBatchForTest(ctx context.Context, buyerID int64) (int, error) {
	return s.purgeBatch(ctx, buyerID)
}
