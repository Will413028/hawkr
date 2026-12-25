package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/preservation"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func newAssistantRetention(d *db.DB, jc jobs.Enqueuer, parties preservation.PartyAccounts, log *slog.Logger) *assistant.Retention {
	return assistant.NewRetention(assistant.RetentionDeps{DB: d, Jobs: jc, Parties: parties, Now: time.Now, Logger: log})
}

func subscribeAssistant(bus *events.Bus, r *assistant.Retention) {
	events.SubscribeNamed(bus, "assistant.buyer_erasable", r.OnBuyerErasable)
}

type assistantOrderReads interface {
	ListOrders(ctx context.Context, buyerID int64, f ordering.OrderFilter, after *ordering.OrderCursor, size int32) (ordering.OrderPage, error)
	BuyerOrderView(ctx context.Context, buyerID int64, orderNo string) (ordering.OrderDetail, error)
	OrderShipments(ctx context.Context, orderIDs []uuid.UUID) (map[uuid.UUID][]ordering.OrderShipment, error)
	OrderAfterSales(ctx context.Context, orderIDs []uuid.UUID) (map[uuid.UUID]ordering.AfterSales, error)
}

type assistantStores interface {
	StoreCards(ctx context.Context, storeIDs []int64) ([]seller.StoreCard, error)
}

type assistantOrders struct {
	orders assistantOrderReads
	stores assistantStores
}

var _ assistant.OrderReader = assistantOrders{}

func (a assistantOrders) storeNames(ctx context.Context, storeIDs []int64) (map[int64]string, error) {
	names := make(map[int64]string, len(storeIDs))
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

func (a assistantOrders) MyOrders(ctx context.Context, buyerID int64, q assistant.BuyerOrderQuery) (assistant.BuyerOrderList, error) {
	statuses := make([]ordering.Status, 0, len(q.Statuses))
	for _, code := range q.Statuses {
		statuses = append(statuses, ordering.Status(code))
	}
	page, err := a.orders.ListOrders(ctx, buyerID, ordering.OrderFilter{Statuses: statuses, PlacedFrom: q.PlacedFrom, Keyword: q.Keyword}, nil, q.Limit)
	if err != nil {
		return assistant.BuyerOrderList{}, err
	}
	orderIDs := make([]uuid.UUID, 0, len(page.Orders))
	storeIDs := make([]int64, 0, len(page.Orders))
	for _, o := range page.Orders {
		orderIDs = append(orderIDs, o.ID)
		storeIDs = append(storeIDs, o.StoreID)
	}
	shipments, err := a.orders.OrderShipments(ctx, orderIDs)
	if err != nil {
		return assistant.BuyerOrderList{}, err
	}
	afterSales, err := a.orders.OrderAfterSales(ctx, orderIDs)
	if err != nil {
		return assistant.BuyerOrderList{}, err
	}
	names, err := a.storeNames(ctx, storeIDs)
	if err != nil {
		return assistant.BuyerOrderList{}, err
	}
	out := assistant.BuyerOrderList{Orders: make([]assistant.BuyerOrder, 0, len(page.Orders)), More: page.Next != nil}
	for _, o := range page.Orders {
		out.Orders = append(out.Orders, assistantOrder(o, shipments[o.ID], afterSales[o.ID], names[o.StoreID], uitext.For(uitext.LocaleFrom(ctx))))
	}
	return out, nil
}

func (a assistantOrders) OrderDetail(ctx context.Context, buyerID int64, orderNo string) (assistant.BuyerOrder, error) {
	d, err := a.orders.BuyerOrderView(ctx, buyerID, orderNo)
	if err != nil {
		if errors.Is(err, ordering.ErrOrderNotFound) {
			return assistant.BuyerOrder{}, fmt.Errorf("%w: %w", assistant.ErrOrderNotFound, err)
		}
		return assistant.BuyerOrder{}, err
	}
	afterSales, err := a.orders.OrderAfterSales(ctx, []uuid.UUID{d.ID})
	if err != nil {
		return assistant.BuyerOrder{}, err
	}
	names, err := a.storeNames(ctx, []int64{d.StoreID})
	if err != nil {
		return assistant.BuyerOrder{}, err
	}
	return assistantOrder(d.Order, d.Shipments, afterSales[d.ID], names[d.StoreID], uitext.For(uitext.LocaleFrom(ctx))), nil
}

func assistantOrder(o ordering.Order, shipments []ordering.OrderShipment, afterSales ordering.AfterSales, sellerName string, text uitext.Text) assistant.BuyerOrder {
	out := assistant.BuyerOrder{
		OrderNo: o.OrderNo, Status: string(o.Status), SellerName: sellerName, Amount: o.PayableAmount, ShippingFee: o.ShippingFee,
		ShippingMethod: o.ShippingOptionName, PlacedAt: o.PlacedAt, HandlingDueAt: o.HandlingDueAt,
		CompletedAt: o.CompletedAt, CancelledAt: o.CancelledAt,
		AfterSale: latestAfterSale(afterSales),
	}
	for _, it := range o.Items {
		out.Items = append(out.Items, assistant.BuyerOrderItem{Title: it.ProductTitle, SKU: it.SkuName, Quantity: strconv.Itoa(int(it.Quantity)), Unit: unitName(text, it.Unit), Amount: it.LineTotal})
	}
	for _, s := range shipments {
		out.Shipments = append(out.Shipments, assistant.BuyerShipment{Carrier: string(s.Carrier), CarrierName: s.CarrierName, TrackingNo: s.TrackingNo, ShippedAt: s.ShippedAt})
	}
	return out
}

func unitName(text uitext.Text, code string) string {
	label, _ := text.CommonUnit(code)
	return label.String()
}

func returnIfUnanswered(reason ordering.ReturnReasonCode) string {
	if reason.SellerPaysShipping() {
		return assistant.UnansweredRefundsWithoutReturn
	}
	return assistant.UnansweredApprovesBuyerShips
}

func latestAfterSale(a ordering.AfterSales) *assistant.BuyerAfterSale {
	var latest *assistant.BuyerAfterSale
	for _, r := range a.ReturnRequests {
		if latest == nil || r.RequestedAt.After(latest.RequestedAt) {
			latest = &assistant.BuyerAfterSale{
				Kind: assistant.AfterSaleReturn, Status: string(r.Status), RequestedAt: r.RequestedAt, RespondDueAt: r.RespondDueAt, RejectReason: r.RejectReason,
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
			latest = &assistant.BuyerAfterSale{
				Kind: assistant.AfterSaleNotReceived, Status: string(r.Status), RequestedAt: r.ReportedAt, RespondDueAt: r.RespondDueAt,
				IfUnanswered: assistant.UnansweredRefunds, RejectReason: r.RejectReason, ClosedAt: r.ClosedAt, RefundCanceled: r.RefundRevoked,
			}
		}
	}
	return latest
}
