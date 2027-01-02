//go:build integration

package ordering

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var readsNow = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

type seededOrder struct {
	id ids.OrderID
	no string
}

type readSeed struct {
	t *testing.T
	d *db.DB
	n int
}

type orderSpec struct {
	buyer             ids.BuyerID
	store             ids.StoreID
	payable, discount int64
	status            Status
	placedAgo         time.Duration
}

func (s *readSeed) exec(sql string, args ...any) {
	s.t.Helper()
	if _, err := s.d.Conn(context.Background()).Exec(context.Background(), sql, args...); err != nil {
		s.t.Fatal(err)
	}
}

func (s *readSeed) order(o orderSpec) seededOrder {
	s.t.Helper()
	s.n++
	if o.placedAgo == 0 {
		o.placedAgo = time.Duration(100-s.n) * time.Minute
	}
	placed := readsNow.Add(-o.placedAgo)
	id, no := ids.New[ids.OrderID](uuid.NewV7), fmt.Sprintf("OREAD%08d", s.n)
	var paidAt, completedAt, cancelledAt *time.Time
	switch o.status {
	case StatusPaid, StatusShipped:
		paidAt = &placed
	case StatusCompleted:
		paidAt, completedAt = &placed, &placed
	case StatusCancelled:
		cancelledAt = &placed
	case StatusPendingPayment:
	}
	s.exec(`INSERT INTO ordering.orders (
		id, source_kind, quote_acceptance_id, order_no, buyer_id, store_id, status, currency,
		items_subtotal, shipping_fee, discount_amount, payable_amount,
		receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1,
		handling_days, placed_at, payment_due_at, paid_at, completed_at, cancelled_at
	) VALUES ($1, 'QUOTE', $2, $3, $4, $5, $6, 'TWD', $7, 0, $8, $7, '王小明', '0912345678', 'TW', '100', '63000', '63000010', '忠孝東路一段 1 號', 2, $9, $9, $10, $11, $12)`,
		id, uuid.NewV7(), no, o.buyer, o.store, string(o.status), o.payable, o.discount, placed, paidAt, completedAt, cancelledAt)
	return seededOrder{id: id, no: no}
}

func (s *readSeed) item(orderID ids.OrderID, productID ids.ProductID) ids.OrderItemID {
	s.t.Helper()
	id := ids.New[ids.OrderItemID](uuid.NewV7)
	s.exec(`INSERT INTO ordering.order_items (id, order_id, sku_id, product_id, product_title, sku_name, unit_price, quantity, line_total)
		VALUES ($1, $2, $3, $4, '高麗菜', '一箱', 120, 1, 120)`, id, orderID, uuid.NewV7(), productID)
	return id
}

func (s *readSeed) shipment(orderID ids.OrderID, trackingNo string) {
	s.t.Helper()
	s.exec(`INSERT INTO ordering.shipments (id, order_id, carrier_code, tracking_no, shipped_at) VALUES ($1, $2, 'BLACK_CAT', $3, $4)`,
		uuid.NewV7(), orderID, trackingNo, readsNow)
}

func (s *readSeed) returnRequest(orderID ids.OrderID, status string, refund *int64) {
	s.t.Helper()
	s.exec(`INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at, refund_amount, reject_reason)
		VALUES ($1, $2, gen_random_uuid(), $3, 'DEFECTIVE', $4, $4, $5, CASE WHEN $3 = 'REJECTED' THEN '已超過可退貨的情況' END)`, uuid.NewV7(), orderID, status, readsNow, refund)
}

func (s *readSeed) notReceived(orderID ids.OrderID, status string) {
	s.t.Helper()
	s.exec(`INSERT INTO ordering.not_received_reports (id, order_id, request_id, status, reported_at, respond_due_at, refund_amount)
		VALUES ($1, $2, gen_random_uuid(), $3, $4, $4, (SELECT CASE WHEN $3 = 'APPROVED' THEN payable_amount END FROM ordering.orders WHERE id = $2))`, uuid.NewV7(), orderID, status, readsNow)
}

