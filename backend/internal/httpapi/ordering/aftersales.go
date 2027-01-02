package ordering

import (
	"context"
	"slices"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1/orderingv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/postal"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/redact"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type AfterSales interface {
	CreateReturnRequest(ctx context.Context, in modordering.CreateReturnRequestInput) (ids.ReturnRequestID, error)
	ReportNotReceived(ctx context.Context, in modordering.ReportNotReceivedInput) (ids.NotReceivedReportID, error)
	WithdrawAfterSale(ctx context.Context, buyerID ids.BuyerID, id ids.AfterSaleCaseID) error
	ShipReturn(ctx context.Context, in modordering.ShipReturnInput) error
	ApproveReturnRequest(ctx context.Context, in modordering.ApproveReturnRequestInput) error
	RejectReturnRequest(ctx context.Context, storeID ids.StoreID, id ids.ReturnRequestID, reason string) error
	RefundReturnWithoutShipping(ctx context.Context, storeID ids.StoreID, id ids.ReturnRequestID) error
	ConfirmReturnReceipt(ctx context.Context, in modordering.ConfirmReturnReceiptInput) error
	ExtendReturnConfirmation(ctx context.Context, storeID ids.StoreID, id ids.ReturnRequestID) error
	ApproveNotReceivedReport(ctx context.Context, storeID ids.StoreID, id ids.NotReceivedReportID) error
	RejectNotReceivedReport(ctx context.Context, storeID ids.StoreID, id ids.NotReceivedReportID, reason string) error
	RefundSellerOrder(ctx context.Context, in modordering.RefundSellerOrderInput) (modordering.SellerRefund, error)
	OrderAfterSales(ctx context.Context, orderIDs []ids.OrderID) (map[ids.OrderID]modordering.AfterSales, error)
	BuyerAfterSales(ctx context.Context, buyerID ids.BuyerID, openOnly bool, after *modordering.AfterSaleCursor, size int32) (modordering.AfterSalePage, error)
	StoreAfterSales(ctx context.Context, storeID ids.StoreID, openOnly bool, after *modordering.AfterSaleCursor, size int32) (modordering.AfterSalePage, error)
	BuyerAfterSale(ctx context.Context, buyerID ids.BuyerID, id ids.AfterSaleCaseID) (modordering.AfterSaleView, error)
	StoreAfterSale(ctx context.Context, storeID ids.StoreID, id ids.AfterSaleCaseID) (modordering.AfterSaleView, error)
}

const afterSaleEvidencePath = "/api/files/app/after_sale_evidence/"

var (
	createReturnPaths = rpc.FieldPaths{
		"order_no": "order_no", "reason": "reason", "description": "description", "request_id": "request_id",
		"evidence_staged_tokens": "evidence_staged_tokens", "evidence_staged_tokens[]": "evidence_staged_tokens[]",
	}
	reportPaths        = rpc.FieldPaths{"order_no": "order_no", "description": "description", "request_id": "request_id"}
	afterSaleIDPaths   = rpc.FieldPaths{"after_sale_id": "after_sale_id"}
	shipReturnPaths    = rpc.FieldPaths{"carrier": "carrier", "carrier_name": "carrier_name", "tracking_no": "tracking_no"}
	approveReturnPaths = postal.Merge(rpc.FieldPaths{
		"receiver_name": "return_address.receiver_name", "receiver_phone": "return_address.receiver_phone", "shipping_payer": "shipping_payer",
		"return_label": "return_label", "return_label.staged_token": "return_label.staged_token", "return_label.carrier": "return_label.carrier",
		"return_label.carrier_name": "return_label.carrier_name", "return_label.tracking_no": "return_label.tracking_no",
	}, postal.Paths("destination", "return_address.address"))
	rejectPaths        = rpc.FieldPaths{"reason": "reason"}
	confirmReturnPaths = rpc.FieldPaths{
		"refund_amount": "refund_amount", "short_refund_reason": "short_refund_reason",
		"evidence_staged_tokens": "evidence_staged_tokens", "evidence_staged_tokens[]": "evidence_staged_tokens[]",
	}
	sellerRefundPaths = rpc.FieldPaths{
		"order_no": "order_no", "amount": "amount", "reason": "reason", "refund_amount": "amount", "request_id": "request_id",
	}
)

func toRefunds(o modordering.Order, refunds map[ids.OrderID][]modordering.OrderRefund) ([]*pb.OrderRefund, error) {
	var out []*pb.OrderRefund
	for _, r := range refunds[o.ID] {
		p, err := toRefund(o.Currency, r)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func toRefund(currency string, r modordering.OrderRefund) (*pb.OrderRefund, error) {
	amounts := rpc.NewAmounts(currency)
	out := &pb.OrderRefund{State: rpc.EnumToProto[pb.OrderRefundState](r.State), Amount: amounts.Of(r.Amount)}
	return out, amounts.Err()
}

func refundOf(o modordering.Order, sourceID uuid.UUID, refunds map[ids.OrderID][]modordering.OrderRefund) (*pb.OrderRefund, error) {
	i := slices.IndexFunc(refunds[o.ID], func(r modordering.OrderRefund) bool { return r.SourceID == sourceID })
	if i < 0 {
		return nil, nil
	}
	return toRefund(o.Currency, refunds[o.ID][i])
}

func toAfterSaleSummary(a modordering.AfterSale) *pb.AfterSaleSummary {
	out := &pb.AfterSaleSummary{
		Id: a.ID.String(), Type: rpc.EnumToProto[pb.AfterSaleType](a.Type), OrderNo: a.OrderNo,
		NextDueAt: optionalTime(a.NextDueAt()), CreatedAt: timestamppb.New(a.CreatedAt),
	}
	switch {
	case a.Return != nil:
		out.Status = &pb.AfterSaleSummary_ReturnStatus{ReturnStatus: rpc.EnumToProto[pb.ReturnRequestStatus](a.Return.Status)}
		out.RefundRevoked = a.Return.RefundRevoked
	case a.NotReceived != nil:
		out.Status = &pb.AfterSaleSummary_NotReceivedStatus{NotReceivedStatus: rpc.EnumToProto[pb.NotReceivedReportStatus](a.NotReceived.Status)}
		out.RefundRevoked = a.NotReceived.RefundRevoked
	}
	return out
}

func currentSummary(o modordering.Order, all map[ids.OrderID]modordering.AfterSales) *pb.AfterSaleSummary {
	a, ok := all[o.ID].Current(o.ID, o.OrderNo)
	if !ok {
		return nil
	}
	return toAfterSaleSummary(a)
}

func fromReturnLabel(l *pb.ReturnLabel) *modordering.ReturnLabelInput {
	if l == nil {
		return nil
	}
	return &modordering.ReturnLabelInput{
		StagedToken: l.GetStagedToken(), Carrier: fromCarrier(l.GetCarrier()), CarrierName: l.GetCarrierName(), TrackingNo: l.GetTrackingNo(),
	}
}

func toReturnAddress(r *modordering.ShippingRecipient, delegated bool) *pb.ReturnAddress {
	if r == nil {
		return nil
	}
	if delegated {
		return &pb.ReturnAddress{
			ReceiverName: redact.Name(r.ReceiverName), ReceiverPhone: redact.Phone(r.ReceiverPhone),
			Address: postal.ToProto(redact.Address(r.Destination)),
		}
	}
	return &pb.ReturnAddress{ReceiverName: r.ReceiverName, ReceiverPhone: r.ReceiverPhone, Address: postal.ToProto(r.Destination)}
}

func toAfterSale(o modordering.Order, a modordering.AfterSale, refunds map[ids.OrderID][]modordering.OrderRefund, delegated bool) (*pb.AfterSale, error) {
	out := &pb.AfterSale{
		Id: a.ID.String(), OrderNo: a.OrderNo, Type: rpc.EnumToProto[pb.AfterSaleType](a.Type),
		CreatedAt: timestamppb.New(a.CreatedAt), NextDueAt: optionalTime(a.NextDueAt()),
		PersonalDataClearedAt: optionalTime(o.PersonalDataClearedAt),
	}
	refund, err := refundOf(o, a.ID.UUID(), refunds)
	if err != nil {
		return nil, err
	}
	amounts := rpc.NewAmounts(o.Currency)
	switch {
	case a.Return != nil:
		r := a.Return
		out.RefundRevoked = r.RefundRevoked
		detail := &pb.ReturnRequest{
			Status: rpc.EnumToProto[pb.ReturnRequestStatus](r.Status), Reason: rpc.EnumToProto[pb.ReturnReason](r.Reason),
			Description: buyerNoteFor(r.Description, delegated), RespondDueAt: timestamppb.New(r.RespondDueAt),
			RespondedAt: optionalTime(r.RespondedAt), RejectReason: r.RejectReason, ShipBackDueAt: optionalTime(r.ShipBackDueAt),
			ReturnAddress: toReturnAddress(r.ReturnAddress, delegated), ShippingPayer: rpc.EnumToProto[pb.ReturnShippingPayer](r.ShippingPayer),
			ReturnCarrier: ToCarrier(r.ReturnCarrier), ReturnCarrierName: r.ReturnCarrierName, ReturnTrackingNo: r.ReturnTrackingNo,
			ShippedBackAt: optionalTime(r.ShippedBackAt), ConfirmDueAt: optionalTime(r.ConfirmDueAt), ConfirmExtendedAt: optionalTime(r.ConfirmExtendedAt),
			ReceivedAt: optionalTime(r.ReceivedAt), RefundAmount: amounts.Opt(r.RefundAmount), ShortRefundReason: r.ShortRefundReason,
			ClosedAt: optionalTime(r.ClosedAt), Refund: refund,
		}
		if !delegated {
			for _, e := range r.Evidence {
				detail.Evidence = append(detail.Evidence, &pb.AfterSaleEvidence{
					Id: e.ID.String(), Role: rpc.EnumToProto[pb.AfterSaleEvidenceRole](e.Role), Url: afterSaleEvidencePath + e.ID.String(),
				})
			}
		}
		if !delegated && r.Label != nil {
			detail.ReturnLabelUrl = afterSaleEvidencePath + r.Label.ID.String()
		}
		out.Detail = &pb.AfterSale_ReturnRequest{ReturnRequest: detail}
	case a.NotReceived != nil:
		n := a.NotReceived
		out.RefundRevoked = n.RefundRevoked
		out.Detail = &pb.AfterSale_NotReceivedReport{NotReceivedReport: &pb.NotReceivedReport{
			Status: rpc.EnumToProto[pb.NotReceivedReportStatus](n.Status), Description: buyerNoteFor(n.Description, delegated),
			RespondDueAt: timestamppb.New(n.RespondDueAt), RespondedAt: optionalTime(n.RespondedAt), RejectReason: n.RejectReason,
			ClosedAt: optionalTime(n.ClosedAt), RefundAmount: amounts.Opt(n.RefundAmount), Refund: refund,
		}}
	}
	if o.PersonalDataClearedAt != nil {
		dropAfterSalePersonalData(out)
	}
	return out, amounts.Err()
}

func dropAfterSalePersonalData(out *pb.AfterSale) {
	if r := out.GetReturnRequest(); r != nil {
		r.Description, r.ReturnAddress, r.Evidence, r.ReturnLabelUrl = "", nil, nil, ""
	}
	if n := out.GetNotReceivedReport(); n != nil {
		n.Description = ""
	}
}

func toSellerRefund(o modordering.Order, r modordering.SellerRefund, refunds map[ids.OrderID][]modordering.OrderRefund) (*pb.SellerRefund, error) {
	refund, err := refundOf(o, r.ID.UUID(), refunds)
	if err != nil {
		return nil, err
	}
	amounts := rpc.NewAmounts(o.Currency)
	out := &pb.SellerRefund{Id: r.ID.String(), Amount: amounts.Of(r.Amount), Reason: r.Reason, CreatedAt: timestamppb.New(r.CreatedAt), Refund: refund}
	return out, amounts.Err()
}

func (h *App) orderAfterSales(ctx context.Context, o modordering.Order, refunds map[ids.OrderID][]modordering.OrderRefund, delegated bool) ([]*pb.AfterSale, []*pb.SellerRefund, error) {
	all, err := h.m.OrderAfterSales(ctx, []ids.OrderID{o.ID})
	if err != nil {
		return nil, nil, err
	}
	var afterSales []*pb.AfterSale
	for _, a := range all[o.ID].Entries(o.ID, o.OrderNo) {
		p, err := toAfterSale(o, a, refunds, delegated)
		if err != nil {
			return nil, nil, err
		}
		afterSales = append(afterSales, p)
	}
	var sellerRefunds []*pb.SellerRefund
	for _, r := range all[o.ID].SellerRefunds {
		p, err := toSellerRefund(o, r, refunds)
		if err != nil {
			return nil, nil, err
		}
		sellerRefunds = append(sellerRefunds, p)
	}
	return afterSales, sellerRefunds, nil
}

func (h *App) afterSaleMessage(ctx context.Context, v modordering.AfterSaleView) (*pb.AfterSale, error) {
	refunds, err := h.m.OrderRefunds(ctx, []modordering.Order{v.Order})
	if err != nil {
		return nil, err
	}
	return toAfterSale(v.Order, v.AfterSale, refunds, false)
}

func (h *App) buyerAfterSale(ctx context.Context, buyerID ids.BuyerID, id ids.AfterSaleCaseID) (*pb.AfterSale, error) {
	v, err := h.m.BuyerAfterSale(ctx, buyerID, id)
	if err != nil {
		return nil, err
	}
	return h.afterSaleMessage(ctx, v)
}

func (h *App) storeAfterSale(ctx context.Context, storeID ids.StoreID, id ids.AfterSaleCaseID) (*pb.AfterSale, error) {
	v, err := h.m.StoreAfterSale(ctx, storeID, id)
	if err != nil {
		return nil, err
	}
	return h.afterSaleMessage(ctx, v)
}

func (h *App) CreateReturnRequest(ctx context.Context, req *connect.Request[pb.CreateReturnRequestRequest]) (*connect.Response[pb.CreateReturnRequestResponse], error) {
	o, err := h.owner(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	orderNo, err := parseOrderNo(uitext.LocaleFrom(ctx), msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	requestID, err := httpdelegation.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	id, err := h.m.CreateReturnRequest(ctx, modordering.CreateReturnRequestInput{
		Owner: o, OrderNo: orderNo, Reason: rpc.EnumFromProto[modordering.ReturnReasonCode](msg.GetReason()), Description: msg.GetDescription(),
		EvidenceTokens: msg.GetEvidenceStagedTokens(), RequestID: requestID,
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, createReturnPaths)
	}
	out, err := h.buyerAfterSale(ctx, o.BuyerID, ids.CaseOfReturnRequest(id))
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.CreateReturnRequestResponse{AfterSale: out}), nil
}

func (h *App) ReportNotReceived(ctx context.Context, req *connect.Request[pb.ReportNotReceivedRequest]) (*connect.Response[pb.ReportNotReceivedResponse], error) {
	o, err := h.owner(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	orderNo, err := parseOrderNo(uitext.LocaleFrom(ctx), msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	requestID, err := httpdelegation.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	id, err := h.m.ReportNotReceived(ctx, modordering.ReportNotReceivedInput{Owner: o, OrderNo: orderNo, Description: msg.GetDescription(), RequestID: requestID})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, reportPaths)
	}
	out, err := h.buyerAfterSale(ctx, o.BuyerID, ids.CaseOfNotReceivedReport(id))
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ReportNotReceivedResponse{AfterSale: out}), nil
}

func buyerAction[I any, P ids.Pointer[I]](ctx context.Context, h *App, field, raw string, paths rpc.FieldPaths, caseOf func(I) ids.AfterSaleCaseID, act func(buyerID ids.BuyerID, id I) error) (*pb.AfterSale, error) {
	buyerID, err := h.caller.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[I, P](field, raw)
	if err != nil {
		return nil, err
	}
	if err := act(buyerID, id); err != nil {
		return nil, rpc.WithFieldPaths(err, paths)
	}
	return h.buyerAfterSale(ctx, buyerID, caseOf(id))
}

func sameCase(id ids.AfterSaleCaseID) ids.AfterSaleCaseID { return id }

func (h *App) WithdrawAfterSale(ctx context.Context, req *connect.Request[pb.WithdrawAfterSaleRequest]) (*connect.Response[pb.WithdrawAfterSaleResponse], error) {
	out, err := buyerAction(ctx, h, "after_sale_id", req.Msg.GetAfterSaleId(), afterSaleIDPaths, sameCase, func(buyerID ids.BuyerID, id ids.AfterSaleCaseID) error {
		return h.m.WithdrawAfterSale(ctx, buyerID, id)
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.WithdrawAfterSaleResponse{AfterSale: out}), nil
}

func (h *App) ShipReturn(ctx context.Context, req *connect.Request[pb.ShipReturnRequest]) (*connect.Response[pb.ShipReturnResponse], error) {
	msg := req.Msg
	out, err := buyerAction(ctx, h, "return_request_id", msg.GetReturnRequestId(), shipReturnPaths, ids.CaseOfReturnRequest, func(buyerID ids.BuyerID, returnID ids.ReturnRequestID) error {
		return h.m.ShipReturn(ctx, modordering.ShipReturnInput{
			BuyerID: buyerID, ReturnID: returnID, Carrier: fromCarrier(msg.GetCarrier()), CarrierName: msg.GetCarrierName(), TrackingNo: msg.GetTrackingNo(),
		})
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ShipReturnResponse{AfterSale: out}), nil
}

func (h *App) GetAfterSale(ctx context.Context, req *connect.Request[pb.GetAfterSaleRequest]) (*connect.Response[pb.GetAfterSaleResponse], error) {
	out, err := buyerAction(ctx, h, "after_sale_id", req.Msg.GetAfterSaleId(), afterSaleIDPaths, sameCase, func(ids.BuyerID, ids.AfterSaleCaseID) error { return nil })
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetAfterSaleResponse{AfterSale: out}), nil
}

func afterSalePageSize(raw int32) (int32, error) {
	size, err := pagination.PageSize(raw, modordering.DefaultAfterSalePageSize, modordering.MaxAfterSalePageSize)
	if err != nil {
		return 0, rpc.WithFieldPaths(err, pagePaths)
	}
	return size, nil
}

func openKey(openOnly bool) string {
	if openOnly {
		return "open"
	}
	return "all"
}

func (h *App) ListAfterSales(ctx context.Context, req *connect.Request[pb.ListAfterSalesRequest]) (*connect.Response[pb.ListAfterSalesResponse], error) {
	buyerID, err := h.caller.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	size, err := afterSalePageSize(msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(orderingv1connect.OrderingAppServiceListAfterSalesProcedure, buyerID.String(), openKey(msg.GetOpenOnly()))
	after, err := decodeAfterSaleCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.BuyerAfterSales(ctx, buyerID, msg.GetOpenOnly(), after, size)
	if err != nil {
		return nil, err
	}
	cards, err := h.views.storeCards(ctx, pageOrders(page))
	if err != nil {
		return nil, err
	}
	out := &pb.ListAfterSalesResponse{NextPageToken: nextAfterSaleToken(scope, page.Next)}
	for _, v := range page.Items {
		out.AfterSales = append(out.AfterSales, &pb.BuyerAfterSaleListItem{Summary: toAfterSaleSummary(v.AfterSale), Store: cards[v.Order.StoreID]})
	}
	return connect.NewResponse(out), nil
}

func pageOrders(page modordering.AfterSalePage) []modordering.Order {
	orders := make([]modordering.Order, len(page.Items))
	for i, v := range page.Items {
		orders[i] = v.Order
	}
	return orders
}

func (h *App) ListSellerAfterSales(ctx context.Context, req *connect.Request[pb.ListSellerAfterSalesRequest]) (*connect.Response[pb.ListSellerAfterSalesResponse], error) {
	msg := req.Msg
	size, err := afterSalePageSize(msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	st, err := h.caller.Store(ctx)
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(orderingv1connect.OrderingAppServiceListSellerAfterSalesProcedure, st.StoreID.String(), openKey(msg.GetOpenOnly()))
	after, err := decodeAfterSaleCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.StoreAfterSales(ctx, st.StoreID, msg.GetOpenOnly(), after, size)
	if err != nil {
		return nil, err
	}
	buyers, err := h.views.buyerViews(ctx, pageOrders(page))
	if err != nil {
		return nil, err
	}
	out := &pb.ListSellerAfterSalesResponse{NextPageToken: nextAfterSaleToken(scope, page.Next)}
	for _, v := range page.Items {
		out.AfterSales = append(out.AfterSales, &pb.SellerAfterSaleListItem{Summary: toAfterSaleSummary(v.AfterSale), Buyer: buyers[v.Order.BuyerID]})
	}
	return connect.NewResponse(out), nil
}

func (h *App) GetSellerAfterSale(ctx context.Context, req *connect.Request[pb.GetSellerAfterSaleRequest]) (*connect.Response[pb.GetSellerAfterSaleResponse], error) {
	id, err := rpc.ParseEntityUUID[ids.AfterSaleCaseID]("after_sale_id", req.Msg.GetAfterSaleId())
	if err != nil {
		return nil, err
	}
	st, err := h.caller.Store(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.storeAfterSale(ctx, st.StoreID, id)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetSellerAfterSaleResponse{AfterSale: out}), nil
}

func sellerAction[I any, P ids.Pointer[I]](ctx context.Context, h *App, field, raw string, paths rpc.FieldPaths, caseOf func(I) ids.AfterSaleCaseID, act func(st seller.Store, id I) error) (*pb.AfterSale, error) {
	st, err := h.caller.Store(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[I, P](field, raw)
	if err != nil {
		return nil, err
	}
	if err := act(st, id); err != nil {
		return nil, rpc.WithFieldPaths(err, paths)
	}
	return h.storeAfterSale(ctx, st.StoreID, caseOf(id))
}

func (h *App) ApproveReturnRequest(ctx context.Context, req *connect.Request[pb.ApproveReturnRequestRequest]) (*connect.Response[pb.ApproveReturnRequestResponse], error) {
	msg := req.Msg
	out, err := sellerAction(ctx, h, "return_request_id", msg.GetReturnRequestId(), approveReturnPaths, ids.CaseOfReturnRequest, func(st seller.Store, id ids.ReturnRequestID) error {
		p, err := h.caller.Account(ctx)
		if err != nil {
			return err
		}
		address := msg.GetReturnAddress()
		if address.GetAddress() == nil {
			return rpc.UserFieldError("return_address.address", text.OrderingReturnAddressRequired(uitext.LocaleFrom(ctx)))
		}
		return h.m.ApproveReturnRequest(ctx, modordering.ApproveReturnRequestInput{
			StoreID: st.StoreID, AccountID: p.AccountID, ReturnID: id, Label: fromReturnLabel(msg.GetReturnLabel()),
			Payer: rpc.EnumFromProto[modordering.ReturnShippingPayer](msg.GetShippingPayer()),
			Address: modordering.ShippingRecipient{
				ReceiverName: address.GetReceiverName(), ReceiverPhone: address.GetReceiverPhone(), Destination: postal.FromProto(address.GetAddress()),
			},
		})
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ApproveReturnRequestResponse{AfterSale: out}), nil
}

func (h *App) RejectReturnRequest(ctx context.Context, req *connect.Request[pb.RejectReturnRequestRequest]) (*connect.Response[pb.RejectReturnRequestResponse], error) {
	out, err := sellerAction(ctx, h, "return_request_id", req.Msg.GetReturnRequestId(), rejectPaths, ids.CaseOfReturnRequest, func(st seller.Store, id ids.ReturnRequestID) error {
		return h.m.RejectReturnRequest(ctx, st.StoreID, id, req.Msg.GetReason())
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RejectReturnRequestResponse{AfterSale: out}), nil
}

func (h *App) RefundReturnWithoutShipping(ctx context.Context, req *connect.Request[pb.RefundReturnWithoutShippingRequest]) (*connect.Response[pb.RefundReturnWithoutShippingResponse], error) {
	out, err := sellerAction(ctx, h, "return_request_id", req.Msg.GetReturnRequestId(), nil, ids.CaseOfReturnRequest, func(st seller.Store, id ids.ReturnRequestID) error {
		return h.m.RefundReturnWithoutShipping(ctx, st.StoreID, id)
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RefundReturnWithoutShippingResponse{AfterSale: out}), nil
}

func (h *App) ConfirmReturnReceipt(ctx context.Context, req *connect.Request[pb.ConfirmReturnReceiptRequest]) (*connect.Response[pb.ConfirmReturnReceiptResponse], error) {
	msg := req.Msg
	currency, amount, err := rpc.ParseMoney(ctx, "refund_amount", msg.GetRefundAmount())
	if err != nil {
		return nil, err
	}
	out, err := sellerAction(ctx, h, "return_request_id", msg.GetReturnRequestId(), confirmReturnPaths, ids.CaseOfReturnRequest, func(st seller.Store, id ids.ReturnRequestID) error {
		p, err := h.caller.Account(ctx)
		if err != nil {
			return err
		}
		return h.m.ConfirmReturnReceipt(ctx, modordering.ConfirmReturnReceiptInput{
			StoreID: st.StoreID, AccountID: p.AccountID, ReturnID: id, Currency: currency, Amount: amount,
			Reason: msg.GetShortRefundReason(), EvidenceTokens: msg.GetEvidenceStagedTokens(),
		})
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ConfirmReturnReceiptResponse{AfterSale: out}), nil
}

func (h *App) ExtendReturnConfirmation(ctx context.Context, req *connect.Request[pb.ExtendReturnConfirmationRequest]) (*connect.Response[pb.ExtendReturnConfirmationResponse], error) {
	out, err := sellerAction(ctx, h, "return_request_id", req.Msg.GetReturnRequestId(), nil, ids.CaseOfReturnRequest, func(st seller.Store, id ids.ReturnRequestID) error {
		return h.m.ExtendReturnConfirmation(ctx, st.StoreID, id)
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ExtendReturnConfirmationResponse{AfterSale: out}), nil
}

func (h *App) ApproveNotReceivedReport(ctx context.Context, req *connect.Request[pb.ApproveNotReceivedReportRequest]) (*connect.Response[pb.ApproveNotReceivedReportResponse], error) {
	out, err := sellerAction(ctx, h, "report_id", req.Msg.GetReportId(), nil, ids.CaseOfNotReceivedReport, func(st seller.Store, id ids.NotReceivedReportID) error {
		return h.m.ApproveNotReceivedReport(ctx, st.StoreID, id)
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ApproveNotReceivedReportResponse{AfterSale: out}), nil
}

func (h *App) RejectNotReceivedReport(ctx context.Context, req *connect.Request[pb.RejectNotReceivedReportRequest]) (*connect.Response[pb.RejectNotReceivedReportResponse], error) {
	out, err := sellerAction(ctx, h, "report_id", req.Msg.GetReportId(), rejectPaths, ids.CaseOfNotReceivedReport, func(st seller.Store, id ids.NotReceivedReportID) error {
		return h.m.RejectNotReceivedReport(ctx, st.StoreID, id, req.Msg.GetReason())
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RejectNotReceivedReportResponse{AfterSale: out}), nil
}

func (h *App) RefundSellerOrder(ctx context.Context, req *connect.Request[pb.RefundSellerOrderRequest]) (*connect.Response[pb.RefundSellerOrderResponse], error) {
	msg := req.Msg
	orderNo, err := parseOrderNo(uitext.LocaleFrom(ctx), msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	currency, amount, err := rpc.ParseMoney(ctx, "amount", msg.GetAmount())
	if err != nil {
		return nil, err
	}
	in := modordering.RefundSellerOrderInput{OrderNo: orderNo, Currency: currency, Amount: amount, Reason: msg.GetReason()}
	if c, err := httpdelegation.CallerFrom(ctx); err == nil {
		return h.refundDelegated(ctx, c, msg, in)
	}
	p, err := h.caller.Account(ctx)
	if err != nil {
		return nil, err
	}
	requestID, err := httpdelegation.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	hash, err := rpc.RequestHash(msg)
	if err != nil {
		return nil, err
	}
	st, err := h.caller.StoreOf(ctx, p.AccountID)
	if err != nil {
		return nil, err
	}
	in.StoreID = st.StoreID
	key := idempotency.Key{StoreID: st.StoreID, Method: orderingv1connect.OrderingAppServiceRefundSellerOrderProcedure, RequestID: requestID}
	out, _, err := rpc.Idempotent(ctx, h.idem, key, hash, newRefundSellerOrderResponse, func(ctx context.Context) (*pb.RefundSellerOrderResponse, error) {
		return h.refundSeller(ctx, in)
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) refundDelegated(ctx context.Context, c moddelegation.DelegatedCaller, msg *pb.RefundSellerOrderRequest, in modordering.RefundSellerOrderInput) (*connect.Response[pb.RefundSellerOrderResponse], error) {
	requestID, err := httpdelegation.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	out, err := httpdelegation.IdempotentWrite(ctx, h.delegated, h.idem, h.log, c,
		httpdelegation.Write[*pb.RefundSellerOrderResponse]{
			Procedure: orderingv1connect.OrderingAppServiceRefundSellerOrderProcedure, Request: msg, New: newRefundSellerOrderResponse,
			Audit: moddelegation.DelegatedWrite{
				RequestID: requestID, ResourceID: in.OrderNo, ResourceName: in.OrderNo,
			},
		},
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (*pb.RefundSellerOrderResponse, error) {
			in.StoreID, in.Actor = st.StoreID, actor
			return h.refundSeller(ctx, in)
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func newRefundSellerOrderResponse() *pb.RefundSellerOrderResponse {
	return &pb.RefundSellerOrderResponse{}
}

func (h *App) refundSeller(ctx context.Context, in modordering.RefundSellerOrderInput) (*pb.RefundSellerOrderResponse, error) {
	made, err := h.m.RefundSellerOrder(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, sellerRefundPaths)
	}
	order, err := h.m.StoreOrder(ctx, in.StoreID, in.OrderNo)
	if err != nil {
		return nil, err
	}
	refunds, err := h.m.OrderRefunds(ctx, []modordering.Order{order})
	if err != nil {
		return nil, err
	}
	out, err := toSellerRefund(order, made, refunds)
	if err != nil {
		return nil, err
	}
	return &pb.RefundSellerOrderResponse{SellerRefund: out}, nil
}
