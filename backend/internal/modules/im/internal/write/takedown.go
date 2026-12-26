package write

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/live"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type TakedownContentError struct{ ID uuid.UUID }

func (e *TakedownContentError) Error() string {
	return fmt.Sprintf("im：內容下架的對象不是措施的店家寄的訊息：%s", e.ID)
}

func chatMessageIDs(refs []contentkind.ContentRef) []uuid.UUID {
	var out []uuid.UUID
	for _, r := range refs {
		if r.Kind == contentkind.ChatMessage {
			out = append(out, r.ID)
		}
	}
	return out
}

func (s *Service) TakedownCreated(ctx context.Context, e contentaction.Takedown) error {
	ids := chatMessageIDs(e.Contents)
	if len(ids) == 0 {
		return nil
	}
	return s.lockAndNotify(ctx, ids, e.StoreID, func(q *store.Queries) error {
		err := q.InsertContentTakedowns(ctx, store.InsertContentTakedownsParams{MeasureID: e.MeasureID, Ids: ids})
		if db.ViolatesUniqueOn(err, "content_takedowns") {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "content already has an active takedown").WithReason(apperr.ReasonContentTakedownActive)
		}
		if err != nil {
			return fmt.Errorf("im：記下訊息下架：%w", err)
		}
		return nil
	})
}

func (s *Service) TakedownRevoked(ctx context.Context, e contentaction.Release) error {
	ids := chatMessageIDs(e.Contents)
	if len(ids) == 0 {
		return nil
	}
	return s.lockAndNotify(ctx, ids, 0, func(q *store.Queries) error {
		if err := q.DeleteContentTakedowns(ctx, e.MeasureID); err != nil {
			return fmt.Errorf("im：解除訊息下架：%w", err)
		}
		return nil
	})
}

func (s *Service) lockAndNotify(ctx context.Context, ids []uuid.UUID, storeID int64, record func(*store.Queries) error) error {
	q := s.q(ctx)
	rows, err := q.LockMessagesForTakedown(ctx, ids)
	if err != nil {
		return fmt.Errorf("im：鎖定被下架的訊息：%w", err)
	}
	if storeID > 0 {
		for _, r := range rows {
			if model.PartyKind(r.SenderKind) != model.PartyStore || r.StoreID != storeID {
				return &TakedownContentError{ID: r.ID}
			}
		}
	}
	if err := record(q); err != nil {
		return err
	}
	for _, r := range rows {
		if err := q.Notify(ctx, live.Visible(r.ConversationID, r.BuyerID, r.StoreID, r.Seq).Encode()); err != nil {
			return err
		}
	}
	return nil
}
