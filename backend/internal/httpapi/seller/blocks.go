package seller

import (
	"context"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/blocks"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type blockModule interface {
	BlockBuyer(ctx context.Context, storeID uuid.UUID, buyerID ids.BuyerID) (bool, error)
	UnblockBuyer(ctx context.Context, storeID uuid.UUID, buyerID ids.BuyerID) (bool, error)
	ListBlockedBuyers(context.Context, model.BlockedBuyerListInput) (model.BlockedBuyerPage, error)
}

func (h *App) BlockBuyer(ctx context.Context, req *connect.Request[pb.BlockBuyerRequest]) (*connect.Response[pb.BlockBuyerResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	ref := blocks.Ref{CommentID: req.Msg.GetCommentId(), ForumEntryID: req.Msg.GetForumEntryId(), ReviewID: req.Msg.GetReviewId(), MessageID: req.Msg.GetMessageId()}
	author, err := h.blocking.ResolveAuthor(ctx, social.Caller{Store: &current}, ref)
	if err != nil {
		return nil, err
	}
	if author.StoreID != current.StoreID {
		return nil, apperr.ForUser(apperr.KindNotFound, text.CommonContentNotFound(uitext.LocaleFrom(ctx)))
	}
	if author.Author.Kind != social.ActorBuyer {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "only buyers can be blocked")
	}
	buyerID := ids.From[ids.BuyerID](author.Author.ID)
	if err := blocks.LiveBuyer(ctx, h.followers, buyerID); err != nil {
		return nil, err
	}
	if err := h.blocking.Identities.RejectSamePerson(ctx, buyerID, current.StoreID); err != nil {
		return nil, err
	}
	changed, err := h.m.BlockBuyer(ctx, current.StoreID, buyerID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.BlockBuyerResponse{Changed: changed}), nil
}

func (h *App) UnblockBuyer(ctx context.Context, req *connect.Request[pb.UnblockBuyerRequest]) (*connect.Response[pb.UnblockBuyerResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	buyerID, err := rpc.ParseEntityID[ids.BuyerID]("buyer_id", req.Msg.GetBuyerId())
	if err != nil {
		return nil, err
	}
	changed, err := h.m.UnblockBuyer(ctx, current.StoreID, buyerID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.UnblockBuyerResponse{Changed: changed}), nil
}

func (h *App) ListBlockedBuyers(ctx context.Context, req *connect.Request[pb.ListBlockedBuyersRequest]) (*connect.Response[pb.ListBlockedBuyersResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	scope := rpc.PageScope(sellerv1connect.SellerAppServiceListBlockedBuyersProcedure, current.StoreID)
	after, err := rpc.ValidCursor[model.BlockedBuyerCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	out := &pb.ListBlockedBuyersResponse{BlockedBuyers: []*pb.BlockedBuyer{}}
	for {
		page, err := h.m.ListBlockedBuyers(ctx, model.BlockedBuyerListInput{StoreID: current.StoreID, PageSize: req.Msg.GetPageSize(), After: after})
		if err != nil {
			return nil, err
		}
		buyerIDs := make([]ids.BuyerID, len(page.Items))
		for i, item := range page.Items {
			buyerIDs[i] = item.BuyerID
		}
		views, err := blocks.BuyerViews(ctx, h.followers, buyerIDs)
		if err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			v := views[item.BuyerID]
			if v.Deleted {
				continue
			}
			card := &pb.BuyerCard{Id: item.BuyerID.String(), DisplayName: v.DisplayName}
			if v.Avatar != nil {
				if err := rpc.ObjectKey(*v.Avatar); err != nil {
					return nil, err
				}
				card.Avatar = h.images.Image(*v.Avatar)
			}
			out.BlockedBuyers = append(out.BlockedBuyers, &pb.BlockedBuyer{Buyer: card, CreateTime: timestamppb.New(item.BlockedAt)})
		}
		if page.Next == nil {
			return connect.NewResponse(out), nil
		}
		if len(out.BlockedBuyers) > 0 {
			out.NextPageToken = rpc.TokenFor(scope, page.Next)
			return connect.NewResponse(out), nil
		}
		after = page.Next
	}
}
