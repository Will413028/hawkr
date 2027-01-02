package ordering

import (
	"context"
	"fmt"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/blocks"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/ordering/v1"
	adminconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/ordering/v1/orderingv1connect"
	paymentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/payment/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1"
	httppayment "github.com/Will413028/hawkr/backend/internal/httpapi/payment"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type AdminReads interface {
	SearchOrders(ctx context.Context, f modordering.SearchOrderFilter, after *modordering.OrderCursor, size int32) (modordering.OrderPage, error)
	AdminOrderView(ctx context.Context, orderNo string) (modordering.AdminOrderDetail, error)
	AdminRevealRecipient(ctx context.Context, actor adminaudit.Actor, orderNo string, grounds modordering.RevealGrounds) (modordering.RevealedContact, error)
	AdminRevealReturnDetails(ctx context.Context, actor adminaudit.Actor, returnID ids.ReturnRequestID, grounds modordering.RevealGrounds) (modordering.RevealedReturn, error)
	OrderRefunds(ctx context.Context, orders []modordering.Order) (map[ids.OrderID][]modordering.OrderRefund, error)
	WaiveRefund(ctx context.Context, actor adminaudit.Actor, refundID ids.RefundID, reason string) error
}

type AdminPayments interface {
	ListPaymentRefunds(ctx context.Context, f payment.RefundFilter, after *payment.RecordCursor[ids.RefundID], size int32) (payment.RefundRecordPage, error)
	ListPaymentMovements(ctx context.Context, f payment.MovementFilter, after *payment.RecordCursor[ids.MovementID], size int32) (payment.MovementRecordPage, error)
}

const paymentRecordPageSize = 100

var revealPaths = rpc.FieldPaths{"reason": "reason", "case_reference": "case_reference"}

type Admin struct {
	m        AdminReads
	payments AdminPayments
	views    views
}

var _ adminconnect.OrderingAdminServiceHandler = (*Admin)(nil)

func NewAdmin(m AdminReads, payments AdminPayments, buyers blocks.BuyerDisplays, cards StoreCards, products ProductCards, images rpc.Images, now func() time.Time) (*Admin, error) {
	switch {
	case m == nil:
		return nil, fmt.Errorf("httpapi/ordering: admin needs the ordering module")
	case payments == nil:
		return nil, fmt.Errorf("httpapi/ordering: admin needs payment records")
	case buyers == nil || cards == nil || products == nil || now == nil:
		return nil, fmt.Errorf("httpapi/ordering: admin needs buyer displays, store cards, product cards and a clock")
	}
	return &Admin{m: m, payments: payments, views: views{images: images, products: products, buyers: buyers, cards: cards, now: now}}, nil
}

func (h *Admin) SearchOrders(ctx context.Context, req *connect.Request[adminpb.SearchOrdersRequest]) (*connect.Response[adminpb.SearchOrdersResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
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
	storeID, err := parseOptionalID("store_id", msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	orderNo := msg.GetOrderNo()
	if orderNo != "" {
		if orderNo, err = parseOrderNo(uitext.LocaleFrom(ctx), orderNo); err != nil {
			return nil, err
		}
	}
	scope := rpc.FilterScope(adminconnect.OrderingAdminServiceSearchOrdersProcedure, orderNo, buyerID.String(), storeID.String(), statusKey(statuses))
	after, err := decodeCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.SearchOrders(ctx, modordering.SearchOrderFilter{OrderNo: orderNo, BuyerID: buyerID, StoreID: storeID, Statuses: statuses}, after, size)
	if err != nil {
		return nil, err
	}
	buyers, err := h.views.buyerViews(ctx, page.Orders)
	if err != nil {
		return nil, err
	}
	cards, err := h.views.storeCards(ctx, page.Orders)
	if err != nil {
		return nil, err
	}
	out := &adminpb.SearchOrdersResponse{Orders: make([]*adminpb.AdminOrderListItem, len(page.Orders)), NextPageToken: nextToken(scope, page.Next)}
	for i, o := range page.Orders {
		amounts, err := toAmounts(o)
		if err != nil {
			return nil, err
		}
		out.Orders[i] = &adminpb.AdminOrderListItem{
			OrderNo: o.OrderNo, Status: toOrderStatus(o.Status), Source: rpc.EnumToProto[pb.OrderSource](o.Source), Buyer: buyers[o.BuyerID],
			Store: cards[o.StoreID], PayableAmount: amounts.PayableAmount, PlacedAt: timestamppb.New(o.PlacedAt),
		}
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) GetOrder(ctx context.Context, req *connect.Request[adminpb.GetOrderRequest]) (*connect.Response[adminpb.GetOrderResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	orderNo, err := parseOrderNo(uitext.LocaleFrom(ctx), req.Msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	d, err := h.m.AdminOrderView(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	one := []modordering.Order{d.Order}
	images, err := h.views.lineImages(ctx, one)
	if err != nil {
		return nil, err
	}
	buyers, err := h.views.buyerViews(ctx, one)
	if err != nil {
		return nil, err
	}
	cards, err := h.views.storeCards(ctx, one)
	if err != nil {
		return nil, err
	}
	lines, err := toLines(d.Order, images, nil)
	if err != nil {
		return nil, err
	}
	amounts, err := toAmounts(d.Order)
	if err != nil {
		return nil, err
	}
	out := &adminpb.GetOrderResponse{Order: &adminpb.AdminOrder{
		OrderNo: d.OrderNo, Status: toOrderStatus(d.Status), Source: rpc.EnumToProto[pb.OrderSource](d.Source), Buyer: buyers[d.BuyerID], Store: cards[d.StoreID],
		Lines: lines, Amounts: amounts, Recipient: toMaskedRecipient(d.Recipient), ShippingOptionName: d.ShippingOptionName,
		HandlingDays: d.HandlingDays, Shipments: toShipments(d.Shipments), Cancellation: toCancellation(d.Cancellation), Timeline: toTimeline(d.Order),
		PersonalDataClearedAt: optionalTime(d.PersonalDataClearedAt),
	}}
	refunds, err := h.m.OrderRefunds(ctx, one)
	if err != nil {
		return nil, err
	}
	if out.ReturnRequests, err = toReturnRequests(d.Order, d.ReturnRequests, refunds); err != nil {
		return nil, err
	}
	if out.NotReceivedReports, err = toNotReceivedReports(d.Order, d.NotReceivedReports, refunds); err != nil {
		return nil, err
	}
	for _, r := range d.SellerRefunds {
		p, err := toSellerRefund(d.Order, r, refunds)
		if err != nil {
			return nil, err
		}
		out.SellerRefunds = append(out.SellerRefunds, p)
	}
	if out.Refunds, err = h.refunds(ctx, d.OrderNo); err != nil {
		return nil, err
	}
	if out.Movements, err = h.movements(ctx, d.OrderNo); err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) RevealRecipientContact(ctx context.Context, req *connect.Request[adminpb.RevealRecipientContactRequest]) (*connect.Response[adminpb.RevealRecipientContactResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	orderNo, err := parseOrderNo(uitext.LocaleFrom(ctx), req.Msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	grounds := modordering.RevealGrounds{
		Reason:        rpc.EnumFromProto[modordering.RevealReason](req.Msg.GetReason()),
		CaseReference: req.Msg.GetCaseReference(),
	}
	r, err := h.m.AdminRevealRecipient(ctx, adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure}, orderNo, grounds)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, revealPaths)
	}
	return connect.NewResponse(&adminpb.RevealRecipientContactResponse{Recipient: toRecipient(r.Recipient), BuyerNote: r.BuyerNote}), nil
}

func (h *Admin) RevealReturnDetails(ctx context.Context, req *connect.Request[adminpb.RevealReturnDetailsRequest]) (*connect.Response[adminpb.RevealReturnDetailsResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := ids.Parse[ids.ReturnRequestID](req.Msg.GetReturnRequestId())
	if err != nil {
		return nil, rpc.DeveloperFieldError("return_request_id", "return_request_id is not a valid ID")
	}
	grounds := modordering.RevealGrounds{
		Reason:        rpc.EnumFromProto[modordering.RevealReason](req.Msg.GetReason()),
		CaseReference: req.Msg.GetCaseReference(),
	}
	r, err := h.m.AdminRevealReturnDetails(ctx, adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure}, id, grounds)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, revealPaths)
	}
	out := &adminpb.RevealReturnDetailsResponse{ReturnAddress: toReturnAddress(r.ReturnAddress, false)}
	for _, e := range r.Evidence {
		out.Evidence = append(out.Evidence, &pb.AfterSaleEvidence{
			Id: e.ID.String(), Role: rpc.EnumToProto[pb.AfterSaleEvidenceRole](e.Role), Url: adminEvidencePath + e.ID.String(),
		})
	}
	if r.Label != nil {
		out.ReturnLabelUrl = adminEvidencePath + r.Label.ID.String()
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) WaiveOrderRefund(ctx context.Context, req *connect.Request[adminpb.WaiveOrderRefundRequest]) (*connect.Response[adminpb.WaiveOrderRefundResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.RefundID]("refund_id", req.Msg.GetRefundId())
	if err != nil {
		return nil, err
	}
	if err := h.m.WaiveRefund(ctx, adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure}, id, req.Msg.GetReason()); err != nil {
		return nil, rpc.WithFieldPaths(err, rpc.FieldPaths{"Reason": "reason"})
	}
	return connect.NewResponse(&adminpb.WaiveOrderRefundResponse{}), nil
}

func (h *Admin) refunds(ctx context.Context, orderNo string) ([]*paymentpb.PaymentRefund, error) {
	var out []*paymentpb.PaymentRefund
	var after *payment.RecordCursor[ids.RefundID]
	for {
		page, err := h.payments.ListPaymentRefunds(ctx, payment.RefundFilter{OrderNo: orderNo}, after, paymentRecordPageSize)
		if err != nil {
			return nil, fmt.Errorf("httpapi/ordering: read refunds: %w", err)
		}
		for _, r := range page.Records {
			p, err := httppayment.ToAdminRefund(r)
			if err != nil {
				return nil, err
			}
			out = append(out, p)
		}
		if page.Next == nil {
			return out, nil
		}
		after = page.Next
	}
}

func (h *Admin) movements(ctx context.Context, orderNo string) ([]*paymentpb.PaymentMovement, error) {
	var out []*paymentpb.PaymentMovement
	var after *payment.RecordCursor[ids.MovementID]
	for {
		page, err := h.payments.ListPaymentMovements(ctx, payment.MovementFilter{OrderNo: orderNo}, after, paymentRecordPageSize)
		if err != nil {
			return nil, fmt.Errorf("httpapi/ordering: read transfers: %w", err)
		}
		for _, r := range page.Records {
			p, err := httppayment.ToAdminMovement(r.Movement, r.PaymentID, r.OrderNo, r.ExternalID)
			if err != nil {
				return nil, err
			}
			out = append(out, p)
		}
		if page.Next == nil {
			return out, nil
		}
		after = page.Next
	}
}

func toReturnRequests(o modordering.Order, in []modordering.ReturnRequest, refunds map[ids.OrderID][]modordering.OrderRefund) ([]*adminpb.ReturnRequest, error) {
	amounts := rpc.NewAmounts(o.Currency)
	out := make([]*adminpb.ReturnRequest, len(in))
	for i, r := range in {
		refund, err := refundOf(o, r.ID.UUID(), refunds)
		if err != nil {
			return nil, err
		}
		var buyerPhotos, sellerPhotos int32
		for _, e := range r.Evidence {
			switch e.Role {
			case modordering.EvidenceBuyerClaim:
				buyerPhotos++
			case modordering.EvidenceSellerInspection:
				sellerPhotos++
			case modordering.EvidenceReturnLabel:
			}
		}
		out[i] = &adminpb.ReturnRequest{
			Id: r.ID.String(), Status: rpc.EnumToProto[pb.ReturnRequestStatus](r.Status), Reason: rpc.EnumToProto[pb.ReturnReason](r.Reason),
			Description: r.Description, RequestedAt: timestamppb.New(r.RequestedAt), RespondDueAt: timestamppb.New(r.RespondDueAt),
			RespondedAt: optionalTime(r.RespondedAt), RejectReason: r.RejectReason, ShipBackDueAt: optionalTime(r.ShipBackDueAt),
			ReturnCarrier: ToCarrier(r.ReturnCarrier), ReturnTrackingNo: r.ReturnTrackingNo, ShippedBackAt: optionalTime(r.ShippedBackAt),
			ConfirmDueAt: optionalTime(r.ConfirmDueAt), ReceivedAt: optionalTime(r.ReceivedAt), RefundAmount: amounts.Opt(r.RefundAmount),
			ShortRefundReason: r.ShortRefundReason, ClosedAt: optionalTime(r.ClosedAt),
			ReturnAddress: toReturnAddress(r.ReturnAddress, true), ShippingPayer: rpc.EnumToProto[pb.ReturnShippingPayer](r.ShippingPayer),
			ReturnCarrierName: r.ReturnCarrierName, ConfirmExtendedAt: optionalTime(r.ConfirmExtendedAt),
			BuyerEvidenceCount: buyerPhotos, SellerEvidenceCount: sellerPhotos, Refund: refund,
			HasReturnLabel:        r.Label != nil,
			PersonalDataClearedAt: optionalTime(o.PersonalDataClearedAt),
		}
	}
	return out, amounts.Err()
}

func toNotReceivedReports(o modordering.Order, in []modordering.NotReceivedReport, refunds map[ids.OrderID][]modordering.OrderRefund) ([]*adminpb.NotReceivedReport, error) {
	amounts := rpc.NewAmounts(o.Currency)
	out := make([]*adminpb.NotReceivedReport, len(in))
	for i, r := range in {
		refund, err := refundOf(o, r.ID.UUID(), refunds)
		if err != nil {
			return nil, err
		}
		out[i] = &adminpb.NotReceivedReport{
			Id: r.ID.String(), Status: rpc.EnumToProto[pb.NotReceivedReportStatus](r.Status), ReasonCode: r.ReasonCode, Description: r.Description,
			ReportedAt: timestamppb.New(r.ReportedAt), RespondDueAt: timestamppb.New(r.RespondDueAt), RespondedAt: optionalTime(r.RespondedAt),
			RejectReason: r.RejectReason, ClosedAt: optionalTime(r.ClosedAt), RefundAmount: amounts.Opt(r.RefundAmount), Refund: refund,
			PersonalDataClearedAt: optionalTime(o.PersonalDataClearedAt),
		}
	}
	return out, amounts.Err()
}
