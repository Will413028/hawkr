package ordering

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1/orderingv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Reads interface {
	ListOrders(ctx context.Context, buyerID ids.BuyerID, f modordering.OrderFilter, after *modordering.OrderCursor, size int32) (modordering.OrderPage, error)
	BuyerOrderView(ctx context.Context, buyerID ids.BuyerID, orderNo string) (modordering.OrderDetail, error)
	BuyerOrderStatusCounts(ctx context.Context, buyerID ids.BuyerID) (map[modordering.Status]int64, error)
	ListSellerOrders(ctx context.Context, storeID ids.StoreID, f modordering.SellerOrderFilter, after *modordering.OrderCursor, size int32) (modordering.OrderPage, error)
	SellerOrderView(ctx context.Context, storeID ids.StoreID, orderNo string) (modordering.OrderDetail, error)
	SellerOrderStatusCounts(ctx context.Context, storeID ids.StoreID) (modordering.SellerOrderStatusCounts, error)
	StoreOrder(ctx context.Context, storeID ids.StoreID, orderNo string) (modordering.Order, error)
}

type Delegated = httpdelegation.Runner

type cursor struct {
	PlacedAt int64       `json:"t"`
	ID       ids.OrderID `json:"i"`
}

func (c cursor) Valid() bool { return !c.ID.IsZero() }

type afterSaleCursor struct {
	PlacedAt int64               `json:"t"`
	ID       ids.AfterSaleCaseID `json:"i"`
}

func (c afterSaleCursor) Valid() bool { return !c.ID.IsZero() }

func decodeCursor(scope, token string) (*modordering.OrderCursor, error) {
	c, err := rpc.ValidCursor[cursor](scope, token)
	if err != nil || c == nil {
		return nil, err
	}
	return &modordering.OrderCursor{PlacedAt: time.UnixMicro(c.PlacedAt).UTC(), ID: c.ID}, nil
}

func decodeAfterSaleCursor(scope, token string) (*modordering.AfterSaleCursor, error) {
	c, err := rpc.ValidCursor[afterSaleCursor](scope, token)
	if err != nil || c == nil {
		return nil, err
	}
	return &modordering.AfterSaleCursor{CreatedAt: time.UnixMicro(c.PlacedAt).UTC(), ID: c.ID}, nil
}

func nextToken(scope string, next *modordering.OrderCursor) string {
	if next == nil {
		return ""
	}
	return rpc.TokenFor(scope, cursor{PlacedAt: next.PlacedAt.UnixMicro(), ID: next.ID})
}

func nextAfterSaleToken(scope string, next *modordering.AfterSaleCursor) string {
	if next == nil {
		return ""
	}
	return rpc.TokenFor(scope, afterSaleCursor{PlacedAt: next.CreatedAt.UnixMicro(), ID: next.ID})
}

var pagePaths = rpc.FieldPaths{"PageSize": "page_size"}

func pageSize(raw int32) (int32, error) {
	size, err := pagination.PageSize(raw, modordering.DefaultOrderPageSize, modordering.MaxOrderPageSize)
	if err != nil {
		return 0, rpc.WithFieldPaths(err, pagePaths)
	}
	return size, nil
}

func parseStatuses(in []pb.OrderStatus) ([]modordering.Status, error) {
	var out []modordering.Status
	for _, s := range in {
		status := rpc.EnumFromProto[modordering.Status](s)
		if toOrderStatus(status) == pb.OrderStatus_ORDER_STATUS_UNSPECIFIED {
			return nil, rpc.DeveloperFieldError("statuses", "statuses contains an invalid order status")
		}
		if !slices.Contains(out, status) {
			out = append(out, status)
		}
	}
	slices.Sort(out)
	return out, nil
}

func statusKey(statuses []modordering.Status) string {
	parts := make([]string, len(statuses))
	for i, s := range statuses {
		parts[i] = string(s)
	}
	return strings.Join(parts, ",")
}

