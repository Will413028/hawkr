package write

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type TakedownContentError struct{ ID uuid.UUID }

func (e *TakedownContentError) Error() string {
	return fmt.Sprintf("review：內容下架的對象不是措施的店家的評價回覆：%s", e.ID)
}

func replyReviewIDs(refs []contentkind.ContentRef) []uuid.UUID {
	var out []uuid.UUID
	for _, r := range refs {
		if r.Kind == contentkind.ReviewReply {
			out = append(out, r.ID)
		}
	}
	return out
}

func (s *Service) TakedownCreated(ctx context.Context, e contentaction.Takedown) error {
	ids := replyReviewIDs(e.Contents)
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.q(ctx).LockReviewsForTakedown(ctx, ids)
	if err != nil {
		return fmt.Errorf("review：鎖定被下架回覆的評價：%w", err)
	}
	for _, r := range rows {
		if r.StoreID != e.StoreID {
			return &TakedownContentError{ID: r.ID}
		}
	}
	err = s.q(ctx).InsertContentTakedowns(ctx, store.InsertContentTakedownsParams{MeasureID: e.MeasureID, Ids: ids})
	if db.ViolatesUniqueOn(err, "content_takedowns") {
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "content already has an active takedown").WithReason(apperr.ReasonContentTakedownActive)
	}
	if err != nil {
		return fmt.Errorf("review：記下回覆下架：%w", err)
	}
	return nil
}

func (s *Service) TakedownRevoked(ctx context.Context, e contentaction.Release) error {
	ids := replyReviewIDs(e.Contents)
	if len(ids) == 0 {
		return nil
	}
	if _, err := s.q(ctx).LockReviewsForTakedown(ctx, ids); err != nil {
		return fmt.Errorf("review：鎖定被撤銷下架回覆的評價：%w", err)
	}
	if err := s.q(ctx).DeleteContentTakedowns(ctx, e.MeasureID); err != nil {
		return fmt.Errorf("review：解除回覆下架：%w", err)
	}
	return nil
}
