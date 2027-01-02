package delegation

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/delegation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/delegation/v1/delegationv1connect"
	dpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Governance interface {
	RecordAdminAction(ctx context.Context, a moddelegation.AdminAction) error
	DelegationPreflight(ctx context.Context, in moddelegation.DelegationPreflightInput) (moddelegation.DelegationPreflight, error)
	StartDelegation(ctx context.Context, in moddelegation.StartDelegationInput) (moddelegation.StartedDelegation, error)
	DelegationSessions(ctx context.Context, f moddelegation.DelegationSessionFilter, p moddelegation.DelegationPaging[ids.DelegationSessionID]) (moddelegation.DelegationSessionPage, error)
	RevokeDelegation(ctx context.Context, in moddelegation.RevokeDelegationInput) (moddelegation.DelegationSession, error)
	OwnDelegationSession(ctx context.Context, sessionID ids.DelegationSessionID, adminID ids.AdminID) (moddelegation.DelegationSession, error)
	EndOwnDelegationSession(ctx context.Context, sessionID ids.DelegationSessionID, adminID ids.AdminID) (moddelegation.DelegationSession, error)
	DelegationSessionSummary(ctx context.Context, id ids.DelegationSessionID) (moddelegation.DelegationSummary, error)
	DelegationAuditLogs(ctx context.Context, f moddelegation.AuditLogFilter, p moddelegation.DelegationPaging[ids.AdminAuditLogID]) (moddelegation.AuditLogPage, error)
	DelegationAuthorizations(ctx context.Context, in moddelegation.ListDelegationAuthorizationsInput) (moddelegation.DelegationAuthorizationPage, error)
	DelegationAuthorizationOfStore(ctx context.Context, adminID ids.AdminID, storeID ids.StoreID) (moddelegation.DelegationAuthorizationPanel, error)
	GrantDelegationAuthorization(ctx context.Context, in moddelegation.DelegationAuthorizationChange) (moddelegation.GrantedAuthorization, error)
	UpdateDelegationAuthorization(ctx context.Context, in moddelegation.DelegationAuthorizationChange) (moddelegation.DelegationAuthorization, error)
	RevokeDelegationAuthorization(ctx context.Context, in moddelegation.DelegationAuthorizationRevocation) (moddelegation.RevokedAuthorization, error)
	DelegationAuthorizationHistory(ctx context.Context, in moddelegation.DelegationAuthorizationHistoryInput) (moddelegation.AuthorizationHistoryPage, error)
}

type Admin struct {
	m    Governance
	db   *db.DB
	idem rpc.IdempotencyStore
}

var _ delegationv1connect.DelegationAdminServiceHandler = (*Admin)(nil)

func NewAdmin(m Governance, d *db.DB, idem rpc.IdempotencyStore) *Admin {
	return &Admin{m: m, db: d, idem: idem}
}

func idempotentWrite[Resp proto.Message](ctx context.Context, h *Admin, procedure string, adminID ids.AdminID, storeID ids.StoreID, requestID *uuid.UUID, msg proto.Message, newResp func() Resp, fn func(ctx context.Context) (Resp, error)) (Resp, error) {
	var zero Resp
	hash, err := rpc.RequestHash(msg)
	if err != nil {
		return zero, err
	}
	out, _, err := rpc.Idempotent(ctx, h.idem, idempotency.Key{StoreID: storeID, Method: actorScoped(procedure, adminID), RequestID: *requestID}, hash, newResp, fn)
	return out, err
}

func actorScoped(procedure string, adminID ids.AdminID) string {
	return procedure + "#admin=" + adminID.String()
}

func (h *Admin) audited(ctx context.Context, action moddelegation.AdminAction, fn func(ctx context.Context) error) error {
	return h.db.InTx(ctx, func(ctx context.Context) error {
		if err := fn(ctx); err != nil {
			return err
		}
		return h.m.RecordAdminAction(ctx, action)
	})
}

const maxPageSize = 50

type pageCursor struct {
	T  time.Time `json:"t"`
	ID string    `json:"i"`
}

func (c pageCursor) Valid() bool { return !c.T.IsZero() && c.ID != "" }

