package app

import (
	"context"

	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type sellerDashboardOrders struct{ reads *ordering.Reader }

func (o sellerDashboardOrders) SalesStats(ctx context.Context, storeID ids.StoreID, windows []httpseller.SalesWindow) ([]httpseller.SalesStats, error) {
	in := make([]ordering.StatsWindow, len(windows))
	for i, w := range windows {
		in[i] = ordering.StatsWindow{Start: w.Start, End: w.End}
	}
	stats, err := o.reads.StorePeriodOrderStats(ctx, storeID, in)
	if err != nil {
		return nil, err
	}
	out := make([]httpseller.SalesStats, len(stats))
	for i, s := range stats {
		out[i] = httpseller.SalesStats{Orders: s.QualifyingOrders, Customers: s.DistinctBuyers, Revenue: s.Revenue}
	}
	return out, nil
}

func (o sellerDashboardOrders) StatusCounts(ctx context.Context, storeID ids.StoreID) (httpseller.OrderStatusCounts, error) {
	counts, err := o.reads.SellerOrderStatusCounts(ctx, storeID)
	if err != nil {
		return httpseller.OrderStatusCounts{}, err
	}
	return httpseller.OrderStatusCounts(counts), nil
}
