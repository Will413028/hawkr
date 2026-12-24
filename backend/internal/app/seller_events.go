package app

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeSellerBuyerErasure(bus *events.Bus, module *seller.Module) {
	events.SubscribeNamed(bus, "seller.buyer_erasable", func(ctx context.Context, e buyer.BuyerErasable) error {
		return module.OnBuyerErasable(ctx, e.BuyerID)
	})
}

func subscribeSellerViews(bus *events.Bus, module *seller.Module) {
	events.Subscribe(bus, func(ctx context.Context, e buyer.ProductViewed) error {
		return module.IngestProductView(ctx, seller.ProductView{EventID: e.EventID, ProductID: e.ProductID, OccurredAt: e.OccurredAt})
	})
}

type sellerProducts struct{ catalog *catalog.Module }

func (p sellerProducts) ProfileUsage(ctx context.Context, storeID int64) (map[int64]int64, error) {
	return p.catalog.ShippingProfileUsage(ctx, storeID)
}

func (p sellerProducts) StoreIDs(ctx context.Context, productIDs []uuid.UUID) (map[uuid.UUID]int64, error) {
	stores, err := p.catalog.ProductStoreIDs(ctx, productIDs)
	if err != nil {
		return nil, fmt.Errorf("商品：%w", err)
	}
	return stores, nil
}
