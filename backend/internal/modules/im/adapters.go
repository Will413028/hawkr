package im

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
)

type imOrders struct{ reads *ordering.Reader }

func (a imOrders) OpenOrderBetween(ctx context.Context, buyerID, storeID int64) (bool, error) {
	return a.reads.HasOrderBetween(ctx, buyerID, storeID)
}

func (a imOrders) PaidOrderBetween(ctx context.Context, buyerID, storeID int64) (bool, error) {
	return a.reads.HasPaidOrderBetween(ctx, buyerID, storeID)
}
