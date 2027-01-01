//go:build integration

package refusal_test

import (
	"context"
	"uuid"

	httpbuyer "github.com/Will413028/hawkr/backend/internal/httpapi/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type spending struct {
	httpbuyer.Orders
	reads *ordering.Reader
}

func (s spending) SpendingRecords(ctx context.Context, buyerID ids.BuyerID, storeID uuid.UUID, after *httpbuyer.SpendingPosition, size int) (httpbuyer.SpendingPage, error) {
	var cursor *ordering.OrderCursor
	if after != nil {
		cursor = &ordering.OrderCursor{PlacedAt: after.PlacedAt, ID: after.ID}
	}
	response, err := s.reads.BuyerOrdersForSeller(ctx, buyerID, storeID, cursor, size)
	if err != nil {
		return httpbuyer.SpendingPage{}, err
	}
	out := httpbuyer.SpendingPage{}
	if response.Next != nil {
		out.Next = &httpbuyer.SpendingPosition{PlacedAt: response.Next.PlacedAt, ID: response.Next.ID}
	}
	for _, record := range response.Records {
		out.Records = append(out.Records, httpbuyer.SpendingRecord{OrderNo: record.OrderNo, OrderTime: record.PlacedAt, Amount: record.Amount, Refunded: record.Refunded, CouponApplied: record.CouponApplied})
	}
	return out, nil
}
