package moderation

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1/moderationv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

var (
	createAuthorityOrderPaths = rpc.FieldPaths{
		"Agency": "agency", "DocumentNo": "document_no", "ReceivedAt": "receive_time", "Kind": "kind", "Summary": "summary", "Targets": "targets",
		"DueAt": "due_time", "RequestID": "request_id", "Targets[].AccountID": "targets[].account_id", "Targets[].StoreID": "targets[].store_id",
		"Targets[].ProductIDs": "targets[].product_ids",
	}
	completeAuthorityOrderPaths = rpc.FieldPaths{
		"ResolutionSummary": "resolution_summary", "ProvideTime": "provide_time", "ExpectedVersion": "etag", "TargetNotices": "target_notices",
		"TargetNotices[]": "target_notices[]", "TargetNotices[].Notice.Kind": "target_notices[].notice.kind",
		"TargetNotices[].Notice.Note": "target_notices[].notice.note", "TargetNotices[].Notice.NotifiedAt": "target_notices[].notice.notify_time",
		"TargetNotices[].Notice.RecheckOn": "target_notices[].notice.recheck_date",
	}
	extendAuthorityHoldPaths  = rpc.FieldPaths{"HoldUntil": "hold_until", "Reason": "reason", "ExpectedVersion": "etag"}
	revokeAuthorityOrderPaths = rpc.FieldPaths{"Reason": "reason", "ExpectedVersion": "etag"}
	recordTargetNoticePaths   = rpc.FieldPaths{
		"TargetPosition": "target_position", "ExpectedVersion": "etag", "Notice.Kind": "notice.kind", "Notice.Note": "notice.note",
		"Notice.NotifiedAt": "notice.notify_time", "Notice.RecheckOn": "notice.recheck_date",
	}
)

func toAuthorityNotice(n *moderation.AuthorityNotice) *adminpb.AuthorityTargetNotice {
	if n == nil {
		return nil
	}
	out := &adminpb.AuthorityTargetNotice{
		Kind: rpc.EnumToProto[adminpb.AuthorityTargetNoticeKind](n.Kind), NotifyTime: rpc.OptionalTimestamp(n.NotifiedAt), Note: n.Note,
		RecordTime: timestamppb.New(n.RecordedAt), RecordedByAdminId: n.RecordedByAdminID.String(),
	}
	if n.RecheckOn != nil {
		out.RecheckDate = rpc.ProtoDate(*n.RecheckOn)
	}
	return out
}

func authorityUnavailabilities(blocks []moderation.AuthorityOrderBlock) []*adminpb.AuthorityOrderUnavailability {
	var out []*adminpb.AuthorityOrderUnavailability
	for _, b := range blocks {
		out = append(out, &adminpb.AuthorityOrderUnavailability{
			Reason: rpc.EnumToProto[adminpb.AuthorityOrderUnavailableReason](b), Message: rpc.LocalizedMessage(b.Text()),
		})
	}
	return out
}

