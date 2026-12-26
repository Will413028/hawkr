package seller

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
)

type TaxIDStore = model.TaxIDStore

func (m *Module) CurrentStoreExists(ctx context.Context, storeID int64) (bool, error) {
	return m.profile.CurrentStoreExists(ctx, storeID)
}

func (m *Module) TaxIDStores(ctx context.Context, taxIDs []string) ([]TaxIDStore, error) {
	return m.profile.TaxIDStores(ctx, taxIDs)
}
