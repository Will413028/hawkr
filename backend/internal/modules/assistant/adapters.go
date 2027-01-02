package assistant

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/buyeragent"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	Logger *slog.Logger

	DB *db.DB

	LLM llm.Model

	Orders *ordering.Module

	Sellers *seller.Module

	Buyers *buyer.Module

	Now func() time.Time
}

type buyerGuard interface {
	RequireNotClosed(ctx context.Context, buyerID ids.BuyerID) error
}

type ports struct {
	DB     *db.DB
	LLM    llm.Model
	Orders buyeragent.Orders
	Buyers buyerGuard
	Now    func() time.Time
	Logger *slog.Logger
}

func portsOf(d Deps) ports {
	return ports{DB: d.DB, LLM: d.LLM, Now: d.Now, Logger: d.Logger, Orders: buyerOrders{orders: d.Orders, stores: d.Sellers}, Buyers: d.Buyers}
}

type RetentionDeps struct {
	DB           *db.DB
	Jobs         *jobs.Client
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type retentionPorts struct {
	DB            *db.DB
	Jobs          jobs.Enqueuer
	BuyerAccounts func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error)
	Now           func() time.Time
	Logger        *slog.Logger
	Preservation  *preservation.Module
}

func NewRetention(d RetentionDeps) *Retention {
	required.Deps("assistant.NewRetention", map[string]bool{"DB": d.DB == nil, "Jobs": d.Jobs == nil, "Now": d.Now == nil, "Logger": d.Logger == nil, "Preservation": d.Preservation == nil})
	return newRetention(retentionPorts{Preservation: d.Preservation, DB: d.DB, Jobs: d.Jobs, BuyerAccounts: buyer.AccountLookup(d.DB), Now: d.Now, Logger: d.Logger})
}

func newRetention(d retentionPorts) *Retention {
	return &Retention{svc: retention.New(retention.Deps{Preservation: d.Preservation, DB: d.DB, Jobs: d.Jobs, BuyerAccounts: d.BuyerAccounts, Now: d.Now, Logger: d.Logger})}
}

type orderViews interface {
	ListOrders(ctx context.Context, buyerID ids.BuyerID, f ordering.OrderFilter, after *ordering.OrderCursor, size int32) (ordering.OrderPage, error)
	BuyerOrderView(ctx context.Context, buyerID ids.BuyerID, orderNo string) (ordering.OrderDetail, error)
	OrderShipments(ctx context.Context, orderIDs []ids.OrderID) (map[ids.OrderID][]ordering.OrderShipment, error)
	OrderAfterSales(ctx context.Context, orderIDs []ids.OrderID) (map[ids.OrderID]ordering.AfterSales, error)
}

type storeNameReader interface {
	StoreCards(ctx context.Context, storeIDs []ids.StoreID) ([]seller.StoreCard, error)
}

type buyerOrders struct {
	orders orderViews
	stores storeNameReader
}

var _ buyeragent.Orders = buyerOrders{}

