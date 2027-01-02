package seller

import (
	"context"

	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

var (
	appealPaths  = rpc.FieldPaths{"MeasureID": "measure_id", "Reason": "reason", "EvidenceTokens[]": "evidence_staged_tokens[]", "ExpectedVersion": "etag"}
	measurePaths = rpc.FieldPaths{"State": "state"}
)

func (h *App) ListMyMeasures(ctx context.Context, req *connect.Request[pb.ListMyMeasuresRequest]) (*connect.Response[pb.ListMyMeasuresResponse], error) {
	p, err := h.caller.Account(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	scope := rpc.FilterScope(sellerv1connect.SellerAppServiceListMyMeasuresProcedure, msg.GetState().String())
	scope = rpc.FilterScope(scope, p.AccountID.String())
	after, err := rpc.ValidCursor[moderation.MeasureCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	in := moderation.AccountMeasureListInput{AccountID: p.AccountID, PageSize: msg.GetPageSize(), After: after}
	if state := rpc.EnumFromProto[moderation.MeasureState](msg.GetState()); state != "" {
		in.State = &state
	}
	page, err := h.sanctions.AccountMeasures(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, measurePaths)
	}
	measures, err := sellerMeasures(ctx, h.links, page.Items)
	if err != nil {
		return nil, err
	}
	out := &pb.ListMyMeasuresResponse{Measures: measures}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *App) GetMyMeasure(ctx context.Context, req *connect.Request[pb.GetMyMeasureRequest]) (*connect.Response[pb.GetMyMeasureResponse], error) {
	p, err := h.caller.Account(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.MeasureID]("measure_id", req.Msg.GetMeasureId())
	if err != nil {
		return nil, err
	}
	m, err := h.sanctions.AccountMeasure(ctx, p.AccountID, id)
	if err != nil {
		return nil, err
	}
	measure, err := sellerMeasure(ctx, h.links, m)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetMyMeasureResponse{Measure: measure}), nil
}

func (h *App) SubmitAppeal(ctx context.Context, req *connect.Request[pb.SubmitAppealRequest]) (*connect.Response[pb.SubmitAppealResponse], error) {
	p, err := h.caller.Account(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.MeasureID]("measure_id", req.Msg.GetMeasureId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	m, err := h.sanctions.SubmitAppeal(ctx, moderation.SubmitAppealInput{
		AccountID: p.AccountID, MeasureID: id, ExpectedVersion: version, Reason: req.Msg.GetReason(), EvidenceTokens: req.Msg.GetEvidenceStagedTokens(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, appealPaths)
	}
	measure, err := sellerMeasure(ctx, h.links, m)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.SubmitAppealResponse{Measure: measure}), nil
}

func (h *App) RequestRemediation(ctx context.Context, req *connect.Request[pb.RequestRemediationRequest]) (*connect.Response[pb.RequestRemediationResponse], error) {
	p, err := h.caller.Account(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.MeasureID]("measure_id", req.Msg.GetMeasureId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	m, err := h.sanctions.RequestRemediation(ctx, moderation.RequestRemediationInput{
		AccountID: p.AccountID, MeasureID: id, ExpectedVersion: version, Reason: req.Msg.GetReason(), EvidenceTokens: req.Msg.GetEvidenceStagedTokens(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, appealPaths)
	}
	measure, err := sellerMeasure(ctx, h.links, m)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RequestRemediationResponse{Measure: measure}), nil
}

func toRequest(r moderation.MeasureRequest) *pb.MeasureRequest {
	out := &pb.MeasureRequest{
		Id: r.ID.String(), Kind: rpc.EnumToProto[modsharedpb.MeasureRequestKind](r.Kind), State: rpc.EnumToProto[modsharedpb.MeasureRequestState](r.State), Reason: r.Reason,
		SubmitTime: timestamppb.New(r.SubmittedAt), DecisionReason: deref(r.DecisionReason),
	}
	if r.DecidedAt != nil {
		out.DecideTime = timestamppb.New(*r.DecidedAt)
	}
	if r.CloseCause != nil {
		out.CloseCause = rpc.EnumToProto[modsharedpb.MeasureRequestCloseCause](*r.CloseCause)
	}
	return out
}

func toMeasure(l uitext.Locale, m moderation.Measure) *pb.Measure {
	out := &pb.Measure{
		Id: m.ID.String(), Kind: rpc.EnumToProto[pb.MeasureKind](m.Kind), Basis: rpc.EnumToProto[modsharedpb.MeasureBasis](m.Basis),
		Statement: m.Statement, State: rpc.EnumToProto[modsharedpb.MeasureState](m.State), CreateTime: timestamppb.New(m.CreatedAt),
		Etag: rpc.Etag(m.SellerVersion()), CanAppeal: m.CanAppeal(), CanRequestRemediation: m.CanRequestRemediation(),
	}
	if m.RiskGround != nil {
		out.RiskGround = rpc.EnumToProto[modsharedpb.RiskGround](*m.RiskGround)
	}
	if m.RevokedReason != nil {
		out.RevokeReason = rpc.EnumToProto[modsharedpb.RevokeReason](*m.RevokedReason)
	}
	if m.RevokedCascadeFromMeasureID != nil {
		out.RevokedCascadeFromMeasureId = m.RevokedCascadeFromMeasureID.String()
	}
	for _, f := range m.Findings {
		finding := &pb.MeasureFinding{
			Id: f.ID.String(), Category: rpc.EnumToProto[commonpb.PolicyCategory](f.Category),
			Severity: rpc.EnumToProto[modsharedpb.ViolationSeverity](f.Severity), CreateTime: timestamppb.New(f.CreatedAt),
		}
		if f.RevokedCascadeFromMeasureID != nil {
			finding.RevokedCascadeFromMeasureId = f.RevokedCascadeFromMeasureID.String()
		}
		out.Findings = append(out.Findings, finding)
	}
	for _, c := range m.Contents {
		out.Contents = append(out.Contents, measurepb.ContentRef(c))
	}
	if m.Kind.Restrictive() {
		out.Period = &modsharedpb.MeasurePeriod{StartTime: timestamppb.New(m.StartsAt)}
		if m.EndsAt != nil {
			out.Period.EndTime = timestamppb.New(*m.EndsAt)
		}
	}
	if m.TerminationGround != nil {
		out.TerminationGround = rpc.EnumToProto[modsharedpb.TerminationGround](*m.TerminationGround)
	}
	out.AppealDeadlineTime = timestamppb.New(m.AppealDeadline())
	for _, u := range m.AppealUnavailabilities(l) {
		out.AppealUnavailabilities = append(out.AppealUnavailabilities, &pb.AppealUnavailability{
			Reason: rpc.EnumToProto[pb.AppealUnavailableReason](u.Reason), Message: rpc.LocalizedMessage(u.Message),
		})
	}
	for _, r := range m.EffectiveRequests() {
		out.Requests = append(out.Requests, toRequest(r))
	}
	for _, u := range m.RemediationUnavailabilities(l) {
		out.RemediationUnavailabilities = append(out.RemediationUnavailabilities, &pb.RemediationUnavailability{
			Reason: rpc.EnumToProto[pb.RemediationUnavailableReason](u.Reason), Message: rpc.LocalizedMessage(u.Message),
		})
	}
	if next := m.NextRemediationTime(); next != nil {
		out.NextRemediationTime = timestamppb.New(*next)
	}
	if d := m.RejectionCooldown(); d > 0 {
		out.RejectionCooldown = durationpb.New(d)
	}
	return out
}
