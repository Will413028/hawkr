package catalog

import (
	"context"
	"uuid"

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
