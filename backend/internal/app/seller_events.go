package app

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeSellerBuyerErasure(bus *events.Bus, module *seller.Module) {
	events.SubscribeNamed(bus, "seller.buyer_erasable", module.OnBuyerErasable)
}

func subscribeSellerViews(bus *events.Bus, module *seller.Module) {
	events.Subscribe(bus, module.OnProductViewed)
}

type sellerProducts struct{ catalog *catalog.Reader }

func (p sellerProducts) StoreIDs(ctx context.Context, productIDs []uuid.UUID) (map[uuid.UUID]int64, error) {
	stores, err := p.catalog.ProductStoreIDs(ctx, productIDs)
	if err != nil {
		return nil, fmt.Errorf("商品：%w", err)
	}
	return stores, nil
}
