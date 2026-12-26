package assembly

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
)

type CatalogSKUGuard struct{ Reader *catalog.Reader }

func (g CatalogSKUGuard) LockForSubscription(ctx context.Context, productID, skuID uuid.UUID) (bool, error) {
	return g.Reader.LockSKUForSubscription(ctx, productID, skuID)
}

type CatalogProductStores struct{ Reader *catalog.Reader }

func (p CatalogProductStores) StoreIDs(ctx context.Context, productIDs []uuid.UUID) (map[uuid.UUID]int64, error) {
	stores, err := p.Reader.ProductStoreIDs(ctx, productIDs)
	if err != nil {
		return nil, fmt.Errorf("商品：%w", err)
	}
	return stores, nil
}
