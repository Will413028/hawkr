package write

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/live"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

type TakedownContentError struct{ ID uuid.UUID }

func (e *TakedownContentError) Error() string {
	return fmt.Sprintf("im：內容下架的對象不是措施的店家寄的訊息：%s", e.ID)
}

func chatMessageIDs(refs []seller.ContentRef) []uuid.UUID {
	var out []uuid.UUID
	for _, r := range refs {
		if r.Kind == contentkind.ChatMessage {
			out = append(out, r.ID)
		}
	}
	return out
}

func (s *Service) TakedownCreated(ctx context.Context, e seller.MeasureCreated) error {
	ids := chatMessageIDs(e.Contents)
	if len(ids) == 0 {
		return nil
	}
	return s.lockAndNotify(ctx, ids, e.StoreID)
}

func (s *Service) TakedownRevoked(ctx context.Context, e seller.MeasureRevoked) error {
	ids := chatMessageIDs(e.Contents)
	if len(ids) == 0 {
		return nil
	}
	return s.lockAndNotify(ctx, ids, 0)
}

func (s *Service) lockAndNotify(ctx context.Context, ids []uuid.UUID, storeID int64) error {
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
	for _, r := range rows {
		if err := q.Notify(ctx, live.Visible(r.ConversationID, r.BuyerID, r.StoreID, r.Seq).Encode()); err != nil {
			return err
		}
	}
	return nil
}
