package moderation

import (
	"context"
	"fmt"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1/moderationv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
)

type Enforcements interface {
	Enforcements(ctx context.Context, buyerID ids.BuyerID, after *moderation.EnforcementCursor, size int32) (moderation.EnforcementPage, error)
	Enforcement(ctx context.Context, buyerID ids.BuyerID, id ids.MeasureID) (moderation.Enforcement, error)
	SubmitEnforcementAppeal(ctx context.Context, in moderation.SubmitEnforcementAppeal) (moderation.Enforcement, error)
}

type SocialHidden interface {
	ContentPreviews(ctx context.Context, ids []uuid.UUID) ([]social.ContentPreview, error)
}

type ReviewHidden interface {
	ContentPreviews(ctx context.Context, ids []uuid.UUID) ([]review.ContentPreview, error)
}

type MessageHidden interface {
	ContentPreviews(ctx context.Context, ids []uuid.UUID) ([]im.ContentPreview, error)
}

type HiddenOwners struct {
	Social SocialHidden
	Review ReviewHidden
	IM     MessageHidden
}

const (
	defaultEnforcementPageSize int32 = 20
	maxEnforcementPageSize     int32 = 50
)

var appealPaths = rpc.FieldPaths{"Reason": "reason", "RequestID": "request_id"}

func (h *App) ListMyEnforcements(ctx context.Context, req *connect.Request[pb.ListMyEnforcementsRequest]) (*connect.Response[pb.ListMyEnforcementsResponse], error) {
	buyerID, err := h.caller.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	size, err := pagination.PageSize(req.Msg.GetPageSize(), defaultEnforcementPageSize, maxEnforcementPageSize)
	if err != nil {
		return nil, err
	}
	scope := rpc.PageScope(moderationv1connect.ModerationAppServiceListMyEnforcementsProcedure, buyerID)
	after, err := rpc.ValidCursor[moderation.EnforcementCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.enforcements.Enforcements(ctx, buyerID, after, size)
	if err != nil {
		return nil, err
	}
	items, err := h.enforcementsPB(ctx, page.Items)
	if err != nil {
		return nil, err
	}
	out := &pb.ListMyEnforcementsResponse{Enforcements: items}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *App) GetMyEnforcement(ctx context.Context, req *connect.Request[pb.GetMyEnforcementRequest]) (*connect.Response[pb.GetMyEnforcementResponse], error) {
	buyerID, err := h.caller.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.MeasureID]("enforcement_id", req.Msg.GetEnforcementId())
	if err != nil {
		return nil, err
	}
	found, err := h.enforcements.Enforcement(ctx, buyerID, id)
	if err != nil {
		return nil, err
	}
	items, err := h.enforcementsPB(ctx, []moderation.Enforcement{found})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetMyEnforcementResponse{Enforcement: items[0]}), nil
}

func (h *App) SubmitEnforcementAppeal(ctx context.Context, req *connect.Request[pb.SubmitEnforcementAppealRequest]) (*connect.Response[pb.SubmitEnforcementAppealResponse], error) {
	account, err := h.caller.Account(ctx)
	if err != nil {
		return nil, err
	}
	buyerID, err := h.caller.BuyerOf(ctx, account.AccountID)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.MeasureID]("enforcement_id", req.Msg.GetEnforcementId())
	if err != nil {
		return nil, err
	}
	requestID, err := rpc.ParseRequestID(req.Msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	in := moderation.SubmitEnforcementAppeal{AccountID: account.AccountID, BuyerID: buyerID, EnforcementID: id, Reason: req.Msg.GetReason()}
	if requestID != nil {
		in.RequestID = *requestID
	}
	saved, err := h.enforcements.SubmitEnforcementAppeal(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, appealPaths)
	}
	items, err := h.enforcementsPB(ctx, []moderation.Enforcement{saved})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.SubmitEnforcementAppealResponse{Enforcement: items[0]}), nil
}

func (h *App) enforcementsPB(ctx context.Context, items []moderation.Enforcement) ([]*pb.Enforcement, error) {
	contents, err := h.hiddenContents(ctx, items)
	if err != nil {
		return nil, err
	}
	out := make([]*pb.Enforcement, len(items))
	for i, it := range items {
		row := &pb.Enforcement{
			Id: it.ID.String(), Kind: rpc.EnumToProto[pb.EnforcementKind](it.Kind), State: rpc.EnumToProto[pb.EnforcementState](it.State),
			Category: rpc.EnumToProto[commonpb.PolicyCategory](it.Category), Statement: it.Statement,
			CreateTime: timestamppb.New(it.CreatedAt), CanAppeal: it.CanAppeal, AppealDeadline: timestamppb.New(it.AppealDeadline),
		}
		if it.EndsAt != nil {
			row.EndTime = timestamppb.New(*it.EndsAt)
		}
		if a := it.Appeal; a != nil {
			row.Appeal = &pb.EnforcementAppeal{
				State: rpc.EnumToProto[pb.MeasureRequestState](a.State), Reason: a.Reason,
				SubmitTime: timestamppb.New(a.SubmittedAt), DecisionReason: a.DecisionReason,
			}
			if a.DecidedAt != nil {
				row.Appeal.DecideTime = timestamppb.New(*a.DecidedAt)
			}
		}
		if it.Content != nil {
			row.HiddenContent = contents[*it.Content]
		}
		out[i] = row
	}
	return out, nil
}

func (h *App) hiddenContents(ctx context.Context, items []moderation.Enforcement) (map[contentkind.ContentRef]*pb.HiddenEnforcementContent, error) {
	var social, reviews, messages []uuid.UUID
	for _, it := range items {
		if it.Content == nil {
			continue
		}
		switch it.Content.Kind {
		case contentkind.Comment, contentkind.ForumEntry:
			social = append(social, it.Content.ID)
		case contentkind.Review:
			reviews = append(reviews, it.Content.ID)
		case contentkind.ChatMessage:
			messages = append(messages, it.Content.ID)
		case contentkind.Post, contentkind.ReviewReply, contentkind.Product, contentkind.Buyer, contentkind.Store:
			return nil, fmt.Errorf("httpapi/moderation：買家沒有這種內容：%q", it.Content.Kind)
		}
	}
	out := map[contentkind.ContentRef]*pb.HiddenEnforcementContent{}
	add := func(kind contentkind.Kind, contentID uuid.UUID, body string, postID *uuid.UUID, storeID *ids.StoreID) {
		content := &pb.HiddenEnforcementContent{Kind: rpc.EnumToProto[commonpb.SubjectKind](moderation.TargetKind(kind)), ContentId: contentID.String(), Body: body}
		if postID != nil {
			id := postID.String()
			content.PostId = &id
		}
		if storeID != nil {
			id := storeID.String()
			content.StoreId = &id
		}
		out[contentkind.ContentRef{Kind: kind, ID: contentID}] = content
	}
	if len(social) > 0 {
		rows, err := h.hidden.Social.ContentPreviews(ctx, social)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			add(contentkind.Kind(r.Target.Kind), r.Target.ID, r.Body, r.PostID, r.StoreID)
		}
	}
	if len(reviews) > 0 {
		rows, err := h.hidden.Review.ContentPreviews(ctx, reviews)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			add(contentkind.Review, r.ContentID, r.Body, nil, &r.StoreID)
		}
	}
	if len(messages) > 0 {
		rows, err := h.hidden.IM.ContentPreviews(ctx, messages)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			add(contentkind.ChatMessage, r.ContentID, r.Body, nil, &r.StoreID)
		}
	}
	return out, nil
}
