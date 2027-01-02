package payment

import (
	"context"
	"strconv"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/payment/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/payment/v1/paymentv1connect"
	paymentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

var disputePaths = rpc.FieldPaths{"OrderNo": "order_no", "PageSize": "page_size", "Reason": "reason"}

func (h *Admin) ListPaymentDisputes(ctx context.Context, req *connect.Request[adminpb.ListPaymentDisputesRequest]) (*connect.Response[adminpb.ListPaymentDisputesResponse], error) {
	f := payment.DisputeFilter{OrderNo: req.Msg.GetOrderNo(), NeedsAssignmentOnly: req.Msg.GetNeedsAssignmentOnly()}
	if raw := req.Msg.GetDisputeId(); raw != "" {
		id, err := rpc.ParseEntityUUID[ids.DisputeID]("dispute_id", raw)
		if err != nil {
			return nil, err
		}
		f.DisputeID = &id
	}
	scope := rpc.FilterScope(paymentv1connect.PaymentAdminServiceListPaymentDisputesProcedure, f.OrderNo, strconv.FormatBool(f.NeedsAssignmentOnly), req.Msg.GetDisputeId())
	after, err := pageCursor[ids.DisputeID](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.ListDisputes(ctx, f, after, req.Msg.GetPageSize())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, disputePaths)
	}
	out := &adminpb.ListPaymentDisputesResponse{Disputes: make([]*adminpb.PaymentDispute, len(page.Records))}
	for i, r := range page.Records {
		if out.Disputes[i], err = toAdminDispute(r); err != nil {
			return nil, err
		}
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func toAdminDispute(r payment.DisputeRecord) (*adminpb.PaymentDispute, error) {
	out := &adminpb.PaymentDispute{
		Id: r.ID.String(), ExternalDisputeId: r.ExternalDisputeID, PaymentId: r.PaymentID.String(),
		Status:   rpc.EnumToProto[paymentpb.PaymentDisputeStatus](r.Outcome),
		OpenTime: timestamppb.New(r.OpenedAt), CloseTime: optTimestamp(r.ClosedAt),
		NeedsAssignment: r.NeedsAssignment, PlatformAbsorbed: r.PlatformAbsorbedAt != nil,
		AvailableActions: disputeActions(r), DebitBlocked: r.DebitBlocked,
	}
	disputed := rpc.NewAmounts(r.Currency)
	out.Amount = disputed.Opt(r.Amount)
	if err := disputed.Err(); err != nil {
		return nil, err
	}
	settled := rpc.NewAmounts(r.SettlementCurrency)
	if !r.DebitUnreadable {
		out.DebitedAmount = settled.Opt(r.Debited)
	}
	charging := !r.Superseded && r.PlatformAbsorbedAt == nil && (r.Outcome == payment.DisputeOutcomeOpen || r.Outcome == payment.DisputeOutcomeLost)
	for _, o := range r.Orders {
		order := &adminpb.PaymentDisputeOrder{PaymentOrderId: o.PaymentOrderID.String(), OrderNo: o.OrderNo, StoreId: o.StoreID.String(), Allocated: o.Allocated}
		charged := rpc.NewAmounts(o.Currency)
		order.Amount = charged.Of(o.OrderAmount)
		if err := charged.Err(); err != nil {
			return nil, err
		}
		if charging && !r.DebitUnreadable && o.Allocated && o.Debited != nil {
			order.Deduction = settled.Of(o.Deduction)
		}
		out.Orders = append(out.Orders, order)
	}
	if err := settled.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func disputeActions(r payment.DisputeRecord) []adminpb.PaymentDisputeAction {
	if r.Superseded || r.Outcome == payment.DisputeOutcomeClosed || r.Outcome == payment.DisputeOutcomeWon {
		return nil
	}
	if r.PlatformAbsorbedAt != nil {
		return []adminpb.PaymentDisputeAction{adminpb.PaymentDisputeAction_PAYMENT_DISPUTE_ACTION_CHARGE_SELLER}
	}
	var out []adminpb.PaymentDisputeAction
	if r.Allocation == payment.DisputeAllocationManual && len(r.Orders) > 1 {
		out = append(out, adminpb.PaymentDisputeAction_PAYMENT_DISPUTE_ACTION_ASSIGN)
	}
	return append(out, adminpb.PaymentDisputeAction_PAYMENT_DISPUTE_ACTION_ABSORB)
}

func (h *Admin) AssignPaymentDispute(ctx context.Context, req *connect.Request[adminpb.AssignPaymentDisputeRequest]) (*connect.Response[adminpb.AssignPaymentDisputeResponse], error) {
	paymentOrderID, err := rpc.ParseEntityUUID[ids.PaymentOrderID]("payment_order_id", req.Msg.GetPaymentOrderId())
	if err != nil {
		return nil, err
	}
	id, actor, err := refundAction[ids.DisputeID](ctx, req.Spec().Procedure, "dispute_id", req.Msg.GetDisputeId())
	if err != nil {
		return nil, err
	}
	if err := h.m.AssignDispute(ctx, actor, id, paymentOrderID, req.Msg.GetReason()); err != nil {
		return nil, rpc.WithFieldPaths(err, disputePaths)
	}
	return connect.NewResponse(&adminpb.AssignPaymentDisputeResponse{}), nil
}

func (h *Admin) SetPaymentDisputeAbsorbed(ctx context.Context, req *connect.Request[adminpb.SetPaymentDisputeAbsorbedRequest]) (*connect.Response[adminpb.SetPaymentDisputeAbsorbedResponse], error) {
	id, actor, err := refundAction[ids.DisputeID](ctx, req.Spec().Procedure, "dispute_id", req.Msg.GetDisputeId())
	if err != nil {
		return nil, err
	}
	if err := h.m.SetDisputeAbsorbed(ctx, actor, id, req.Msg.GetPlatformAbsorbed(), req.Msg.GetReason()); err != nil {
		return nil, rpc.WithFieldPaths(err, disputePaths)
	}
	return connect.NewResponse(&adminpb.SetPaymentDisputeAbsorbedResponse{}), nil
}
