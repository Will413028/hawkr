//go:build integration

package ordering

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func orderNos(page OrderPage) []string {
	out := []string{}
	for _, o := range page.Orders {
		out = append(out, o.OrderNo)
	}
	return out
}

func walkPages(t *testing.T, list func(after *OrderCursor) (OrderPage, error)) []string {
	t.Helper()
	var out []string
	var after *OrderCursor
	for range 20 {
		page, err := list(after)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, orderNos(page)...)
		if page.Next == nil {
			return out
		}
		after = page.Next
	}
	t.Fatal("pagination does not end")
	return nil
}

func TestListsPageThroughOwnOrdersOnlyNewestFirst(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	var mine []string
	for range 5 {
		mine = append(mine, seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusPaid}).no)
	}
	tied := []string{
		seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusPaid, placedAgo: time.Hour * 5}).no,
		seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusShipped, placedAgo: time.Hour * 5}).no,
	}
	seed.order(orderSpec{buyer: idfixture.Buyer(2), store: idfixture.Store(20), payable: 100, status: StatusPaid})
	slices.Reverse(mine)
	slices.Reverse(tied)
	want := slices.Concat(mine, tied)

	buyer := walkPages(t, func(after *OrderCursor) (OrderPage, error) {
		return reads.ListOrders(ctx, idfixture.Buyer(1), OrderFilter{}, after, 2)
	})
	if !slices.Equal(buyer, want) {
		t.Fatalf("buyer pages = %v, want %v", buyer, want)
	}
	seller := walkPages(t, func(after *OrderCursor) (OrderPage, error) {
		return reads.ListSellerOrders(ctx, idfixture.Store(10), SellerOrderFilter{}, after, 3)
	})
	if !slices.Equal(seller, want) {
		t.Fatalf("seller pages = %v, want %v", seller, want)
	}
	all := walkPages(t, func(after *OrderCursor) (OrderPage, error) {
		return reads.SearchOrders(ctx, SearchOrderFilter{}, after, 3)
	})
	if len(all) != 8 {
		t.Fatalf("admin pages = %v", all)
	}
	shipped, err := reads.ListOrders(ctx, idfixture.Buyer(1), OrderFilter{Statuses: []Status{StatusShipped}}, nil, 10)
	if err != nil || len(shipped.Orders) != 1 {
		t.Fatalf("status filter = %v, %v", orderNos(shipped), err)
	}
}

func TestBuyerOrdersPlacedFromIsInclusiveAndAppliesBeforeTheLimit(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusPaid, placedAgo: 3 * time.Hour})
	edge := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusPaid, placedAgo: 2 * time.Hour})
	page, err := reads.ListOrders(ctx, idfixture.Buyer(1), OrderFilter{PlacedFrom: readsNow.Add(-2 * time.Hour)}, nil, 1)
	if err != nil || !slices.Equal(orderNos(page), []string{edge.no}) || page.Next != nil {
		t.Fatalf("placed from = %v, next %v, %v", orderNos(page), page.Next, err)
	}
}

func TestBuyerOrderKeywordMatchesProductsAndOrderNumbersOnly(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	old := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusCompleted, placedAgo: 3 * time.Hour})
	seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusCompleted, placedAgo: time.Hour})
	others := seed.order(orderSpec{buyer: idfixture.Buyer(2), store: idfixture.Store(10), payable: 100, status: StatusCompleted})
	seed.item(old.id, ids.New[ids.ProductID](uuid.NewV7))
	seed.item(others.id, ids.New[ids.ProductID](uuid.NewV7))
	for keyword, want := range map[string][]string{"高麗": {old.no}, "一箱": {old.no}, old.no: {old.no}, "王小": {}, "%": {}} {
		page, err := reads.ListOrders(ctx, idfixture.Buyer(1), OrderFilter{Keyword: keyword}, nil, 1)
		if err != nil || !slices.Equal(orderNos(page), want) {
			t.Errorf("keyword %q = %v, %v; want %v", keyword, orderNos(page), err, want)
		}
	}
}

