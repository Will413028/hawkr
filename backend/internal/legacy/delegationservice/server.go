package delegationservice

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/legacy/gen/account"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/account/accountconnect"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
)

type Server struct {
	accountconnect.UnimplementedDelegationServiceHandler
	m   *delegation.Module
	log *slog.Logger
}

var _ accountconnect.DelegationServiceHandler = (*Server)(nil)

func New(m *delegation.Module, log *slog.Logger) *Server {
	return &Server{m: m, log: log}
}

var bizCodes = map[delegation.DelegationDenial]int32{
	delegation.DenialInvalidCommand:             9260,
	delegation.DenialAdminRequired:              9261,
	delegation.DenialCapabilityDenied:           9262,
	delegation.DenialAuthorizationRevoked:       9264,
	delegation.DenialStoreNotDelegable:          9265,
	delegation.DenialStoreClosed:                9265,
	delegation.DenialActorBusy:                  9268,
	delegation.DenialStoreBusy:                  9269,
	delegation.DenialSessionExpired:             9270,
	delegation.DenialSessionRevoked:             9271,
	delegation.DenialStoreNotOperable:           9272,
	delegation.DenialCredentialInvalid:          9274,
	delegation.DenialSessionNotFound:            9277,
	delegation.DenialHandoffInvalid:             9282,
	delegation.DenialAuthorizationAlreadyActive: 9285,
	delegation.DenialAuthorizationNotFound:      9286,
	delegation.DenialAdminNotAllowlisted:        9288,
}

var (
	codeInvalidCommand  = bizCodes[delegation.DenialInvalidCommand]
	codeSessionNotFound = bizCodes[delegation.DenialSessionNotFound]
)

func (s *Server) reject(ctx context.Context, rpc string, err error) (code int32, msg string, rpcErr error) {
	if d, ok := delegation.DelegationDenialOf(err); ok {
		if c, ok := bizCodes[d.Denial]; ok {
			return c, d.Message(), nil
		}
	}
	s.log.ErrorContext(ctx, "delegationservice：失敗", "rpc", rpc, "err", err)
	return 0, "", connect.NewError(connect.CodeInternal, err)
}

const success = "success"

func (s *Server) RedeemHandoff(ctx context.Context, req *connect.Request[pb.RedeemHandoffRequest]) (*connect.Response[pb.RedeemHandoffResponse], error) {
	res, err := s.m.RedeemDelegationHandoff(ctx, req.Msg.GetHandoffCode())
	if err != nil {
		code, msg, err := s.reject(ctx, "RedeemHandoff", err)
		return connect.NewResponse(&pb.RedeemHandoffResponse{Code: code, Message: msg}), err
	}
	return connect.NewResponse(&pb.RedeemHandoffResponse{Message: success, Data: &pb.RedeemHandoffData{
		OperationCredential: res.Credential, Session: toSummary(res.Session),
	}}), nil
}

func (s *Server) GetCurrentSession(ctx context.Context, req *connect.Request[pb.GetCurrentSessionRequest]) (*connect.Response[pb.GetCurrentSessionResponse], error) {
	sess, err := s.m.ResolveDelegation(ctx, req.Msg.GetOperationCredential(), req.Msg.GetCountsAsActivity())
	if err != nil {
		code, msg, err := s.reject(ctx, "GetCurrentSession", err)
		return connect.NewResponse(&pb.GetCurrentSessionResponse{Code: code, Message: msg}), err
	}
	return connect.NewResponse(&pb.GetCurrentSessionResponse{Message: success, Data: toSummary(sess)}), nil
}

func (s *Server) EndSession(ctx context.Context, req *connect.Request[pb.EndSessionRequest]) (*connect.Response[pb.EndSessionResponse], error) {
	if err := s.m.EndDelegation(ctx, req.Msg.GetOperationCredential()); err != nil {
		code, msg, err := s.reject(ctx, "EndSession", err)
		return connect.NewResponse(&pb.EndSessionResponse{Code: code, Message: msg}), err
	}
	return connect.NewResponse(&pb.EndSessionResponse{Message: success, Data: &pb.EndSessionData{Ended: true}}), nil
}

func (s *Server) RevokeSession(ctx context.Context, req *connect.Request[pb.RevokeSessionRequest]) (*connect.Response[pb.RevokeSessionResponse], error) {
	sessionID, ok := parseID(req.Msg.GetSessionId())
	if !ok {
		return connect.NewResponse(&pb.RevokeSessionResponse{Code: codeSessionNotFound, Message: "找不到指定的代行工作階段"}), nil
	}
	adminID, ok := parseID(req.Msg.GetActorAdminId())
	if !ok {
		return connect.NewResponse(&pb.RevokeSessionResponse{Code: codeInvalidCommand, Message: "actorAdminId 不正確"}), nil
	}
	sess, err := s.m.RevokeDelegation(ctx, delegation.RevokeDelegationInput{
		SessionID: sessionID, AdminID: adminID, Reason: req.Msg.GetRevokeReason(),
	})
	if err != nil {
		code, msg, err := s.reject(ctx, "RevokeSession", err)
		return connect.NewResponse(&pb.RevokeSessionResponse{Code: code, Message: msg}), err
	}
	return connect.NewResponse(&pb.RevokeSessionResponse{Message: success, Data: &pb.RevokeSessionData{
		SessionId: formatID(sess.ID), Status: toWire(delegation.DelegationRevoked), Revision: int64(sess.Revision),
		RevokedAt: formatTimePtr(sess.RevokedAt),
	}}), nil
}

func parseID(s string) (int64, bool) {
	v, err := strconv.ParseInt(s, 10, 64)
	return v, err == nil && v > 0
}

func formatTime(t time.Time) string { return t.UTC().Truncate(time.Second).Format(time.RFC3339) }

func formatTimePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return formatTime(*t)
}

func optionalTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := formatTime(*t)
	return &v
}

func optionalID(id *int64) *string {
	if id == nil {
		return nil
	}
	v := strconv.FormatInt(*id, 10)
	return &v
}

func formatID(id int64) string { return strconv.FormatInt(id, 10) }

func capabilityStrings(c []delegation.Capability) []string {
	out := make([]string, len(c))
	for i, v := range c {
		out[i] = capabilityToWire(v)
	}
	return out
}

func toTarget(t delegation.DelegationTarget) *pb.DelegationTarget {
	return &pb.DelegationTarget{StoreId: formatID(t.StoreID), SellerAccountId: formatID(t.SellerAccountID), StoreName: t.StoreName}
}

func toActor(a delegation.DelegationActor) *pb.DelegationActor {
	return &pb.DelegationActor{AdminId: formatID(a.AdminID), DisplayName: a.DisplayName}
}

func toReason(s delegation.DelegationSession) *pb.DelegationReason {
	return &pb.DelegationReason{Code: toWire(s.Reason), Label: s.ReasonLabel, CaseReferenceRequired: s.Reason.CaseReferenceRequired()}
}

func toSummary(s delegation.DelegationSession) *pb.OperationSessionSummary {
	return &pb.OperationSessionSummary{
		SessionId:     formatID(s.ID),
		DisplayCode:   s.DisplayCode,
		Target:        toTarget(s.Target),
		Actor:         toActor(s.Actor),
		Reason:        toReason(s),
		CaseReference: s.CaseReference,
		Capabilities:  capabilityStrings(s.Capabilities),
		IssuedAt:      formatTime(s.IssuedAt),
		ExpiresAt:     formatTime(s.ExpiresAt),
		Status:        toWire(s.Status),
		Revision:      int64(s.Revision),
	}
}
