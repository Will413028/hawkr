package delegation

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	dpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1/delegationv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type ActivityModule interface {
	StoreDelegationSessions(ctx context.Context, storeID ids.StoreID, p moddelegation.DelegationPaging[ids.DelegationSessionID]) (moddelegation.SellerSessionPage, error)
	StoreDelegationActions(ctx context.Context, storeID ids.StoreID, sessionID ids.DelegationSessionID, p moddelegation.DelegationPaging[ids.AdminAuditLogID]) (moddelegation.SellerActionPage, error)
}

type App struct {
	m      ActivityModule
	caller rpc.Caller
}

var _ delegationv1connect.DelegationAppServiceHandler = (*App)(nil)

func NewApp(m ActivityModule, caller rpc.Caller) *App { return &App{m: m, caller: caller} }

func (h *App) ownStore(ctx context.Context) (ids.StoreID, error) {
	st, err := h.caller.Store(ctx)
	if err != nil {
		return ids.StoreID{}, err
	}
	return st.StoreID, nil
}

func sellerStateToProto(s moddelegation.SellerSession) dpb.SellerDelegationState {
	switch {
	case s.Active:
		return dpb.SellerDelegationState_SELLER_DELEGATION_STATE_ACTIVE
	case s.Revoked:
		return dpb.SellerDelegationState_SELLER_DELEGATION_STATE_REVOKED
	}
	switch s.EndReason {
	case moddelegation.EndExpired, moddelegation.EndIdleExpired, "":
		return dpb.SellerDelegationState_SELLER_DELEGATION_STATE_EXPIRED
	case moddelegation.EndedByOperator, moddelegation.OperatorSignedOut, moddelegation.StoreUnavailable,
		moddelegation.EndRevoked, moddelegation.OperatorDeauthorized, moddelegation.StoreAuthorizationRevoke:
		return dpb.SellerDelegationState_SELLER_DELEGATION_STATE_ENDED
	}
	return dpb.SellerDelegationState_SELLER_DELEGATION_STATE_UNSPECIFIED
}

func count(n int64) int32 { return int32(min(n, int64(^uint32(0)>>1))) } //nolint:gosec // 計數非負且夾在 MaxInt32

func sellerSessionPB(s moddelegation.SellerSession) *dpb.SellerDelegationSession {
	out := &dpb.SellerDelegationSession{
		Id: s.ID.String(), DisplayCode: s.DisplayCode, AdminDisplayName: s.AdminName,
		Reason: rpc.EnumToProto[dpb.DelegationReason](s.Reason), CaseReference: s.CaseReference,
		Capabilities: capabilitiesToProto(s.Capabilities), StartTime: timestamppb.New(s.IssuedAt),
		State: sellerStateToProto(s), ReadCount: count(s.ReadCount), ChangeCount: count(s.ChangeCount), RevealCount: count(s.RevealCount),
		RecordsExpired: s.RecordsExpired,
	}
	if s.EndedAt != nil {
		out.EndTime = timestamppb.New(*s.EndedAt)
	}
	return out
}

func sellerActionPB(a moddelegation.SellerAction) *dpb.SellerDelegationAction {
	return &dpb.SellerDelegationAction{
		Id: a.ID.String(), Action: auditActionToProto(a.Action), Capability: capabilityToProto(a.Capability),
		ResourceType: rpc.EnumToProto[dpb.AuditResourceType](a.ResourceType), ResourceId: a.ResourceID, ResourceName: a.ResourceName,
		Result: rpc.EnumToProto[dpb.AuditResult](a.Result), CreateTime: timestamppb.New(a.OccurredAt),
	}
}

func (h *App) ListMyDelegationSessions(ctx context.Context, req *connect.Request[dpb.ListMyDelegationSessionsRequest]) (*connect.Response[dpb.ListMyDelegationSessionsResponse], error) {
	storeID, err := h.ownStore(ctx)
	if err != nil {
		return nil, err
	}
	scope := rpc.PageScope(delegationv1connect.DelegationAppServiceListMyDelegationSessionsProcedure, storeID)
	p, err := paging[ids.DelegationSessionID](scope, req.Msg.GetPageToken(), req.Msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	page, err := h.m.StoreDelegationSessions(ctx, storeID, p)
	if err != nil {
		return nil, err
	}
	out := &dpb.ListMyDelegationSessionsResponse{Sessions: make([]*dpb.SellerDelegationSession, len(page.Sessions)), NextPageToken: nextToken(scope, page.Next),
		AuditRetentionDays: int32(page.AuditRetentionDays)} //nolint:gosec // fixed at 730
	for i, s := range page.Sessions {
		out.Sessions[i] = sellerSessionPB(s)
	}
	return connect.NewResponse(out), nil
}

func (h *App) ListMyDelegationActions(ctx context.Context, req *connect.Request[dpb.ListMyDelegationActionsRequest]) (*connect.Response[dpb.ListMyDelegationActionsResponse], error) {
	storeID, err := h.ownStore(ctx)
	if err != nil {
		return nil, err
	}
	sessionID, err := rpc.ParseEntityUUID[ids.DelegationSessionID]("session_id", req.Msg.GetSessionId())
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(delegationv1connect.DelegationAppServiceListMyDelegationActionsProcedure, storeID.String(), sessionID.String())
	p, err := paging[ids.AdminAuditLogID](scope, req.Msg.GetPageToken(), req.Msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	page, err := h.m.StoreDelegationActions(ctx, storeID, sessionID, p)
	if err != nil {
		return nil, err
	}
	out := &dpb.ListMyDelegationActionsResponse{Actions: make([]*dpb.SellerDelegationAction, len(page.Actions)), NextPageToken: nextToken(scope, page.Next)}
	for i, a := range page.Actions {
		out.Actions[i] = sellerActionPB(a)
	}
	return connect.NewResponse(out), nil
}