func toAuthorityOrder(o moderation.AdminAuthorityOrder) *adminpb.AuthorityOrder {
	out := &adminpb.AuthorityOrder{
		Id: o.ID.String(), Agency: o.Agency, DocumentNo: o.DocumentNo, ReceiveTime: timestamppb.New(o.ReceivedAt),
		Kind: rpc.EnumToProto[adminpb.AuthorityOrderKind](o.Kind), Summary: o.Summary, State: rpc.EnumToProto[adminpb.AuthorityOrderState](o.State()),
		HoldUntil: timestamppb.New(o.HoldUntil), HoldActive: o.HoldActive, RegisteredByAdminId: o.RegisteredByAdminID.String(),
		CreateTime: timestamppb.New(o.RegisteredAt), Etag: rpc.Etag(o.Version),
		CanComplete: len(o.Availability.Complete) == 0, CanExtendHold: len(o.Availability.ExtendHold) == 0,
		CanRevoke: len(o.Availability.Revoke) == 0, RevokeUnavailabilities: authorityUnavailabilities(o.Availability.Revoke),
		MissingEvidenceProductIds: o.MissingEvidenceProductIDs,
	}
	out.Deadline = rpc.ToDeadline(o.Deadline)
	if c := o.Completed; c != nil {
		out.CompleteTime, out.CompletedByAdminId, out.ResolutionSummary = timestamppb.New(c.At), c.AdminID.String(), c.Summary
	}
	if r := o.Revoked; r != nil {
		out.RevokeTime, out.RevokedByAdminId, out.RevokeReason = timestamppb.New(r.At), r.AdminID.String(), r.Reason
	}
	for i, t := range o.Targets {
		var noticeBlocks []moderation.AuthorityOrderBlock
		if i < len(o.Availability.RecordNotice) {
			noticeBlocks = o.Availability.RecordNotice[i]
		}
		pt := &adminpb.AuthorityOrderTarget{
			AccountId: t.AccountID.String(), ProductIds: t.ProductIDs, NoSellerData: t.NoSellerData, ClearingStartedBeforeRegistration: t.ClearingStarted, Notice: toAuthorityNotice(t.Notice),
			CanRecordNotice: len(noticeBlocks) == 0, RecordNoticeUnavailabilities: authorityUnavailabilities(noticeBlocks),
		}
		if t.StoreID != nil {
			pt.StoreId = t.StoreID.String()
		}
		for _, s := range t.Stores {
			name := derefString(s.StoreName)
			pt.CoveredStores = append(pt.CoveredStores, &adminpb.AuthorityTargetStore{
				StoreId: s.StoreID.String(), StoreName: name, Coverage: rpc.EnumToProto[adminpb.AuthorityStoreCoverage](s.Coverage),
				CanCreateMeasure: s.CanCreateMeasure, CanCreateTermination: s.CanCreateTermination,
			})
			if t.StoreID != nil {
				pt.StoreName = name
			}
		}
		out.Targets = append(out.Targets, pt)
	}
	for _, e := range o.HoldExtensions {
		out.HoldExtensions = append(out.HoldExtensions, &adminpb.AuthorityHoldExtension{
			FromTime: timestamppb.New(e.From), ToTime: timestamppb.New(e.To), Cause: rpc.EnumToProto[adminpb.AuthorityHoldExtensionCause](e.Cause),
			Reason: e.Reason, AdminId: e.AdminID.String(), CreateTime: timestamppb.New(e.CreatedAt),
		})
	}
	return out
}

func noticeInputFrom(n *adminpb.AuthorityTargetNotice) moderation.AuthorityNoticeInput {
	return moderation.AuthorityNoticeInput{
		Kind: rpc.EnumFromProto[moderation.AuthorityNoticeKind](n.GetKind()), NotifiedAt: rpc.OptionalTime(n.GetNotifyTime()), Note: n.GetNote(),
		RecheckOn: civilDate(n.GetRecheckDate()),
	}
}

