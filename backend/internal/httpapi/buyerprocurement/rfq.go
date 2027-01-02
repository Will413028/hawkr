package buyerprocurement

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/procurementwire"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	rangeLowerPath = "buyer_requested_range.lower_bound_amount_minor"
	rangeUpperPath = "buyer_requested_range.upper_bound_amount_minor"
)

var (
	pricePaths   = rpc.FieldPaths{"LowerBoundAmount": rangeLowerPath, "UpperBoundAmount": rangeUpperPath}
	publishPaths = rpc.FieldPaths{
		"LowerBoundAmount": rangeLowerPath, "UpperBoundAmount": rangeUpperPath, "BuyerNote": "buyer_note",
		"CandidateSetID": "candidate_set_id", "SelectedCandidateIDs[]": "selected_candidate_ids[]",
		"ResponseDeadline": "response_deadline", "client_request_id": "client_request_id",
	}
	executePaths = rpc.FieldPaths{"client_request_id": "client_request_id"}
)

func (h *App) PreviewRfqPrice(ctx context.Context, req *connect.Request[pb.PreviewRfqPriceRequest]) (*connect.Response[pb.PreviewRfqPriceResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	requestID, err := rpc.ParseEntityUUID[ids.ProcurementRequestID]("request_id", msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	expected, err := rpc.ParseEntityUUID[ids.RequestRevisionID]("expected_revision_id", msg.GetExpectedRevisionId())
	if err != nil {
		return nil, err
	}
	lower, upper, err := requestedRange(uitext.LocaleFrom(ctx), msg.GetBuyerRequestedRange())
	if err != nil {
		return nil, err
	}
	p, err := h.m.PreviewRfqPrice(ctx, procurement.PreviewRfqPriceInput{
		BuyerID: buyerID, RequestID: requestID, ExpectedRevisionID: expected, LowerBoundAmount: lower, UpperBoundAmount: upper,
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, pricePaths)
	}
	out := &pb.PreviewRfqPriceResponse{
		BuyerRequestedRange: &pb.BuyerRequestedRange{
			LowerBoundAmountMinor: p.LowerBoundAmount, UpperBoundAmountMinor: p.UpperBoundAmount,
		},
		BuyerCurrencyCode: p.Currency,
	}
	if t := p.Total; t != nil {
		totals := rpc.NewAmounts(t.Currency)
		out.QuoteTotalRange = &pb.QuoteTotalRange{LowerBoundAmount: totals.Of(t.LowerBoundAmount), UpperBoundAmount: totals.Of(t.UpperBoundAmount), Quantity: t.Quantity, QuantityUnit: rpc.EnumToProto[commonpb.Unit](t.Unit)}
		if err := totals.Err(); err != nil {
			return nil, err
		}
	}
	return connect.NewResponse(out), nil
}

func (h *App) PreviewRfqPublication(ctx context.Context, req *connect.Request[pb.PreviewRfqPublicationRequest]) (*connect.Response[pb.PreviewRfqPublicationResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	requestID, err := rpc.ParseEntityUUID[ids.ProcurementRequestID]("request_id", msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	cid, err := clientRequestID(msg.GetClientRequestId())
	if err != nil {
		return nil, err
	}
	expected, err := rpc.ParseEntityUUID[ids.RequestRevisionID]("expected_revision_id", msg.GetExpectedRevisionId())
	if err != nil {
		return nil, err
	}
	lower, upper, err := requestedRange(uitext.LocaleFrom(ctx), msg.GetBuyerRequestedRange())
	if err != nil {
		return nil, err
	}
	in := procurement.PreviewRfqPublicationInput{
		ExactMatchRequired: msg.GetExactMatchRequired(), BuyerID: buyerID, RequestID: requestID, ClientRequestID: cid, ExpectedRevisionID: expected,
		LowerBoundAmount: lower, UpperBoundAmount: upper, BuyerNote: msg.GetBuyerNote(),
	}
	if raw := msg.GetCandidateSetId(); raw != "" {
		id, err := rpc.ParseEntityUUID[ids.CandidateSetID]("candidate_set_id", raw)
		if err != nil {
			return nil, err
		}
		in.CandidateSetID = id
	}
	for i, raw := range msg.GetSelectedCandidateIds() {
		id, err := ids.Parse[ids.CandidateID](raw)
		if err != nil || len(raw) != 36 {
			return nil, rpc.WithFieldPaths(apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("selected_candidate_ids[%d] must be a valid ID", i)).On(apperr.IndexedField("SelectedCandidateIDs", i)), publishPaths)
		}
		in.SelectedCandidateIDs = append(in.SelectedCandidateIDs, id)
	}
	if in.ResponseDeadline, err = rpc.ParseDate(ctx, "response_deadline", msg.ResponseDeadline); err != nil {
		return nil, err
	}
	p, err := h.m.PreviewRfqPublication(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, publishPaths)
	}
	payload, err := procurementwire.SellerFacing(p.Payload, "")
	if err != nil {
		return nil, err
	}
	payload.ReferenceImages = procurementwire.ReferenceImages(p.Payload.ReferenceImages, h.images)
	return connect.NewResponse(&pb.PreviewRfqPublicationResponse{
		ApprovalId: p.ApprovalID.String(), ApprovalVersion: strconv.FormatInt(int64(p.ApprovalVersion), 10), AudienceHash: p.AudienceHash,
		SellerFacingPayloadHash: p.SellerFacingHash, SellerFacingPayload: payload, ExpireTime: timestamppb.New(p.ExpiresAt),
		RecipientCount: p.RecipientCount,
	}), nil
}

func (h *App) ExecuteRfqPublication(ctx context.Context, req *connect.Request[pb.ExecuteRfqPublicationRequest]) (*connect.Response[pb.ExecuteRfqPublicationResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	requestID, err := rpc.ParseEntityUUID[ids.ProcurementRequestID]("request_id", msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	cid, err := clientRequestID(msg.GetClientRequestId())
	if err != nil {
		return nil, err
	}
	approvalID, err := rpc.ParseEntityUUID[ids.PublicationApprovalID]("approval_id", msg.GetApprovalId())
	if err != nil {
		return nil, err
	}
	version, err := strconv.ParseInt(msg.GetApprovalVersion(), 10, 32)
	if err != nil || version < 1 {
		return nil, rpc.DeveloperFieldError("approval_version", "approval_version must be the approval version returned by the preview")
	}
	expected, err := rpc.ParseEntityUUID[ids.RequestRevisionID]("expected_revision_id", msg.GetExpectedRevisionId())
	if err != nil {
		return nil, err
	}
	if msg.GetPayloadHash() == "" {
		return nil, rpc.DeveloperFieldError("payload_hash", "payload_hash must not be empty")
	}
	pub, err := h.m.ExecuteRfqPublication(ctx, procurement.ExecuteRfqPublicationInput{
		BuyerID: buyerID, RequestID: requestID, ClientRequestID: cid, ApprovalID: approvalID, ApprovalVersion: int32(version), //nolint:gosec // ParseInt 的 bitSize 32 已限制範圍
		ExpectedRevisionID: expected, PayloadHash: msg.GetPayloadHash(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, executePaths)
	}
	state, err := publicationStateToProto(pub.State)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ExecuteRfqPublicationResponse{
		PublicationId: pub.ID.String(), PublicationVersion: strconv.FormatInt(int64(pub.Version), 10), State: state,
		AudienceHash: pub.AudienceHash, SellerFacingPayloadHash: pub.SellerFacingHash, PublishTime: timestamppb.New(pub.PublishedAt), Replayed: pub.Replayed,
	}), nil
}

func requestedRange(l uitext.Locale, r *pb.BuyerRequestedRange) (lower, upper int64, err error) {
	if r == nil {
		return 0, 0, rpc.UserFieldError("buyer_requested_range", text.BuyerprocurementBudgetRequired(l))
	}
	return r.GetLowerBoundAmountMinor(), r.GetUpperBoundAmountMinor(), nil
}

func publicationStateToProto(code string) (pb.PublicationState, error) {
	v, ok := pb.PublicationState_value["PUBLICATION_STATE_"+strings.ToUpper(code)]
	if !ok || v == int32(pb.PublicationState_PUBLICATION_STATE_UNSPECIFIED) {
		return 0, fmt.Errorf("buyerprocurement：發布狀態 %q 沒有對應的 PublicationState", code)
	}
	return pb.PublicationState(v), nil
}
