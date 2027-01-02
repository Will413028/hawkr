package product

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) ApplyTakedown(ctx context.Context, measureID ids.MeasureID, productIDs []ids.ProductID) error {
	q := s.q(ctx)
	if _, err := q.LockProductsForTakedown(ctx, ids.UUIDs(productIDs)); err != nil {
		return fmt.Errorf("catalog: lock products for takedown: %w", err)
	}
	err := q.InsertContentTakedowns(ctx, store.InsertContentTakedownsParams{MeasureID: measureID.UUID(), Ids: ids.UUIDs(productIDs)})
	if db.ViolatesUniqueOn(err, "content_takedowns") {
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "content already has an active takedown").WithReason(apperr.ReasonContentTakedownActive)
	}
	if err != nil {
		return fmt.Errorf("catalog: record product takedown: %w", err)
	}
	return nil
}

func (s *Service) ReleaseTakedown(ctx context.Context, measureID ids.MeasureID) error {
	if err := s.q(ctx).DeleteContentTakedowns(ctx, measureID); err != nil {
		return fmt.Errorf("catalog: release product takedown: %w", err)
	}
	return nil
}
