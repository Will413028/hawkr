package review

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Reads interface {
	ListProductReviews(ctx context.Context, productID ids.ProductID, viewerBuyerID ids.BuyerID, f review.Filter, after *review.Cursor, size int32) (review.Page, error)
	ListStoreReviews(ctx context.Context, storeID ids.StoreID, viewerBuyerID ids.BuyerID, f review.Filter, after *review.Cursor, size int32) (review.Page, error)
	ListOwnStoreReviews(ctx context.Context, storeID ids.StoreID, f review.Filter, after *review.Cursor, size int32) (review.Page, error)
	ListMyReviews(ctx context.Context, buyerID ids.BuyerID, orderItemID *ids.OrderItemID, after *review.Cursor, size int32) (review.Page, error)
	GetReview(ctx context.Context, id uuid.UUID, viewerBuyerID ids.BuyerID) (review.Review, error)
	ReviewStore(ctx context.Context, id uuid.UUID) (review.ReviewStore, error)
	StoreStats(ctx context.Context, storeID ids.StoreID) (review.StoreStats, error)
	ProductStats(ctx context.Context, productID ids.ProductID) (review.ProductStats, error)
}

type Writes interface {
	Submit(ctx context.Context, in review.SubmitInput) (review.Review, error)
	Reply(ctx context.Context, in review.ReplyInput) (review.Review, error)
}

type Buyers interface {
	BatchDisplay(ctx context.Context, buyerIDs []ids.BuyerID) ([]buyer.Display, error)
}

type Stores interface {
	Store(ctx context.Context, storeID ids.StoreID) (seller.Store, error)
}

type Products interface {
	ProductCards(ctx context.Context, at time.Time, idList []ids.ProductID, includeInactive bool) (map[ids.ProductID]catalog.ProductCard, error)
}

type presenter struct {
	caller   rpc.Caller
	buyers   Buyers
	products Products
	images   rpc.Images
	log      *slog.Logger
	reasonOf func(error) review.Reason
}

func newPresenter(caller rpc.Caller, buyers Buyers, products Products, images rpc.Images, log *slog.Logger) (*presenter, error) {
	if log == nil {
		return nil, fmt.Errorf("httpapi/review：需要 logger")
	}
	if buyers == nil {
		return nil, fmt.Errorf("httpapi/review：需要 Buyers")
	}
	if products == nil {
		return nil, fmt.Errorf("httpapi/review：需要 Products")
	}
	return &presenter{caller: caller, buyers: buyers, products: products, images: images, log: log, reasonOf: review.ReasonOf}, nil
}

func (p *presenter) viewer(ctx context.Context) (ids.BuyerID, error) {
	pr, ok, err := p.caller.Viewer(ctx)
	if err != nil || !ok {
		return ids.BuyerID{}, err
	}
	return p.caller.BuyerOf(ctx, pr.AccountID)
}

type cursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
}

func (c cursor) Valid() bool { return !c.CreatedAt.IsZero() && c.ID != uuid.UUID{} }

func decodeCursor(scope, token string) (*review.Cursor, error) {
	c, err := rpc.ValidCursor[cursor](scope, token)
	if err != nil || c == nil {
		return nil, err
	}
	return &review.Cursor{CreatedAt: c.CreatedAt, ID: c.ID}, nil
}

func nextToken(scope string, next *review.Cursor) string {
	if next == nil {
		return ""
	}
	return rpc.TokenFor(scope, cursor{CreatedAt: next.CreatedAt, ID: next.ID})
}