func paging[I any, P ids.Pointer[I]](scope, token string, size int32) (moddelegation.DelegationPaging[I], error) {
	if size < 0 {
		return moddelegation.DelegationPaging[I]{}, rpc.DeveloperFieldError("page_size", "page_size must not be negative")
	}
	p := moddelegation.DelegationPaging[I]{PageSize: min(size, maxPageSize)}
	c, err := rpc.ValidCursor[pageCursor](scope, token)
	if err != nil {
		return p, err
	}
	if c == nil {
		return p, nil
	}
	id, perr := ids.Parse[I, P](c.ID)
	if perr != nil {
		return p, rpc.DeveloperFieldError("page_token", "page_token is not valid")
	}
	p.After = &moddelegation.PageKey[I]{CreatedAt: c.T, ID: id}
	return p, nil
}

func nextToken[I fmt.Stringer](scope string, k *moddelegation.PageKey[I]) string {
	if k == nil {
		return ""
	}
	return rpc.TokenFor(scope, pageCursor{T: k.CreatedAt, ID: k.ID.String()})
}

func requireRequestID(raw string) (*uuid.UUID, error) {
	id, err := rpc.ParseRequestID(raw)
	if err != nil {
		return nil, err
	}
	if id == nil {
		return nil, rpc.DeveloperFieldError("request_id", "request_id is required")
	}
	return id, nil
}

func total(n int64) int32 { return int32(min(n, int64(^uint32(0)>>1))) } //nolint:gosec // count is nonnegative and capped at MaxInt32

func optionalTime(t *timestamppb.Timestamp) *time.Time {
	if t == nil {
		return nil
	}
	v := t.AsTime()
	return &v
}