func parseOptionalID(path, raw string) (ids.StoreID, error) {
	if raw == "" {
		return ids.StoreID{}, nil
	}
	return rpc.ParseEntityID[ids.StoreID](path, raw)
}

func parseOptionalBuyerID(path, raw string) (ids.BuyerID, error) {
	if raw == "" {
		return ids.BuyerID{}, nil
	}
	return rpc.ParseEntityID[ids.BuyerID](path, raw)
}

func parseOrderNo(l uitext.Locale, raw string) (string, error) {
	if raw == "" || utf8.RuneCountInString(raw) > modordering.MaxOrderNoRunes || !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return "", rpc.UserFieldError("order_no", text.OrderingOrderNoRequired(l, text.OrderingOrderNoRequiredArgs{Max: 64}))
	}
	return raw, nil
}

func parseTime(path string, t *timestamppb.Timestamp) (time.Time, error) {
	if t == nil {
		return time.Time{}, nil
	}
	if err := t.CheckValid(); err != nil {
		return time.Time{}, rpc.DeveloperFieldError(path, path+" is not a valid time")
	}
	return t.AsTime(), nil
}

func (h *App) itemStates(ctx context.Context, buyerID ids.BuyerID, orders []modordering.Order) (map[ids.OrderItemID]review.ItemState, error) {
	var items []review.StateCandidate
	for _, o := range orders {
		var completedAt time.Time
		if o.CompletedAt != nil {
			completedAt = *o.CompletedAt
		}
		for _, line := range o.Items {
			c := review.StateCandidate{OrderItemID: line.ID, OrderStatus: string(o.Status), CompletedAt: completedAt, FullyRefunded: o.FullyRefunded}
			if line.ProductID != nil {
				c.ProductID = *line.ProductID
			}
			items = append(items, c)
		}
	}
	return h.reviews.ItemStates(ctx, buyerID, items)
}