func boolKey(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func filterOf(l uitext.Locale, rating *int32, withImages bool) (review.Filter, error) {
	if rating != nil && (*rating < 1 || *rating > 5) {
		return review.Filter{}, rpc.UserFieldError("rating", text.ReviewRatingRange(l))
	}
	return review.Filter{Rating: ratingOf(rating), WithImages: withImages}, nil
}

func ratingOf(r *int32) int {
	if r == nil {
		return 0
	}
	return int(*r)
}

func respond[T any](ctx context.Context, p *presenter, page review.Page, scope string, withOrder bool, viewer ids.BuyerID, build func([]*pb.Review, string) *T) (*connect.Response[T], error) {
	reviews, err := p.toReviews(ctx, page.Reviews, withOrder, viewer)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(build(reviews, nextToken(scope, page.Next))), nil
}

func filterScope(procedure, owner string, f review.Filter) string {
	return rpc.FilterScope(procedure, owner, strconv.Itoa(f.Rating), boolKey(f.WithImages))
}

var reviewPaths = rpc.FieldPaths{
	"Filter.Rating": "rating", "OrderNo": "order_no", "OrderItemID": "order_item_id", "Rating": "rating",
	"Content": "content", "StagedTokens": "image_staged_tokens",
}

var reasons = map[review.Reason]apperr.Reason{
	review.ReasonAlreadyExists:      apperr.ReasonReviewAlreadyExists,
	review.ReasonOrderNotReviewable: apperr.ReasonOrderNotReviewable,
	review.ReasonItemHasNoProduct:   apperr.ReasonReviewItemHasNoProduct,
	review.ReasonWindowExpired:      apperr.ReasonReviewWindowExpired,
	review.ReasonHidden:             apperr.ReasonReviewHidden,
	review.ReasonReplyTakenDown:     apperr.ReasonReviewReplyTakenDown,
}

func (p *presenter) failure(err error) error {
	if err == nil {
		return nil
	}
	var ae *apperr.Error
	if r, ok := reasons[p.reasonOf(err)]; ok && errors.As(err, &ae) {
		_ = ae.WithReason(r)
	}
	return rpc.WithFieldPaths(err, reviewPaths)
}

func (p *presenter) toReviews(ctx context.Context, in []review.Review, withOrder bool, viewer ids.BuyerID) ([]*pb.Review, error) {
	covers, err := p.covers(ctx, in)
	if err != nil {
		return nil, err
	}
	return p.present(ctx, in, covers, withOrder, viewer)
}

func (p *presenter) toWrittenReview(ctx context.Context, r review.Review, viewer ids.BuyerID) (*pb.Review, error) {
	in := []review.Review{r}
	covers, err := p.covers(ctx, in)
	if err != nil {
		p.log.WarnContext(ctx, "review.product_image_unavailable", "review_id", r.ID, "error", err)
	}
	out, err := p.present(ctx, in, covers, true, viewer)
	if err != nil {
		return nil, err
	}
	return out[0], nil
}

func (p *presenter) present(ctx context.Context, in []review.Review, covers map[ids.ProductID]string, withOrder bool, viewer ids.BuyerID) ([]*pb.Review, error) {
	buyerIDs := make([]ids.BuyerID, 0, len(in))
	seen := make(map[ids.BuyerID]bool, len(in))
	for _, r := range in {
		if !seen[r.BuyerID] {
			seen[r.BuyerID] = true
			buyerIDs = append(buyerIDs, r.BuyerID)
		}
	}
	displays := make(map[ids.BuyerID]buyer.Display, len(buyerIDs))
	for start := 0; start < len(buyerIDs); start += buyer.MaxBatchSize {
		rows, err := p.buyers.BatchDisplay(ctx, buyerIDs[start:min(start+buyer.MaxBatchSize, len(buyerIDs))])
		if err != nil {
			return nil, err
		}
		for _, d := range rows {
			displays[d.BuyerID] = d
		}
	}
	out := make([]*pb.Review, len(in))
	for i, r := range in {
		v, err := p.toReview(r, displays[r.BuyerID], covers[r.ProductID], withOrder, viewer)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func (p *presenter) covers(ctx context.Context, in []review.Review) (map[ids.ProductID]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	idList := make([]ids.ProductID, 0, len(in))
	seen := make(map[ids.ProductID]bool, len(in))
	for _, r := range in {
		if !seen[r.ProductID] {
			seen[r.ProductID] = true
			idList = append(idList, r.ProductID)
		}
	}
	cards, err := p.products.ProductCards(ctx, time.Now(), idList, true)
	if err != nil {
		return nil, err
	}
	out := make(map[ids.ProductID]string, len(cards))
	for id, card := range cards {
		if card.Visible {
			out[id] = card.CoverKey
		}
	}
	return out, nil
}

func (p *presenter) toReview(r review.Review, d buyer.Display, cover string, withOrder bool, viewer ids.BuyerID) (*pb.Review, error) {
	amounts := rpc.NewAmounts(r.Currency)
	out := &pb.Review{
		Id:         r.ID.String(),
		ProductId:  r.ProductID.String(),
		StoreId:    r.StoreID.String(),
		Rating:     int32(r.Rating), //nolint:gosec // 評價分數由 reviews_rating_check 保證 1 到 5
		Content:    r.Content,
		SkuName:    r.SkuName,
		Price:      amounts.Of(r.Price),
		CreateTime: timestamppb.New(r.CreatedAt),
		Author:     &pb.ReviewAuthor{},
		IsMine:     !viewer.IsZero() && r.BuyerID == viewer,
	}
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	for _, img := range r.Images {
		im, err := p.image(img.ObjectKey)
		if err != nil {
			return nil, err
		}
		out.Images = append(out.Images, im)
	}
	if cover != "" {
		im, err := p.image(cover)
		if err != nil {
			return nil, err
		}
		out.ItemImage = im
	}
	if r.Reply != nil {
		out.Reply = &pb.ReviewReply{Content: r.Reply.Content, ReplyTime: timestamppb.New(r.Reply.RepliedAt)}
	}
	if !d.Deleted {
		out.Author.Name = d.DisplayName
		if d.Avatar != nil {
			im, err := p.image(*d.Avatar)
			if err != nil {
				return nil, err
			}
			out.Author.Avatar = im
		}
	}
	if withOrder {
		orderNo, itemID := r.OrderNo, r.OrderItemID.String()
		out.OrderNo, out.OrderItemId = &orderNo, &itemID
	}
	return out, nil
}

func (p *presenter) image(key string) (*commonpb.Image, error) {
	if err := rpc.ObjectKey(key); err != nil {
		return nil, err
	}
	return p.images.Image(key), nil
}
