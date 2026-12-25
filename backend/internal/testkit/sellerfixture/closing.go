//go:build integration

package sellerfixture

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func Close(ctx context.Context, d *db.DB, m *seller.Module, accountID int64) (seller.Store, error) {
	entered, err := m.CloseCurrent(ctx, accountID)
	if err != nil {
		return seller.Store{}, err
	}
	if err := Finish(ctx, d, m, entered.StoreID); err != nil {
		return seller.Store{}, err
	}
	stores, err := m.BatchStores(ctx, []int64{entered.StoreID})
	if err != nil {
		return seller.Store{}, err
	}
	if len(stores) != 1 {
		return seller.Store{}, fmt.Errorf("sellerfixture: store %d not found after closing", entered.StoreID)
	}
	return stores[0], nil
}

func Finish(ctx context.Context, d *db.DB, m *seller.Module, storeID int64) error {
	return d.InTx(ctx, func(ctx context.Context) error {
		_, err := m.CloseIfClosing(ctx, storeID)
		return err
	})
}

func Terminate(ctx context.Context, d *db.DB, m *seller.Module, measureID uuid.UUID, storeID int64) error {
	if err := m.EffectTermination(ctx, measureID); err != nil {
		return err
	}
	return Finish(ctx, d, m, storeID)
}