func TestOrderAfterSalesAreGroupedByOrder(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	a := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	b := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	none := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	refund := int64(40)
	seed.returnRequest(a.id, "RECEIVED", &refund)
	seed.notReceived(b.id, "REPORTED")
	got, err := reads.OrderAfterSales(ctx, []ids.OrderID{a.id, b.id, none.id})
	if err != nil || len(got) != 2 || len(got[a.id].ReturnRequests) != 1 || *got[a.id].ReturnRequests[0].RefundAmount != refund || len(got[a.id].NotReceivedReports) != 0 ||
		len(got[b.id].NotReceivedReports) != 1 || got[b.id].NotReceivedReports[0].Status != NotReceivedReported || len(got[b.id].ReturnRequests) != 0 {
		t.Fatalf("after-sales = %+v, %v", got, err)
	}
}

func TestOrderShipmentsAreGroupedByOrder(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	a := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	b := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusShipped})
	none := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusPaid})
	seed.shipment(a.id, "TA")
	seed.shipment(b.id, "TB")
	got, err := reads.OrderShipments(ctx, []ids.OrderID{a.id, b.id, none.id})
	if err != nil || len(got) != 2 || len(got[a.id]) != 1 || got[a.id][0].TrackingNo != "TA" || got[b.id][0].TrackingNo != "TB" || !got[a.id][0].ShippedAt.Equal(readsNow) {
		t.Fatalf("shipments = %+v, %v", got, err)
	}
	view, err := reads.BuyerOrderView(ctx, idfixture.Buyer(1), a.no)
	if err != nil || len(view.Shipments) != 1 || view.Shipments[0].Carrier != CarrierBlackCat {
		t.Fatalf("view shipments = %+v, %v", view.Shipments, err)
	}
}

func TestSellerAndAdminFilters(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	first := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusPaid, placedAgo: 3 * time.Hour})
	second := seed.order(orderSpec{buyer: idfixture.Buyer(2), store: idfixture.Store(10), payable: 100, status: StatusShipped, placedAgo: time.Hour})
	other := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(20), payable: 100, status: StatusPaid})
	seed.item(first.id, ids.New[ids.ProductID](uuid.NewV7))

	seller := func(f SellerOrderFilter) []string {
		page, err := reads.ListSellerOrders(ctx, idfixture.Store(10), f, nil, 10)
		if err != nil {
			t.Fatal(err)
		}
		return orderNos(page)
	}
	for name, c := range map[string]struct {
		filter SellerOrderFilter
		want   []string
	}{
		"buyer":              {SellerOrderFilter{BuyerID: idfixture.Buyer(1)}, []string{first.no}},
		"from is inclusive":  {SellerOrderFilter{PlacedFrom: readsNow.Add(-time.Hour)}, []string{second.no}},
		"to is exclusive":    {SellerOrderFilter{PlacedTo: readsNow.Add(-time.Hour)}, []string{first.no}},
		"order number":       {SellerOrderFilter{Keyword: second.no[5:]}, []string{second.no}},
		"receiver name":      {SellerOrderFilter{Keyword: "王小", MatchRecipient: true}, []string{second.no, first.no}},
		"masked receiver":    {SellerOrderFilter{Keyword: "王小"}, []string{}},
		"product title":      {SellerOrderFilter{Keyword: "高麗"}, []string{first.no}},
		"sku name":           {SellerOrderFilter{Keyword: "一箱"}, []string{first.no}},
		"phone is private":   {SellerOrderFilter{Keyword: "0912"}, []string{}},
		"address is private": {SellerOrderFilter{Keyword: "忠孝"}, []string{}},
		"percent is literal": {SellerOrderFilter{Keyword: "%"}, []string{}},
		"other store":        {SellerOrderFilter{Keyword: other.no}, []string{}},
	} {
		if got := seller(c.filter); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	for name, c := range map[string]struct {
		filter SearchOrderFilter
		want   []string
	}{
		"order number": {SearchOrderFilter{OrderNo: other.no}, []string{other.no}},
		"buyer":        {SearchOrderFilter{BuyerID: idfixture.Buyer(2)}, []string{second.no}},
		"store":        {SearchOrderFilter{StoreID: idfixture.Store(20)}, []string{other.no}},
		"status":       {SearchOrderFilter{Statuses: []Status{StatusShipped}}, []string{second.no}},
	} {
		page, err := reads.SearchOrders(ctx, c.filter, nil, 10)
		if err != nil || !slices.Equal(orderNos(page), c.want) {
			t.Errorf("%s: %v, %v, want %v", name, orderNos(page), err, c.want)
		}
	}
}