func (s *readSeed) cancellation(orderID ids.OrderID, role string) {
	s.t.Helper()
	s.exec(`INSERT INTO ordering.cancellations (id, order_id, role, reason_code, created_at) VALUES ($1, $2, $3, 'OUT_OF_STOCK', $4)`,
		uuid.NewV7(), orderID, role, readsNow)
}

func newReadSeed(t *testing.T) (*readSeed, *Reader) {
	t.Helper()
	d := setup(t)
	return &readSeed{t: t, d: d}, NewReader(d, func() time.Time { return readsNow })
}

func amount(v int64) *int64 { return &v }

func TestOpenOrdersCoverEveryUnfinishedStatusAndOpenAfterSales(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	open := map[Status]bool{StatusPendingPayment: true, StatusPaid: true, StatusShipped: true, StatusCompleted: false, StatusCancelled: false}
	n := int64(0)
	for status, want := range open {
		n++
		next := idfixture.Buyer(n)
		seed.order(orderSpec{buyer: next, store: idfixture.Store(100 + n), payable: 100, status: status})
		buyer, err := reads.HasUnsettledOrders(ctx, next, ids.StoreID{})
		if err != nil || buyer != want {
			t.Fatalf("buyer HasUnsettledOrders(%s) = %v, %v, want %v", status, buyer, err, want)
		}
		store, err := reads.HasUnsettledOrders(ctx, ids.BuyerID{}, idfixture.Store(100+n))
		if err != nil || store != want {
			t.Fatalf("store HasUnsettledOrders(%s) = %v, %v, want %v", status, store, err, want)
		}
	}
	withReturn := seed.order(orderSpec{buyer: idfixture.Buyer(50), store: idfixture.Store(150), payable: 100, status: StatusCompleted})
	seed.returnRequest(withReturn.id, "REQUESTED", nil)
	withReport := seed.order(orderSpec{buyer: idfixture.Buyer(51), store: idfixture.Store(151), payable: 100, status: StatusCompleted})
	seed.notReceived(withReport.id, "REPORTED")
	for _, buyer := range []ids.BuyerID{idfixture.Buyer(50), idfixture.Buyer(51)} {
		got, err := reads.HasUnsettledOrders(ctx, buyer, ids.StoreID{})
		if err != nil || !got {
			t.Fatalf("open after-sale must keep buyer %s open: %v, %v", buyer, got, err)
		}
	}
	for i, status := range []Status{StatusPaid, StatusShipped, StatusPendingPayment, StatusCompleted} {
		seed.order(orderSpec{buyer: idfixture.Buyer(52 + int64(i)), store: idfixture.Store(152), payable: 100, status: status})
	}
	if count, err := reads.CountUnsettledOrders(ctx, ids.BuyerID{}, idfixture.Store(152)); err != nil || count != 3 {
		t.Fatalf("CountUnsettledOrders = %d, %v, want 3", count, err)
	}
	for _, store := range []ids.StoreID{idfixture.Store(150), idfixture.Store(151)} {
		got, err := reads.HasUnsettledOrders(ctx, ids.BuyerID{}, store)
		if err != nil || !got {
			t.Fatalf("open after-sale must keep store %s open: %v, %v", store, got, err)
		}
	}
}

func TestAShippedOrderStaysUnsettledThroughTheAfterSaleWindow(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	rejected := seed.order(orderSpec{buyer: idfixture.Buyer(60), store: idfixture.Store(160), payable: 100, status: StatusShipped})
	seed.returnRequest(rejected.id, "REJECTED", nil)
	for _, party := range []struct {
		buyer ids.BuyerID
		store ids.StoreID
	}{{idfixture.Buyer(60), ids.StoreID{}}, {ids.BuyerID{}, idfixture.Store(160)}, {idfixture.Buyer(60), idfixture.Store(999)}, {idfixture.Buyer(999), idfixture.Store(160)}} {
		got, err := reads.HasUnsettledOrders(ctx, party.buyer, party.store)
		if err != nil || !got {
			t.Fatalf("售後期限內（買家 %s、店家 %s）= %v, %v", party.buyer, party.store, got, err)
		}
	}
	if got, err := reads.HasUnsettledOrders(ctx, idfixture.Buyer(999), idfixture.Store(999)); err != nil || got {
		t.Fatalf("無關的買家與店家 = %v, %v", got, err)
	}
}

