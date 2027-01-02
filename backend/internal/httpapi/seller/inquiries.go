package seller

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

var (
	inquiryListPaths  = rpc.FieldPaths{"State": "state"}
	inquiryReplyPaths = rpc.FieldPaths{"InquiryID": "inquiry_id", "Body": "body", "EvidenceTokens[]": "evidence_staged_tokens[]"}
)

func toSellerInquiry(i moderation.SellerInquiry) *pb.Inquiry {
	out := &pb.Inquiry{
		Id: i.ID.String(), Kind: rpc.EnumToProto[pb.InquiryKind](i.Kind), Message: i.Message, CreateTime: timestamppb.New(i.CreatedAt),
		State: rpc.EnumToProto[pb.InquiryState](i.State()), CanReply: i.CanReply, ReplyAttachmentMax: moderation.MaxEvidence,
	}
	if i.Open() {
		out.ReplyDeadline = &commonpb.Deadline{StartTime: timestamppb.New(i.CreatedAt), DueTime: timestamppb.New(i.DueAt)}
	}
	if r := i.Reply; r != nil {
		out.Reply = &pb.InquiryReply{
			Body: r.Body, Channel: rpc.EnumToProto[pb.InquiryReplyChannel](r.Channel), ReceiveTime: timestamppb.New(r.ReceivedAt),
			AttachmentCount: int32(i.AttachmentCount), //nolint:gosec // 附件最多 MaxEvidence
		}
	}
	if w := i.Withdrawn; w != nil {
		out.WithdrawTime = timestamppb.New(w.At)
	}
	return out
}

func (h *App) ListMyInquiries(ctx context.Context, req *connect.Request[pb.ListMyInquiriesRequest]) (*connect.Response[pb.ListMyInquiriesResponse], error) {
	p, err := h.caller.Account(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	scope := rpc.FilterScope(sellerv1connect.SellerAppServiceListMyInquiriesProcedure, msg.GetState().String())
	scope = rpc.FilterScope(scope, p.AccountID.String())
	after, err := rpc.ValidCursor[moderation.InquiryCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	in := moderation.AccountInquiryListInput{AccountID: p.AccountID, PageSize: msg.GetPageSize(), After: after}
	if state := rpc.EnumFromProto[moderation.InquiryState](msg.GetState()); state != "" {
		in.State = &state
	}
	page, err := h.sanctions.AccountInquiries(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, inquiryListPaths)
	}
	out := &pb.ListMyInquiriesResponse{Inquiries: make([]*pb.Inquiry, len(page.Items)), PendingReplyCount: page.PendingReplyCount}
	for i, item := range page.Items {
		out.Inquiries[i] = toSellerInquiry(item)
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *App) GetMyInquiry(ctx context.Context, req *connect.Request[pb.GetMyInquiryRequest]) (*connect.Response[pb.GetMyInquiryResponse], error) {
	p, err := h.caller.Account(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.CaseInquiryID]("inquiry_id", req.Msg.GetInquiryId())
	if err != nil {
		return nil, err
	}
	i, err := h.sanctions.AccountInquiry(ctx, p.AccountID, id)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetMyInquiryResponse{Inquiry: toSellerInquiry(i)}), nil
}

func (h *App) ReplyToInquiry(ctx context.Context, req *connect.Request[pb.ReplyToInquiryRequest]) (*connect.Response[pb.ReplyToInquiryResponse], error) {
	p, err := h.caller.Account(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.CaseInquiryID]("inquiry_id", req.Msg.GetInquiryId())
	if err != nil {
		return nil, err
	}
	i, err := h.sanctions.ReplyToInquiry(ctx, moderation.ReplyToInquiryInput{
		AccountID: p.AccountID, InquiryID: id, Body: req.Msg.GetBody(), EvidenceTokens: req.Msg.GetEvidenceStagedTokens(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, inquiryReplyPaths)
	}
	return connect.NewResponse(&pb.ReplyToInquiryResponse{Inquiry: toSellerInquiry(i)}), nil
}
