package seller

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/type/date"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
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
	SalesStats(ctx context.Context, storeID int64, windows []SalesWindow) ([]SalesStats, error)
	StatusCounts(ctx context.Context, storeID int64) (OrderStatusCounts, error)
}

type ProductViews interface {
	ProductViewsBetween(ctx context.Context, storeID int64, start, end time.Time) (int64, error)
}

type FollowerStats interface {
	SubscriberStats(ctx context.Context, storeID int64, windows []buyer.TimeWindow) (buyer.SubscriberStats, error)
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
	return &pb.DashboardPeriod{FirstDate: protoDate(p.start), LastDate: protoDate(p.end.AddDate(0, 0, -1))}
}

func protoDate(t time.Time) *date.Date {
	y, m, d := t.Date()
	return &date.Date{Year: int32(y), Month: int32(m), Day: int32(d)} //nolint:gosec // 年月日在 int32 範圍內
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

func (h *App) dashboardLog() *slog.Logger {
	if h.dash.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return h.dash.Log
}

func periodCount(current, previous int64) *pb.PeriodCount {
	c, p := count32(current), count32(previous)
	if c == nil || p == nil {
		return nil
	}
	return &pb.PeriodCount{Current: *c, Previous: *p}
}

func (h *App) dashboardSales(ctx context.Context, storeID int64, cur, prev dashboardPeriod) *pb.DashboardSales {
	stats, err := h.dash.Orders.SalesStats(ctx, storeID, []SalesWindow{cur.window(), prev.window()})
	if err != nil {
		h.dashboardLog().WarnContext(ctx, "seller：讀取儀表板的銷售失敗，dashboard.sales 不設", "store_id", storeID, "error", err)
		return nil
	}
	if len(stats) != 2 {
		h.dashboardLog().ErrorContext(ctx, "seller：儀表板的銷售回應的時間窗數量不符，dashboard.sales 不設", "store_id", storeID, "windows", len(stats))
		return nil
	}
	c, p := stats[0], stats[1]
	orders, customers := periodCount(c.Orders, p.Orders), periodCount(c.Customers, p.Customers)
	if orders == nil || customers == nil || c.Revenue < 0 || p.Revenue < 0 {
		h.dashboardLog().ErrorContext(ctx, "seller：儀表板的銷售數值不合法或超出範圍，dashboard.sales 不設", "store_id", storeID)
		return nil
	}
	return &pb.DashboardSales{Revenue: &pb.PeriodAmount{Current: c.Revenue, Previous: p.Revenue}, Orders: orders, Customers: customers}
}

func (h *App) dashboardFollowers(ctx context.Context, storeID int64, cur, prev dashboardPeriod) *pb.DashboardFollowers {
	stats, err := h.dash.Followers.SubscriberStats(ctx, storeID, []buyer.TimeWindow{{Start: cur.start, End: cur.end}, {Start: prev.start, End: prev.end}})
	if err != nil {
		h.dashboardLog().WarnContext(ctx, "seller：讀取儀表板的粉絲失敗，dashboard.followers 不設", "store_id", storeID, "error", err)
		return nil
	}
	if len(stats.New) != 2 {
		h.dashboardLog().ErrorContext(ctx, "seller：儀表板的粉絲回應的時間窗數量不符，dashboard.followers 不設", "store_id", storeID, "windows", len(stats.New))
		return nil
	}
	total, fresh := count32(stats.Total), periodCount(stats.New[0], stats.New[1])
	if total == nil || fresh == nil {
		h.dashboardLog().ErrorContext(ctx, "seller：儀表板的粉絲數值超出範圍，dashboard.followers 不設", "store_id", storeID)
		return nil
	}
	return &pb.DashboardFollowers{Total: *total, NewFollowers: fresh}
}

func (h *App) dashboardViews(ctx context.Context, storeID int64, cur, prev dashboardPeriod) *pb.PeriodCount {
	current, err := h.dash.Views.ProductViewsBetween(ctx, storeID, cur.start, cur.end)
	if err != nil {
		h.dashboardLog().WarnContext(ctx, "seller：讀取儀表板的商品瀏覽數失敗，dashboard.product_views 不設", "store_id", storeID, "error", err)
		return nil
	}
	previous, err := h.dash.Views.ProductViewsBetween(ctx, storeID, prev.start, prev.end)
	if err != nil {
		h.dashboardLog().WarnContext(ctx, "seller：讀取儀表板的商品瀏覽數失敗，dashboard.product_views 不設", "store_id", storeID, "error", err)
		return nil
	}
	views := periodCount(current, previous)
	if views == nil {
		h.dashboardLog().ErrorContext(ctx, "seller：儀表板的商品瀏覽數超出範圍，dashboard.product_views 不設", "store_id", storeID)
	}
	return views
}

func (h *App) dashboardOrderStatus(ctx context.Context, storeID int64) *pb.OrderStatusCounts {
	counts, err := h.dash.Orders.StatusCounts(ctx, storeID)
	if err != nil {
		h.dashboardLog().WarnContext(ctx, "seller：讀取儀表板的訂單狀態失敗，dashboard.order_status_counts 不設", "store_id", storeID, "error", err)
		return nil
	}
	pending, inProgress, closed, aftersales := count32(counts.PendingShipment), count32(counts.InProgress), count32(counts.Closed), count32(counts.Aftersales)
	if pending == nil || inProgress == nil || closed == nil || aftersales == nil {
		h.dashboardLog().ErrorContext(ctx, "seller：儀表板的訂單狀態數值超出範圍，dashboard.order_status_counts 不設", "store_id", storeID)
		return nil
	}
	return &pb.OrderStatusCounts{PendingShipmentCount: *pending, InProgressCount: *inProgress, ClosedCount: *closed, AftersalesCount: *aftersales}
}
