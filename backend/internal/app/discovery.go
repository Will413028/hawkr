package app

import (
	"context"

	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
)

type storeRatings interface {
	StoreRatingStats(ctx context.Context, storeIDs []int64) (map[int64]review.StoreRating, error)
}

func ratingStats[T ~struct {
	Count   int64
	Average float64
}](ctx context.Context, client storeRatings, storeIDs []int64) (map[int64]T, error) {
	if len(storeIDs) == 0 {
		return map[int64]T{}, nil
	}
	stats, err := client.StoreRatingStats(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]T, len(stats))
	for id, s := range stats {
		out[id] = T(s)
	}
	return out, nil
}

type sellerRatings struct{ client storeRatings }

type appRatingPorts struct {
	seller sellerRatings
	legacy legacySellerRatings
}

func newAppRatingPorts(reviews storeRatings) appRatingPorts {
	return appRatingPorts{
		seller: sellerRatings{client: reviews},
		legacy: legacySellerRatings{client: reviews},
	}
}

func (r sellerRatings) StoreRatingStats(ctx context.Context, storeIDs []int64) (map[int64]httpseller.RatingStats, error) {
	return ratingStats[httpseller.RatingStats](ctx, r.client, storeIDs)
}
