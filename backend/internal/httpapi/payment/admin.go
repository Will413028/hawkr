package payment

import (
	"context"
	"encoding/json"
	"strconv"
	"time"
	"unicode/utf8"

	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/payment/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/payment/v1/paymentv1connect"
	paymentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

type AdminModule interface {
	Account(ctx context.Context, storeID ids.StoreID) (payment.Account, error)
	RefreshAccount(ctx context.Context, storeID ids.StoreID) (payment.Account, error)
	RetryAccountCreate(ctx context.Context, actor payment.AdminActor, storeID ids.StoreID, acknowledgeNoProviderAccount bool) (payment.Account, error)
	RetryAccountPurge(ctx context.Context, actor payment.AdminActor, storeID ids.StoreID) (payment.Account, error)
	DeleteAccountMapping(ctx context.Context, actor payment.AdminActor, storeID ids.StoreID) error
	ListPayments(ctx context.Context, f payment.PaymentFilter, after *payment.RecordCursor[ids.PaymentID], size int32) (payment.PaymentRecordPage, error)
	ListPaymentMovements(ctx context.Context, f payment.MovementFilter, after *payment.RecordCursor[ids.MovementID], size int32) (payment.MovementRecordPage, error)
	ListBlockedSettlements(ctx context.Context, f payment.BlockedSettlementFilter, after *payment.BlockedCursor, size int32) (payment.BlockedSettlementPage, error)
	RetryOrderSettlement(ctx context.Context, actor payment.AdminActor, paymentOrderID ids.PaymentOrderID, note string) error
	RecordExternalPayout(ctx context.Context, actor payment.AdminActor, paymentOrderID ids.PaymentOrderID, in payment.ExternalPayout) error
	OrdersWaitingForAccount(ctx context.Context, storeID ids.StoreID) (int64, error)
	ListPaymentRefunds(ctx context.Context, f payment.RefundFilter, after *payment.RecordCursor[ids.RefundID], size int32) (payment.RefundRecordPage, error)
	ResolveAnomaly(ctx context.Context, actor payment.AdminActor, kind payment.AnomalyKind, id uuid.UUID, outcome payment.AnomalyOutcome, reason payment.AnomalyResolutionReason, note, evidence string) error
	RetryRefund(ctx context.Context, actor payment.AdminActor, refundID ids.RefundID, confirmedAtProvider bool, note string) error
	RecordExternalRefund(ctx context.Context, actor payment.AdminActor, refundID ids.RefundID, transferredOn time.Time, reference string) error
	RecordDisputeRecovery(ctx context.Context, actor payment.AdminActor, refundID ids.RefundID, externalDisputeID string) error
	ListPaymentRefundDuplicates(ctx context.Context, orderNo string, after *payment.RecordCursor[ids.RefundDuplicateID], size int32) (payment.RefundDuplicatePage, error)
	ResolveDuplicateRefund(ctx context.Context, actor payment.AdminActor, duplicateID ids.RefundDuplicateID, resolution payment.DuplicateResolution, note string) error
	ListDisputes(ctx context.Context, f payment.DisputeFilter, after *payment.RecordCursor[ids.DisputeID], size int32) (payment.DisputeRecordPage, error)
	AssignDispute(ctx context.Context, actor payment.AdminActor, disputeID ids.DisputeID, paymentOrderID ids.PaymentOrderID, reason string) error
	SetDisputeAbsorbed(ctx context.Context, actor payment.AdminActor, disputeID ids.DisputeID, absorbed bool, reason string) error
}

func actorFrom(ctx context.Context, procedure string) (payment.AdminActor, error) {
	id, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return payment.AdminActor{}, err
	}
	return payment.AdminActor{AdminID: id, Action: procedure}, nil
}

type Admin struct{ m AdminModule }

var _ paymentv1connect.PaymentAdminServiceHandler = (*Admin)(nil)

func NewAdmin(m AdminModule) *Admin { return &Admin{m: m} }

func requirements(raw json.RawMessage) *structpb.Struct {
	out := &structpb.Struct{}
	if len(raw) == 0 || out.UnmarshalJSON(raw) != nil {
		return &structpb.Struct{Fields: map[string]*structpb.Value{}}
	}
	return out
}

func optTimestamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func toAdminAccount(a payment.Account) *adminpb.PaymentAccount {
	return &adminpb.PaymentAccount{
		StoreId: a.StoreID.String(), Provider: a.Provider, ExternalAccountId: deref(a.ExternalAccountID),
		Status:                rpc.EnumToProto[paymentpb.PaymentAccountStatus](a.Status),
		RequirementCollection: rpc.EnumToProto[paymentpb.RequirementCollection](a.RequirementCollection),
		TransfersActive:       a.TransfersActive, PayoutsActive: a.PayoutsActive, Requirements: requirements(a.Requirements),
		StatusReason: deref(a.StatusReason), FetchTime: optTimestamp(a.FetchedAt), CreateFailedTime: optTimestamp(a.CreateFailedAt),
		PurgeBlockedTime: optTimestamp(a.PurgeBlockedAt), PurgeBlockedReason: deref(a.PurgeBlockedReason), CreateUnresolved: a.CreateUnresolved, PurgeReplayPending: a.PurgeReplayPending, PurgePendingTime: optTimestamp(a.PurgePendingAt),
		CreateTime: timestamppb.New(a.CreatedAt), UpdateTime: timestamppb.New(a.UpdatedAt),
	}
}

func (h *Admin) GetPaymentAccount(ctx context.Context, req *connect.Request[adminpb.GetPaymentAccountRequest]) (*connect.Response[adminpb.GetPaymentAccountResponse], error) {
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	acct, err := h.m.Account(ctx, storeID)
	if err != nil {
		return nil, err
	}
	pb, err := h.account(ctx, acct)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetPaymentAccountResponse{Account: pb}), nil
}

func (h *Admin) RefreshPaymentAccount(ctx context.Context, req *connect.Request[adminpb.RefreshPaymentAccountRequest]) (*connect.Response[adminpb.RefreshPaymentAccountResponse], error) {
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	acct, err := h.m.RefreshAccount(ctx, storeID)
	if err != nil {
		return nil, err
	}
	pb, err := h.account(ctx, acct)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.RefreshPaymentAccountResponse{Account: pb}), nil
}

func (h *Admin) RetryPaymentAccountCreate(ctx context.Context, req *connect.Request[adminpb.RetryPaymentAccountCreateRequest]) (*connect.Response[adminpb.RetryPaymentAccountCreateResponse], error) {
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	actor, err := actorFrom(ctx, req.Spec().Procedure)
	if err != nil {
		return nil, err
	}
	acct, err := h.m.RetryAccountCreate(ctx, actor, storeID, req.Msg.GetAcknowledgeNoProviderAccount())
	if err != nil {
		return nil, err
	}
	pb, err := h.account(ctx, acct)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.RetryPaymentAccountCreateResponse{Account: pb}), nil
}

func (h *Admin) RetryPaymentAccountPurge(ctx context.Context, req *connect.Request[adminpb.RetryPaymentAccountPurgeRequest]) (*connect.Response[adminpb.RetryPaymentAccountPurgeResponse], error) {
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	actor, err := actorFrom(ctx, req.Spec().Procedure)
	if err != nil {
		return nil, err
	}
	acct, err := h.m.RetryAccountPurge(ctx, actor, storeID)
	if err != nil {
		return nil, err
	}
	pb, err := h.account(ctx, acct)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.RetryPaymentAccountPurgeResponse{Account: pb}), nil
}

func (h *Admin) DeletePaymentAccountMapping(ctx context.Context, req *connect.Request[adminpb.DeletePaymentAccountMappingRequest]) (*connect.Response[adminpb.DeletePaymentAccountMappingResponse], error) {
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	actor, err := actorFrom(ctx, req.Spec().Procedure)
	if err != nil {
		return nil, err
	}
	if err := h.m.DeleteAccountMapping(ctx, actor, storeID); err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.DeletePaymentAccountMappingResponse{}), nil
}

var listPaths = rpc.FieldPaths{"Status": "status", "OrderNo": "order_no", "PageSize": "page_size"}

