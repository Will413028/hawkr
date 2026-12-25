package purge

import (
	"context"
	"uuid"
)

func (s *Service) PurgeBatchForTest(ctx context.Context, buyerID int64) (int, error) {
	_, n, err := s.purgeBatch(ctx, buyerID, uuid.UUID{})
	return n, err
}
