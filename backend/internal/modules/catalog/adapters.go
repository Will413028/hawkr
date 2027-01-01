package catalog

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type sellerPort struct{ module *seller.Module }

func (p sellerPort) accountID(ctx context.Context, storeID uuid.UUID) (uuid.UUID, error) {
	store, err := p.module.Store(ctx, storeID)
	if err != nil {
		return uuid.Nil(), err
	}
	return store.AccountID, nil
}
