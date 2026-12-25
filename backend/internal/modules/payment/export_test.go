package payment

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
)

func (m *Module) CheckEarnings(ctx context.Context) (int, error) { return m.charges.CheckEarnings(ctx) }

func (m *Module) StoreBalances(ctx context.Context, storeID int64) (model.StoreBalances, error) {
	return m.charges.StoreBalances(ctx, storeID)
}
