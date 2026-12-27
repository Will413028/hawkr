package moderation

import (
	"context"
	"fmt"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1/moderationv1alpha1connect"
	sellerpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
)

type Enforcements interface {
	Enforcements(ctx context.Context, buyerID int64, after *moderation.EnforcementCursor, size int32) (moderation.EnforcementPage, error)
	Enforcement(ctx context.Context, buyerID int64, id uuid.UUID) (moderation.Enforcement, error)
	SubmitEnforcementAppeal(ctx context.Context, in moderation.SubmitEnforcementAppeal) (moderation.Enforcement, error)
}

type SocialHidden interface {
	HiddenContentsByHideIDs(ctx context.Context, hideIDs []uuid.UUID) ([]social.HiddenContent, error)
}

type ReviewHidden interface {
	HiddenContentsByHideIDs(ctx context.Context, hideIDs []uuid.UUID) ([]review.HiddenContent, error)
}

type MessageHidden interface {
	HiddenContentsByHideIDs(ctx context.Context, hideIDs []uuid.UUID) ([]im.HiddenContent, error)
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

type hiddenDetail struct {
	content *pb.HiddenEnforcementContent
	text    string
}

func (h *App) ListMyEnforcements(ctx context.Context, req *connect.Request[pb.ListMyEnforcementsRequest]) (*connect.Response[pb.ListMyEnforcementsResponse], error) {
	buyerID, err := rpc.AccountBuyerID(ctx, h.buyers)
	if err != nil {
		return nil, err
	}
	size, err := pagination.PageSize(req.Msg.GetPageSize(), defaultEnforcementPageSize, maxEnforcementPageSize)
	if err != nil {
		return nil, err
	}
	scope := rpc.PageScope(moderationv1alpha1connect.ModerationAppServiceListMyEnforcementsProcedure, buyerID)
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
	buyerID, err := rpc.AccountBuyerID(ctx, h.buyers)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("enforcement_id", req.Msg.GetEnforcementId())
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
	account, err := rpc.RequireAccount(ctx)
	if err != nil {
		return nil, err
	}
	buyerID, err := rpc.AccountBuyerID(ctx, h.buyers)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("enforcement_id", req.Msg.GetEnforcementId())
	if err != nil {
		return nil, err
	}
	requestID, err := rpc.ParseRequestID(req.Msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	in := moderation.SubmitEnforcementAppeal{AccountID: account.ID, BuyerID: buyerID, EnforcementID: id, Reason: req.Msg.GetReason()}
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
	details, err := h.hiddenDetails(ctx, items)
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
				State: rpc.EnumToProto[sellerpb.MeasureRequestState](a.State), Reason: a.Reason,
				SubmitTime: timestamppb.New(a.SubmittedAt), DecisionReason: a.DecisionReason,
			}
			if a.DecidedAt != nil {
				row.Appeal.DecideTime = timestamppb.New(*a.DecidedAt)
			}
		}
		if it.Hidden != nil {
			detail := details[it.Hidden.HideID]
			row.HiddenContent, row.Statement = detail.content, detail.text
		}
		out[i] = row
	}
	return out, nil
}

func (h *App) hiddenDetails(ctx context.Context, items []moderation.Enforcement) (map[uuid.UUID]hiddenDetail, error) {
	ids := map[string][]uuid.UUID{}
	for _, it := range items {
		if it.Hidden != nil {
			ids[it.Hidden.OwnerKind] = append(ids[it.Hidden.OwnerKind], it.Hidden.HideID)
		}
	}
	out := map[uuid.UUID]hiddenDetail{}
	add := func(hideID uuid.UUID, kind moderation.TargetKind, contentID uuid.UUID, body, reason string, postID *uuid.UUID, storeID *int64) {
		content := &pb.HiddenEnforcementContent{Kind: rpc.EnumToProto[pb.ReportTargetKind](kind), ContentId: contentID.String(), Body: body}
		if postID != nil {
			id := postID.String()
			content.PostId = &id
		}
		if storeID != nil {
			id := rpc.FormatID(*storeID)
			content.StoreId = &id
		}
		out[hideID] = hiddenDetail{content: content, text: reason}
	}
	for owner, hideIDs := range ids {
		switch owner {
		case moderation.HideOwnerSocial:
			rows, err := h.hidden.Social.HiddenContentsByHideIDs(ctx, hideIDs)
			if err != nil {
				return nil, err
			}
			for _, r := range rows {
				add(r.HideID, moderation.TargetKind(r.Target.Kind), r.Target.ID, r.Body, r.Text, r.PostID, r.StoreID)
			}
		case moderation.HideOwnerReview:
			rows, err := h.hidden.Review.HiddenContentsByHideIDs(ctx, hideIDs)
			if err != nil {
				return nil, err
			}
			for _, r := range rows {
				add(r.HideID, moderation.TargetReview, r.ContentID, r.Body, r.Text, nil, &r.StoreID)
			}
		case moderation.HideOwnerIM:
			rows, err := h.hidden.IM.HiddenContentsByHideIDs(ctx, hideIDs)
			if err != nil {
				return nil, err
			}
			for _, r := range rows {
				add(r.HideID, moderation.TargetChatMessage, r.ContentID, r.Body, r.Text, nil, &r.StoreID)
			}
		default:
			return nil, fmt.Errorf("httpapi/moderation：未知的隱藏擁有者 %q", owner)
		}
	}
	return out, nil
}
