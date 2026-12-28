package write

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/live"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type TakedownContentError struct{ ID uuid.UUID }

func (e *TakedownContentError) Error() string {
	return fmt.Sprintf("im：內容下架的對象不是措施的當事人寄的訊息：%s", e.ID)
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
	owns := func(r store.LockMessagesForTakedownRow) bool {
		if e.BuyerID > 0 {
			return model.PartyKind(r.SenderKind) == model.PartyBuyer && r.BuyerID == e.BuyerID
		}
		return model.PartyKind(r.SenderKind) == model.PartyStore && r.StoreID == e.StoreID
	}
	required := 0
	if e.BuyerID > 0 {
		required = len(ids)
	}
	return s.lockAndNotify(ctx, ids, required, owns, func(q *store.Queries) error {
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
	return s.lockAndNotify(ctx, ids, 0, nil, func(q *store.Queries) error {
		if err := q.DeleteContentTakedowns(ctx, e.MeasureID); err != nil {
			return fmt.Errorf("im：解除訊息下架：%w", err)
		}
		return nil
	})
}

func (s *Service) lockAndNotify(ctx context.Context, ids []uuid.UUID, required int, owns func(store.LockMessagesForTakedownRow) bool, record func(*store.Queries) error) error {
	q := s.q(ctx)
	rows, err := q.LockMessagesForTakedown(ctx, ids)
	if err != nil {
		return fmt.Errorf("im：鎖定被下架的訊息：%w", err)
	}
	if owns != nil {
		for _, r := range rows {
			if !owns(r) {
				return &TakedownContentError{ID: r.ID}
			}
		}
	}
	if len(rows) < required {
		return apperr.ForUser(apperr.KindNotFound, text.HideMessageNotFound())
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

func (s *Service) ContentVisible(ctx context.Context, id uuid.UUID) (bool, error) {
	visible, err := s.q(ctx).MessageVisible(ctx, id)
	if err != nil {
		return false, fmt.Errorf("im：讀取訊息是否可見 %s：%w", id, err)
	}
	return visible, nil
}
