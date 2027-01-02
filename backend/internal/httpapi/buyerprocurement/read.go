package buyerprocurement

import (
	"context"
	"fmt"

	"connectrpc.com/connect"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/procurementwire"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

var (
	listPaths   = rpc.FieldPaths{"page_size": "page_size", "page_token": "page_token"}
	renamePaths = rpc.FieldPaths{"title": "title"}
)

func (h *App) GetSnapshot(ctx context.Context, req *connect.Request[pb.GetSnapshotRequest]) (*connect.Response[pb.GetSnapshotResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	requestID, err := rpc.ParseEntityUUID[ids.ProcurementRequestID]("request_id", req.Msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	snap, err := h.m.GetSnapshot(ctx, buyerID, requestID)
	if err != nil {
		return nil, err
	}
	out, err := requestSnapshotToProto(snap)
	if err != nil {
		return nil, err
	}
	out.Slots.ReferenceImages = procurementwire.ReferenceImages(snap.Slots.ReferenceImages, h.images)
	return connect.NewResponse(out), nil
}

func (h *App) GetConversationMessages(ctx context.Context, req *connect.Request[pb.GetConversationMessagesRequest]) (*connect.Response[pb.GetConversationMessagesResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	conversationID, err := rpc.ParseEntityUUID[ids.ProcurementConversationID]("conversation_id", req.Msg.GetConversationId())
	if err != nil {
		return nil, err
	}
	res, err := h.m.GetConversationMessages(ctx, buyerID, conversationID)
	if err != nil {
		return nil, err
	}
	status, err := requestStatusToProto(res.Status)
	if err != nil {
		return nil, err
	}
	messages, err := messagesToProto(res.Messages)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetConversationMessagesResponse{
		ConversationId: res.ConversationID.String(), RequestId: res.RequestID.String(), Status: status, Title: res.Title, Messages: messages,
	}), nil
}

func (h *App) ListConversations(ctx context.Context, req *connect.Request[pb.ListConversationsRequest]) (*connect.Response[pb.ListConversationsResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	page, err := h.m.ListConversations(ctx, buyerID, req.Msg.GetPageSize(), req.Msg.GetPageToken())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listPaths)
	}
	out := &pb.ListConversationsResponse{NextPageToken: page.NextPageToken}
	for _, c := range page.Conversations {
		out.Conversations = append(out.Conversations, &pb.ConversationSummary{
			Id: c.ID.String(), Title: c.Title, LastMessagePreview: c.LastMessagePreview, UpdateTime: timestampOf(c.UpdateTime),
		})
	}
	return connect.NewResponse(out), nil
}

func (h *App) RenameConversation(ctx context.Context, req *connect.Request[pb.RenameConversationRequest]) (*connect.Response[pb.RenameConversationResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	conversationID, err := rpc.ParseEntityUUID[ids.ProcurementConversationID]("conversation_id", req.Msg.GetConversationId())
	if err != nil {
		return nil, err
	}
	if _, err := clientRequestID(req.Msg.GetClientRequestId()); err != nil {
		return nil, err
	}
	if err := h.m.RenameConversation(ctx, buyerID, conversationID, req.Msg.GetTitle()); err != nil {
		return nil, rpc.WithFieldPaths(err, renamePaths)
	}
	return connect.NewResponse(&pb.RenameConversationResponse{}), nil
}

func (h *App) DeleteConversation(ctx context.Context, req *connect.Request[pb.DeleteConversationRequest]) (*connect.Response[pb.DeleteConversationResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	conversationID, err := rpc.ParseEntityUUID[ids.ProcurementConversationID]("conversation_id", req.Msg.GetConversationId())
	if err != nil {
		return nil, err
	}
	if _, err := clientRequestID(req.Msg.GetClientRequestId()); err != nil {
		return nil, err
	}
	if err := h.m.DeleteConversation(ctx, buyerID, conversationID); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.DeleteConversationResponse{}), nil
}

func (h *App) GetCandidateSearch(ctx context.Context, req *connect.Request[pb.GetCandidateSearchRequest]) (*connect.Response[pb.GetCandidateSearchResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	requestID, err := rpc.ParseEntityUUID[ids.ProcurementRequestID]("request_id", req.Msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	runID, err := rpc.ParseEntityUUID[ids.AgentRunID]("run_id", req.Msg.GetRunId())
	if err != nil {
		return nil, err
	}
	res, err := h.m.GetCandidateSearch(ctx, buyerID, requestID, runID, uitext.LocaleFrom(ctx))
	if err != nil {
		return nil, err
	}
	storeIDs := make([]ids.StoreID, len(res.Candidates))
	for i, c := range res.Candidates {
		storeIDs[i] = c.StoreID
	}
	cards, err := h.storeCards(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	out, err := candidateSearchToProto(res, cards)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) storeCards(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]*commonpb.StoreCard, error) {
	out := make(map[ids.StoreID]*commonpb.StoreCard, len(storeIDs))
	for start := 0; start < len(storeIDs); start += seller.MaxBatchSize {
		end := min(start+seller.MaxBatchSize, len(storeIDs))
		rows, err := h.cards.StoreCards(ctx, storeIDs[start:end])
		if err != nil {
			return nil, fmt.Errorf("buyerprocurement：讀店家卡片：%w", err)
		}
		for _, c := range rows {
			card, err := httpseller.ToStoreCard(h.images, c)
			if err != nil {
				return nil, err
			}
			out[c.StoreID] = card
		}
	}
	return out, nil
}