func TestHasOrderBetweenMatchesBothPartiesAndOnlyOrdersInProgress(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	seed.order(orderSpec{buyer: idfixture.Buyer(2), store: idfixture.Store(20), payable: 100, status: StatusPaid})
	seed.order(orderSpec{buyer: idfixture.Buyer(3), store: idfixture.Store(30), payable: 100, status: StatusCompleted})
	seed.order(orderSpec{buyer: idfixture.Buyer(3), store: idfixture.Store(30), payable: 100, status: StatusPendingPayment})
	for _, c := range []struct {
		buyer ids.BuyerID
		store ids.StoreID
		want  bool
	}{{idfixture.Buyer(1), idfixture.Store(10), true}, {idfixture.Buyer(2), idfixture.Store(20), true}, {idfixture.Buyer(1), idfixture.Store(20), false}, {idfixture.Buyer(2), idfixture.Store(10), false}, {idfixture.Buyer(3), idfixture.Store(30), false}} {
		got, err := reads.HasOrderBetween(ctx, c.buyer, c.store)
		if err != nil || got != c.want {
			t.Fatalf("HasOrderBetween(%s, %s) = %v, %v, want %v", c.buyer, c.store, got, err, c.want)
		}
	}
}

func TestHasPaidOrderBetweenCountsEveryPaidOrderWhateverHappenedLater(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusCompleted})
	cancelled := seed.order(orderSpec{buyer: idfixture.Buyer(2), store: idfixture.Store(20), payable: 100, status: StatusCancelled})
	seed.exec(`UPDATE ordering.orders SET paid_at = $2 WHERE id = $1`, cancelled.id, readsNow)
	refunded := seed.order(orderSpec{buyer: idfixture.Buyer(3), store: idfixture.Store(30), payable: 100, status: StatusCompleted})
	seed.returnRequest(refunded.id, "RECEIVED", amount(100))
	seed.order(orderSpec{buyer: idfixture.Buyer(4), store: idfixture.Store(40), payable: 100, status: StatusPendingPayment})
	seed.order(orderSpec{buyer: idfixture.Buyer(5), store: idfixture.Store(50), payable: 100, status: StatusCancelled})
	for _, c := range []struct {
		buyer ids.BuyerID
		store ids.StoreID
		want  bool
	}{{idfixture.Buyer(1), idfixture.Store(10), true}, {idfixture.Buyer(2), idfixture.Store(20), true}, {idfixture.Buyer(3), idfixture.Store(30), true}, {idfixture.Buyer(4), idfixture.Store(40), false}, {idfixture.Buyer(5), idfixture.Store(50), false}, {idfixture.Buyer(1), idfixture.Store(20), false}, {idfixture.Buyer(2), idfixture.Store(10), false}} {
		got, err := reads.HasPaidOrderBetween(ctx, c.buyer, c.store)
		if err != nil || got != c.want {
			t.Fatalf("HasPaidOrderBetween(%s, %s) = %v, %v, want %v", c.buyer, c.store, got, err, c.want)
		}
	}
}

