package im

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type imOrders struct{ reads *ordering.Reader }

func (a imOrders) OpenOrderBetween(ctx context.Context, buyerID ids.BuyerID, storeID uuid.UUID) (bool, error) {
	return a.reads.HasOrderBetween(ctx, buyerID, storeID)
}

func (a imOrders) PaidOrderBetween(ctx context.Context, buyerID ids.BuyerID, storeID uuid.UUID) (bool, error) {
	return a.reads.HasPaidOrderBetween(ctx, buyerID, storeID)
}
