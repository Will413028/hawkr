//go:build integration

package refusal_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1/reviewv1connect"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/orderfixture"
)

const reviewApp = "review.v1.ReviewAppService"

func reviewCases() map[string]caseSetup {
	return map[string]caseSetup{
		key(reviewApp, "CreateReview", "image_staged_tokens"): createReviewImageCase,
		key(reviewApp, "CreateReview", "order_item_id"):       createReviewItemCase,
		key(reviewApp, "CreateReview", "order_no"):            createReviewOrderCase,
		key(reviewApp, "ListMyReviews", "order_item_id"):      listMyReviewsCase,
		key(reviewApp, "ReplyReview", "review_id"):            replyReviewCase,
	}
}

func (w *world) reviews() reviewv1connect.ReviewAppServiceClient {
	return reviewv1connect.NewReviewAppServiceClient(w.http, w.base)
}

type bought struct{ orderNo, item string }

func (w *world) bought(t *testing.T, buyer, seller actor) bought {
	t.Helper()
	ctx := context.Background()
	id, err := orderfixture.Insert(ctx, w.d, orderfixture.Order{StoreID: seller.store, BuyerID: buyer.buyer, Payable: 460, Status: "COMPLETED", CompletedAt: time.Now().Add(-24 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	item := uuid.NewV7()
	if err := orderfixture.Item(ctx, w.d, id, ids.From[ids.OrderItemID](item), ids.New[ids.ProductID](uuid.NewV7), "帆布袋"+nonce(), 460); err != nil {
		t.Fatal(err)
	}
	return bought{orderNo: w.text(t, "SELECT order_no FROM ordering.orders WHERE id = $1", id), item: item.String()}
}

func (w *world) createReview(who actor, orderNo, item, content string, images ...string) (*connect.Response[pb.CreateReviewResponse], error) {
	return w.reviews().CreateReview(context.Background(), as(who, &pb.CreateReviewRequest{OrderNo: orderNo, OrderItemId: item, Rating: 5, Content: content, ImageStagedTokens: images}))
}

func (w *world) reviewsOf(buyerIDs ...ids.BuyerID) func(t *testing.T) string {
	var selections []selection
	for _, buyerID := range buyerIDs {
		selections = append(selections,
			from("review.reviews WHERE buyer_id = $1", buyerID),
			from("review.review_images WHERE review_id IN (SELECT id FROM review.reviews WHERE buyer_id = $1)", buyerID),
		)
	}
	return w.snapshot(selections...)
}

func createReviewOrderCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	o := w.bought(t, a, seller)
	create := func(who actor, orderNo string) (proto.Message, error) {
		return reply(w.createReview(who, orderNo, o.item, "很好"))
	}
	return probe{
		target: o.orderNo, absent: missingOrderNo(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return create(b, sent) },
		owner: func(t *testing.T) {
			_, err := create(a, o.orderNo)
			succeeds(t, err)
		},
		snapshot: w.reviewsOf(a.buyer, b.buyer),
	}
}

func createReviewItemCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	mine, theirs := w.bought(t, a, seller), w.bought(t, b, seller)
	create := func(who actor, orderNo, item string) (proto.Message, error) {
		return reply(w.createReview(who, orderNo, item, "很好"))
	}
	return probe{
		target: mine.item, absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return create(b, theirs.orderNo, sent) },
		owner: func(t *testing.T) {
			_, err := create(a, mine.orderNo, mine.item)
			succeeds(t, err)
		},
		snapshot: w.reviewsOf(a.buyer, b.buyer),
		secrets:  []string{mine.orderNo},
	}
}

func createReviewImageCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	mine, theirs := w.bought(t, a, seller), w.bought(t, b, seller)
	token := w.uploads.Public(t, media.Uploader{AccountID: a.account}, "review-"+nonce()).Token
	create := func(who actor, o bought, sent string) (proto.Message, error) {
		return reply(w.createReview(who, o.orderNo, o.item, "很好", sent))
	}
	return tokenProbe(token, w.reviewsOf(a.buyer, b.buyer),
		func(sent string) (proto.Message, error) { return create(a, mine, sent) },
		func(sent string) (proto.Message, error) { return create(b, theirs, sent) })
}

func listMyReviewsCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	o := w.bought(t, a, seller)
	content := "評價" + nonce()
	created, err := w.createReview(a, o.orderNo, o.item, content)
	ok(t, created, err)
	list := func(who actor, item string) (*connect.Response[pb.ListMyReviewsResponse], error) {
		return w.reviews().ListMyReviews(context.Background(), as(who, &pb.ListMyReviewsRequest{OrderItemId: &item}))
	}
	return probe{
		target: o.item, absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return reply(list(b, sent)) },
		owner: func(t *testing.T) {
			res, err := list(a, o.item)
			if got := ok(t, res, err).GetReviews(); len(got) != 1 {
				t.Fatalf("甲自己要看得到那則評價：%v", got)
			}
		},
		snapshot: w.reviewsOf(a.buyer),
		secrets:  []string{content, o.orderNo},
	}
}

func replyReviewCase(t *testing.T, w *world) probe {
	buyer, a, b := w.customer(t), w.merchant(t), w.merchant(t)
	written := func() (string, string) {
		o := w.bought(t, buyer, a)
		content := "評價" + nonce()
		res, err := w.createReview(buyer, o.orderNo, o.item, content)
		return ok(t, res, err).GetReview().GetId(), content
	}
	replyTo := func(who actor, id string) (*connect.Response[pb.ReplyReviewResponse], error) {
		return w.reviews().ReplyReview(context.Background(), as(who, &pb.ReplyReviewRequest{ReviewId: id, Content: "謝謝"}))
	}
	shown, _ := written()
	hidden, content := written()
	err := w.d.InTx(context.Background(), func(ctx context.Context) error {
		_, err := w.stack.Review.ApplyTakedown(ctx, contentaction.Takedown{
			MeasureID: ids.New[ids.MeasureID](uuid.NewV7), BuyerID: buyer.buyer, OccurredAt: time.Now(),
			Contents: []contentkind.ContentRef{{Kind: contentkind.Review, ID: parsed(t, hidden)}},
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return probe{
		target: hidden, absent: newUUID(),
		as:     func(_ *testing.T, sent string) (proto.Message, error) { return reply(replyTo(b, sent)) },
		public: func(*testing.T) (proto.Message, error) { return reply(replyTo(b, shown)) },
		owner: func(t *testing.T) {
			w.exec(t, "DELETE FROM review.content_takedowns WHERE review_id = $1", hidden)
			res, err := replyTo(a, hidden)
			ok(t, res, err)
		},
		snapshot: w.snapshot(from("review.reviews WHERE store_id = $1", a.store)),
		secrets:  []string{content},
	}
}
