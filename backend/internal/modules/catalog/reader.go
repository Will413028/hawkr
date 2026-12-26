package catalog

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/product"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Reader struct {
	product *product.Service
}

func NewReader(d *db.DB, now func() time.Time) *Reader {
	return &Reader{product: product.New(product.Deps{DB: d, Now: now})}
}

func (r *Reader) ProductStoreIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]int64, error) {
	return r.product.StoreIDs(ctx, ids)
}
