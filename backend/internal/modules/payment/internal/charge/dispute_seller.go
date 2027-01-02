package charge

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) sellerDisputes(ctx context.Context, storeID ids.StoreID, orderNo string) ([]model.SellerDispute, error) {
	q := store.New(s.d.DB.Conn(ctx))
	order, err := q.SellerOrderSettlement(ctx, store.SellerOrderSettlementParams{StoreID: storeID.UUID(), OrderNo: orderNo})
	if err != nil {
		return nil, fmt.Errorf("charge：讀訂單應收：%w", err)
	}
	rows, err := q.SellerOrderDisputes(ctx, order.ID)
	if err != nil {
		return nil, fmt.Errorf("charge：讀訂單爭議：%w", err)
	}
	var out []model.SellerDispute
	for _, r := range rows {
		if d, shown := sellerDispute(r); shown {
			out = append(out, d)
		}
	}
	return out, nil
}

func sellerDispute(r store.SellerOrderDisputesRow) (model.SellerDispute, bool) {
	d := model.SellerDispute{Outcome: model.DisputeOutcome(r.Outcome), ClosedAt: r.ClosedAt, Currency: derefString(r.SettlementCurrency)}
	switch {
	case d.Outcome == model.DisputeOutcomeClosed || r.AssignedElsewhere:
		return model.SellerDispute{}, false
	case d.Outcome == model.DisputeOutcomeWon:
	case r.Absorbed:
		d.PlatformAbsorbed = true
	case r.AwaitingRecord:
	case r.Allocated:
		if r.Deduction == 0 {
			return model.SellerDispute{}, false
		}
		d.Amount = &r.Deduction
	case d.Outcome == model.DisputeOutcomeLost && r.Allocation == nil && r.SettlementDebited != nil:
		return model.SellerDispute{}, false
	}
	return d, true
}
