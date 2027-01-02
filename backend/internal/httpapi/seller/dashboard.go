package seller

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

const dashboardBudget = time.Second

const dashboardDays = 7

type SalesWindow struct {
	Start, End time.Time
}

type SalesStats struct {
	Orders    int64
	Customers int64
	Revenue   int64
}

type OrderStatusCounts struct {
	PendingShipment int64
	InProgress      int64
	Closed          int64
	Aftersales      int64
}

type DashboardOrders interface {
	SalesStats(ctx context.Context, storeID ids.StoreID, windows []SalesWindow) ([]SalesStats, error)
	StatusCounts(ctx context.Context, storeID ids.StoreID) (OrderStatusCounts, error)
}

type ProductViews interface {
	ProductViewsBetween(ctx context.Context, storeID ids.StoreID, start, end time.Time) (int64, error)
}

type FollowerStats interface {
	SubscriberStats(ctx context.Context, storeID ids.StoreID, windows []buyer.TimeWindow) (buyer.SubscriberStats, error)
}

type Dashboard struct {
	Orders    DashboardOrders
	Views     ProductViews
	Followers FollowerStats

	Now func() time.Time

	Budget time.Duration

	Log *slog.Logger
}

func (d Dashboard) now() time.Time {
	if d.Now == nil {
		return time.Now()
	}
	return d.Now()
}

func (d Dashboard) budget() time.Duration {
	if d.Budget <= 0 {
		return dashboardBudget
	}
	return d.Budget
}

type dashboardPeriod struct {
	start, end time.Time
}

func (p dashboardPeriod) window() SalesWindow { return SalesWindow{Start: p.start, End: p.end} }

func (p dashboardPeriod) proto() *pb.DashboardPeriod {
	return &pb.DashboardPeriod{FirstDate: rpc.ProtoDate(p.start), LastDate: rpc.ProtoDate(p.end.AddDate(0, 0, -1))}
}

func dashboardPeriods(now time.Time) (current, previous dashboardPeriod) {
	today := twtime.Midnight(now)
	current = dashboardPeriod{start: today.AddDate(0, 0, -dashboardDays), end: today}
	previous = dashboardPeriod{start: today.AddDate(0, 0, -2*dashboardDays), end: current.start}
	return current, previous
}

