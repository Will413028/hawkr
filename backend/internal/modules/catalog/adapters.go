package catalog

import (
	"context"
	"errors"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type sellerPort struct{ module *seller.Module }

func (p sellerPort) hasActive(ctx context.Context, productID uuid.UUID) (bool, error) {
	measureID, err := p.module.ActiveTakedownOfContent(ctx, seller.ContentRef{Kind: seller.ContentProduct, ID: productID})
	return measureID != nil, err
}

func (p sellerPort) hasOpenReview(ctx context.Context, productID uuid.UUID) (bool, error) {
	return p.module.HasOpenMatchReview(ctx, seller.ContentRef{Kind: seller.ContentProduct, ID: productID})
}

func (p sellerPort) accountID(ctx context.Context, storeID int64) (int64, error) {
	store, err := p.module.Store(ctx, storeID)
	if err != nil {
		return 0, err
	}
	return store.AccountID, nil
}

type restockBuyers interface {
	FanOut(ctx context.Context, input buyer.FanOutInput) (int, bool, error)
	PurgeRestockSKUs(ctx context.Context, skuIDs []uuid.UUID) error
	RestockSubscribedSKUs(ctx context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error)
}

var errNoRestockProgress = errors.New("補貨通知這一批沒有進展")

type restockFanOut struct{ buyer restockBuyers }

func (r restockFanOut) NotifyRestocked(ctx context.Context, sku RestockedSKU) error {
	for {
		notified, more, err := r.buyer.FanOut(ctx, buyer.FanOutInput{
			ProductID: sku.ProductID, SKUID: sku.SKUID, Limit: buyer.MaxBatchSize,
			ProductName: sku.Name, ImageKey: sku.ImageKey, OccurredAt: sku.OccurredAt,
		})
		if err != nil || !more {
			return err
		}
		if notified == 0 {
			return errNoRestockProgress
		}
	}
}

func (r restockFanOut) PurgeSKUSubscriptions(ctx context.Context, skuIDs []uuid.UUID) error {
	return r.buyer.PurgeRestockSKUs(ctx, skuIDs)
}

func (r restockFanOut) SubscribedSKUs(ctx context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error) {
	return r.buyer.RestockSubscribedSKUs(ctx, after, limit)
}