func TestStoreSpendingExcludesFullyRefundedAndNotReceivedOrders(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	full := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusCompleted})
	seed.returnRequest(full.id, "RECEIVED", amount(100))
	lost := seed.order(orderSpec{buyer: idfixture.Buyer(2), store: idfixture.Store(10), payable: 100, status: StatusCompleted})
	seed.notReceived(lost.id, "APPROVED")
	partial := seed.order(orderSpec{buyer: idfixture.Buyer(3), store: idfixture.Store(10), payable: 100, status: StatusCompleted})
	seed.returnRequest(partial.id, "RECEIVED", amount(40))
	seed.order(orderSpec{buyer: idfixture.Buyer(4), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	seed.order(orderSpec{buyer: idfixture.Buyer(5), store: idfixture.Store(20), payable: 100, status: StatusCompleted})
	for buyer, want := range map[ids.BuyerID]bool{idfixture.Buyer(1): false, idfixture.Buyer(2): false, idfixture.Buyer(3): true, idfixture.Buyer(4): false, idfixture.Buyer(5): false} {
		stores, err := reads.StoresWithSpending(ctx, buyer)
		if got := slices.Contains(stores, idfixture.Store(10)); err != nil || got != want {
			t.Errorf("StoresWithSpending(%s) = %v, %v, want store 10 = %v", buyer, stores, err, want)
		}
	}
}

func TestSellerStatisticsCountOnlyTheAskingStore(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusPaid})
	seed.order(orderSpec{buyer: idfixture.Buyer(2), store: idfixture.Store(10), payable: 200, status: StatusShipped})
	partly := seed.order(orderSpec{buyer: idfixture.Buyer(2), store: idfixture.Store(10), payable: 300, status: StatusCompleted})
	seed.returnRequest(partly.id, "RECEIVED", amount(50))
	full := seed.order(orderSpec{buyer: idfixture.Buyer(3), store: idfixture.Store(10), payable: 400, status: StatusCompleted})
	seed.returnRequest(full.id, "RECEIVED", amount(400))
	disputed := seed.order(orderSpec{buyer: idfixture.Buyer(4), store: idfixture.Store(10), payable: 500, status: StatusShipped})
	seed.returnRequest(disputed.id, "REQUESTED", nil)
	seed.order(orderSpec{buyer: idfixture.Buyer(5), store: idfixture.Store(10), payable: 600, status: StatusCancelled})
	seed.order(orderSpec{buyer: idfixture.Buyer(9), store: idfixture.Store(20), payable: 9000, status: StatusPaid})
	seed.order(orderSpec{buyer: idfixture.Buyer(9), store: idfixture.Store(20), payable: 9000, status: StatusShipped})

	counts, err := reads.SellerOrderStatusCounts(ctx, idfixture.Store(10))
	want := SellerOrderStatusCounts{PendingShipment: 1, InProgress: 1, Closed: 3, Aftersales: 1}
	if err != nil || counts != want {
		t.Fatalf("SellerOrderStatusCounts = %+v, %v, want %+v", counts, err, want)
	}

	stats, err := reads.StorePeriodOrderStats(ctx, idfixture.Store(10), []StatsWindow{
		{Start: readsNow.Add(-24 * time.Hour), End: readsNow},
		{Start: readsNow.Add(-48 * time.Hour), End: readsNow.Add(-24 * time.Hour)},
	})
	wantStats := []PeriodOrderStats{{QualifyingOrders: 4, DistinctBuyers: 3, Revenue: 100 + 200 + 250 + 500}, {}}
	if err != nil || !slices.Equal(stats, wantStats) {
		t.Fatalf("StorePeriodOrderStats = %+v, %v, want %+v", stats, err, wantStats)
	}
}

