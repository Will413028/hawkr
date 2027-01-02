package app

import (
	"context"

	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type storeRatings interface {
	StoreRatingStats(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]review.StoreRating, error)
}

func ratingStats[T ~struct {
	Count   int64
	Average float64
}](ctx context.Context, client storeRatings, storeIDs []ids.StoreID) (map[ids.StoreID]T, error) {
	if len(storeIDs) == 0 {
		return map[ids.StoreID]T{}, nil
	}
	stats, err := client.StoreRatingStats(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[ids.StoreID]T, len(stats))
	for id, s := range stats {
		out[id] = T(s)
	}
	return out, nil
}

type sellerRatings struct{ client storeRatings }

func (r sellerRatings) StoreRatingStats(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]httpseller.RatingStats, error) {
	return ratingStats[httpseller.RatingStats](ctx, r.client, storeIDs)
}
