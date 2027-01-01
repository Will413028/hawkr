package seller

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
)

type TaxIDStore = model.TaxIDStore

func (m *Module) CurrentStoreExists(ctx context.Context, storeID uuid.UUID) (bool, error) {
	return m.profile.CurrentStoreExists(ctx, storeID)
}

func (m *Module) TaxIDStores(ctx context.Context, taxIDs []string) ([]TaxIDStore, error) {
	return m.profile.TaxIDStores(ctx, taxIDs)
}
