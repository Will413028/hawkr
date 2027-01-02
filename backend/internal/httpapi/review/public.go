package review

import (
	"context"
	"log/slog"
	"math"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1/reviewv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Public struct {
	*presenter
	reads Reads
}

var _ reviewv1connect.ReviewPublicServiceHandler = (*Public)(nil)

func NewPublic(reads Reads, caller rpc.Caller, buyers Buyers, products Products, images rpc.Images, log *slog.Logger) (*Public, error) {
	p, err := newPresenter(caller, buyers, products, images, log)
	if err != nil {
		return nil, err
	}
	return &Public{presenter: p, reads: reads}, nil
}

func (h *Public) ListProductReviews(ctx context.Context, req *connect.Request[pb.ListProductReviewsRequest]) (*connect.Response[pb.ListProductReviewsResponse], error) {
	msg := req.Msg
	productID, err := rpc.ParseEntityUUID[ids.ProductID]("product_id", msg.GetProductId())
	if err != nil {
		return nil, err
	}
	f, err := filterOf(uitext.LocaleFrom(ctx), msg.Rating, msg.GetWithImages())
	if err != nil {
		return nil, err
	}
	scope := filterScope(reviewv1connect.ReviewPublicServiceListProductReviewsProcedure, productID.String(), f)
	after, err := decodeCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	viewer, err := h.viewer(ctx)
	if err != nil {
		return nil, err
	}
	page, err := h.reads.ListProductReviews(ctx, productID, viewer, f, after, msg.GetPageSize())
	if err != nil {
		return nil, h.failure(err)
	}
	return respond(ctx, h.presenter, page, scope, false, viewer, func(r []*pb.Review, token string) *pb.ListProductReviewsResponse {
		return &pb.ListProductReviewsResponse{Reviews: r, NextPageToken: token}
	})
}

func (h *Public) ListStoreReviews(ctx context.Context, req *connect.Request[pb.ListStoreReviewsRequest]) (*connect.Response[pb.ListStoreReviewsResponse], error) {
	msg := req.Msg
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	f, err := filterOf(uitext.LocaleFrom(ctx), msg.Rating, msg.GetWithImages())
	if err != nil {
		return nil, err
	}
	scope := filterScope(reviewv1connect.ReviewPublicServiceListStoreReviewsProcedure, storeID.String(), f)
	after, err := decodeCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	viewer, err := h.viewer(ctx)
	if err != nil {
		return nil, err
	}
	page, err := h.reads.ListStoreReviews(ctx, storeID, viewer, f, after, msg.GetPageSize())
	if err != nil {
		return nil, h.failure(err)
	}
	return respond(ctx, h.presenter, page, scope, false, viewer, func(r []*pb.Review, token string) *pb.ListStoreReviewsResponse {
		return &pb.ListStoreReviewsResponse{Reviews: r, NextPageToken: token}
	})
}

func (h *Public) GetStoreReviewStats(ctx context.Context, req *connect.Request[pb.GetStoreReviewStatsRequest]) (*connect.Response[pb.GetStoreReviewStatsResponse], error) {
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	s, err := h.reads.StoreStats(ctx, storeID)
	if err != nil {
		return nil, h.failure(err)
	}
	return connect.NewResponse(&pb.GetStoreReviewStatsResponse{Count: statCount(s.Count), Average: s.Average, Distribution: ratingCounts(s.Distribution)}), nil
}

func statCount(n int64) int32 {
	return int32(min(n, math.MaxInt32)) //nolint:gosec // clamped above
}

func ratingCounts(d [5]int64) []*pb.RatingCount {
	out := make([]*pb.RatingCount, 0, len(d))
	for i, n := range d {
		out = append(out, &pb.RatingCount{Rating: int32(i + 1), Count: statCount(n)})
	}
	return out
}

func (h *Public) GetProductReviewStats(ctx context.Context, req *connect.Request[pb.GetProductReviewStatsRequest]) (*connect.Response[pb.GetProductReviewStatsResponse], error) {
	productID, err := rpc.ParseEntityUUID[ids.ProductID]("product_id", req.Msg.GetProductId())
	if err != nil {
		return nil, err
	}
	s, err := h.reads.ProductStats(ctx, productID)
	if err != nil {
		return nil, h.failure(err)
	}
	return connect.NewResponse(&pb.GetProductReviewStatsResponse{Count: statCount(s.Count), WithImagesCount: statCount(s.WithImagesCount), Average: s.Average, Distribution: ratingCounts(s.Distribution)}), nil
}
