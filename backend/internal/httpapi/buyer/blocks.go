package buyer

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/blocks"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1/buyerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type blockModule interface {
	BlockBuyer(ctx context.Context, buyerID, targetBuyerID ids.BuyerID) (bool, error)
	UnblockBuyer(ctx context.Context, buyerID, targetBuyerID ids.BuyerID) (bool, error)
	BlockStore(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error)
	UnblockStore(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error)
	ListBlockedBuyers(context.Context, model.BlockedBuyerListInput) (model.BlockedBuyerPage, error)
	ListBlockedStores(context.Context, model.BlockedStoreListInput) (model.BlockedStorePage, error)
	BatchDisplay(ctx context.Context, buyerIDs []ids.BuyerID) ([]model.Display, error)
}

func (h *App) BlockAuthor(ctx context.Context, req *connect.Request[pb.BlockAuthorRequest]) (*connect.Response[pb.BlockAuthorResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	ref := blocks.Ref{CommentID: req.Msg.GetCommentId(), ForumEntryID: req.Msg.GetForumEntryId(), ReviewID: req.Msg.GetReviewId(), MessageID: req.Msg.GetMessageId()}
	author, err := h.blocking.ResolveAuthor(ctx, social.Caller{BuyerID: buyerID}, ref)
	if err != nil {
		return nil, err
	}
	var changed bool
	target, targetIsBuyer := author.Author.Buyer()
	targetStore, targetIsStore := author.Author.Store()
	switch {
	case targetIsBuyer:
		changed, err = h.m.BlockBuyer(ctx, buyerID, target)
	case targetIsStore:
		if req.Msg.GetMessageId() != "" {
			changed, err = h.blockKnownStore(ctx, buyerID, targetStore)
		} else {
			changed, err = h.blockStore(ctx, buyerID, targetStore)
		}
	default:
		return nil, apperr.ForUser(apperr.KindNotFound, text.CommonContentNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.BlockAuthorResponse{Changed: changed}), nil
}

func (h *App) BlockStore(ctx context.Context, req *connect.Request[pb.BlockStoreRequest]) (*connect.Response[pb.BlockStoreResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	changed, err := h.blockStore(ctx, buyerID, storeID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.BlockStoreResponse{Changed: changed}), nil
}

func (h *App) blockStore(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
	cards, err := h.storeCards(ctx, []ids.StoreID{storeID})
	if err != nil {
		return false, err
	}
	if cards[storeID] == nil {
		return false, apperr.ForUser(apperr.KindNotFound, text.CommonStoreNotFound(uitext.LocaleFrom(ctx)))
	}
	return h.blockKnownStore(ctx, buyerID, storeID)
}

func (h *App) blockKnownStore(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
	if err := h.blocking.Identities.RejectSamePerson(ctx, buyerID, storeID); err != nil {
		return false, err
	}
	return h.m.BlockStore(ctx, buyerID, storeID)
}

func (h *App) UnblockBuyer(ctx context.Context, req *connect.Request[pb.UnblockBuyerRequest]) (*connect.Response[pb.UnblockBuyerResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	target, err := rpc.ParseEntityID[ids.BuyerID]("buyer_id", req.Msg.GetBuyerId())
	if err != nil {
		return nil, err
	}
	changed, err := h.m.UnblockBuyer(ctx, buyerID, target)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.UnblockBuyerResponse{Changed: changed}), nil
}

func (h *App) UnblockStore(ctx context.Context, req *connect.Request[pb.UnblockStoreRequest]) (*connect.Response[pb.UnblockStoreResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	changed, err := h.m.UnblockStore(ctx, buyerID, storeID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.UnblockStoreResponse{Changed: changed}), nil
}

func (h *App) ListBlockedBuyers(ctx context.Context, req *connect.Request[pb.ListBlockedBuyersRequest]) (*connect.Response[pb.ListBlockedBuyersResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	scope := rpc.PageScope(buyerv1connect.BuyerAppServiceListBlockedBuyersProcedure, buyerID)
	after, err := rpc.ValidCursor[model.BlockedBuyerCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.ListBlockedBuyers(ctx, model.BlockedBuyerListInput{BuyerID: buyerID, PageSize: req.Msg.GetPageSize(), After: after})
	if err != nil {
		return nil, err
	}
	buyerIDs := make([]ids.BuyerID, len(page.Items))
	for i, item := range page.Items {
		buyerIDs[i] = item.BuyerID
	}
	views, err := blocks.BuyerViews(ctx, h.m, buyerIDs)
	if err != nil {
		return nil, err
	}
	out := &pb.ListBlockedBuyersResponse{BlockedBuyers: make([]*pb.BlockedBuyer, len(page.Items))}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	for i, item := range page.Items {
		v := views[item.BuyerID]
		row := &pb.BlockedBuyer{BuyerId: item.BuyerID.String(), Deleted: v.Deleted, DisplayName: v.DisplayName, CreateTime: timestamppb.New(item.Time)}
		if v.Avatar != nil {
			if err := rpc.ObjectKey(*v.Avatar); err != nil {
				return nil, err
			}
			row.Avatar = h.images.Image(*v.Avatar)
		}
		out.BlockedBuyers[i] = row
	}
	return connect.NewResponse(out), nil
}

func (h *App) ListBlockedStores(ctx context.Context, req *connect.Request[pb.ListBlockedStoresRequest]) (*connect.Response[pb.ListBlockedStoresResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	scope := rpc.PageScope(buyerv1connect.BuyerAppServiceListBlockedStoresProcedure, buyerID)
	after, err := rpc.ValidCursor[model.BlockedStoreCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.ListBlockedStores(ctx, model.BlockedStoreListInput{BuyerID: buyerID, PageSize: req.Msg.GetPageSize(), After: after})
	if err != nil {
		return nil, err
	}
	ids := make([]ids.StoreID, len(page.Items))
	for i, item := range page.Items {
		ids[i] = item.StoreID
	}
	stores, err := h.storeCards(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := &pb.ListBlockedStoresResponse{BlockedStores: make([]*pb.BlockedStore, len(page.Items))}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	for i, item := range page.Items {
		out.BlockedStores[i] = &pb.BlockedStore{StoreId: item.StoreID.String(), Store: stores[item.StoreID], CreateTime: timestamppb.New(item.Time)}
	}
	return connect.NewResponse(out), nil
}