func (h *App) GetMyDashboard(ctx context.Context, _ *connect.Request[pb.GetMyDashboardRequest]) (*connect.Response[pb.GetMyDashboardResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	cur, prev := dashboardPeriods(h.dash.now())
	out := &pb.Dashboard{CurrentPeriod: cur.proto(), PreviousPeriod: prev.proto()}
	var wg sync.WaitGroup
	wg.Add(4)
	section := func(read func(ctx context.Context)) {
		defer wg.Done()
		ctx, cancel := context.WithTimeout(ctx, h.dash.budget())
		defer cancel()
		read(ctx)
	}
	go section(func(ctx context.Context) { out.Sales = h.dashboardSales(ctx, current.StoreID, cur, prev) })
	go section(func(ctx context.Context) { out.Followers = h.dashboardFollowers(ctx, current.StoreID, cur, prev) })
	go section(func(ctx context.Context) { out.ProductViews = h.dashboardViews(ctx, current.StoreID, cur, prev) })
	go section(func(ctx context.Context) { out.OrderStatusCounts = h.dashboardOrderStatus(ctx, current.StoreID) })
	wg.Wait()
	return connect.NewResponse(&pb.GetMyDashboardResponse{Dashboard: out}), nil
}

func periodCount(current, previous int64) *pb.PeriodCount {
	c, p := count32(current), count32(previous)
	if c == nil || p == nil {
		return nil
	}
	return &pb.PeriodCount{Current: *c, Previous: *p}
}

func (h *App) dashboardSales(ctx context.Context, storeID ids.StoreID, cur, prev dashboardPeriod) *pb.DashboardSales {
	stats, err := h.dash.Orders.SalesStats(ctx, storeID, []SalesWindow{cur.window(), prev.window()})
	if err != nil {
		h.dash.Log.WarnContext(ctx, "seller.dashboard_sales_unavailable", "store_id", storeID, "error", err)
		return nil
	}
	if len(stats) != 2 {
		h.dash.Log.ErrorContext(ctx, "seller.dashboard_sales_window_mismatch", "store_id", storeID, "window_count", len(stats))
		return nil
	}
	c, p := stats[0], stats[1]
	orders, customers := periodCount(c.Orders, p.Orders), periodCount(c.Customers, p.Customers)
	if orders == nil || customers == nil || c.Revenue < 0 || p.Revenue < 0 {
		h.dash.Log.ErrorContext(ctx, "seller.dashboard_sales_out_of_range", "store_id", storeID)
		return nil
	}
	return &pb.DashboardSales{Revenue: &pb.PeriodAmount{Current: c.Revenue, Previous: p.Revenue}, Orders: orders, Customers: customers}
}

func (h *App) dashboardFollowers(ctx context.Context, storeID ids.StoreID, cur, prev dashboardPeriod) *pb.DashboardFollowers {
	stats, err := h.dash.Followers.SubscriberStats(ctx, storeID, []buyer.TimeWindow{{Start: cur.start, End: cur.end}, {Start: prev.start, End: prev.end}})
	if err != nil {
		h.dash.Log.WarnContext(ctx, "seller.dashboard_followers_unavailable", "store_id", storeID, "error", err)
		return nil
	}
	if len(stats.New) != 2 {
		h.dash.Log.ErrorContext(ctx, "seller.dashboard_followers_window_mismatch", "store_id", storeID, "window_count", len(stats.New))
		return nil
	}
	total, fresh := count32(stats.Total), periodCount(stats.New[0], stats.New[1])
	if total == nil || fresh == nil {
		h.dash.Log.ErrorContext(ctx, "seller.dashboard_followers_out_of_range", "store_id", storeID)
		return nil
	}
	return &pb.DashboardFollowers{Total: *total, NewFollowers: fresh}
}

func (h *App) dashboardViews(ctx context.Context, storeID ids.StoreID, cur, prev dashboardPeriod) *pb.PeriodCount {
	current, err := h.dash.Views.ProductViewsBetween(ctx, storeID, cur.start, cur.end)
	if err != nil {
		h.dash.Log.WarnContext(ctx, "seller.dashboard_views_unavailable", "store_id", storeID, "error", err)
		return nil
	}
	previous, err := h.dash.Views.ProductViewsBetween(ctx, storeID, prev.start, prev.end)
	if err != nil {
		h.dash.Log.WarnContext(ctx, "seller.dashboard_views_unavailable", "store_id", storeID, "error", err)
		return nil
	}
	views := periodCount(current, previous)
	if views == nil {
		h.dash.Log.ErrorContext(ctx, "seller.dashboard_views_out_of_range", "store_id", storeID)
	}
	return views
}

func (h *App) dashboardOrderStatus(ctx context.Context, storeID ids.StoreID) *pb.OrderStatusCounts {
	counts, err := h.dash.Orders.StatusCounts(ctx, storeID)
	if err != nil {
		h.dash.Log.WarnContext(ctx, "seller.dashboard_orders_unavailable", "store_id", storeID, "error", err)
		return nil
	}
	pending, inProgress, closed, aftersales := count32(counts.PendingShipment), count32(counts.InProgress), count32(counts.Closed), count32(counts.Aftersales)
	if pending == nil || inProgress == nil || closed == nil || aftersales == nil {
		h.dash.Log.ErrorContext(ctx, "seller.dashboard_orders_out_of_range", "store_id", storeID)
		return nil
	}
	return &pb.OrderStatusCounts{PendingShipmentCount: *pending, InProgressCount: *inProgress, ClosedCount: *closed, AftersalesCount: *aftersales}
}
