package read

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) ReportableOrder(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID, productID *ids.ProductID, orderNo string) error {
	_, err := s.q(ctx).ReportableOrder(ctx, store.ReportableOrderParams{OrderNo: orderNo, BuyerID: buyerID, StoreID: storeID, ProductID: ids.UUIDPtr(productID)})
	if errors.Is(err, pgx.ErrNoRows) {
		return orderNotFound(ctx)
	}
	return err
}
