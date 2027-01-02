package catalog

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type sellerPort struct{ module *seller.Module }

func (p sellerPort) accountID(ctx context.Context, storeID uuid.UUID) (ids.AccountID, error) {
	store, err := p.module.Store(ctx, storeID)
	if err != nil {
		return ids.AccountID{}, err
	}
	return store.AccountID, nil
}