func (h *App) ListOrders(ctx context.Context, req *connect.Request[pb.ListOrdersRequest]) (*connect.Response[pb.ListOrdersResponse], error) {
	buyerID, err := h.caller.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	size, err := pageSize(req.Msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	statuses, err := parseStatuses(req.Msg.GetStatuses())
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(orderingv1connect.OrderingAppServiceListOrdersProcedure, buyerID.String(), statusKey(statuses))
	after, err := decodeCursor(scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.ListOrders(ctx, buyerID, modordering.OrderFilter{Statuses: statuses}, after, size)
	if err != nil {
		return nil, err
	}
	images, err := h.views.lineImages(ctx, page.Orders)
	if err != nil {
		return nil, err
	}
	cards, err := h.views.storeCards(ctx, page.Orders)
	if err != nil {
		return nil, err
	}
	states, err := h.itemStates(ctx, buyerID, page.Orders)
	if err != nil {
		return nil, err
	}
	refunds, err := h.m.OrderRefunds(ctx, page.Orders)
	if err != nil {
		return nil, err
	}
	afterSales, err := h.m.OrderAfterSales(ctx, orderIDs(page.Orders))
	if err != nil {
		return nil, err
	}
	out := &pb.ListOrdersResponse{Orders: make([]*pb.BuyerOrderListItem, len(page.Orders)), NextPageToken: nextToken(scope, page.Next)}
	for i, order := range page.Orders {
		lines, err := toLines(order, images, states)
		if err != nil {
			return nil, err
		}
		amounts, err := toAmounts(order)
		if err != nil {
			return nil, err
		}
		refund, err := toRefunds(order, refunds)
		if err != nil {
			return nil, err
		}
		out.Orders[i] = &pb.BuyerOrderListItem{
			OrderNo: order.OrderNo, Status: toOrderStatus(order.Status), Store: cards[order.StoreID], Lines: lines,
			PayableAmount: amounts.PayableAmount, PlacedAt: timestamppb.New(order.PlacedAt), PaymentDueAt: timestamppb.New(order.PaymentDueAt),
			Refunds: refund, AfterSale: currentSummary(order, afterSales),
		}
	}
	return connect.NewResponse(out), nil
}

func (h *App) GetOrder(ctx context.Context, req *connect.Request[pb.GetOrderRequest]) (*connect.Response[pb.GetOrderResponse], error) {
	buyerID, err := h.caller.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	orderNo, err := parseOrderNo(uitext.LocaleFrom(ctx), req.Msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	d, err := h.m.BuyerOrderView(ctx, buyerID, orderNo)
	if err != nil {
		return nil, err
	}
	one := []modordering.Order{d.Order}
	images, err := h.views.lineImages(ctx, one)
	if err != nil {
		return nil, err
	}
	cards, err := h.views.storeCards(ctx, one)
	if err != nil {
		return nil, err
	}
	states, err := h.itemStates(ctx, buyerID, one)
	if err != nil {
		return nil, err
	}
	lines, err := toLines(d.Order, images, states)
	if err != nil {
		return nil, err
	}
	amounts, err := toAmounts(d.Order)
	if err != nil {
		return nil, err
	}
	refunds, err := h.m.OrderRefunds(ctx, one)
	if err != nil {
		return nil, err
	}
	refund, err := toRefunds(d.Order, refunds)
	if err != nil {
		return nil, err
	}
	afterSales, sellerRefunds, err := h.orderAfterSales(ctx, d.Order, refunds, false)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetOrderResponse{Order: &pb.BuyerOrder{
		OrderNo: d.OrderNo, Status: toOrderStatus(d.Status), Source: rpc.EnumToProto[pb.OrderSource](d.Source), Store: cards[d.StoreID],
		Lines: lines, Amounts: amounts, Recipient: toRecipient(d.Recipient), BuyerNote: d.BuyerNote, ShippingOptionName: d.ShippingOptionName,
		HandlingDays: d.HandlingDays, Shipments: toShipments(d.Shipments), Cancellation: toCancellation(d.Cancellation), Timeline: toTimeline(d.Order),
		Refunds: refund, AfterSales: afterSales, SellerRefunds: sellerRefunds,
		PersonalDataClearedAt: optionalTime(d.PersonalDataClearedAt),
	}}), nil
}

func (h *App) GetOrderStatusCounts(ctx context.Context, _ *connect.Request[pb.GetOrderStatusCountsRequest]) (*connect.Response[pb.GetOrderStatusCountsResponse], error) {
	buyerID, err := h.caller.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	counts, err := h.m.BuyerOrderStatusCounts(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetOrderStatusCountsResponse{
		PendingPayment: counts[modordering.StatusPendingPayment], Paid: counts[modordering.StatusPaid], Shipped: counts[modordering.StatusShipped],
		Completed: counts[modordering.StatusCompleted], Cancelled: counts[modordering.StatusCancelled],
	}), nil
}

func (h *App) sellerRead(ctx context.Context, resourceID string, fn func(ctx context.Context, storeID ids.StoreID, delegated bool) error) error {
	if c, err := httpdelegation.CallerFrom(ctx); err == nil {
		return httpdelegation.Read(ctx, h.delegated, c, resourceID, func(ctx context.Context, st seller.Store) error {
			return fn(ctx, st.StoreID, true)
		})
	}
	st, err := h.caller.Store(ctx)
	if err != nil {
		return err
	}
	return fn(ctx, st.StoreID, false)
}

func orderIDs(orders []modordering.Order) []ids.OrderID {
	out := make([]ids.OrderID, len(orders))
	for i, o := range orders {
		out[i] = o.ID
	}
	return out
}

func recipientFor(r modordering.Recipient, delegated bool) *pb.OrderRecipient {
	if delegated {
		return toMaskedRecipient(r)
	}
	return toRecipient(r)
}

func buyerNoteFor(note string, delegated bool) string {
	if delegated {
		return ""
	}
	return note
}

func (h *App) ListSellerOrders(ctx context.Context, req *connect.Request[pb.ListSellerOrdersRequest]) (*connect.Response[pb.ListSellerOrdersResponse], error) {
	msg := req.Msg
	size, err := pageSize(msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	statuses, err := parseStatuses(msg.GetStatuses())
	if err != nil {
		return nil, err
	}
	buyerID, err := parseOptionalBuyerID("buyer_id", msg.GetBuyerId())
	if err != nil {
		return nil, err
	}
	from, err := parseTime("placed_from", msg.GetPlacedFrom())
	if err != nil {
		return nil, err
	}
	to, err := parseTime("placed_to", msg.GetPlacedTo())
	if err != nil {
		return nil, err
	}
	if !from.IsZero() && !to.IsZero() && !from.Before(to) {
		return nil, rpc.UserFieldError("placed_to", text.CommonEndBeforeStart(uitext.LocaleFrom(ctx)))
	}
	keyword := trimtext.Trim(msg.GetKeyword())
	if utf8.RuneCountInString(keyword) > modordering.MaxOrderKeywordRunes || strings.ContainsRune(keyword, 0) {
		return nil, rpc.UserFieldError("keyword", text.CommonTooLong(uitext.LocaleFrom(ctx), text.CommonTooLongArgs{Max: modordering.MaxOrderKeywordRunes}))
	}
	filter := modordering.SellerOrderFilter{Statuses: statuses, BuyerID: buyerID, PlacedFrom: from, PlacedTo: to, Keyword: keyword}
	out := &pb.ListSellerOrdersResponse{}
	err = h.sellerRead(ctx, "", func(ctx context.Context, storeID ids.StoreID, delegated bool) error {
		scope := rpc.FilterScope(orderingv1connect.OrderingAppServiceListSellerOrdersProcedure, storeID.String(), statusKey(statuses),
			buyerID.String(), from.Format(time.RFC3339Nano), to.Format(time.RFC3339Nano), keyword)
		after, err := decodeCursor(scope, msg.GetPageToken())
		if err != nil {
			return err
		}
		filter.MatchRecipient = !delegated
		page, err := h.m.ListSellerOrders(ctx, storeID, filter, after, size)
		if err != nil {
			return err
		}
		images, err := h.views.lineImages(ctx, page.Orders)
		if err != nil {
			return err
		}
		buyers, err := h.views.buyerViews(ctx, page.Orders)
		if err != nil {
			return err
		}
		refunds, err := h.m.OrderRefunds(ctx, page.Orders)
		if err != nil {
			return err
		}
		afterSales, err := h.m.OrderAfterSales(ctx, orderIDs(page.Orders))
		if err != nil {
			return err
		}
		out.NextPageToken = nextToken(scope, page.Next)
		out.Orders = make([]*pb.SellerOrderListItem, len(page.Orders))
		for i, order := range page.Orders {
			lines, err := toLines(order, images, nil)
			if err != nil {
				return err
			}
			amounts, err := toAmounts(order)
			if err != nil {
				return err
			}
			refund, err := toRefunds(order, refunds)
			if err != nil {
				return err
			}
			out.Orders[i] = &pb.SellerOrderListItem{
				OrderNo: order.OrderNo, Status: toOrderStatus(order.Status), Buyer: buyers[order.BuyerID], Recipient: recipientFor(order.Recipient, delegated),
				Lines: lines, PayableAmount: amounts.PayableAmount, PlacedAt: timestamppb.New(order.PlacedAt), HandlingDueAt: optionalTime(order.HandlingDueAt),
				Refunds: refund, AfterSale: currentSummary(order, afterSales),
				PersonalDataClearedAt: optionalTime(order.PersonalDataClearedAt), PaidAt: optionalTime(order.PaidAt),
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) GetSellerOrder(ctx context.Context, req *connect.Request[pb.GetSellerOrderRequest]) (*connect.Response[pb.GetSellerOrderResponse], error) {
	orderNo, err := parseOrderNo(uitext.LocaleFrom(ctx), req.Msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	out := &pb.GetSellerOrderResponse{}
	err = h.sellerRead(ctx, orderNo, func(ctx context.Context, storeID ids.StoreID, delegated bool) error {
		d, err := h.m.SellerOrderView(ctx, storeID, orderNo)
		if err != nil {
			return err
		}
		one := []modordering.Order{d.Order}
		images, err := h.views.lineImages(ctx, one)
		if err != nil {
			return err
		}
		buyers, err := h.views.buyerViews(ctx, one)
		if err != nil {
			return err
		}
		lines, err := toLines(d.Order, images, nil)
		if err != nil {
			return err
		}
		amounts, err := toAmounts(d.Order)
		if err != nil {
			return err
		}
		refunds, err := h.m.OrderRefunds(ctx, one)
		if err != nil {
			return err
		}
		refund, err := toRefunds(d.Order, refunds)
		if err != nil {
			return err
		}
		afterSales, sellerRefunds, err := h.orderAfterSales(ctx, d.Order, refunds, delegated)
		if err != nil {
			return err
		}
		out.Order = &pb.SellerOrder{
			OrderNo: d.OrderNo, Status: toOrderStatus(d.Status), Source: rpc.EnumToProto[pb.OrderSource](d.Source), Buyer: buyers[d.BuyerID],
			Lines: lines, Amounts: amounts, Recipient: recipientFor(d.Recipient, delegated), BuyerNote: buyerNoteFor(d.BuyerNote, delegated), ShippingOptionName: d.ShippingOptionName,
			HandlingDays: d.HandlingDays, Shipments: toShipments(d.Shipments), Cancellation: toCancellation(d.Cancellation), Timeline: toTimeline(d.Order),
			Refunds: refund, AfterSales: afterSales, SellerRefunds: sellerRefunds,
			PersonalDataClearedAt: optionalTime(d.PersonalDataClearedAt),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) GetSellerOrderStatusCounts(ctx context.Context, _ *connect.Request[pb.GetSellerOrderStatusCountsRequest]) (*connect.Response[pb.GetSellerOrderStatusCountsResponse], error) {
	out := &pb.GetSellerOrderStatusCountsResponse{}
	err := h.sellerRead(ctx, "", func(ctx context.Context, storeID ids.StoreID, _ bool) error {
		c, err := h.m.SellerOrderStatusCounts(ctx, storeID)
		if err != nil {
			return err
		}
		out.PendingShipment, out.InProgress, out.Closed, out.Aftersales = c.PendingShipment, c.InProgress, c.Closed, c.Aftersales
		return nil
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) RevealRecipientContact(ctx context.Context, req *connect.Request[pb.RevealRecipientContactRequest]) (*connect.Response[pb.RevealRecipientContactResponse], error) {
	if _, err := httpdelegation.CallerFrom(ctx); err != nil {
		if _, err := h.caller.Account(ctx); err != nil {
			return nil, err
		}
		return nil, rpc.CommonFailure(ctx, connect.CodePermissionDenied)
	}
	orderNo, err := parseOrderNo(uitext.LocaleFrom(ctx), req.Msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	out := &pb.RevealRecipientContactResponse{}
	err = h.sellerRead(ctx, orderNo, func(ctx context.Context, storeID ids.StoreID, _ bool) error {
		d, err := h.m.SellerOrderView(ctx, storeID, orderNo)
		if err != nil {
			return err
		}
		if d.PersonalDataClearedAt != nil {
			return modordering.ErrPersonalDataCleared
		}
		out.Recipient, out.BuyerNote = toRecipient(d.Recipient), d.BuyerNote
		return nil
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}
