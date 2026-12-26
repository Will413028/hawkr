package catalog

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type sellerPort struct{ module *seller.Module }

func (p sellerPort) accountID(ctx context.Context, storeID int64) (int64, error) {
	store, err := p.module.Store(ctx, storeID)
	if err != nil {
		return 0, err
	}
	return store.AccountID, nil
}