func timePB(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

func idPB(id *ids.AdminID) *string {
	if id == nil {
		return nil
	}
	v := id.String()
	return &v
}

func targetPB(t moddelegation.DelegationTarget) *adminpb.Target {
	return &adminpb.Target{StoreId: t.StoreID.String(), SellerAccountId: t.SellerAccountID.String(), StoreName: t.StoreName}
}

func actorPB(a moddelegation.DelegationActor) *adminpb.Actor {
	return &adminpb.Actor{AdminId: a.AdminID.String(), DisplayName: a.DisplayName}
}

func sessionPB(s moddelegation.DelegationSession) *adminpb.Session {
	return &adminpb.Session{
		Id:                   s.ID.String(),
		DisplayCode:          s.DisplayCode,
		Target:               targetPB(s.Target),
		Actor:                actorPB(s.Actor),
		Reason:               rpc.EnumToProto[dpb.DelegationReason](s.Reason),
		CaseReference:        s.CaseReference,
		Capabilities:         capabilitiesToProto(s.Capabilities),
		IssueTime:            timestamppb.New(s.IssuedAt),
		ExpireTime:           timestamppb.New(s.ExpiresAt),
		EndTime:              timePB(s.EndedAt),
		Status:               rpc.EnumToProto[dpb.DelegationStatus](s.Status),
		Revision:             s.Revision,
		RevokeTime:           timePB(s.RevokedAt),
		RevokedByAdminId:     idPB(s.RevokedByAdminID),
		RevokedByDisplayName: s.RevokedByDisplayName,
		RevokeReason:         s.RevokeReason,
	}
}

func authorizationPB(a moddelegation.DelegationAuthorization) *adminpb.Authorization {
	return &adminpb.Authorization{
		Id:                    a.ID.String(),
		StoreId:               a.StoreID.String(),
		Source:                rpc.EnumToProto[adminpb.AuthorizationSource](a.Source),
		SourceReference:       a.SourceReference,
		Capabilities:          capabilitiesToProto(a.Capabilities),
		EffectiveFrom:         timestamppb.New(a.EffectiveFrom),
		EffectiveUntil:        timePB(a.EffectiveUntil),
		ApprovedByAdminId:     a.ApprovedByAdminID.String(),
		ApprovedByDisplayName: a.ApprovedByDisplayName,
		ApproveTime:           timestamppb.New(a.ApprovedAt),
		RevokeTime:            timePB(a.RevokedAt),
		RevokedByAdminId:      idPB(a.RevokedByAdminID),
		RevokedByDisplayName:  a.RevokedByDisplayName,
		RevokeReason:          a.RevokeReason,
		Effective:             a.Effective,
		CreateTime:            timestamppb.New(a.CreatedAt),
		UpdateTime:            timestamppb.New(a.UpdatedAt),
	}
}

func (h *Admin) PreflightDelegation(ctx context.Context, req *connect.Request[adminpb.PreflightDelegationRequest]) (*connect.Response[adminpb.PreflightDelegationResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	res, err := h.m.DelegationPreflight(ctx, moddelegation.DelegationPreflightInput{AdminID: adminID, StoreID: storeID})
	if err != nil {
		return nil, err
	}
	out := &adminpb.PreflightDelegationResponse{
		Allowed:      res.Allowed,
		Actor:        actorPB(res.Actor),
		Capabilities: capabilitiesToProto(res.Capabilities),
		TtlSeconds:   int32(res.TTL.Seconds()),
		IdleSeconds:  int32(res.IdleTimeout.Seconds()),
		Target:       &adminpb.Target{StoreId: res.Target.StoreID.String()},
	}
	if res.TargetKnown {
		out.Target = targetPB(res.Target)
	}
	for _, o := range res.ReasonOptions {
		out.ReasonOptions = append(out.ReasonOptions, &adminpb.ReasonOption{
			Reason: rpc.EnumToProto[dpb.DelegationReason](o.Code),
		})
	}
	if !res.Allowed {
		d := preflightDenialToProto(res.Denial)
		out.Denial = &d
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) StartDelegation(ctx context.Context, req *connect.Request[adminpb.StartDelegationRequest]) (*connect.Response[adminpb.StartDelegationResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	requestID, err := requireRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	capabilities := capabilitiesFromProto(msg.GetCapabilities())
	reason := rpc.EnumFromProto[moddelegation.DelegationReason](msg.GetReason())
	ttl := int32(moddelegation.DelegationTTL.Seconds())
	if msg.TtlSeconds != nil {
		ttl = msg.GetTtlSeconds()
	}
	resp, err := idempotentWrite(ctx, h, delegationv1connect.DelegationAdminServiceStartDelegationProcedure, adminID, storeID, requestID, msg,
		func() *adminpb.StartDelegationResponse { return &adminpb.StartDelegationResponse{} },
		func(ctx context.Context) (*adminpb.StartDelegationResponse, error) {
			var res moddelegation.StartedDelegation
			err := h.audited(ctx, moddelegation.AdminAction{AdminID: adminID, Action: delegationv1connect.DelegationAdminServiceStartDelegationProcedure, TargetType: "store", TargetID: storeID.String(), Start: &moddelegation.StartAuditDetail{Reason: reason, TTLSeconds: ttl}}, func(ctx context.Context) error {
				var err error
				res, err = h.m.StartDelegation(ctx, moddelegation.StartDelegationInput{
					AdminID:       adminID,
					StoreID:       storeID,
					Reason:        reason,
					CaseReference: msg.GetCaseReference(),
					Capabilities:  capabilities,
					TTLSeconds:    ttl,
					RequestID:     requestID.String(),
					CorrelationID: rpc.TraceID(ctx),
					UserAgent:     req.Header().Get("User-Agent"),
				})
				return err
			})
			if err != nil {
				return nil, err
			}
			return &adminpb.StartDelegationResponse{Session: sessionPB(res.Session)}, nil
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *Admin) ListSessions(ctx context.Context, req *connect.Request[adminpb.ListSessionsRequest]) (*connect.Response[adminpb.ListSessionsResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	msg := req.Msg
	adminFilter, err := rpc.ParseOptional("admin_id", msg.GetAdminId(), rpc.ParseEntityUUID[ids.AdminID])
	if err != nil {
		return nil, err
	}
	storeFilter, err := rpc.ParseOptional("store_id", msg.GetStoreId(), rpc.ParseEntityID[ids.StoreID])
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(delegationv1connect.DelegationAdminServiceListSessionsProcedure,
		msg.GetAdminId(), msg.GetStoreId(), msg.GetDisplayCode(), timeScope(msg.GetIssueTimeStart()), timeScope(msg.GetIssueTimeEnd()))
	p, err := paging[ids.DelegationSessionID](scope, msg.GetPageToken(), msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	page, err := h.m.DelegationSessions(ctx, moddelegation.DelegationSessionFilter{
		AdminID: adminFilter, StoreID: storeFilter, DisplayCode: msg.GetDisplayCode(),
		From: optionalTime(msg.GetIssueTimeStart()), To: optionalTime(msg.GetIssueTimeEnd()),
	}, p)
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListSessionsResponse{
		Sessions: make([]*adminpb.Session, len(page.Sessions)), NextPageToken: nextToken(scope, page.Next), TotalSize: total(page.Total),
	}
	for i, s := range page.Sessions {
		out.Sessions[i] = sessionPB(s)
	}
	return connect.NewResponse(out), nil
}

func timeScope(t *timestamppb.Timestamp) string {
	if t == nil {
		return ""
	}
	return t.AsTime().UTC().Format(time.RFC3339Nano)
}

func (h *Admin) RevokeSession(ctx context.Context, req *connect.Request[adminpb.RevokeSessionRequest]) (*connect.Response[adminpb.RevokeSessionResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	sessionID, err := rpc.ParseEntityUUID[ids.DelegationSessionID]("session_id", req.Msg.GetSessionId())
	if err != nil {
		return nil, err
	}
	var s moddelegation.DelegationSession
	err = h.audited(ctx, moddelegation.AdminAction{AdminID: adminID, Action: delegationv1connect.DelegationAdminServiceRevokeSessionProcedure, TargetType: "delegation_session", TargetID: sessionID.String()}, func(ctx context.Context) error {
		var err error
		s, err = h.m.RevokeDelegation(ctx, moddelegation.RevokeDelegationInput{SessionID: sessionID, AdminID: adminID, Reason: req.Msg.GetReason()})
		return err
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.RevokeSessionResponse{Session: sessionPB(s)}), nil
}

func (h *Admin) GetSession(ctx context.Context, req *connect.Request[adminpb.GetSessionRequest]) (*connect.Response[adminpb.GetSessionResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	sessionID, err := rpc.ParseEntityUUID[ids.DelegationSessionID]("session_id", req.Msg.GetSessionId())
	if err != nil {
		return nil, err
	}
	s, err := h.m.OwnDelegationSession(ctx, sessionID, adminID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetSessionResponse{Session: sessionPB(s)}), nil
}

func (h *Admin) EndSession(ctx context.Context, req *connect.Request[adminpb.EndSessionRequest]) (*connect.Response[adminpb.EndSessionResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	sessionID, err := rpc.ParseEntityUUID[ids.DelegationSessionID]("session_id", req.Msg.GetSessionId())
	if err != nil {
		return nil, err
	}
	var s moddelegation.DelegationSession
	err = h.audited(ctx, moddelegation.AdminAction{AdminID: adminID, Action: delegationv1connect.DelegationAdminServiceEndSessionProcedure, TargetType: "delegation_session", TargetID: sessionID.String()}, func(ctx context.Context) error {
		var err error
		s, err = h.m.EndOwnDelegationSession(ctx, sessionID, adminID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.EndSessionResponse{Session: sessionPB(s)}), nil
}

func (h *Admin) GetSessionSummary(ctx context.Context, req *connect.Request[adminpb.GetSessionSummaryRequest]) (*connect.Response[adminpb.GetSessionSummaryResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	sessionID, err := rpc.ParseEntityUUID[ids.DelegationSessionID]("session_id", req.Msg.GetSessionId())
	if err != nil {
		return nil, err
	}
	s, err := h.m.DelegationSessionSummary(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	actions := make([]*adminpb.ActionCount, len(s.ActionCounts))
	for i, a := range s.ActionCounts {
		actions[i] = &adminpb.ActionCount{Action: rpc.EnumToProto[dpb.AuditAction](a.Action), SucceededCount: total(a.SucceededCount)}
	}
	return connect.NewResponse(&adminpb.GetSessionSummaryResponse{Summary: &adminpb.SessionSummary{
		Session:              sessionPB(s.Session),
		DurationSeconds:      int32(min(int64(s.Duration.Seconds()), int64(^uint32(0)>>1))), //nolint:gosec // capped at MaxInt32
		OperationCount:       total(s.OperationCount),
		RiskOperationCount:   total(s.RiskOperationCount),
		FailedOperationCount: total(s.FailedOperationCount),
		ActionCounts:         actions,
		AuditRetentionDays:   int32(s.AuditRetentionDays), //nolint:gosec // fixed at 730
		RecordsExpired:       s.RecordsExpired,
	}}), nil
}

func (h *Admin) ListAuditLogs(ctx context.Context, req *connect.Request[adminpb.ListAuditLogsRequest]) (*connect.Response[adminpb.ListAuditLogsResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	msg := req.Msg
	sessionFilter, err := rpc.ParseOptional("session_id", msg.GetSessionId(), rpc.ParseEntityUUID[ids.DelegationSessionID])
	if err != nil {
		return nil, err
	}
	adminFilter, err := rpc.ParseOptional("admin_id", msg.GetAdminId(), rpc.ParseEntityUUID[ids.AdminID])
	if err != nil {
		return nil, err
	}
	storeFilter, err := rpc.ParseOptional("store_id", msg.GetStoreId(), rpc.ParseEntityID[ids.StoreID])
	if err != nil {
		return nil, err
	}
	var action moddelegation.AuditAction
	if msg.GetAction() != dpb.AuditAction_AUDIT_ACTION_UNSPECIFIED {
		if action = auditActionFromProto(msg.GetAction()); action == "" {
			return nil, rpc.DeveloperFieldError("action", "action is not a known audit action")
		}
	}
	scope := rpc.FilterScope(delegationv1connect.DelegationAdminServiceListAuditLogsProcedure,
		msg.GetSessionId(), msg.GetAdminId(), msg.GetStoreId(), string(action),
		msg.GetResourceType().String(), msg.GetResult().String(), timeScope(msg.GetCreateTimeStart()), timeScope(msg.GetCreateTimeEnd()))
	p, err := paging[ids.AdminAuditLogID](scope, msg.GetPageToken(), msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	page, err := h.m.DelegationAuditLogs(ctx, moddelegation.AuditLogFilter{
		SessionID: sessionFilter, AdminID: adminFilter, StoreID: storeFilter, Action: action,
		ResourceType: rpc.EnumFromProto[moddelegation.AuditResourceType](msg.GetResourceType()),
		Result:       rpc.EnumFromProto[moddelegation.AuditResult](msg.GetResult()),
		From:         optionalTime(msg.GetCreateTimeStart()), To: optionalTime(msg.GetCreateTimeEnd()),
	}, p)
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListAuditLogsResponse{
		AuditLogs: make([]*adminpb.AuditLog, len(page.Logs)), NextPageToken: nextToken(scope, page.Next), TotalSize: total(page.Total),
	}
	for i, l := range page.Logs {
		out.AuditLogs[i] = auditLogPB(l)
	}
	return connect.NewResponse(out), nil
}

func auditLogPB(l moddelegation.AuditLog) *adminpb.AuditLog {
	out := &adminpb.AuditLog{
		Id:                    l.ID.String(),
		SessionId:             l.SessionID.String(),
		CreateTime:            timestamppb.New(l.CreatedAt),
		Actor:                 actorPB(l.Actor),
		Target:                targetPB(l.Target),
		Action:                auditActionToProto(l.Action),
		RiskLevel:             rpc.EnumToProto[dpb.RiskLevel](l.RiskLevel),
		Capability:            capabilityToProto(l.Capability),
		ResourceType:          rpc.EnumToProto[dpb.AuditResourceType](l.ResourceType),
		Reason:                rpc.EnumToProto[dpb.DelegationReason](moddelegation.DelegationReason(l.ReasonCode)),
		CaseReference:         l.CaseReference,
		Result:                rpc.EnumToProto[dpb.AuditResult](l.Result),
		ResourceVersionBefore: l.ResourceVersionBefore,
		ResourceVersionAfter:  l.ResourceVersionAfter,
		CorrelationId:         l.CorrelationID,
		RequestId:             l.RequestID,
		Origin:                rpc.EnumToProto[adminpb.AuditOrigin](l.Origin),
	}
	if l.ResourceID != nil {
		out.ResourceId = *l.ResourceID
	}
	if l.ResourceName != nil {
		out.ResourceName = *l.ResourceName
	}
	if l.FailureReason != nil {
		out.FailureReason = *l.FailureReason
	}
	if l.UserAgent != nil {
		out.UserAgent = *l.UserAgent
	}
	for _, f := range l.ChangedFields {
		out.ChangedFields = append(out.ChangedFields, &adminpb.ChangedField{Field: f.Field, Label: f.Label, Before: f.Before, After: f.After})
	}
	return out
}

func (h *Admin) ListCapabilities(ctx context.Context, _ *connect.Request[adminpb.ListCapabilitiesRequest]) (*connect.Response[adminpb.ListCapabilitiesResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	caps := moddelegation.Capabilities()
	out := &adminpb.ListCapabilitiesResponse{Capabilities: make([]*adminpb.CapabilityDescriptor, len(caps))}
	for i, c := range caps {
		out.Capabilities[i] = &adminpb.CapabilityDescriptor{
			Capability: capabilityToProto(c),
			RiskLevel:  rpc.EnumToProto[dpb.RiskLevel](c.RiskLevel()),
			DependsOn:  capabilitiesToProto(c.DependsOn()),
		}
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) ListAuthorizations(ctx context.Context, req *connect.Request[adminpb.ListAuthorizationsRequest]) (*connect.Response[adminpb.ListAuthorizationsResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	storeFilter, err := rpc.ParseOptional("store_id", msg.GetStoreId(), rpc.ParseEntityID[ids.StoreID])
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(delegationv1connect.DelegationAdminServiceListAuthorizationsProcedure, msg.GetStatus().String(), msg.GetStoreId())
	p, err := paging[ids.DelegationAuthorizationID](scope, msg.GetPageToken(), msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	var status moddelegation.AuthorizationStatusFilter
	switch msg.GetStatus() {
	case adminpb.AuthorizationStatusFilter_AUTHORIZATION_STATUS_FILTER_EFFECTIVE:
		status = moddelegation.AuthorizationEffective
	case adminpb.AuthorizationStatusFilter_AUTHORIZATION_STATUS_FILTER_INEFFECTIVE:
		status = moddelegation.AuthorizationIneffective
	case adminpb.AuthorizationStatusFilter_AUTHORIZATION_STATUS_FILTER_UNSPECIFIED:
		status = moddelegation.AuthorizationAny
	}
	page, err := h.m.DelegationAuthorizations(ctx, moddelegation.ListDelegationAuthorizationsInput{
		AdminID: adminID, Filter: moddelegation.DelegationAuthorizationFilter{Status: status, StoreID: storeFilter}, Paging: p,
	})
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListAuthorizationsResponse{
		Authorizations: make([]*adminpb.Authorization, len(page.Authorizations)), NextPageToken: nextToken(scope, page.Next), TotalSize: total(page.Total),
	}
	for i, a := range page.Authorizations {
		out.Authorizations[i] = authorizationPB(a)
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) GetAuthorization(ctx context.Context, req *connect.Request[adminpb.GetAuthorizationRequest]) (*connect.Response[adminpb.GetAuthorizationResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	panel, err := h.m.DelegationAuthorizationOfStore(ctx, adminID, storeID)
	if err != nil {
		return nil, err
	}
	out := &adminpb.GetAuthorizationResponse{ActiveSessionCount: total(panel.ActiveSessions)}
	if panel.Exists {
		out.Authorization = authorizationPB(panel.Authorization)
	}
	return connect.NewResponse(out), nil
}

func authorizationChange(ctx context.Context, adminID ids.AdminID, id *uuid.UUID, storeID string, source adminpb.AuthorizationSource, ref string, caps []dpb.Capability, until *timestamppb.Timestamp, reason string) (moddelegation.DelegationAuthorizationChange, error) {
	store, err := rpc.ParseEntityID[ids.StoreID]("store_id", storeID)
	if err != nil {
		return moddelegation.DelegationAuthorizationChange{}, err
	}
	capabilities := capabilitiesFromProto(caps)
	return moddelegation.DelegationAuthorizationChange{
		AdminID:         adminID,
		StoreID:         store,
		Source:          rpc.EnumFromProto[moddelegation.AuthorizationSource](source),
		SourceReference: ref,
		Capabilities:    capabilities,
		EffectiveUntil:  optionalTime(until),
		OperationReason: reason,
		RequestID:       id.String(),
		CorrelationID:   rpc.TraceID(ctx),
	}, nil
}

func (h *Admin) GrantAuthorization(ctx context.Context, req *connect.Request[adminpb.GrantAuthorizationRequest]) (*connect.Response[adminpb.GrantAuthorizationResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	requestID, err := requireRequestID(m.GetRequestId())
	if err != nil {
		return nil, err
	}
	in, err := authorizationChange(ctx, adminID, requestID, m.GetStoreId(), m.GetSource(), m.GetSourceReference(), m.GetCapabilities(), m.GetEffectiveUntil(), m.GetOperationReason())
	if err != nil {
		return nil, err
	}
	resp, err := idempotentWrite(ctx, h, delegationv1connect.DelegationAdminServiceGrantAuthorizationProcedure, adminID, in.StoreID, requestID, m,
		func() *adminpb.GrantAuthorizationResponse { return &adminpb.GrantAuthorizationResponse{} },
		func(ctx context.Context) (*adminpb.GrantAuthorizationResponse, error) {
			var res moddelegation.GrantedAuthorization
			err := h.audited(ctx, moddelegation.AdminAction{AdminID: adminID, Action: delegationv1connect.DelegationAdminServiceGrantAuthorizationProcedure, TargetType: "store", TargetID: in.StoreID.String(), Authorization: &moddelegation.AuthorizationAuditDetail{Source: in.Source, Capabilities: len(in.Capabilities)}}, func(ctx context.Context) error {
				var err error
				res, err = h.m.GrantDelegationAuthorization(ctx, in)
				return err
			})
			if err != nil {
				return nil, err
			}
			outcome := adminpb.GrantOutcome_GRANT_OUTCOME_CREATED
			if res.Outcome == moddelegation.GrantReinstated {
				outcome = adminpb.GrantOutcome_GRANT_OUTCOME_REINSTATED
			}
			return &adminpb.GrantAuthorizationResponse{Authorization: authorizationPB(res.Authorization), Outcome: outcome}, nil
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *Admin) UpdateAuthorization(ctx context.Context, req *connect.Request[adminpb.UpdateAuthorizationRequest]) (*connect.Response[adminpb.UpdateAuthorizationResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	requestID, err := requireRequestID(m.GetRequestId())
	if err != nil {
		return nil, err
	}
	in, err := authorizationChange(ctx, adminID, requestID, m.GetStoreId(), m.GetSource(), m.GetSourceReference(), m.GetCapabilities(), m.GetEffectiveUntil(), m.GetOperationReason())
	if err != nil {
		return nil, err
	}
	resp, err := idempotentWrite(ctx, h, delegationv1connect.DelegationAdminServiceUpdateAuthorizationProcedure, adminID, in.StoreID, requestID, m,
		func() *adminpb.UpdateAuthorizationResponse { return &adminpb.UpdateAuthorizationResponse{} },
		func(ctx context.Context) (*adminpb.UpdateAuthorizationResponse, error) {
			var a moddelegation.DelegationAuthorization
			err := h.audited(ctx, moddelegation.AdminAction{AdminID: adminID, Action: delegationv1connect.DelegationAdminServiceUpdateAuthorizationProcedure, TargetType: "store", TargetID: in.StoreID.String(), Authorization: &moddelegation.AuthorizationAuditDetail{Source: in.Source, Capabilities: len(in.Capabilities)}}, func(ctx context.Context) error {
				var err error
				a, err = h.m.UpdateDelegationAuthorization(ctx, in)
				return err
			})
			if err != nil {
				return nil, err
			}
			return &adminpb.UpdateAuthorizationResponse{Authorization: authorizationPB(a)}, nil
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *Admin) RevokeAuthorization(ctx context.Context, req *connect.Request[adminpb.RevokeAuthorizationRequest]) (*connect.Response[adminpb.RevokeAuthorizationResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	requestID, err := requireRequestID(req.Msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	resp, err := idempotentWrite(ctx, h, delegationv1connect.DelegationAdminServiceRevokeAuthorizationProcedure, adminID, storeID, requestID, req.Msg,
		func() *adminpb.RevokeAuthorizationResponse { return &adminpb.RevokeAuthorizationResponse{} },
		func(ctx context.Context) (*adminpb.RevokeAuthorizationResponse, error) {
			var res moddelegation.RevokedAuthorization
			err := h.audited(ctx, moddelegation.AdminAction{AdminID: adminID, Action: delegationv1connect.DelegationAdminServiceRevokeAuthorizationProcedure, TargetType: "store", TargetID: storeID.String()}, func(ctx context.Context) error {
				var err error
				res, err = h.m.RevokeDelegationAuthorization(ctx, moddelegation.DelegationAuthorizationRevocation{
					AdminID: adminID, StoreID: storeID, Reason: req.Msg.GetReason(),
					RequestID: requestID.String(), CorrelationID: rpc.TraceID(ctx),
				})
				return err
			})
			if err != nil {
				return nil, err
			}
			out := &adminpb.RevokeAuthorizationResponse{Authorization: authorizationPB(res.Authorization), AlreadyRevoked: res.AlreadyRevoked}
			for _, id := range res.RevokedSessions {
				out.RevokedSessionIds = append(out.RevokedSessionIds, id.String())
			}
			return out, nil
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *Admin) ListAuthorizationHistory(ctx context.Context, req *connect.Request[adminpb.ListAuthorizationHistoryRequest]) (*connect.Response[adminpb.ListAuthorizationHistoryResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(delegationv1connect.DelegationAdminServiceListAuthorizationHistoryProcedure, req.Msg.GetStoreId())
	p, err := paging[ids.DelegationAuditLogID](scope, req.Msg.GetPageToken(), req.Msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	page, err := h.m.DelegationAuthorizationHistory(ctx, moddelegation.DelegationAuthorizationHistoryInput{AdminID: adminID, StoreID: storeID, Paging: p})
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListAuthorizationHistoryResponse{
		Entries: make([]*adminpb.AuthorizationHistoryEntry, len(page.Entries)), NextPageToken: nextToken(scope, page.Next), TotalSize: total(page.Total),
	}
	for i, e := range page.Entries {
		entry := &adminpb.AuthorizationHistoryEntry{
			Id:                   e.ID.String(),
			AuthorizationId:      e.AuthorizationID.String(),
			StoreId:              e.StoreID.String(),
			Action:               rpc.EnumToProto[adminpb.AuthorizationAction](e.Action),
			ActorAdminId:         e.ActorAdminID.String(),
			ActorDisplayName:     e.ActorDisplayName,
			OperationReason:      e.OperationReason,
			SourceReference:      e.SourceReference,
			CapabilitiesBefore:   capabilitiesToProto(e.CapabilitiesBefore),
			CapabilitiesAfter:    capabilitiesToProto(e.CapabilitiesAfter),
			EffectiveUntilBefore: timePB(e.EffectiveUntilBefore),
			EffectiveUntilAfter:  timePB(e.EffectiveUntilAfter),
			CreateTime:           timestamppb.New(e.CreatedAt),
		}
		if e.Source != nil {
			s := rpc.EnumToProto[adminpb.AuthorizationSource](*e.Source)
			entry.Source = &s
		}
		out.Entries[i] = entry
	}
	return connect.NewResponse(out), nil
}