func TestOrderViewsAreScopedToTheirOwner(t *testing.T) {
	seed, reads := newReadSeed(t)
	ctx := context.Background()
	o := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusCancelled})
	product := ids.New[ids.ProductID](uuid.NewV7)
	seed.item(o.id, product)
	seed.cancellation(o.id, "SELLER")
	seed.returnRequest(o.id, "WITHDRAWN", nil)
	seed.notReceived(o.id, "WITHDRAWN")

	mine, err := reads.BuyerOrderView(ctx, idfixture.Buyer(1), o.no)
	if err != nil || len(mine.Items) != 1 || mine.Items[0].Quantity != 1 || *mine.Items[0].ProductID != product ||
		mine.Cancellation == nil || mine.Cancellation.Role != RoleSeller || mine.Recipient.Phone != "0912345678" {
		t.Fatalf("buyer view = %+v, %v", mine, err)
	}
	if _, err := reads.BuyerOrderView(ctx, idfixture.Buyer(2), o.no); !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("another buyer = %v", err)
	}
	if _, err := reads.SellerOrderView(ctx, idfixture.Store(10), o.no); err != nil {
		t.Fatal(err)
	}
	if _, err := reads.SellerOrderView(ctx, idfixture.Store(20), o.no); !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("another store = %v", err)
	}
	admin, err := reads.AdminOrderView(ctx, o.no)
	if err != nil || len(admin.ReturnRequests) != 1 || len(admin.NotReceivedReports) != 1 {
		t.Fatalf("admin view = %+v, %v", admin, err)
	}
	counts, err := reads.BuyerOrderStatusCounts(ctx, idfixture.Buyer(1))
	if err != nil || counts[StatusCancelled] != 1 || len(counts) != 1 {
		t.Fatalf("counts = %v, %v", counts, err)
	}
}

func TestAdminRevealWritesOneRecordWithoutContactDataOrReturnsNothing(t *testing.T) {
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: "ordering", Dir: Migrations()},
	))
	seed, reads := &readSeed{t: t, d: d}, NewReader(d, func() time.Time { return readsNow })
	ctx := context.Background()
	o := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 100, status: StatusPaid})
	actor := adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "reveal"}
	audit := adminaudit.New(d, time.Now)

	grounds := RevealGrounds{Reason: RevealReasonDeliveryDispute, CaseReference: "HK-2026-1"}

	for _, bad := range []RevealGrounds{{}, {Reason: "OTHER"}, {Reason: RevealReasonLegalRequest, CaseReference: "HK"}} {
		refused, err := reads.AdminRevealRecipient(ctx, actor, o.no, bad)
		if apperr.KindOf(err) != apperr.KindInvalidInput || refused.Recipient.Phone != "" || refused.BuyerNote != "" {
			t.Fatalf("grounds %+v = %+v, %v", bad, refused, err)
		}
	}
	if _, err := reads.AdminRevealRecipient(ctx, actor, "missing", grounds); !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("missing order = %v", err)
	}
	got, err := reads.AdminRevealRecipient(ctx, adminaudit.Actor{Action: "reveal"}, o.no, grounds)
	if err == nil || got.Recipient.Phone != "" || got.Recipient.Name != "" {
		t.Fatalf("unrecordable reveal = %+v, %v", got, err)
	}
	if records, err := audit.List(ctx, adminaudit.Filter{}); err != nil || len(records) != 0 {
		t.Fatalf("records after refusals = %+v, %v", records, err)
	}
	if _, err := d.Conn(ctx).Exec(ctx, "UPDATE ordering.orders SET buyer_note = 'leave with guard' WHERE order_no = $1", o.no); err != nil {
		t.Fatal(err)
	}
	got, err = reads.AdminRevealRecipient(ctx, actor, o.no, grounds)
	if err != nil || got.Recipient.Phone != "0912345678" || got.BuyerNote != "leave with guard" {
		t.Fatalf("reveal = %+v, %v", got, err)
	}
	records, err := audit.List(ctx, adminaudit.Filter{})
	if err != nil || len(records) != 1 || records[0].AdminID != idfixture.Admin(7) || records[0].Action != "reveal" ||
		records[0].TargetType != "order" || records[0].TargetID != o.no ||
		string(records[0].Detail) != `{"reason": "DELIVERY_DISPUTE", "case_reference": "HK-2026-1"}` {
		t.Fatalf("records = %+v, %v", records, err)
	}
}
