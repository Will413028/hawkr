package profile

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) CurrentStoreExists(ctx context.Context, storeID ids.StoreID) (bool, error) {
	return store.New(s.d.DB.Conn(ctx)).CurrentStoreExists(ctx, storeID)
}

func (s *Service) TaxIDStores(ctx context.Context, taxIDs []string) ([]model.TaxIDStore, error) {
	if len(taxIDs) == 0 {
		return nil, nil
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).OpenStoresByTaxIDs(ctx, taxIDs)
	if err != nil {
		return nil, err
	}
	out := make([]model.TaxIDStore, len(rows))
	for i, row := range rows {
		out[i] = model.TaxIDStore{
			TaxID: row.TaxID, StoreID: row.StoreID, StoreName: row.StoreName, CompanyName: row.CompanyName, KYCStatus: model.KYCStatus(row.KycStatus),
		}
	}
	return out, nil
}
