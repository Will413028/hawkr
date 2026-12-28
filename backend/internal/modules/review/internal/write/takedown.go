package write

import (
	"context"
	"fmt"
	"slices"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type TakedownContentError struct{ ID uuid.UUID }

func (e *TakedownContentError) Error() string {
	return fmt.Sprintf("review：內容下架的對象不屬於措施的當事人：%s", e.ID)
}

func reviewIDs(refs []contentkind.ContentRef, kind contentkind.Kind) []uuid.UUID {
	var out []uuid.UUID
	for _, r := range refs {
		if r.Kind == kind {
			out = append(out, r.ID)
		}
	}
	return out
}

func (s *Service) TakedownCreated(ctx context.Context, e contentaction.Takedown) error {
	kind := contentkind.ReviewReply
	if e.BuyerID > 0 {
		kind = contentkind.Review
	}
	ids := reviewIDs(e.Contents, kind)
	if len(ids) == 0 {
		return nil
	}
	q := s.q(ctx)
	rows, err := q.LockReviewsForTakedown(ctx, ids)
	if err != nil {
		return fmt.Errorf("review：鎖定被下架內容的評價：%w", err)
	}
	for _, r := range rows {
		if (kind == contentkind.ReviewReply && r.StoreID != e.StoreID) || (kind == contentkind.Review && r.BuyerID != e.BuyerID) {
			return &TakedownContentError{ID: r.ID}
		}
	}
	if kind == contentkind.Review && len(rows) != len(ids) {
		return apperr.ForUser(apperr.KindNotFound, text.HideReviewNotFound())
	}
	err = q.InsertContentTakedowns(ctx, store.InsertContentTakedownsParams{MeasureID: e.MeasureID, ContentKind: string(kind), Ids: ids})
	if db.ViolatesUniqueOn(err, "content_takedowns") {
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "content already has an active takedown").WithReason(apperr.ReasonContentTakedownActive)
	}
	if err != nil {
		return fmt.Errorf("review：記下評價內容下架：%w", err)
	}
	if kind != contentkind.Review {
		return nil
	}
	for _, r := range rows {
		if err := s.aggregateChanged(ctx, q, r.StoreID, r.ProductID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) TakedownRevoked(ctx context.Context, e contentaction.Release) error {
	bodies := reviewIDs(e.Contents, contentkind.Review)
	ids := append(reviewIDs(e.Contents, contentkind.ReviewReply), bodies...)
	if len(ids) == 0 {
		return nil
	}
	q := s.q(ctx)
	rows, err := q.LockReviewsForTakedown(ctx, ids)
	if err != nil {
		return fmt.Errorf("review：鎖定被撤銷下架的評價：%w", err)
	}
	if err := q.DeleteContentTakedowns(ctx, e.MeasureID); err != nil {
		return fmt.Errorf("review：解除評價內容下架：%w", err)
	}
	for _, r := range rows {
		if !slices.Contains(bodies, r.ID) {
			continue
		}
		if err := s.aggregateChanged(ctx, q, r.StoreID, r.ProductID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ContentVisible(ctx context.Context, id uuid.UUID) (bool, error) {
	visible, err := s.q(ctx).ReviewVisible(ctx, id)
	if err != nil {
		return false, fmt.Errorf("review：讀取評價是否可見 %s：%w", id, err)
	}
	return visible, nil
}