func TestShippedOrdersWithSettledAfterSalesCountAsClosed(t *testing.T) {
	seed, reads := newReadSeed(t)
	returned := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	seed.returnRequest(returned.id, "RECEIVED", amount(100))
	lapsed := seed.order(orderSpec{buyer: idfixture.Buyer(2), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	seed.returnRequest(lapsed.id, "LAPSED", nil)
	lost := seed.order(orderSpec{buyer: idfixture.Buyer(3), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	seed.notReceived(lost.id, "APPROVED")
	withdrawn := seed.order(orderSpec{buyer: idfixture.Buyer(4), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	seed.returnRequest(withdrawn.id, "WITHDRAWN", nil)
	reopened := seed.order(orderSpec{buyer: idfixture.Buyer(5), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	seed.returnRequest(reopened.id, "LAPSED", nil)
	seed.returnRequest(reopened.id, "REQUESTED", nil)

	got, err := reads.SellerOrderStatusCounts(context.Background(), idfixture.Store(10))
	want := SellerOrderStatusCounts{InProgress: 1, Closed: 3, Aftersales: 1}
	if err != nil || got != want {
		t.Fatalf("SellerOrderStatusCounts = %+v, %v, want %+v", got, err, want)
	}
}

func TestSellerAfterSaleCountMatchesTheOrdersInTheOpenList(t *testing.T) {
	seed, reads := newReadSeed(t)
	both := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	seed.returnRequest(both.id, "REQUESTED", nil)
	seed.notReceived(both.id, "REPORTED")
	reported := seed.order(orderSpec{buyer: idfixture.Buyer(2), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	seed.notReceived(reported.id, "REPORTED")
	for _, status := range []string{"REJECTED", "WITHDRAWN", "LAPSED", "RECEIVED"} {
		closed := seed.order(orderSpec{buyer: idfixture.Buyer(3), store: idfixture.Store(10), payable: 100, status: StatusShipped})
		seed.returnRequest(closed.id, status, amount(10))
	}
	elsewhere := seed.order(orderSpec{buyer: idfixture.Buyer(4), store: idfixture.Store(20), payable: 100, status: StatusShipped})
	seed.returnRequest(elsewhere.id, "REQUESTED", nil)

	counts, err := reads.SellerOrderStatusCounts(context.Background(), idfixture.Store(10))
	if err != nil {
		t.Fatal(err)
	}
	page, err := reads.StoreAfterSales(context.Background(), idfixture.Store(10), true, nil, MaxAfterSalePageSize)
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, item := range page.Items {
		listed[item.Order.OrderNo] = true
	}
	if counts.Aftersales != 2 || len(listed) != 2 {
		t.Fatalf("aftersales = %d, open list orders = %v, want 2 and 2", counts.Aftersales, listed)
	}
}

func TestStoreOrderStatsFollowTheDiscoveryDefinition(t *testing.T) {
	seed, reads := newReadSeed(t)
	seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusPaid})
	seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusCompleted})
	seed.order(orderSpec{buyer: idfixture.Buyer(2), store: idfixture.Store(10), payable: 100, status: StatusPendingPayment})
	seed.order(orderSpec{buyer: idfixture.Buyer(3), store: idfixture.Store(10), payable: 100, status: StatusPaid, placedAgo: 31 * 24 * time.Hour})
	lost := seed.order(orderSpec{buyer: idfixture.Buyer(4), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	seed.notReceived(lost.id, "APPROVED")
	bySeller := seed.order(orderSpec{buyer: idfixture.Buyer(5), store: idfixture.Store(10), payable: 100, status: StatusCancelled})
	seed.cancellation(bySeller.id, "SELLER")
	byBuyer := seed.order(orderSpec{buyer: idfixture.Buyer(6), store: idfixture.Store(10), payable: 100, status: StatusCancelled})
	seed.cancellation(byBuyer.id, "BUYER")
	seed.order(orderSpec{buyer: idfixture.Buyer(7), store: idfixture.Store(20), payable: 100, status: StatusShipped})

	got, err := reads.StoreOrderStats(context.Background(), 30)
	want := []StoreOrderStats{
		{StoreID: idfixture.Store(10), DistinctBuyers: 1, QualifyingOrders: 2, SellerCancelledOrders: 1},
		{StoreID: idfixture.Store(20), DistinctBuyers: 1, QualifyingOrders: 1},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("StoreOrderStats = %+v, %v, want %+v", got, err, want)
	}
}

func TestBuyerSpendingCountsCompletedOrdersThatWereNotFullyRefunded(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	first := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, discount: 5, status: StatusCompleted})
	partly := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 300, status: StatusCompleted})
	seed.returnRequest(partly.id, "RECEIVED", amount(50))
	full := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 400, status: StatusCompleted})
	seed.returnRequest(full.id, "RECEIVED", amount(400))
	seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 500, status: StatusShipped})
	seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(20), payable: 700, status: StatusCompleted})
	seed.order(orderSpec{buyer: idfixture.Buyer(2), store: idfixture.Store(10), payable: 900, status: StatusCompleted})

	summary, err := reads.BuyerMerchantSummary(ctx, idfixture.Buyer(1))
	want := []MerchantSummary{{StoreID: idfixture.Store(20), Spent: 700}, {StoreID: idfixture.Store(10), Spent: 400, Refunded: 50}}
	if err != nil || !slices.Equal(summary, want) {
		t.Fatalf("BuyerMerchantSummary = %+v, %v, want %+v", summary, err, want)
	}

	newest, err := reads.BuyerOrdersForSeller(ctx, idfixture.Buyer(1), idfixture.Store(10), nil, 1)
	if err != nil || newest.Next == nil {
		t.Fatalf("first page = %+v, %v", newest, err)
	}
	page, err := reads.BuyerOrdersForSeller(ctx, idfixture.Buyer(1), idfixture.Store(10), newest.Next, 1)
	if err != nil || page.Next != nil || len(page.Records) != 1 {
		t.Fatalf("BuyerOrdersForSeller = %+v, %v", page, err)
	}
	if r := page.Records[0]; r.OrderNo != first.no || r.Amount != 100 || !r.CouponApplied || r.Refunded != 0 {
		t.Fatalf("record = %+v, want the older order %s", r, first.no)
	}
}

