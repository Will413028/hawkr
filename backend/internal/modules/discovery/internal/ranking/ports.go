package ranking

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type Orders interface {
	StoreOrderStats(ctx context.Context, days int) ([]model.OrderStats, error)
}

type Products interface {
	StoresWithPublicProducts(ctx context.Context, at time.Time) ([]int64, error)
}

const MaxRatingBatch = 100

type Reviews interface {
	StoreRatingStats(ctx context.Context, storeIDs []int64) (map[int64]model.RatingStats, error)
}

type Stores interface {
	ExposableStores(ctx context.Context, ids []int64) ([]seller.ExposableStore, error)
}

type (
	OrderStats  = model.OrderStats
	RatingStats = model.RatingStats
)
