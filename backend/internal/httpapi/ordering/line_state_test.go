package ordering

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestBuyerListAsksReviewOnceForEveryLineAndShowsEachState(t *testing.T) {
	f := newQueryFixture(t)
	completed := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	done := sampleOrder()
	done.Status, done.CompletedAt = modordering.StatusCompleted, &completed
	product := *done.Items[0].ProductID
	done.Items = append(done.Items, modordering.OrderLine{ID: ids.New[ids.OrderItemID](uuid.NewV7), ProductID: &product}, modordering.OrderLine{ID: ids.New[ids.OrderItemID](uuid.NewV7)})
	open := sampleOrder()
	f.m.page = modordering.OrderPage{Orders: []modordering.Order{done, open}}
	f.reviews.states = map[ids.OrderItemID]review.ItemState{
		done.Items[0].ID: review.ItemReviewable, done.Items[1].ID: review.ItemReviewed, done.Items[2].ID: review.ItemNotReviewable,
	}

	res, err := f.app.ListOrders(accessCtx("ListOrders", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.ListOrdersRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	lines := res.Msg.GetOrders()[0].GetLines()
	want := []pb.OrderLineReviewState{
		pb.OrderLineReviewState_ORDER_LINE_REVIEW_STATE_REVIEWABLE,
		pb.OrderLineReviewState_ORDER_LINE_REVIEW_STATE_REVIEWED,
		pb.OrderLineReviewState_ORDER_LINE_REVIEW_STATE_NOT_REVIEWABLE,
	}
	for i, state := range want {
		if lines[i].GetReviewState() != state {
			t.Errorf("line %d review_state = %v, want %v", i, lines[i].GetReviewState(), state)
		}
	}
	if len(f.reviews.asked) != 1 || len(f.reviews.asked[0]) != 4 || f.reviews.buyers[0] != idfixture.Buyer(50) {
		t.Fatalf("review asked %d times for %v", len(f.reviews.asked), f.reviews.buyers)
	}
	first, withoutProduct := f.reviews.asked[0][0], f.reviews.asked[0][2]
	if first.OrderStatus != "COMPLETED" || !first.CompletedAt.Equal(completed) || first.ProductID != product || !withoutProduct.ProductID.IsZero() {
		t.Fatalf("candidates = %+v", f.reviews.asked[0])
	}
}

func TestBuyerDetailShowsTheReviewStateAndSellerReadsDoNot(t *testing.T) {
	f := newQueryFixture(t)
	f.reviews.states = map[ids.OrderItemID]review.ItemState{f.m.detail.Items[0].ID: review.ItemReviewed}
	detail, err := f.app.GetOrder(accessCtx("GetOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.GetOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := detail.Msg.GetOrder().GetLines()[0].GetReviewState(); got != pb.OrderLineReviewState_ORDER_LINE_REVIEW_STATE_REVIEWED {
		t.Fatalf("buyer detail review_state = %v", got)
	}
	seller, err := f.app.GetSellerOrder(accessCtx("GetSellerOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.GetSellerOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := seller.Msg.GetOrder().GetLines()[0].GetReviewState(); got != pb.OrderLineReviewState_ORDER_LINE_REVIEW_STATE_UNSPECIFIED {
		t.Fatalf("seller detail review_state = %v", got)
	}
	if len(f.reviews.asked) != 1 {
		t.Fatalf("seller reads must not ask review: %d", len(f.reviews.asked))
	}
}

func TestBuyerListFailsWhenReviewStatesCannotBeRead(t *testing.T) {
	f := newQueryFixture(t)
	f.reviews.err = errors.New("boom")
	if _, err := f.app.ListOrders(accessCtx("ListOrders", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.ListOrdersRequest{})); err == nil {
		t.Fatal("ListOrders must fail")
	}
}

func TestListItemsCarryTheirDeadlines(t *testing.T) {
	f := newQueryFixture(t)
	due := time.Date(2026, 12, 20, 0, 30, 0, 0, time.UTC)
	handling := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	paid := sampleOrder()
	paid.PaymentDueAt, paid.HandlingDueAt = due, &handling
	unpaid := sampleOrder()
	unpaid.PaymentDueAt = due.Add(time.Minute)
	f.m.page = modordering.OrderPage{Orders: []modordering.Order{paid, unpaid}}

	buyer, err := f.app.ListOrders(accessCtx("ListOrders", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.ListOrdersRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if a, b := buyer.Msg.GetOrders()[0].GetPaymentDueAt(), buyer.Msg.GetOrders()[1].GetPaymentDueAt(); !a.AsTime().Equal(due) || !b.AsTime().Equal(due.Add(time.Minute)) {
		t.Fatalf("payment_due_at = %v, %v", a, b)
	}
	seller, err := f.app.ListSellerOrders(accessCtx("ListSellerOrders", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.ListSellerOrdersRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if got := seller.Msg.GetOrders()[0].GetHandlingDueAt(); got == nil || !got.AsTime().Equal(handling) {
		t.Fatalf("handling_due_at = %v", got)
	}
	if got := seller.Msg.GetOrders()[1].GetHandlingDueAt(); got != nil {
		t.Fatalf("handling_due_at without a deadline = %v", got)
	}
}