func TestBuyerOrdersForSellerPagesStayStableWhileNewOrdersArrive(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	var want []string
	for _, ago := range []time.Duration{time.Hour, 2 * time.Hour, 2 * time.Hour, 3 * time.Hour, 4 * time.Hour} {
		want = append(want, seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusCompleted, placedAgo: ago}).no)
	}
	want[1], want[2] = want[2], want[1]

	var got []string
	var after *OrderCursor
	for range len(want) + 1 {
		page, err := reads.BuyerOrdersForSeller(ctx, idfixture.Buyer(1), idfixture.Store(10), after, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range page.Records {
			got = append(got, r.OrderNo)
		}
		if after = page.Next; after == nil {
			break
		}
		seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusCompleted, placedAgo: time.Minute})
	}
	if !slices.Equal(got, want) {
		t.Fatalf("pages = %v, want %v", got, want)
	}
}

func TestOrderReviewAndBuyerReads(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	done := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 120, status: StatusCompleted})
	product := ids.New[ids.ProductID](uuid.NewV7)
	itemID := seed.item(done.id, product)
	review, err := reads.OrderForReview(ctx, done.no)
	if err != nil || review.BuyerID != idfixture.Buyer(1) || review.Status != StatusCompleted || review.CompletedAt.IsZero() || len(review.Items) != 1 {
		t.Fatalf("OrderForReview = %+v, %v", review, err)
	}
	if it := review.Items[0]; it.OrderItemID != itemID || it.ProductID == nil || *it.ProductID != product || it.Price != 120 || it.SkuName != "一箱" {
		t.Fatalf("review item = %+v", it)
	}

	if _, err := reads.OrderForReview(ctx, "missing"); !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("missing review order err = %v", err)
	}
}

func TestStoresWithSpendingListsEveryStoreOfTheBuyerOnce(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(20), payable: 100, status: StatusCompleted})
	seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusCompleted})
	seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusCompleted})
	refunded := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(30), payable: 100, status: StatusCompleted})
	seed.returnRequest(refunded.id, "RECEIVED", amount(100))
	seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(40), payable: 100, status: StatusShipped})
	seed.order(orderSpec{buyer: idfixture.Buyer(2), store: idfixture.Store(50), payable: 100, status: StatusCompleted})

	got, err := reads.StoresWithSpending(ctx, idfixture.Buyer(1))

	if err != nil || !slices.Equal(got, []ids.StoreID{idfixture.Store(10), idfixture.Store(20)}) {
		t.Fatalf("StoresWithSpending = %v, %v，預期 [10 20]", got, err)
	}
}
