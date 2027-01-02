package rows

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func RequestRatingRecompute(ctx context.Context, q *store.Queries, now time.Time, productIDs ...ids.ProductID) error {
	return q.RequestRatingRecompute(ctx, store.RequestRatingRecomputeParams{ProductIds: ids.UUIDs(productIDs), Now: now})
}

func Review(r store.ReviewReview, images []model.Image) model.Review {
	out := model.Review{
		ID: r.ID, OrderNo: r.OrderNo, OrderItemID: r.OrderItemID, BuyerID: r.BuyerID, StoreID: r.StoreID, ProductID: r.ProductID,
		Rating: int(r.Rating), Images: images, SkuName: r.SkuName, Price: r.Price, Currency: r.Currency, CreatedAt: r.CreatedAt,
	}
	if out.Images == nil {
		out.Images = []model.Image{}
	}
	if r.Content != nil {
		out.Content = *r.Content
	}
	if r.ReplyContent != nil && r.RepliedAt != nil {
		out.Reply = &model.Reply{Content: *r.ReplyContent, RepliedAt: *r.RepliedAt}
	}
	return out
}

func Images(list []store.ReviewReviewImage) map[uuid.UUID][]model.Image {
	out := make(map[uuid.UUID][]model.Image)
	for _, im := range list {
		out[im.ReviewID] = append(out[im.ReviewID], model.Image{AssetID: im.AssetID, ObjectKey: im.ObjectKey})
	}
	return out
}
