package write

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func statusRefusal(status string) error {
	if status != model.OrderStatusCompleted {
		return model.WithReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the order is not completed"), model.ReasonOrderNotReviewable)
	}
	return nil
}

func refundRefusal(fullyRefunded bool) error {
	if fullyRefunded {
		return model.WithReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the order was fully refunded"), model.ReasonOrderNotReviewable)
	}
	return nil
}

func windowRefusal(completedAt, now time.Time) error {
	if now.After(completedAt.Add(model.ReviewWindow)) {
		return model.WithReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the review period has ended"), model.ReasonWindowExpired)
	}
	return nil
}

func productRefusal(productID uuid.UUID) error {
	if productID == uuid.Nil() {
		return model.WithReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the order item has no product"), model.ReasonItemHasNoProduct)
	}
	return nil
}

func (s *Service) ItemStates(ctx context.Context, buyerID ids.BuyerID, items []model.StateCandidate) (map[uuid.UUID]model.ItemState, error) {
	out := make(map[uuid.UUID]model.ItemState, len(items))
	if len(items) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(items))
	for i, it := range items {
		ids[i] = it.OrderItemID
	}
	q := s.q(ctx)
	reviewed, err := q.ListReviewedOrderItems(ctx, ids)
	if err != nil {
		return nil, err
	}
	written := make(map[uuid.UUID]bool, len(reviewed))
	for _, id := range reviewed {
		written[id] = true
	}
	inactive, err := q.AuthorInactive(ctx, buyerID.UUID())
	if err != nil {
		return nil, err
	}
	now := s.d.Now()
	for _, it := range items {
		switch {
		case written[it.OrderItemID]:
			out[it.OrderItemID] = model.ItemReviewed
		case !inactive && statusRefusal(it.OrderStatus) == nil && refundRefusal(it.FullyRefunded) == nil && windowRefusal(it.CompletedAt, now) == nil && productRefusal(it.ProductID) == nil:
			out[it.OrderItemID] = model.ItemReviewable
		default:
			out[it.OrderItemID] = model.ItemNotReviewable
		}
	}
	return out, nil
}
