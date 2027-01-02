//go:build integration

package sellerfixture

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func Close(ctx context.Context, d *db.DB, m *seller.Module, accountID ids.AccountID) (seller.Store, error) {
	entered, err := m.CloseCurrent(ctx, accountID)
	if err != nil {
		return seller.Store{}, err
	}
	if err := Finish(ctx, d, m, entered.StoreID); err != nil {
		return seller.Store{}, err
	}
	return m.Store(ctx, entered.StoreID)
}

func Finish(ctx context.Context, d *db.DB, m *seller.Module, storeID uuid.UUID) error {
	return d.InTx(ctx, func(ctx context.Context) error {
		_, err := m.CloseIfClosing(ctx, storeID)
		return err
	})
}
