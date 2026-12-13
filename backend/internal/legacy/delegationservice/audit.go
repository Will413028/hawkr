package delegationservice

import (
	"context"
	"encoding/json"
	"strconv"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/legacy/gen/account"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
)

func toIntentInput(m *pb.RecordAuditIntentRequest) (delegation.AuditIntentInput, bool) {
	sessionID, ok := parseID(m.GetSessionId())
	if !ok {
		return delegation.AuditIntentInput{}, false
	}
	in := delegation.AuditIntentInput{
		SessionID:             sessionID,
		Capability:            capabilityFromWire(m.GetCapability()),
		Action:                delegation.AuditAction(m.GetAction()),
		ResourceType:          fromWire[delegation.AuditResourceType](m.GetResourceType()),
		ResourceID:            m.GetResourceId(),
		ResourceName:          m.GetResourceName(),
		ResourceVersionBefore: parseOptionalInt64(m.GetResourceVersionBefore()),
		IdempotencyKey:        m.GetIdempotencyKey(),
		RequestID:             m.GetRequestId(),
		CorrelationID:         m.GetCorrelationId(),
		UserAgent:             m.GetUserAgent(),
		PayloadHash:           m.GetPayloadHash(),
		Origin:                fromWire[delegation.AuditOrigin](m.GetOrigin()),
	}
	if raw := m.GetBeforeSnapshotJson(); raw != "" {
		in.BeforeSnapshot = json.RawMessage(raw)
	}
	return in, true
}

func toIntentData(i delegation.AuditIntent) *pb.RecordAuditIntentData {
	return &pb.RecordAuditIntentData{AuditLogId: i.AuditLogID.String(), Replayed: i.Replayed, Result: string(i.Result)}
}

func (s *Server) RecordAuditIntent(ctx context.Context, req *connect.Request[pb.RecordAuditIntentRequest]) (*connect.Response[pb.RecordAuditIntentResponse], error) {
	in, ok := toIntentInput(req.Msg)
	if !ok {
		return connect.NewResponse(&pb.RecordAuditIntentResponse{Code: codeInvalidCommand, Message: "sessionId 不正確"}), nil
	}
	res, err := s.m.RecordDelegationAuditIntent(ctx, in)
	if err != nil {
		code, msg, err := s.reject(ctx, "RecordAuditIntent", err)
		return connect.NewResponse(&pb.RecordAuditIntentResponse{Code: code, Message: msg}), err
	}
	return connect.NewResponse(&pb.RecordAuditIntentResponse{Message: success, Data: toIntentData(res)}), nil
}

func (s *Server) RecordAuditIntentBatch(ctx context.Context, req *connect.Request[pb.RecordAuditIntentBatchRequest]) (*connect.Response[pb.RecordAuditIntentBatchResponse], error) {
	items := req.Msg.GetItems()
	if len(items) == 0 || len(items) > delegation.DelegationMaxBatch {
		return connect.NewResponse(&pb.RecordAuditIntentBatchResponse{
			Code: codeInvalidCommand, Message: "items 必須為 1–" + strconv.Itoa(delegation.DelegationMaxBatch) + " 筆",
		}), nil
	}
	results := make([]*pb.RecordAuditIntentItemResult, len(items))
	var inputs []delegation.AuditIntentInput
	var positions []int
	for i, it := range items {
		in, ok := toIntentInput(it)
		if !ok {
			results[i] = &pb.RecordAuditIntentItemResult{ResourceId: it.GetResourceId(), BizCode: codeInvalidCommand}
			continue
		}
		inputs = append(inputs, in)
		positions = append(positions, i)
	}
	if len(inputs) > 0 {
		outcomes, err := s.m.RecordDelegationAuditIntents(ctx, inputs)
		if err != nil {
			code, msg, err := s.reject(ctx, "RecordAuditIntentBatch", err)
			return connect.NewResponse(&pb.RecordAuditIntentBatchResponse{Code: code, Message: msg}), err
		}
		for j, o := range outcomes {
			r := &pb.RecordAuditIntentItemResult{ResourceId: inputs[j].ResourceID}
			if o.Err != nil {
				r.BizCode = codeAuditIntentFailed
				if d, ok := delegation.DelegationDenialOf(o.Err); ok {
					r.BizCode = bizCodes[d.Denial]
				} else {
					s.log.ErrorContext(ctx, "delegationservice：批次稽核 intent 的一項失敗", "err", o.Err)
				}
			} else {
				r.Ok, r.Data = true, toIntentData(o.Intent)
			}
			results[positions[j]] = r
		}
	}
	return connect.NewResponse(&pb.RecordAuditIntentBatchResponse{Message: success, Results: results}), nil
}

