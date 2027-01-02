package discovery

import (
	"context"
	"errors"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type collectionGetter interface {
	AdminGetCollection(ctx context.Context, id ids.CollectionID) (catalog.Collection, error)
}

type discoveryCollections struct{ client collectionGetter }

func (c discoveryCollections) CollectionExists(ctx context.Context, id ids.CollectionID) (bool, error) {
	_, err := c.client.AdminGetCollection(ctx, id)
	if errors.Is(err, catalog.ErrCollectionNotFound) {
		return false, nil
	}
	return err == nil, err
}

type orderStatsReader interface {
	StoreOrderStats(ctx context.Context, days int) ([]ordering.StoreOrderStats, error)
}

type discoveryOrders struct{ reads orderStatsReader }

func (o discoveryOrders) StoreOrderStats(ctx context.Context, days int) ([]OrderStats, error) {
	stats, err := o.reads.StoreOrderStats(ctx, days)
	if err != nil {
		return nil, err
	}
	out := make([]OrderStats, len(stats))
	for i, s := range stats {
		out[i] = OrderStats(s)
	}
	return out, nil
}

type storeRatings interface {
	StoreRatingStats(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]review.StoreRating, error)
}

type discoveryReviews struct{ client storeRatings }

func (r discoveryReviews) StoreRatingStats(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]RatingStats, error) {
	if len(storeIDs) == 0 {
		return map[ids.StoreID]RatingStats{}, nil
	}
	stats, err := r.client.StoreRatingStats(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[ids.StoreID]RatingStats, len(stats))
	for id, s := range stats {
		out[id] = RatingStats(s)
	}
	return out, nil
}