func (h *Admin) CreateAuthorityOrder(ctx context.Context, req *connect.Request[adminpb.CreateAuthorityOrderRequest]) (*connect.Response[adminpb.CreateAuthorityOrderResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	reqID, err := rpc.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	var received time.Time
	if t := rpc.OptionalTime(msg.GetReceiveTime()); t != nil {
		received = *t
	}
	in := moderation.CreateAuthorityOrderInput{
		AdminID: adminID, Action: req.Spec().Procedure, RequestID: reqID, Agency: msg.GetAgency(), DocumentNo: msg.GetDocumentNo(), ReceivedAt: received,
		Kind: rpc.EnumFromProto[moderation.AuthorityOrderKind](msg.GetKind()), Summary: msg.GetSummary(), DueAt: rpc.OptionalTime(msg.GetDueTime()),
	}
	for i, t := range msg.GetTargets() {
		account, err := rpc.ParseEntityID[ids.AccountID]("targets["+strconv.Itoa(i)+"].account_id", t.GetAccountId())
		if err != nil {
			return nil, err
		}
		target := moderation.AuthorityTargetInput{AccountID: account, ProductIDs: t.GetProductIds()}
		if raw := t.GetStoreId(); raw != "" {
			store, err := rpc.ParseEntityID[ids.StoreID]("targets["+strconv.Itoa(i)+"].store_id", raw)
			if err != nil {
				return nil, err
			}
			target.StoreID = &store
		}
		in.Targets = append(in.Targets, target)
	}
	result, err := h.sanctions.CreateAuthorityOrder(ctx, in)
	if err != nil {
		if mapped, ok := authorityTargetProductError(ctx, err, in.Targets); ok {
			return nil, mapped
		}
		return nil, rpc.WithFieldPaths(err, createAuthorityOrderPaths)
	}
	return connect.NewResponse(&adminpb.CreateAuthorityOrderResponse{Order: toAuthorityOrder(result.Order)}), nil
}

func authorityTargetProductError(ctx context.Context, err error, targets []moderation.AuthorityTargetInput) (error, bool) {
	var targetErr *moderation.AuthorityOrderTargetEventError
	if !errors.As(err, &targetErr) || targetErr.TargetPosition < 0 || targetErr.TargetPosition >= len(targets) {
		return err, false
	}
	var id uuid.UUID
	rejected := func(field string) *apperr.Error {
		return apperr.ForUser(apperr.KindInvalidInput, text.SellerAuthorityProductMismatch()).On(field)
	}
	var bad *catalog.TakedownContentError
	var unavailable *catalog.EvidenceImageUnavailableError
	switch {
	case errors.As(err, &bad):
		id = bad.ID
	case errors.As(err, &unavailable):
		id = unavailable.ContentID
		rejected = func(field string) *apperr.Error {
			return apperr.ForUser(apperr.KindInvalidInput, catalog.EvidenceImageUnavailableText(ctx)).On(field)
		}
	default:
		return err, false
	}
	for _, raw := range targets[targetErr.TargetPosition].ProductIDs {
		productID, parseErr := uuid.Parse(strings.TrimSpace(raw))
		if parseErr == nil && productID == id {
			field := apperr.IndexedField("Targets", targetErr.TargetPosition) + ".ProductIDs"
			return rpc.WithFieldPaths(rejected(field), createAuthorityOrderPaths), true
		}
	}
	return err, false
}

func (h *Admin) ListAuthorityOrders(ctx context.Context, req *connect.Request[adminpb.ListAuthorityOrdersRequest]) (*connect.Response[adminpb.ListAuthorityOrdersResponse], error) {
	msg := req.Msg
	in := moderation.AuthorityOrderListInput{PageSize: msg.GetPageSize()}
	if state := rpc.EnumFromProto[moderation.AuthorityOrderState](msg.GetState()); state != "" {
		in.State = &state
	}
	if msg.GetAccountId() != "" {
		id, err := rpc.ParseEntityID[ids.AccountID]("account_id", msg.GetAccountId())
		if err != nil {
			return nil, err
		}
		in.AccountID = id
	}
	scope := rpc.FilterScope(moderationv1connect.ModerationAdminServiceListAuthorityOrdersProcedure, msg.GetState().String(), msg.GetAccountId())
	after, err := rpc.ValidCursor[moderation.AuthorityCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	in.After = after
	page, err := h.sanctions.AuthorityOrders(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, rpc.FieldPaths{"State": "state", "AccountID": "account_id"})
	}
	out := &adminpb.ListAuthorityOrdersResponse{Orders: make([]*adminpb.AuthorityOrder, len(page.Items))}
	for i, item := range page.Items {
		out.Orders[i] = toAuthorityOrder(item)
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) GetAuthorityOrder(ctx context.Context, req *connect.Request[adminpb.GetAuthorityOrderRequest]) (*connect.Response[adminpb.GetAuthorityOrderResponse], error) {
	id, err := rpc.ParseEntityUUID[ids.AuthorityOrderID]("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	order, err := h.sanctions.AuthorityOrder(ctx, id)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetAuthorityOrderResponse{Order: toAuthorityOrder(order)}), nil
}

func (h *Admin) CompleteAuthorityOrder(ctx context.Context, req *connect.Request[adminpb.CompleteAuthorityOrderRequest]) (*connect.Response[adminpb.CompleteAuthorityOrderResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	id, err := rpc.ParseEntityUUID[ids.AuthorityOrderID]("id", msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	in := moderation.CompleteAuthorityOrderInput{
		ID: id, AdminID: adminID, Action: req.Spec().Procedure, ExpectedVersion: version, ResolutionSummary: msg.GetResolutionSummary(), ProvideTime: rpc.OptionalTime(msg.GetProvideTime()),
	}
	for _, n := range msg.GetTargetNotices() {
		in.TargetNotices = append(in.TargetNotices, moderation.TargetNoticeInput{Position: int(n.GetTargetPosition()), Notice: noticeInputFrom(n.GetNotice())})
	}
	order, err := h.sanctions.CompleteAuthorityOrder(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, completeAuthorityOrderPaths)
	}
	return connect.NewResponse(&adminpb.CompleteAuthorityOrderResponse{Order: toAuthorityOrder(order)}), nil
}

func (h *Admin) ExtendAuthorityOrderHold(ctx context.Context, req *connect.Request[adminpb.ExtendAuthorityOrderHoldRequest]) (*connect.Response[adminpb.ExtendAuthorityOrderHoldResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	id, err := rpc.ParseEntityUUID[ids.AuthorityOrderID]("id", msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	until := rpc.OptionalTime(msg.GetHoldUntil())
	if until == nil {
		return nil, rpc.UserFieldError("hold_until", text.SellerHoldUntilRequired())
	}
	order, err := h.sanctions.ExtendAuthorityOrderHold(ctx, moderation.ExtendAuthorityOrderHoldInput{
		ID: id, AdminID: adminID, Action: req.Spec().Procedure, ExpectedVersion: version, HoldUntil: *until, Reason: msg.GetReason(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, extendAuthorityHoldPaths)
	}
	return connect.NewResponse(&adminpb.ExtendAuthorityOrderHoldResponse{Order: toAuthorityOrder(order)}), nil
}

func (h *Admin) RecordAuthorityTargetNotice(ctx context.Context, req *connect.Request[adminpb.RecordAuthorityTargetNoticeRequest]) (*connect.Response[adminpb.RecordAuthorityTargetNoticeResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	id, err := rpc.ParseEntityUUID[ids.AuthorityOrderID]("id", msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	order, err := h.sanctions.RecordAuthorityTargetNotice(ctx, moderation.RecordAuthorityTargetNoticeInput{
		ID: id, AdminID: adminID, Action: req.Spec().Procedure, ExpectedVersion: version, Position: int(msg.GetTargetPosition()), Notice: noticeInputFrom(msg.GetNotice()),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, recordTargetNoticePaths)
	}
	return connect.NewResponse(&adminpb.RecordAuthorityTargetNoticeResponse{Order: toAuthorityOrder(order)}), nil
}

func (h *Admin) RevokeAuthorityOrder(ctx context.Context, req *connect.Request[adminpb.RevokeAuthorityOrderRequest]) (*connect.Response[adminpb.RevokeAuthorityOrderResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	id, err := rpc.ParseEntityUUID[ids.AuthorityOrderID]("id", msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	result, err := h.sanctions.RevokeAuthorityOrder(ctx, moderation.RevokeAuthorityOrderInput{ID: id, AdminID: adminID, Action: req.Spec().Procedure, ExpectedVersion: version, Reason: msg.GetReason()})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, revokeAuthorityOrderPaths)
	}
	return connect.NewResponse(&adminpb.RevokeAuthorityOrderResponse{Order: toAuthorityOrder(result.Order), AlreadyRevoked: result.AlreadyRevoked}), nil
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
