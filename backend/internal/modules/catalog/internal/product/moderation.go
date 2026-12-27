package product

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func (s *Service) ApplyTakedown(ctx context.Context, measureID uuid.UUID, productIDs []uuid.UUID) error {
	q := s.q(ctx)
	if _, err := q.LockProductsForTakedown(ctx, productIDs); err != nil {
		return fmt.Errorf("catalog: lock products for takedown: %w", err)
	}
	err := q.InsertContentTakedowns(ctx, store.InsertContentTakedownsParams{MeasureID: measureID, Ids: productIDs})
	if db.ViolatesUniqueOn(err, "content_takedowns") {
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "content already has an active takedown").WithReason(apperr.ReasonContentTakedownActive)
	}
	if err != nil {
		return fmt.Errorf("catalog: record product takedown: %w", err)
	}
	return nil
}

func (s *Service) ReleaseTakedown(ctx context.Context, measureID uuid.UUID) error {
	if err := s.q(ctx).DeleteContentTakedowns(ctx, measureID); err != nil {
		return fmt.Errorf("catalog: release product takedown: %w", err)
	}
	return nil
}

func (s *Service) OpenMatchReview(ctx context.Context, productID, reviewID uuid.UUID) error {
	if err := s.q(ctx).InsertPendingMatchReview(ctx, store.InsertPendingMatchReviewParams{ProductID: productID, ReviewID: reviewID}); err != nil {
		return fmt.Errorf("catalog: record pending match review: %w", err)
	}
	return nil
}

func (s *Service) ClearStoreMatchReviews(ctx context.Context, storeID int64) error {
	if err := s.q(ctx).DeleteStorePendingReviews(ctx, storeID); err != nil {
		return fmt.Errorf("catalog: clear pending match reviews of store %d: %w", storeID, err)
	}
	return nil
}

func (s *Service) CloseMatchReview(ctx context.Context, reviewID uuid.UUID) error {
	if err := s.q(ctx).DeletePendingMatchReview(ctx, reviewID); err != nil {
		return fmt.Errorf("catalog: clear pending match review: %w", err)
	}
	return nil
}
