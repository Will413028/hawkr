package seller

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/views"
)

type ProductStores = views.ProductStores

type ProductView struct {
	EventID    uuid.UUID
	ProductID  uuid.UUID
	OccurredAt time.Time
}

func (m *Module) RecordProductView(ctx context.Context, productID uuid.UUID) error {
	return m.views.Record(ctx, productID)
}

func (m *Module) IngestProductView(ctx context.Context, v ProductView) error {
	return m.views.Ingest(ctx, v.EventID, v.ProductID, v.OccurredAt)
}

func (m *Module) OnProductViewed(ctx context.Context, e buyer.ProductViewed) error {
	return m.IngestProductView(ctx, ProductView{EventID: e.EventID, ProductID: e.ProductID, OccurredAt: e.OccurredAt})
}

func (m *Module) ProductViewsBetween(ctx context.Context, storeID int64, start, end time.Time) (int64, error) {
	return m.views.Between(ctx, storeID, start, end)
}

func (m *Module) RollupProductViews(ctx context.Context) (int, error) {
	return m.views.Rollup(ctx)
}

func (m *Module) RebuildProductViews(ctx context.Context, fromDay, toDay time.Time) error {
	return m.views.Rebuild(ctx, fromDay, toDay)
}

func (m *Module) PurgeProductViewEvents(ctx context.Context) (int, error) {
	return m.views.Purge(ctx)
}
