package review

import (
	"context"
	"fmt"
	"log/slog"
	"uuid"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1/reviewv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type App struct {
	*presenter
	reads  Reads
	writes Writes
	stores Stores
}

var _ reviewv1connect.ReviewAppServiceHandler = (*App)(nil)

func NewApp(reads Reads, writes Writes, caller rpc.Caller, buyers Buyers, stores Stores, products Products, images rpc.Images, log *slog.Logger) (*App, error) {
	return newApp(declarations, reads, writes, caller, buyers, stores, products, images, log)
}

func newApp(table map[string]rpc.SellerAccess, reads Reads, writes Writes, caller rpc.Caller, buyers Buyers, stores Stores, products Products, images rpc.Images, log *slog.Logger) (*App, error) {
	p, err := newPresenter(caller, buyers, products, images, log)
	if err != nil {
		return nil, err
	}
	if stores == nil {
		return nil, fmt.Errorf("httpapi/review：需要 Stores")
	}
	if err := rpc.CheckSellerDeclarations("httpapi/review", table, serviceDescriptor()); err != nil {
		return nil, err
	}
	return &App{presenter: p, reads: reads, writes: writes, stores: stores}, nil
}

func (h *App) replyStore(ctx context.Context, reviewID uuid.UUID) (seller.Store, error) {
	p, err := h.caller.Account(ctx)
	if err != nil {
		return seller.Store{}, err
	}
	ref, err := h.reads.ReviewStore(ctx, reviewID)
	if err != nil {
		return seller.Store{}, err
	}
	st, err := h.stores.Store(ctx, ref.StoreID)
	if err != nil {
		return seller.Store{}, err
	}
	if st.AccountID != p.AccountID {
		if !ref.Public {
			return seller.Store{}, review.NotFound(ctx)
		}
		return seller.Store{}, apperr.ForUser(apperr.KindPermissionDenied, text.ReviewNotYourStore(uitext.LocaleFrom(ctx)))
	}
	return st, nil
}

func (h *App) GetReview(ctx context.Context, req *connect.Request[pb.GetReviewRequest]) (*connect.Response[pb.GetReviewResponse], error) {
	id, err := rpc.ParseUUID("review_id", req.Msg.GetReviewId())
	if err != nil {
		return nil, err
	}
	viewer, err := h.caller.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	r, err := h.reads.GetReview(ctx, id, viewer)
	if err != nil {
		return nil, h.failure(err)
	}
	reviews, err := h.toReviews(ctx, []review.Review{r}, false, viewer)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetReviewResponse{Review: reviews[0]}), nil
}

func (h *App) ReplyReview(ctx context.Context, req *connect.Request[pb.ReplyReviewRequest]) (*connect.Response[pb.ReplyReviewResponse], error) {
	id, err := rpc.ParseUUID("review_id", req.Msg.GetReviewId())
	if err != nil {
		return nil, err
	}
	st, err := h.replyStore(ctx, id)
	if err != nil {
		return nil, err
	}
	r, err := h.writes.Reply(ctx, review.ReplyInput{Store: st, ReviewID: id, Content: req.Msg.GetContent()})
	if err != nil {
		return nil, h.failure(err)
	}
	saved, err := h.toWrittenReview(ctx, r, ids.BuyerID{})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ReplyReviewResponse{Review: saved}), nil
}

func (h *App) CreateReview(ctx context.Context, req *connect.Request[pb.CreateReviewRequest]) (*connect.Response[pb.CreateReviewResponse], error) {
	msg := req.Msg
	itemID, err := rpc.ParseEntityUUID[ids.OrderItemID]("order_item_id", msg.GetOrderItemId())
	if err != nil {
		return nil, err
	}
	buyerID, err := h.caller.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	r, err := h.writes.Submit(ctx, review.SubmitInput{
		BuyerID: buyerID, OrderNo: msg.GetOrderNo(), OrderItemID: itemID, Rating: int(msg.GetRating()),
		Content: msg.GetContent(), StagedTokens: msg.GetImageStagedTokens(),
	})
	if err != nil {
		return nil, h.failure(err)
	}
	saved, err := h.toWrittenReview(ctx, r, buyerID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.CreateReviewResponse{Review: saved}), nil
}

func (h *App) ListMyReviews(ctx context.Context, req *connect.Request[pb.ListMyReviewsRequest]) (*connect.Response[pb.ListMyReviewsResponse], error) {
	msg := req.Msg
	var itemID *ids.OrderItemID
	var itemScope string
	if msg.OrderItemId != nil {
		id, err := rpc.ParseEntityUUID[ids.OrderItemID]("order_item_id", msg.GetOrderItemId())
		if err != nil {
			return nil, err
		}
		itemID, itemScope = &id, id.String()
	}
	buyerID, err := h.caller.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(reviewv1connect.ReviewAppServiceListMyReviewsProcedure, buyerID.String(), itemScope)
	after, err := decodeCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.reads.ListMyReviews(ctx, buyerID, itemID, after, msg.GetPageSize())
	if err != nil {
		return nil, h.failure(err)
	}
	return respond(ctx, h.presenter, page, scope, true, buyerID, func(r []*pb.Review, token string) *pb.ListMyReviewsResponse {
		return &pb.ListMyReviewsResponse{Reviews: r, NextPageToken: token}
	})
}

func (h *App) ListOwnStoreReviews(ctx context.Context, req *connect.Request[pb.ListOwnStoreReviewsRequest]) (*connect.Response[pb.ListOwnStoreReviewsResponse], error) {
	msg := req.Msg
	st, err := h.caller.Store(ctx)
	if err != nil {
		return nil, err
	}
	f, err := filterOf(uitext.LocaleFrom(ctx), msg.Rating, msg.GetWithImages())
	if err != nil {
		return nil, err
	}
	scope := filterScope(reviewv1connect.ReviewAppServiceListOwnStoreReviewsProcedure, st.StoreID.String(), f)
	after, err := decodeCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.reads.ListOwnStoreReviews(ctx, st.StoreID, f, after, msg.GetPageSize())
	if err != nil {
		return nil, h.failure(err)
	}
	return respond(ctx, h.presenter, page, scope, true, ids.BuyerID{}, func(r []*pb.Review, token string) *pb.ListOwnStoreReviewsResponse {
		return &pb.ListOwnStoreReviewsResponse{Reviews: r, NextPageToken: token}
	})
}