func toAdminPayment(r payment.PaymentRecord) (*adminpb.Payment, error) {
	orders := make([]*adminpb.PaymentOrder, len(r.Orders))
	for i, o := range r.Orders {
		amounts := rpc.NewAmounts(o.Currency)
		orders[i] = &adminpb.PaymentOrder{Id: o.ID.String(), OrderNo: o.OrderNo, StoreId: o.StoreID.String(), Amount: amounts.Of(o.Amount)}
		if err := amounts.Err(); err != nil {
			return nil, err
		}
	}
	amounts := rpc.NewAmounts(r.Currency)
	out := &adminpb.Payment{
		Id: r.ID.String(), Orders: orders, BuyerId: r.BuyerID.String(), Amount: amounts.Of(r.Amount), Provider: r.Provider,
		Status:            rpc.EnumToProto[paymentpb.PaymentStatus](r.Status),
		ExternalPaymentId: r.ExternalPaymentID, PaidTime: optTimestamp(r.PaidAt), LastError: r.LastError, FailureReason: r.FailureReason,
		CreateTime: timestamppb.New(r.CreatedAt), UpdateTime: timestamppb.New(r.UpdatedAt),
	}
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func ToAdminMovement(m payment.PaymentMovement, paymentID ids.PaymentID, orderNo, externalID string) (*adminpb.PaymentMovement, error) {
	amounts := rpc.NewAmounts(m.Currency)
	out := &adminpb.PaymentMovement{
		Id: m.ID.String(), PaymentId: paymentID.String(), PaymentOrderId: m.PaymentOrderID.String(), OrderNo: orderNo, StoreId: m.StoreID.String(),
		Kind:   rpc.EnumToProto[paymentpb.PaymentMovementKind](m.Kind),
		Amount: amounts.Of(m.Amount), Status: rpc.EnumToProto[paymentpb.PaymentMovementStatus](m.Status),
		ExternalId: externalID, FailureReason: m.FailureReason, ProviderErrorCode: m.ProviderErrorCode, CreateTime: timestamppb.New(m.CreatedAt),
	}
	if m.TargetMovementID != nil {
		out.TargetMovementId = m.TargetMovementID.String()
	}
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (h *Admin) account(ctx context.Context, a payment.Account) (*adminpb.PaymentAccount, error) {
	out := toAdminAccount(a)
	n, err := h.m.OrdersWaitingForAccount(ctx, a.StoreID)
	if err != nil {
		return nil, err
	}
	out.WaitingAccountOrderCount = n
	return out, nil
}

func ToAdminRefund(r payment.RefundRecord) (*adminpb.PaymentRefund, error) {
	amounts := rpc.NewAmounts(r.Currency)
	out := &adminpb.PaymentRefund{
		Id: r.ID.String(), PaymentId: r.PaymentID.String(), PaymentOrderId: r.PaymentOrderID.String(), OrderNo: r.OrderNo, Amount: amounts.Of(r.Amount), Auto: r.Auto,
		Status:           rpc.EnumToProto[paymentpb.PaymentRefundStatus](r.Status),
		ExternalRefundId: r.ExternalRefundID, FailureReason: r.FailureReason, RequestKey: r.RequestKey, CreateTime: timestamppb.New(r.CreatedAt),
		NeedsActionTime: optTimestamp(r.NeedsActionSince), RetryRequiresConfirmation: r.RetryRequiresConfirmation, HasOpenDispute: r.HasOpenDispute,
		AvailableActions: refundActions(r),
	}
	if !r.CurrentAttemptID.IsZero() {
		out.CurrentAttemptId = r.CurrentAttemptID.String()
	}
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func refundActions(r payment.RefundRecord) []adminpb.PaymentRefundAction {
	if r.Status != payment.RefundNeedsAction {
		return nil
	}
	var out []adminpb.PaymentRefundAction
	if !r.HasOpenDispute {
		out = append(out, adminpb.PaymentRefundAction_PAYMENT_REFUND_ACTION_RETRY, adminpb.PaymentRefundAction_PAYMENT_REFUND_ACTION_RECORD_EXTERNAL)
	}
	out = append(out, adminpb.PaymentRefundAction_PAYMENT_REFUND_ACTION_RECORD_DISPUTE_RECOVERY)
	if ordering.RefundWaivable(r.RequestKey) {
		out = append(out, adminpb.PaymentRefundAction_PAYMENT_REFUND_ACTION_WAIVE)
	}
	return out
}

func pageCursor[I comparable](scope, token string) (*payment.RecordCursor[I], error) {
	return rpc.ValidCursor[payment.RecordCursor[I]](scope, token)
}

func (h *Admin) ListPayments(ctx context.Context, req *connect.Request[adminpb.ListPaymentsRequest]) (*connect.Response[adminpb.ListPaymentsResponse], error) {
	f := payment.PaymentFilter{OrderNo: req.Msg.GetOrderNo()}
	if req.Msg.Status != nil {
		f.Status = rpc.EnumFromProto[payment.PaymentStatus](req.Msg.GetStatus())
		if f.Status == "" {
			return nil, rpc.DeveloperError(connect.CodeInvalidArgument, "status is not valid")
		}
	}
	scope := rpc.FilterScope(paymentv1connect.PaymentAdminServiceListPaymentsProcedure, string(f.Status), f.OrderNo)
	after, err := pageCursor[ids.PaymentID](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.ListPayments(ctx, f, after, req.Msg.GetPageSize())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listPaths)
	}
	out := &adminpb.ListPaymentsResponse{Payments: make([]*adminpb.Payment, len(page.Records))}
	for i, r := range page.Records {
		if out.Payments[i], err = toAdminPayment(r); err != nil {
			return nil, err
		}
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) ListPaymentMovements(ctx context.Context, req *connect.Request[adminpb.ListPaymentMovementsRequest]) (*connect.Response[adminpb.ListPaymentMovementsResponse], error) {
	f := payment.MovementFilter{OrderNo: req.Msg.GetOrderNo()}
	if req.Msg.Status != nil {
		f.Status = rpc.EnumFromProto[payment.PaymentMovementStatus](req.Msg.GetStatus())
		if f.Status == "" {
			return nil, rpc.DeveloperError(connect.CodeInvalidArgument, "status is not valid")
		}
	}
	if req.Msg.Kind != nil {
		f.Kind = rpc.EnumFromProto[payment.PaymentMovementKind](req.Msg.GetKind())
		if f.Kind == "" {
			return nil, rpc.DeveloperError(connect.CodeInvalidArgument, "kind is not valid")
		}
	}
	scope := rpc.FilterScope(paymentv1connect.PaymentAdminServiceListPaymentMovementsProcedure, string(f.Status), string(f.Kind), f.OrderNo)
	after, err := pageCursor[ids.MovementID](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.ListPaymentMovements(ctx, f, after, req.Msg.GetPageSize())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listPaths)
	}
	out := &adminpb.ListPaymentMovementsResponse{Movements: make([]*adminpb.PaymentMovement, len(page.Records))}
	for i, r := range page.Records {
		if out.Movements[i], err = ToAdminMovement(r.Movement, r.PaymentID, r.OrderNo, r.ExternalID); err != nil {
			return nil, err
		}
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) ListBlockedSettlements(ctx context.Context, req *connect.Request[adminpb.ListBlockedSettlementsRequest]) (*connect.Response[adminpb.ListBlockedSettlementsResponse], error) {
	f := payment.BlockedSettlementFilter{OrderNo: req.Msg.GetOrderNo()}
	if req.Msg.Reason != nil {
		f.Reason = rpc.EnumFromProto[payment.SettleBlockedReason](req.Msg.GetReason())
		if f.Reason == "" {
			return nil, rpc.DeveloperError(connect.CodeInvalidArgument, "reason is not valid")
		}
	}
	scope := rpc.FilterScope(paymentv1connect.PaymentAdminServiceListBlockedSettlementsProcedure, string(f.Reason), f.OrderNo)
	after, err := rpc.ValidCursor[payment.BlockedCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.ListBlockedSettlements(ctx, f, after, req.Msg.GetPageSize())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, rpc.FieldPaths{"Reason": "reason", "OrderNo": "order_no", "PageSize": "page_size"})
	}
	out := &adminpb.ListBlockedSettlementsResponse{Settlements: make([]*adminpb.BlockedSettlement, len(page.Settlements))}
	for i, b := range page.Settlements {
		amounts := rpc.NewAmounts(b.SettlementCurrency)
		item := &adminpb.BlockedSettlement{
			PaymentOrderId: b.PaymentOrderID.String(), OrderNo: b.OrderNo, StoreId: b.StoreID.String(), PaymentId: b.PaymentID.String(),
			Reason: rpc.EnumToProto[paymentpb.SettlementBlockedReason](b.Reason), BlockedTime: timestamppb.New(b.BlockedAt), OutstandingAmount: amounts.Opt(b.Outstanding),
			CanRecordExternalPayout: b.CanRecordExternalPayout,
		}
		if err := amounts.Err(); err != nil {
			return nil, err
		}
		if b.LastRefused != nil {
			if item.LastRefusedMovement, err = ToAdminMovement(*b.LastRefused, b.PaymentID, b.OrderNo, ""); err != nil {
				return nil, err
			}
		}
		out.Settlements[i] = item
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) RecordExternalSettlementPayout(ctx context.Context, req *connect.Request[adminpb.RecordExternalSettlementPayoutRequest]) (*connect.Response[adminpb.RecordExternalSettlementPayoutResponse], error) {
	currency, amount, err := rpc.ParseMoney(ctx, "expected_amount", req.Msg.GetExpectedAmount())
	if err != nil {
		return nil, err
	}
	on, err := rpc.ParseDate(ctx, "transferred_on", req.Msg.GetTransferredOn())
	if err != nil {
		return nil, err
	}
	in := payment.ExternalPayout{ExpectedAmount: amount, Currency: currency, Reference: req.Msg.GetReference()}
	if on != nil {
		in.TransferredOn = *on
	}
	id, actor, err := refundAction[ids.PaymentOrderID](ctx, req.Spec().Procedure, "payment_order_id", req.Msg.GetPaymentOrderId())
	if err != nil {
		return nil, err
	}
	if err := h.m.RecordExternalPayout(ctx, actor, id, in); err != nil {
		return nil, rpc.WithFieldPaths(err, rpc.FieldPaths{"Reference": "reference", "TransferredOn": "transferred_on"})
	}
	return connect.NewResponse(&adminpb.RecordExternalSettlementPayoutResponse{}), nil
}

func (h *Admin) RetryOrderSettlement(ctx context.Context, req *connect.Request[adminpb.RetryOrderSettlementRequest]) (*connect.Response[adminpb.RetryOrderSettlementResponse], error) {
	id, err := rpc.ParseEntityUUID[ids.PaymentOrderID]("payment_order_id", req.Msg.GetPaymentOrderId())
	if err != nil {
		return nil, err
	}
	note, err := requiredNote(req.Msg.GetNote())
	if err != nil {
		return nil, err
	}
	actor, err := actorFrom(ctx, req.Spec().Procedure)
	if err != nil {
		return nil, err
	}
	if err := h.m.RetryOrderSettlement(ctx, actor, id, note); err != nil {
		return nil, rpc.WithFieldPaths(err, rpc.FieldPaths{"Note": "note"})
	}
	return connect.NewResponse(&adminpb.RetryOrderSettlementResponse{}), nil
}

func (h *Admin) ListPaymentRefunds(ctx context.Context, req *connect.Request[adminpb.ListPaymentRefundsRequest]) (*connect.Response[adminpb.ListPaymentRefundsResponse], error) {
	f := payment.RefundFilter{OrderNo: req.Msg.GetOrderNo(), AnomalyOnly: req.Msg.GetAnomalyOnly()}
	if req.Msg.Status != nil {
		f.Status = rpc.EnumFromProto[payment.PaymentRefundStatus](req.Msg.GetStatus())
		if f.Status == "" {
			return nil, rpc.DeveloperError(connect.CodeInvalidArgument, "status is not valid")
		}
	}
	scope := rpc.FilterScope(paymentv1connect.PaymentAdminServiceListPaymentRefundsProcedure, string(f.Status), f.OrderNo, strconv.FormatBool(f.AnomalyOnly))
	after, err := pageCursor[ids.RefundID](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.ListPaymentRefunds(ctx, f, after, req.Msg.GetPageSize())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listPaths)
	}
	out := &adminpb.ListPaymentRefundsResponse{Refunds: make([]*adminpb.PaymentRefund, len(page.Records))}
	for i, r := range page.Records {
		if out.Refunds[i], err = ToAdminRefund(r); err != nil {
			return nil, err
		}
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func requiredNote(raw string) (string, error) {
	note := trimtext.Trim(raw)
	if note == "" {
		return "", rpc.UserFieldError("note", text.PaymentNoteRequired())
	}
	if utf8.RuneCountInString(note) > payment.AnomalyResolutionNoteMaxRunes {
		return "", rpc.WithFieldPaths(apperr.ForUser(apperr.KindInvalidInput, text.PaymentNoteTooLong(text.PaymentNoteTooLongArgs{Max: payment.AnomalyResolutionNoteMaxRunes})).On("note"), rpc.FieldPaths{"note": "note"})
	}
	return note, nil
}

var anomalyKinds = map[paymentpb.PaymentAnomalyKind]payment.AnomalyKind{
	paymentpb.PaymentAnomalyKind_PAYMENT_ANOMALY_KIND_PAYMENT:  payment.AnomalyPayment,
	paymentpb.PaymentAnomalyKind_PAYMENT_ANOMALY_KIND_REFUND:   payment.AnomalyRefund,
	paymentpb.PaymentAnomalyKind_PAYMENT_ANOMALY_KIND_MOVEMENT: payment.AnomalyMovement,
}

var resolvePaths = rpc.FieldPaths{"Evidence": "evidence", "Reason": "reason", "Note": "note"}

func (h *Admin) ResolvePaymentAnomaly(ctx context.Context, req *connect.Request[adminpb.ResolvePaymentAnomalyRequest]) (*connect.Response[adminpb.ResolvePaymentAnomalyResponse], error) {
	kind, ok := anomalyKinds[req.Msg.GetKind()]
	if !ok {
		return nil, rpc.DeveloperError(connect.CodeInvalidArgument, "kind is not valid")
	}
	id, err := rpc.ParseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	outcome := rpc.EnumFromProto[payment.AnomalyOutcome](req.Msg.GetOutcome())
	if outcome == "" {
		return nil, rpc.DeveloperError(connect.CodeInvalidArgument, "outcome is not valid")
	}
	reason := rpc.EnumFromProto[payment.AnomalyResolutionReason](req.Msg.GetReason())
	if reason == "" {
		return nil, rpc.UserFieldError("reason", text.PaymentResolutionReasonRequired())
	}
	note, err := requiredNote(req.Msg.GetNote())
	if err != nil {
		return nil, err
	}
	actor, err := actorFrom(ctx, req.Spec().Procedure)
	if err != nil {
		return nil, err
	}
	if err := h.m.ResolveAnomaly(ctx, actor, kind, id, outcome, reason, note, req.Msg.GetEvidence()); err != nil {
		return nil, rpc.WithFieldPaths(err, resolvePaths)
	}
	return connect.NewResponse(&adminpb.ResolvePaymentAnomalyResponse{}), nil
}

var refundActionPaths = rpc.FieldPaths{"Note": "note", "Reference": "reference", "TransferredOn": "transferred_on", "DisputeID": "external_dispute_id", "Resolution": "resolution"}

func refundAction[I any, P ids.Pointer[I]](ctx context.Context, procedure, field, rawID string) (I, payment.AdminActor, error) {
	id, err := rpc.ParseEntityUUID[I, P](field, rawID)
	if err != nil {
		return id, payment.AdminActor{}, err
	}
	actor, err := actorFrom(ctx, procedure)
	return id, actor, err
}

func (h *Admin) RetryPaymentRefund(ctx context.Context, req *connect.Request[adminpb.RetryPaymentRefundRequest]) (*connect.Response[adminpb.RetryPaymentRefundResponse], error) {
	note, err := requiredNote(req.Msg.GetNote())
	if err != nil {
		return nil, err
	}
	id, actor, err := refundAction[ids.RefundID](ctx, req.Spec().Procedure, "refund_id", req.Msg.GetRefundId())
	if err != nil {
		return nil, err
	}
	if err := h.m.RetryRefund(ctx, actor, id, req.Msg.GetConfirmedAtProvider(), note); err != nil {
		return nil, rpc.WithFieldPaths(err, refundActionPaths)
	}
	return connect.NewResponse(&adminpb.RetryPaymentRefundResponse{}), nil
}

func (h *Admin) RecordExternalPaymentRefund(ctx context.Context, req *connect.Request[adminpb.RecordExternalPaymentRefundRequest]) (*connect.Response[adminpb.RecordExternalPaymentRefundResponse], error) {
	on, err := rpc.ParseDate(ctx, "transferred_on", req.Msg.GetTransferredOn())
	if err != nil {
		return nil, err
	}
	if on == nil {
		return nil, rpc.UserFieldError("transferred_on", text.PaymentTransferredOnRequired())
	}
	id, actor, err := refundAction[ids.RefundID](ctx, req.Spec().Procedure, "refund_id", req.Msg.GetRefundId())
	if err != nil {
		return nil, err
	}
	if err := h.m.RecordExternalRefund(ctx, actor, id, *on, req.Msg.GetReference()); err != nil {
		return nil, rpc.WithFieldPaths(err, refundActionPaths)
	}
	return connect.NewResponse(&adminpb.RecordExternalPaymentRefundResponse{}), nil
}

func (h *Admin) RecordPaymentRefundDisputeRecovery(ctx context.Context, req *connect.Request[adminpb.RecordPaymentRefundDisputeRecoveryRequest]) (*connect.Response[adminpb.RecordPaymentRefundDisputeRecoveryResponse], error) {
	id, actor, err := refundAction[ids.RefundID](ctx, req.Spec().Procedure, "refund_id", req.Msg.GetRefundId())
	if err != nil {
		return nil, err
	}
	if err := h.m.RecordDisputeRecovery(ctx, actor, id, req.Msg.GetExternalDisputeId()); err != nil {
		return nil, rpc.WithFieldPaths(err, refundActionPaths)
	}
	return connect.NewResponse(&adminpb.RecordPaymentRefundDisputeRecoveryResponse{}), nil
}

func (h *Admin) ResolvePaymentRefundDuplicate(ctx context.Context, req *connect.Request[adminpb.ResolvePaymentRefundDuplicateRequest]) (*connect.Response[adminpb.ResolvePaymentRefundDuplicateResponse], error) {
	resolution := rpc.EnumFromProto[payment.DuplicateResolution](req.Msg.GetResolution())
	if resolution == "" {
		return nil, rpc.UserFieldError("resolution", text.PaymentResolutionRequired())
	}
	note, err := requiredNote(req.Msg.GetNote())
	if err != nil {
		return nil, err
	}
	id, actor, err := refundAction[ids.RefundDuplicateID](ctx, req.Spec().Procedure, "id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	if err := h.m.ResolveDuplicateRefund(ctx, actor, id, resolution, note); err != nil {
		return nil, rpc.WithFieldPaths(err, refundActionPaths)
	}
	return connect.NewResponse(&adminpb.ResolvePaymentRefundDuplicateResponse{}), nil
}

func (h *Admin) ListPaymentRefundDuplicates(ctx context.Context, req *connect.Request[adminpb.ListPaymentRefundDuplicatesRequest]) (*connect.Response[adminpb.ListPaymentRefundDuplicatesResponse], error) {
	scope := rpc.FilterScope(paymentv1connect.PaymentAdminServiceListPaymentRefundDuplicatesProcedure, req.Msg.GetOrderNo())
	after, err := pageCursor[ids.RefundDuplicateID](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.ListPaymentRefundDuplicates(ctx, req.Msg.GetOrderNo(), after, req.Msg.GetPageSize())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listPaths)
	}
	out := &adminpb.ListPaymentRefundDuplicatesResponse{Duplicates: make([]*adminpb.PaymentRefundDuplicate, len(page.Records))}
	for i, r := range page.Records {
		amounts := rpc.NewAmounts(r.Currency)
		out.Duplicates[i] = &adminpb.PaymentRefundDuplicate{
			Id: r.ID.String(), RefundId: r.RefundID.String(), OrderNo: r.OrderNo, Amount: amounts.Of(r.Amount), ExternalRefundId: r.ExternalRefundID, FoundTime: timestamppb.New(r.FoundAt),
		}
		if err := amounts.Err(); err != nil {
			return nil, err
		}
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}
