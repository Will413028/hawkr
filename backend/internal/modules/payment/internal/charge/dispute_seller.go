package charge

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
)

func disputeOutcome(status DisputeStatus, debited *int64) model.DisputeOutcome {
	switch status {
	case DisputeWon:
		return model.DisputeOutcomeWon
	case DisputeLost:
		return model.DisputeOutcomeLost
	case DisputeWarningClosed, DisputePrevented:
		if debited != nil && *debited > 0 {
			return model.DisputeOutcomeLost
		}
		return model.DisputeOutcomeClosed
	case DisputeWarningNeedsResponse, DisputeWarningUnderReview, DisputeNeedsResponse, DisputeUnderReview, DisputeAppealNeedsResponse, DisputeAppealUnderReview:
		return model.DisputeOutcomeOpen
	}
	return model.DisputeOutcomeOpen
}

func (s *Service) sellerDisputes(ctx context.Context, storeID int64, orderNo string) ([]model.SellerDispute, error) {
	q := store.New(s.d.DB.Conn(ctx))
	order, err := q.SellerOrderSettlement(ctx, store.SellerOrderSettlementParams{StoreID: storeID, OrderNo: orderNo})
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
	d := model.SellerDispute{Outcome: disputeOutcome(DisputeStatus(r.Status), r.SettlementDebited), ClosedAt: r.ClosedAt, Currency: derefString(r.SettlementCurrency)}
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
