//go:build integration

package review_test

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestItemStatesFollowTheSubmitRulesAndCountHiddenReviewsAsReviewed(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID := f.exposableStore(t)
	b := f.newBuyer(t)

	written := f.submit(t, b, storeID, 700, 5, "好喝")
	hidden := f.submit(t, b, storeID, 700, 1, "普通")
	hide(t, f, hidden.ID)

	now := f.clock()
	product := pid(700)
	candidate := func(id ids.OrderItemID) review.StateCandidate {
		return review.StateCandidate{OrderItemID: id, OrderStatus: review.OrderStatusCompleted, CompletedAt: now, ProductID: product}
	}
	fresh, shipped, expired, edge, quote := ids.New[ids.OrderItemID](uuid.NewV7), ids.New[ids.OrderItemID](uuid.NewV7), ids.New[ids.OrderItemID](uuid.NewV7), ids.New[ids.OrderItemID](uuid.NewV7), ids.New[ids.OrderItemID](uuid.NewV7)
	shippedItem, expiredItem, edgeItem, quoteItem := candidate(shipped), candidate(expired), candidate(edge), candidate(quote)
	shippedItem.OrderStatus = "SHIPPED"
	expiredItem.CompletedAt = now.Add(-review.ReviewWindow - 1)
	edgeItem.CompletedAt = now.Add(-review.ReviewWindow)
	quoteItem.ProductID = ids.ProductID{}
	refunded := ids.New[ids.OrderItemID](uuid.NewV7)
	refundedItem := candidate(refunded)
	refundedItem.FullyRefunded = true
	reviewedThenRefunded := candidate(written.OrderItemID)
	reviewedThenRefunded.FullyRefunded = true

	got, err := f.module.ItemStates(ctx, b.BuyerID, []review.StateCandidate{
		reviewedThenRefunded, candidate(hidden.OrderItemID), candidate(fresh), shippedItem, expiredItem, edgeItem, quoteItem, refundedItem,
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		id   ids.OrderItemID
		want review.ItemState
	}{
		"已評價":    {written.OrderItemID, review.ItemReviewed},
		"被下架":    {hidden.OrderItemID, review.ItemReviewed},
		"可評價":    {fresh, review.ItemReviewable},
		"未完成":    {shipped, review.ItemNotReviewable},
		"超過期限":   {expired, review.ItemNotReviewable},
		"期限最後一刻": {edge, review.ItemReviewable},
		"詢價無商品":  {quote, review.ItemNotReviewable},
		"全額退款":   {refunded, review.ItemNotReviewable},
	} {
		if got[c.id] != c.want {
			t.Errorf("%s = %q，預期 %q", name, got[c.id], c.want)
		}
	}

	if err := f.buyers.BeginDeletion(ctx, b.BuyerID); err != nil {
		t.Fatal(err)
	}
	after, err := f.module.ItemStates(ctx, b.BuyerID, []review.StateCandidate{candidate(fresh)})
	if err != nil || after[fresh] != review.ItemNotReviewable {
		t.Fatalf("刪帳中的買家：%v %q", err, after[fresh])
	}
}
