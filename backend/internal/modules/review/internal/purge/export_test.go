package purge

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

func (s *Service) PurgeBatchForTest(ctx context.Context, buyerID int64) (int, error) {
	n := 0
	_, err := preservation.Drain(ctx, s.d.DB, s.gate, purgeHolds, batchSize,
		func(ctx context.Context, after uuid.UUID) ([]authoredReview, error) {
			n = 0
			locked, err := s.q(ctx).LockBuyerReviewBatch(ctx, store.LockBuyerReviewBatchParams{BuyerID: buyerID, AfterID: after, MaxRows: batchSize})
			out := make([]authoredReview, len(locked))
			for i, r := range locked {
				out[i] = authoredReview{buyerID: buyerID, row: r}
			}
			return out, err
		},
		func(r authoredReview) uuid.UUID { return r.row.ID },
		func(ctx context.Context, free, _ []authoredReview) error {
			n = len(free)
			return s.purgeReviews(ctx, free)
		})
	return n, err
}
