package delegationservice

import (
	"context"
	"strconv"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/legacy/gen/account"
)

func (s *Server) GetSessionSummary(ctx context.Context, req *connect.Request[pb.GetSessionSummaryRequest]) (*connect.Response[pb.GetSessionSummaryResponse], error) {
	id, ok := parseID(req.Msg.GetSessionId())
	if !ok {
		return connect.NewResponse(&pb.GetSessionSummaryResponse{Code: codeSessionNotFound, Message: "找不到指定的代行工作階段"}), nil
	}
	sum, err := s.m.DelegationSessionSummary(ctx, id)
	if err != nil {
		code, msg, err := s.reject(ctx, "GetSessionSummary", err)
		return connect.NewResponse(&pb.GetSessionSummaryResponse{Code: code, Message: msg}), err
	}
	sess := sum.Session
	return connect.NewResponse(&pb.GetSessionSummaryResponse{Message: success, Data: &pb.SessionSummaryData{
		Session:                   toSummary(sess),
		SessionId:                 formatID(sess.ID),
		DisplayCode:               sess.DisplayCode,
		Target:                    toTarget(sess.Target),
		Actor:                     toActor(sess.Actor),
		IssuedAt:                  formatTime(sess.IssuedAt),
		EndedAt:                   optionalTime(sess.EndedAt),
		DurationSeconds:           strconv.FormatInt(int64(sum.Duration.Seconds()), 10),
		Status:                    toWire(sess.Status),
		OperationCount:            strconv.FormatInt(sum.OperationCount, 10),
		RiskOperationCount:        strconv.FormatInt(sum.RiskOperationCount, 10),
		FulfillmentActionCount:    strconv.FormatInt(sum.FulfillmentActionCount, 10),
		FinanceActionCount:        strconv.FormatInt(sum.FinanceActionCount, 10),
		AuditRetentionDays:        strconv.Itoa(sum.AuditRetentionDays),
		RevokedAt:                 optionalTime(sess.RevokedAt),
		RevokedByAdminId:          optionalID(sess.RevokedByAdminID),
		RevokedByAdminDisplayName: sess.RevokedByDisplayName,
		RevokeReason:              sess.RevokeReason,
	}}), nil
}
