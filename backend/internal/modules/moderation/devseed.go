package moderation

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/devseed"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type DevSeed struct{ service *devseed.Service }

func NewDevSeed(d *db.DB) *DevSeed { return &DevSeed{service: devseed.New(d)} }

func (s *DevSeed) MixedAuthorityOrders(ctx context.Context, storeIDs []ids.StoreID) ([]string, error) {
	return s.service.MixedAuthorityOrders(ctx, storeIDs)
}

func (s *DevSeed) MeasureIDs(ctx context.Context, storeIDs []ids.StoreID) ([]string, error) {
	return s.service.MeasureIDs(ctx, storeIDs)
}

func (s *DevSeed) Clear(ctx context.Context, storeIDs []ids.StoreID) error {
	return s.service.Clear(ctx, storeIDs)
}
