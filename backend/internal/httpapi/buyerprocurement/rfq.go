package buyerprocurement

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/type/date"
	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/procurementwire"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const (
	rangeLowerPath = "buyer_requested_range.lower_bound_amount"
	rangeUpperPath = "buyer_requested_range.upper_bound_amount"
)

var (
	pricePaths   = rpc.FieldPaths{"Currency": rangeLowerPath, "LowerBoundAmount": rangeLowerPath, "UpperBoundAmount": rangeUpperPath}
	publishPaths = rpc.FieldPaths{
		"Currency": rangeLowerPath, "LowerBoundAmount": rangeLowerPath, "UpperBoundAmount": rangeUpperPath, "BuyerNote": "buyer_note",
		"CandidateSetID": "candidate_set_id", "SelectedCandidateIDs[]": "selected_candidate_ids[]",
		"ResponseDeadline": "response_deadline", "client_request_id": "client_request_id",
	}
	executePaths = rpc.FieldPaths{"client_request_id": "client_request_id"}
)

func (h *App) PreviewRfqPrice(ctx context.Context, req *connect.Request[pb.PreviewRfqPriceRequest]) (*connect.Response[pb.PreviewRfqPriceResponse], error) {
	buyerID, err := h.caller(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	requestID, err := rpc.ParseUUID("request_id", msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	expected, err := rpc.ParseUUID("expected_revision_id", msg.GetExpectedRevisionId())
	if err != nil {
		return nil, err
	}
	currency, lower, upper, err := requestedRange(msg.GetBuyerRequestedRange())
	if err != nil {
		return nil, err
	}
	p, err := h.m.PreviewRfqPrice(ctx, procurement.PreviewRfqPriceInput{
		BuyerID: buyerID, RequestID: requestID, ExpectedRevisionID: expected, Currency: currency, LowerBoundAmount: lower, UpperBoundAmount: upper,
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, pricePaths)
	}
	amounts := rpc.NewAmounts(p.Currency)
	out := &pb.PreviewRfqPriceResponse{
		BuyerRequestedRange: &pb.BuyerRequestedRange{
			LowerBoundAmount: amounts.Of(p.LowerBoundAmount), UpperBoundAmount: amounts.Of(p.UpperBoundAmount), BasisQuantity: p.BasisQuantity, BasisUnit: p.BasisUnit,
		},
	}
	if t := p.Total; t != nil {
		totals := rpc.NewAmounts(t.Currency)
		out.QuoteTotalRange = &pb.QuoteTotalRange{LowerBoundAmount: totals.Of(t.LowerBoundAmount), UpperBoundAmount: totals.Of(t.UpperBoundAmount), Quantity: t.Quantity, QuantityUnit: t.Unit}
		if err := totals.Err(); err != nil {
			return nil, err
		}
	}
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) PreviewRfqPublication(ctx context.Context, req *connect.Request[pb.PreviewRfqPublicationRequest]) (*connect.Response[pb.PreviewRfqPublicationResponse], error) {
	buyerID, err := h.caller(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	requestID, err := rpc.ParseUUID("request_id", msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	cid, err := clientRequestID(msg.GetClientRequestId())
	if err != nil {
		return nil, err
	}
	expected, err := rpc.ParseUUID("expected_revision_id", msg.GetExpectedRevisionId())
	if err != nil {
		return nil, err
	}
	currency, lower, upper, err := requestedRange(msg.GetBuyerRequestedRange())
	if err != nil {
		return nil, err
	}
	in := procurement.PreviewRfqPublicationInput{
		BuyerID: buyerID, RequestID: requestID, ClientRequestID: cid, ExpectedRevisionID: expected,
		Currency: currency, LowerBoundAmount: lower, UpperBoundAmount: upper, BuyerNote: msg.GetBuyerNote(),
	}
	if raw := msg.GetCandidateSetId(); raw != "" {
		id, err := rpc.ParseUUID("candidate_set_id", raw)
		if err != nil {
			return nil, err
		}
		in.CandidateSetID = id
	}
	for i, raw := range msg.GetSelectedCandidateIds() {
		id, err := uuid.Parse(raw)
		if err != nil || len(raw) != 36 {
			return nil, rpc.WithFieldPaths(apperr.InvalidInputOn([]string{apperr.IndexedField("SelectedCandidateIDs", i)}, "selected_candidate_ids[%d] 必須是有效的 ID", i), publishPaths)
		}
		in.SelectedCandidateIDs = append(in.SelectedCandidateIDs, id)
	}
	if in.ResponseDeadline, err = dateFromProto("response_deadline", msg.ResponseDeadline); err != nil {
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
	return connect.NewResponse(&pb.PreviewRfqPublicationResponse{
		ApprovalId: p.ApprovalID.String(), ApprovalVersion: strconv.FormatInt(int64(p.ApprovalVersion), 10), AudienceHash: p.AudienceHash,
		SellerFacingPayloadHash: p.SellerFacingHash, SellerFacingPayload: payload, ExpireTime: timestamppb.New(p.ExpiresAt),
		RecipientCount: p.RecipientCount,
	}), nil
}

func (h *App) ExecuteRfqPublication(ctx context.Context, req *connect.Request[pb.ExecuteRfqPublicationRequest]) (*connect.Response[pb.ExecuteRfqPublicationResponse], error) {
	buyerID, err := h.caller(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	requestID, err := rpc.ParseUUID("request_id", msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	cid, err := clientRequestID(msg.GetClientRequestId())
	if err != nil {
		return nil, err
	}
	approvalID, err := rpc.ParseUUID("approval_id", msg.GetApprovalId())
	if err != nil {
		return nil, err
	}
	version, err := strconv.ParseInt(msg.GetApprovalVersion(), 10, 32)
	if err != nil || version < 1 {
		return nil, rpc.RequiredField("approval_version", "approval_version 必須是預覽回的核准版本")
	}
	expected, err := rpc.ParseUUID("expected_revision_id", msg.GetExpectedRevisionId())
	if err != nil {
		return nil, err
	}
	if msg.GetPayloadHash() == "" {
		return nil, rpc.RequiredField("payload_hash", "payload_hash 不能是空的")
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

func requestedRange(r *pb.BuyerRequestedRange) (currency string, lower, upper int64, err error) {
	if r == nil {
		return "", 0, 0, rpc.RequiredField("buyer_requested_range", "buyer_requested_range 不能是空的")
	}
	currency, lower, err = rpc.ParseMoney(rangeLowerPath, r.GetLowerBoundAmount())
	if err != nil {
		return "", 0, 0, err
	}
	upperCurrency, upper, err := rpc.ParseMoney(rangeUpperPath, r.GetUpperBoundAmount())
	if err != nil {
		return "", 0, 0, err
	}
	if upperCurrency != currency {
		return "", 0, 0, rpc.MoneyFieldError(rangeUpperPath, rangeUpperPath+" 的幣別必須與下界相同")
	}
	return currency, lower, upper, nil
}

func publicationStateToProto(code string) (pb.PublicationState, error) {
	v, ok := pb.PublicationState_value["PUBLICATION_STATE_"+strings.ToUpper(code)]
	if !ok || v == int32(pb.PublicationState_PUBLICATION_STATE_UNSPECIFIED) {
		return 0, fmt.Errorf("buyerprocurement：發布狀態 %q 沒有對應的 PublicationState", code)
	}
	return pb.PublicationState(v), nil
}

func dateFromProto(path string, d *date.Date) (*time.Time, error) {
	if d == nil {
		return nil, nil
	}
	t := time.Date(int(d.GetYear()), time.Month(d.GetMonth()), int(d.GetDay()), 0, 0, 0, 0, time.UTC)
	if d.GetYear() < 1 || d.GetYear() > 9999 || t.Year() != int(d.GetYear()) || t.Month() != time.Month(d.GetMonth()) || t.Day() != int(d.GetDay()) {
		return nil, rpc.RequiredField(path, path+" 不是合法的日期")
	}
	return &t, nil
}
