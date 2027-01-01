package purge

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

func (s *Service) PurgeBatchForTest(ctx context.Context, buyerID ids.BuyerID) (int, error) {
	done, err := retention.Drain(ctx, s.d.DB, s.gate, purgeHolds, batchSize,
		func(ctx context.Context, after uuid.UUID) ([]authoredReview, error) {
			locked, err := s.q(ctx).LockBuyerReviewBatch(ctx, store.LockBuyerReviewBatchParams{BuyerID: buyerID, AfterID: after, MaxRows: batchSize})
			out := make([]authoredReview, len(locked))
			for i, r := range locked {
				out[i] = authoredReview{buyerID: buyerID, row: r}
			}
			return out, err
		},
		func(r authoredReview) uuid.UUID { return r.row.ID },
		func(ctx context.Context, free, _ []authoredReview) (int64, error) {
			return int64(len(free)), s.purgeReviews(ctx, free)
		})
	return int(done.Cleared), err
}
