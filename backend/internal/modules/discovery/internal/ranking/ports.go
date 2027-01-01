package ranking

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type Orders interface {
	StoreOrderStats(ctx context.Context, days int) ([]model.OrderStats, error)
}

type Products interface {
	StoresWithPublicProducts(ctx context.Context, at time.Time) ([]uuid.UUID, error)
}

const MaxRatingBatch = 100

type Reviews interface {
	StoreRatingStats(ctx context.Context, storeIDs []uuid.UUID) (map[uuid.UUID]model.RatingStats, error)
}

type Stores interface {
	ExposableStores(ctx context.Context, ids []uuid.UUID) ([]seller.ExposableStore, error)
}

type (
	OrderStats  = model.OrderStats
	RatingStats = model.RatingStats
)