func (a buyerOrders) storeNames(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]string, error) {
	names := make(map[ids.StoreID]string, len(storeIDs))
	if len(storeIDs) == 0 {
		return names, nil
	}
	cards, err := a.stores.StoreCards(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	for _, c := range cards {
		if c.Name != nil {
			names[c.StoreID] = *c.Name
		}
	}
	return names, nil
}

func (a buyerOrders) MyOrders(ctx context.Context, buyerID ids.BuyerID, q BuyerOrderQuery) (BuyerOrderList, error) {
	statuses := make([]ordering.Status, 0, len(q.Statuses))
	for _, code := range q.Statuses {
		statuses = append(statuses, ordering.Status(code))
	}
	page, err := a.orders.ListOrders(ctx, buyerID, ordering.OrderFilter{Statuses: statuses, PlacedFrom: q.PlacedFrom, Keyword: q.Keyword}, nil, q.Limit)
	if err != nil {
		return BuyerOrderList{}, err
	}
	orderIDs := make([]ids.OrderID, 0, len(page.Orders))
	storeIDs := make([]ids.StoreID, 0, len(page.Orders))
	for _, o := range page.Orders {
		orderIDs = append(orderIDs, o.ID)
		storeIDs = append(storeIDs, o.StoreID)
	}
	shipments, err := a.orders.OrderShipments(ctx, orderIDs)
	if err != nil {
		return BuyerOrderList{}, err
	}
	afterSales, err := a.orders.OrderAfterSales(ctx, orderIDs)
	if err != nil {
		return BuyerOrderList{}, err
	}
	names, err := a.storeNames(ctx, storeIDs)
	if err != nil {
		return BuyerOrderList{}, err
	}
	out := BuyerOrderList{Orders: make([]BuyerOrder, 0, len(page.Orders)), More: page.Next != nil}
	for _, o := range page.Orders {
		out.Orders = append(out.Orders, assistantOrder(o, shipments[o.ID], afterSales[o.ID], names[o.StoreID], uitext.For(uitext.LocaleFrom(ctx))))
	}
	return out, nil
}

func (a buyerOrders) OrderDetail(ctx context.Context, buyerID ids.BuyerID, orderNo string) (BuyerOrder, error) {
	d, err := a.orders.BuyerOrderView(ctx, buyerID, orderNo)
	if err != nil {
		if errors.Is(err, ordering.ErrOrderNotFound) {
			return BuyerOrder{}, fmt.Errorf("%w: %w", ErrOrderNotFound, err)
		}
		return BuyerOrder{}, err
	}
	afterSales, err := a.orders.OrderAfterSales(ctx, []ids.OrderID{d.ID})
	if err != nil {
		return BuyerOrder{}, err
	}
	names, err := a.storeNames(ctx, []ids.StoreID{d.StoreID})
	if err != nil {
		return BuyerOrder{}, err
	}
	return assistantOrder(d.Order, d.Shipments, afterSales[d.ID], names[d.StoreID], uitext.For(uitext.LocaleFrom(ctx))), nil
}

func assistantOrder(o ordering.Order, shipments []ordering.OrderShipment, afterSales ordering.AfterSales, sellerName string, text uitext.Text) BuyerOrder {
	out := BuyerOrder{
		OrderNo: o.OrderNo, Status: string(o.Status), SellerName: sellerName, Amount: o.PayableAmount, ShippingFee: o.ShippingFee,
		ShippingMethod: o.ShippingOptionName, PlacedAt: o.PlacedAt, HandlingDueAt: o.HandlingDueAt,
		CompletedAt: o.CompletedAt, CancelledAt: o.CancelledAt,
		AfterSale: latestAfterSale(afterSales),
	}
	for _, it := range o.Items {
		out.Items = append(out.Items, BuyerOrderItem{Title: it.ProductTitle, SKU: it.SkuName, Quantity: strconv.Itoa(int(it.Quantity)), Unit: unitName(text, it.Unit), Amount: it.LineTotal})
	}
	for _, s := range shipments {
		out.Shipments = append(out.Shipments, BuyerShipment{Carrier: string(s.Carrier), CarrierName: s.CarrierName, TrackingNo: s.TrackingNo, ShippedAt: s.ShippedAt})
	}
	return out
}

func unitName(text uitext.Text, code string) string {
	label, _ := text.CommonUnit(code)
	return label.String()
}

func returnIfUnanswered(reason ordering.ReturnReasonCode) string {
	if reason.SellerPaysShipping() {
		return UnansweredRefundsWithoutReturn
	}
	return UnansweredApprovesBuyerShips
}

func latestAfterSale(a ordering.AfterSales) *BuyerAfterSale {
	var latest *BuyerAfterSale
	for _, r := range a.ReturnRequests {
		if latest == nil || r.RequestedAt.After(latest.RequestedAt) {
			latest = &BuyerAfterSale{
				Kind: AfterSaleReturn, Status: string(r.Status), RequestedAt: r.RequestedAt, RespondDueAt: r.RespondDueAt, RejectReason: r.RejectReason,
				IfUnanswered: returnIfUnanswered(r.Reason), ItemSentBack: r.ShippedBackAt != nil,
				ShipBackDueAt: r.ShipBackDueAt, ConfirmDueAt: r.ConfirmDueAt, RefundAmount: r.RefundAmount, ClosedAt: r.ClosedAt, RefundCanceled: r.RefundRevoked,
			}
			if r.RefundRevoked {
				latest.RefundAmount = nil
			}
		}
	}
	for _, r := range a.NotReceivedReports {
		if latest == nil || r.ReportedAt.After(latest.RequestedAt) {
			latest = &BuyerAfterSale{
				Kind: AfterSaleNotReceived, Status: string(r.Status), RequestedAt: r.ReportedAt, RespondDueAt: r.RespondDueAt,
				IfUnanswered: UnansweredRefunds, RejectReason: r.RejectReason, ClosedAt: r.ClosedAt, RefundCanceled: r.RefundRevoked,
			}
		}
	}
	return latest
}
