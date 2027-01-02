package ranking

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Orders interface {
	StoreOrderStats(ctx context.Context, days int) ([]model.OrderStats, error)
}

type Products interface {
	StoresWithPublicProducts(ctx context.Context, at time.Time) ([]ids.StoreID, error)
}

const MaxRatingBatch = 100

type Reviews interface {
	StoreRatingStats(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]model.RatingStats, error)
}

type Stores interface {
	ExposableStores(ctx context.Context, ids []ids.StoreID) ([]seller.ExposableStore, error)
}

type (
	OrderStats  = model.OrderStats
	RatingStats = model.RatingStats
)