func toConfirmInput(m *pb.ConfirmAuditResultRequest) (delegation.AuditConfirmInput, bool) {
	id, ok := parseUUID(m.GetAuditLogId())
	if !ok {
		return delegation.AuditConfirmInput{}, false
	}
	in := delegation.AuditConfirmInput{
		AuditLogID:           id,
		Result:               delegation.AuditResult(m.GetResult()),
		BizCode:              m.GetBizCode(),
		FailureReason:        failureReasonOfBizCode(m.GetBizCode()),
		ResourceID:           optionalString(m.GetResourceId()),
		ResourceVersionAfter: parseOptionalInt64(m.GetResourceVersionAfter()),
	}
	if raw := m.GetAfterSnapshotJson(); raw != "" {
		in.AfterSnapshot = json.RawMessage(raw)
	}
	for _, f := range m.GetChangedFields() {
		in.ChangedFields = append(in.ChangedFields, delegation.ChangedField{
			Field: f.GetField(), Label: f.GetLabel(), Before: f.GetBefore(), After: f.GetAfter(),
		})
	}
	return in, true
}

func (s *Server) ConfirmAuditResult(ctx context.Context, req *connect.Request[pb.ConfirmAuditResultRequest]) (*connect.Response[pb.ConfirmAuditResultResponse], error) {
	in, ok := toConfirmInput(req.Msg)
	if !ok {
		return connect.NewResponse(&pb.ConfirmAuditResultResponse{Code: codeInvalidCommand, Message: "auditLogId 不正確"}), nil
	}
	l, err := s.m.ConfirmDelegationAudit(ctx, in)
	if err != nil {
		code, msg, err := s.reject(ctx, "ConfirmAuditResult", err)
		return connect.NewResponse(&pb.ConfirmAuditResultResponse{Code: code, Message: msg}), err
	}
	return connect.NewResponse(&pb.ConfirmAuditResultResponse{Message: success, Data: &pb.ConfirmAuditResultData{
		AuditLogId: l.ID.String(), Result: string(l.Result),
	}}), nil
}

func (s *Server) ConfirmAuditResultBatch(ctx context.Context, req *connect.Request[pb.ConfirmAuditResultBatchRequest]) (*connect.Response[pb.ConfirmAuditResultBatchResponse], error) {
	items := req.Msg.GetItems()
	if len(items) == 0 || len(items) > delegation.DelegationMaxBatch {
		return connect.NewResponse(&pb.ConfirmAuditResultBatchResponse{
			Code: codeInvalidCommand, Message: "items 必須為 1–" + strconv.Itoa(delegation.DelegationMaxBatch) + " 筆",
		}), nil
	}
	inputs := make([]delegation.AuditConfirmInput, 0, len(items))
	for _, it := range items {
		in, ok := toConfirmInput(it)
		if !ok {
			return connect.NewResponse(&pb.ConfirmAuditResultBatchResponse{Code: codeInvalidCommand, Message: "auditLogId 不正確"}), nil
		}
		inputs = append(inputs, in)
	}
	logs, err := s.m.ConfirmDelegationAudits(ctx, inputs)
	if err != nil {
		code, msg, err := s.reject(ctx, "ConfirmAuditResultBatch", err)
		return connect.NewResponse(&pb.ConfirmAuditResultBatchResponse{Code: code, Message: msg}), err
	}
	out := &pb.ConfirmAuditResultBatchResponse{Message: success}
	for _, l := range logs {
		out.Results = append(out.Results, &pb.ConfirmAuditResultData{AuditLogId: l.ID.String(), Result: string(l.Result)})
	}
	return connect.NewResponse(out), nil
}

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
		PendingAuditCount:         strconv.FormatInt(sum.PendingAuditCount, 10),
		FulfillmentActionCount:    strconv.FormatInt(sum.FulfillmentActionCount, 10),
		FinanceActionCount:        strconv.FormatInt(sum.FinanceActionCount, 10),
		AuditRetentionDays:        strconv.Itoa(sum.AuditRetentionDays),
		RevokedAt:                 optionalTime(sess.RevokedAt),
		RevokedByAdminId:          optionalID(sess.RevokedByAdminID),
		RevokedByAdminDisplayName: sess.RevokedByDisplayName,
		RevokeReason:              sess.RevokeReason,
	}}), nil
}

func failureReasonOfBizCode(code int32) string {
	if code == 0 {
		return delegation.FailureReasonInternal
	}
	if code == bizCodes[delegation.DenialStoreNotDelegable] {
		return delegation.DenialStoreNotDelegable.Code()
	}
	for d, c := range bizCodes {
		if c == code && d != delegation.DenialStoreClosed {
			return d.Code()
		}
	}
	return delegation.FailureReasonInternal
}
