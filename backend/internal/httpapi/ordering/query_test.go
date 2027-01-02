package ordering

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/ordering/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1/orderingv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type waiveCall struct {
	actor  adminaudit.Actor
	id     ids.RefundID
	reason string
}

type fakeReads struct {
	waived     []waiveCall
	page       modordering.OrderPage
	detail     modordering.OrderDetail
	admin      modordering.AdminOrderDetail
	viewErr    error
	buyerAsked []ids.BuyerID
	storeAsked []ids.StoreID
	after      *modordering.OrderCursor
	filter     modordering.SellerOrderFilter
	search     modordering.SearchOrderFilter
	revealed   []adminaudit.Actor
	revealErr  error
	grounds    []modordering.RevealGrounds
	refunds    map[ids.OrderID][]modordering.OrderRefund
	afterSales map[ids.OrderID]modordering.AfterSales
	AfterSales
}

func (f *fakeReads) OrderAfterSales(context.Context, []ids.OrderID) (map[ids.OrderID]modordering.AfterSales, error) {
	return f.afterSales, nil
}

func (f *fakeReads) OrderRefunds(context.Context, []modordering.Order) (map[ids.OrderID][]modordering.OrderRefund, error) {
	return f.refunds, nil
}

func (f *fakeReads) WaiveRefund(_ context.Context, actor adminaudit.Actor, id ids.RefundID, reason string) error {
	f.waived = append(f.waived, waiveCall{actor, id, reason})
	return f.viewErr
}

func (f *fakeReads) AdminRevealRecipient(_ context.Context, actor adminaudit.Actor, _ string, grounds modordering.RevealGrounds) (modordering.RevealedContact, error) {
	if err := grounds.Validate(); err != nil {
		return modordering.RevealedContact{}, err
	}
	f.revealed, f.grounds = append(f.revealed, actor), append(f.grounds, grounds)
	if f.revealErr != nil {
		return modordering.RevealedContact{}, f.revealErr
	}
	return modordering.RevealedContact{Recipient: f.admin.Recipient, BuyerNote: f.admin.BuyerNote}, nil
}

func (f *fakeReads) AdminRevealReturnDetails(_ context.Context, actor adminaudit.Actor, _ ids.ReturnRequestID, grounds modordering.RevealGrounds) (modordering.RevealedReturn, error) {
	if err := grounds.Validate(); err != nil {
		return modordering.RevealedReturn{}, err
	}
	f.revealed, f.grounds = append(f.revealed, actor), append(f.grounds, grounds)
	if f.revealErr != nil {
		return modordering.RevealedReturn{}, f.revealErr
	}
	request := f.admin.ReturnRequests[0]
	return modordering.RevealedReturn{ReturnAddress: request.ReturnAddress, Evidence: request.Evidence, Label: request.Label}, nil
}

func (f *fakeReads) ListOrders(_ context.Context, buyerID ids.BuyerID, _ modordering.OrderFilter, after *modordering.OrderCursor, _ int32) (modordering.OrderPage, error) {
	f.buyerAsked, f.after = append(f.buyerAsked, buyerID), after
	return f.page, nil
}

func (f *fakeReads) BuyerOrderView(_ context.Context, buyerID ids.BuyerID, _ string) (modordering.OrderDetail, error) {
	f.buyerAsked = append(f.buyerAsked, buyerID)
	return f.detail, f.viewErr
}

func (f *fakeReads) BuyerOrderStatusCounts(_ context.Context, buyerID ids.BuyerID) (map[modordering.Status]int64, error) {
	f.buyerAsked = append(f.buyerAsked, buyerID)
	return map[modordering.Status]int64{modordering.StatusPaid: 2}, nil
}

func (f *fakeReads) ListSellerOrders(_ context.Context, storeID ids.StoreID, filter modordering.SellerOrderFilter, after *modordering.OrderCursor, _ int32) (modordering.OrderPage, error) {
	f.storeAsked, f.filter, f.after = append(f.storeAsked, storeID), filter, after
	return f.page, nil
}

func (f *fakeReads) SellerOrderView(_ context.Context, storeID ids.StoreID, _ string) (modordering.OrderDetail, error) {
	f.storeAsked = append(f.storeAsked, storeID)
	return f.detail, f.viewErr
}

func (f *fakeReads) SellerOrderStatusCounts(_ context.Context, storeID ids.StoreID) (modordering.SellerOrderStatusCounts, error) {
	f.storeAsked = append(f.storeAsked, storeID)
	return modordering.SellerOrderStatusCounts{PendingShipment: 1, Aftersales: 3}, nil
}

func (f *fakeReads) SearchOrders(_ context.Context, filter modordering.SearchOrderFilter, after *modordering.OrderCursor, _ int32) (modordering.OrderPage, error) {
	f.search, f.after = filter, after
	return f.page, nil
}

func (f *fakeReads) AdminOrderView(context.Context, string) (modordering.AdminOrderDetail, error) {
	return f.admin, f.viewErr
}

type fakeDisplays struct{ deleted bool }

func (f fakeDisplays) BatchDisplay(_ context.Context, buyerIDs []ids.BuyerID) ([]buyer.Display, error) {
	name := "buyer name"
	var out []buyer.Display
	for _, id := range buyerIDs {
		out = append(out, buyer.Display{BuyerID: id, DisplayName: &name, Deleted: f.deleted})
	}
	return out, nil
}

type fakeProducts struct{ asked [][]ids.ProductID }

func (f *fakeProducts) ProductCards(_ context.Context, _ time.Time, idList []ids.ProductID, includeInactive bool) (map[ids.ProductID]catalog.ProductCard, error) {
	if !includeInactive {
		return nil, errors.New("delisted products must keep their image on orders")
	}
	f.asked = append(f.asked, idList)
	out := map[ids.ProductID]catalog.ProductCard{}
	for _, id := range idList {
		out[id] = catalog.ProductCard{ProductSummary: catalog.ProductSummary{ID: id, CoverKey: "products/cover.jpg"}}
	}
	return out, nil
}

type fakeDelegated struct {
	auditErr error
	calls    []moddelegation.DelegatedCaller
	ids      []string

	deny     error
	writes   []moddelegation.DelegatedWrite
	failures []error
	replays  []moddelegation.DelegatedWrite
}

func (f *fakeDelegated) BeginDelegatedRead(_ context.Context, c moddelegation.DelegatedCaller, resourceID string) (moddelegation.DelegatedReadTicket, seller.Store, error) {
	f.calls, f.ids = append(f.calls, c), append(f.ids, resourceID)
	return moddelegation.DelegatedReadTicket{}, seller.Store{StoreID: idfixture.Store(900)}, nil
}

func (f *fakeDelegated) CompleteDelegatedRead(context.Context, moddelegation.DelegatedReadTicket) error {
	return f.auditErr
}

func (f *fakeDelegated) FailDelegatedRead(context.Context, moddelegation.DelegatedReadTicket, error) error {
	return nil
}

func (f *fakeDelegated) CheckDelegated(context.Context, moddelegation.DelegatedCaller) error {
	return f.deny
}

func (f *fakeDelegated) BeginDelegatedWrite(_ context.Context, c moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite) (moddelegation.DelegatedWriteTicket, seller.Store, *delegatedactor.Actor, error) {
	f.calls, f.writes = append(f.calls, c), append(f.writes, w)
	st := seller.Store{StoreID: idfixture.Store(900)}
	return moddelegation.DelegatedWriteTicket{}, st, &delegatedactor.Actor{StoreID: st.StoreID, RequestID: w.RequestID.String()}, nil
}

func (f *fakeDelegated) CompleteDelegatedWrite(context.Context, moddelegation.DelegatedWriteTicket) error {
	return nil
}

func (f *fakeDelegated) FailDelegatedWrite(_ context.Context, _ moddelegation.DelegatedWriteTicket, cause error) error {
	f.failures = append(f.failures, cause)
	return nil
}

func (f *fakeDelegated) RecordDelegatedFailure(_ context.Context, _ moddelegation.DelegatedCaller, _ moddelegation.DelegatedWrite, cause error) {
	f.failures = append(f.failures, cause)
}

func (f *fakeDelegated) RecordDelegatedReplay(_ context.Context, _ moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite) error {
	f.replays = append(f.replays, w)
	return nil
}

type fakeSessions struct{}

func (fakeSessions) OwnDelegationSession(context.Context, ids.DelegationSessionID, ids.AdminID) (moddelegation.DelegationSession, error) {
	return moddelegation.DelegationSession{ID: ids.MustParse[ids.DelegationSessionID]("0196a2b0-0000-7000-8000-000000000009")}, nil
}
func (fakeSessions) TouchDelegation(context.Context, ids.DelegationSessionID) error { return nil }
func (fakeSessions) AuthorizeDelegated(context.Context, moddelegation.DelegatedCaller) error {
	return nil
}

const sampleBuyerNote = "call 0987654321 first"

func sampleOrder() modordering.Order {
	product := ids.New[ids.ProductID](uuid.NewV7)
	o := modordering.Order{
		ID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: "O1", BuyerID: idfixture.Buyer(50), StoreID: idfixture.Store(700), Source: modordering.SourceCatalog, Status: modordering.StatusPaid, Currency: "TWD",
		PayableAmount: 120, BuyerNote: sampleBuyerNote, PlacedAt: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC),
		Items: []modordering.OrderLine{{ID: ids.New[ids.OrderItemID](uuid.NewV7), ProductID: &product, ProductTitle: "tea", Quantity: 1}},
	}
	o.Recipient.Name, o.Recipient.Phone = "receiver", "0912345678"
	o.Recipient.Address.RegionCode, o.Recipient.Address.PostalCode = "TW", "100"
	o.Recipient.Address.AdministrativeArea, o.Recipient.Address.Locality = "63000", "63000010"
	o.Recipient.Address.Lines = []string{"street 1", "floor 2"}
	return o
}

type queryFixture struct {
	app       *App
	m         *fakeModule
	acting    *fakeActing
	delegated *fakeDelegated
	products  *fakeProducts
	reviews   *fakeReviews
}

func newQueryFixture(t *testing.T) *queryFixture {
	t.Helper()
	images, err := rpc.NewImages("https://img.example")
	if err != nil {
		t.Fatal(err)
	}
	f := &queryFixture{m: &fakeModule{}, acting: &fakeActing{storeID: idfixture.Store(700)}, delegated: &fakeDelegated{}, products: &fakeProducts{}, reviews: &fakeReviews{}}
	o := sampleOrder()
	f.m.page = modordering.OrderPage{Orders: []modordering.Order{o}, Next: &modordering.OrderCursor{PlacedAt: o.PlacedAt, ID: o.ID}}
	f.m.detail = modordering.OrderDetail{Order: o}
	shop := "shop"
	cards := &fakeCards{cards: []seller.StoreCard{{StoreID: idfixture.Store(700), Name: &shop}}}
	f.app, err = NewApp(f.m, rpc.NewCaller(fakeBuyers{idfixture.Account(5): idfixture.Buyer(50)}, f.acting), cards, images, fakeDisplays{}, f.products, f.delegated, f.reviews, "pk_test_preview", time.Now, &fakeIdem{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *queryFixture) client(t *testing.T) orderingv1connect.OrderingAppServiceClient {
	t.Helper()
	interceptor, err := httpdelegation.NewInterceptor(fakeSessions{}, slog.New(slog.DiscardHandler), DelegatedDeclaration)
	if err != nil {
		t.Fatal(err)
	}
	path, handler := orderingv1connect.NewOrderingAppServiceHandler(f.app, connect.WithInterceptors(rpc.NewAccessInterceptor(testAccess), rpc.NewInterceptor(slog.New(slog.DiscardHandler), DelegatedDeclaration.Procedures()...), interceptor))
	mux := http.NewServeMux()
	mux.Handle(path, handler)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(5)}
		if r.Header.Get(httpdelegation.DelegationSessionHeader) != "" {
			p = identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(1)}
		}
		mux.ServeHTTP(w, r.WithContext(rpc.WithPrincipal(r.Context(), p)))
	}))
	t.Cleanup(srv.Close)
	return orderingv1connect.NewOrderingAppServiceClient(srv.Client(), srv.URL)
}

func delegatedRequest[T any](msg *T) *connect.Request[T] {
	r := connect.NewRequest(msg)
	r.Header().Set(httpdelegation.DelegationSessionHeader, "0196a2b0-0000-7000-8000-000000000009")
	return r
}

func requireUnmasked(t *testing.T, r *pb.OrderRecipient) {
	t.Helper()
	if r.GetName() != "receiver" || r.GetPhone() != "0912345678" || len(r.GetAddress().GetAddressLines()) != 2 || r.GetAddress().GetPostalCode() != "100" {
		t.Fatalf("owner recipient = %v", r)
	}
}

func requireMasked(t *testing.T, r *pb.OrderRecipient) {
	t.Helper()
	if r.GetPhone() != "***-678" || len(r.GetAddress().GetAddressLines()) != 0 || r.GetAddress().GetPostalCode() != "" ||
		r.GetName() != "r***r" || r.GetAddress().GetLocality() != "63000010" {
		t.Fatalf("delegated recipient = %v", r)
	}
}

func TestBuyerReadsUseTheResolvedBuyerAndShowStoreAndImages(t *testing.T) {
	f := newQueryFixture(t)
	ctx := accountCtx(idfixture.Account(5))
	list, err := f.app.ListOrders(accessCtx("ListOrders", ctx), connect.NewRequest(&pb.ListOrdersRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	got := list.Msg.GetOrders()[0]
	if got.GetStore().GetName() != "shop" || got.GetLines()[0].GetImage() == nil || got.GetPayableAmount().GetUnits() != 120 || list.Msg.GetNextPageToken() == "" {
		t.Fatalf("list = %v", list.Msg)
	}
	detail, err := f.app.GetOrder(accessCtx("GetOrder", ctx), connect.NewRequest(&pb.GetOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	requireUnmasked(t, detail.Msg.GetOrder().GetRecipient())
	counts, err := f.app.GetOrderStatusCounts(accessCtx("GetOrderStatusCounts", ctx), connect.NewRequest(&pb.GetOrderStatusCountsRequest{}))
	if err != nil || counts.Msg.GetPaid() != 2 || counts.Msg.GetShipped() != 0 {
		t.Fatalf("counts = %v, %v", counts, err)
	}
	if !slices.Equal(f.m.buyerAsked, []ids.BuyerID{idfixture.Buyer(50), idfixture.Buyer(50), idfixture.Buyer(50)}) {
		t.Fatalf("buyers asked = %v", f.m.buyerAsked)
	}
	_, err = f.app.ListOrders(accessCtx("ListOrders", ctx), connect.NewRequest(&pb.ListOrdersRequest{PageToken: list.Msg.GetNextPageToken()}))
	if err != nil || f.m.after == nil || f.m.after.ID != f.m.page.Orders[0].ID || !f.m.after.PlacedAt.Equal(f.m.page.Orders[0].PlacedAt) {
		t.Fatalf("cursor = %+v, %v", f.m.after, err)
	}
	_, err = f.app.ListOrders(accessCtx("ListOrders", ctx), connect.NewRequest(&pb.ListOrdersRequest{
		PageToken: list.Msg.GetNextPageToken(), Statuses: []pb.OrderStatus{pb.OrderStatus_ORDER_STATUS_PAID},
	}))
	if err == nil || rpc.ConnectError(ctx, err).Code() != connect.CodeInvalidArgument {
		t.Fatalf("token reused with other filters = %v", err)
	}
	f.m.viewErr = modordering.ErrOrderNotFound
	if _, err := f.app.GetOrder(accessCtx("GetOrder", ctx), connect.NewRequest(&pb.GetOrderRequest{OrderNo: "O2"})); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("not mine = %v", err)
	}
}

func TestEveryOrderReadCarriesTheRefundState(t *testing.T) {
	f := newQueryFixture(t)
	ctx := accountCtx(idfixture.Account(5))
	id := f.m.page.Orders[0].ID
	f.m.detail.ID = id
	f.m.refunds = map[ids.OrderID][]modordering.OrderRefund{id: {
		{State: modordering.RefundStateNotCompleted, Amount: 120}, {State: modordering.RefundStateRefunded, Amount: 30},
	}}
	list, err := f.app.ListOrders(accessCtx("ListOrders", ctx), connect.NewRequest(&pb.ListOrdersRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	detail, err := f.app.GetOrder(accessCtx("GetOrder", ctx), connect.NewRequest(&pb.GetOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	sellerList, err := f.app.ListSellerOrders(accessCtx("ListSellerOrders", ctx), connect.NewRequest(&pb.ListSellerOrdersRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	sellerDetail, err := f.app.GetSellerOrder(accessCtx("GetSellerOrder", ctx), connect.NewRequest(&pb.GetSellerOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	for name, refunds := range map[string][]*pb.OrderRefund{
		"buyer list": list.Msg.GetOrders()[0].GetRefunds(), "buyer detail": detail.Msg.GetOrder().GetRefunds(),
		"seller list": sellerList.Msg.GetOrders()[0].GetRefunds(), "seller detail": sellerDetail.Msg.GetOrder().GetRefunds(),
	} {
		if len(refunds) != 2 || refunds[0].GetState() != pb.OrderRefundState_ORDER_REFUND_STATE_NOT_COMPLETED || refunds[0].GetAmount().GetUnits() != 120 ||
			refunds[1].GetState() != pb.OrderRefundState_ORDER_REFUND_STATE_REFUNDED || refunds[1].GetAmount().GetUnits() != 30 {
			t.Errorf("%s refunds = %v", name, refunds)
		}
	}
}

func TestSellerListCarriesThePaymentTimeOnlyForPaidOrders(t *testing.T) {
	f := newQueryFixture(t)
	ctx := accountCtx(idfixture.Account(5))
	listed := func() *timestamppb.Timestamp {
		t.Helper()
		res, err := f.app.ListSellerOrders(accessCtx("ListSellerOrders", ctx), connect.NewRequest(&pb.ListSellerOrdersRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		return res.Msg.GetOrders()[0].GetPaidAt()
	}
	f.m.page.Orders[0].PaidAt = nil
	if got := listed(); got != nil {
		t.Errorf("unpaid order paid_at = %v", got)
	}
	paid := time.Date(2026, 11, 2, 3, 4, 5, 0, time.UTC)
	f.m.page.Orders[0].PaidAt = &paid
	if got := listed(); got == nil || !got.AsTime().Equal(paid) {
		t.Errorf("paid order paid_at = %v, want %v", got, paid)
	}
}

func TestSellerListRejectsBadFiltersAndPassesGoodOnes(t *testing.T) {
	f := newQueryFixture(t)
	ctx := accountCtx(idfixture.Account(5))
	long := make([]rune, 101)
	for i := range long {
		long[i] = 'a'
	}
	for name, msg := range map[string]*pb.ListSellerOrdersRequest{
		"keyword too long": {Keyword: string(long)},
		"negative size":    {PageSize: -1},
		"bad buyer":        {BuyerId: "x"},
		"unknown status":   {Statuses: []pb.OrderStatus{pb.OrderStatus_ORDER_STATUS_UNSPECIFIED}},
	} {
		if _, err := f.app.ListSellerOrders(accessCtx("ListSellerOrders", ctx), connect.NewRequest(msg)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	res, err := f.app.ListSellerOrders(accessCtx("ListSellerOrders", ctx), connect.NewRequest(&pb.ListSellerOrdersRequest{BuyerId: idfixture.Buyer(50).String(), Keyword: " tea "}))
	if err != nil {
		t.Fatal(err)
	}
	requireUnmasked(t, res.Msg.GetOrders()[0].GetRecipient())
	if f.m.filter.BuyerID != idfixture.Buyer(50) || f.m.filter.Keyword != "tea" || !f.m.filter.MatchRecipient || f.acting.asked != seller.CapOrderFulfill || !slices.Equal(f.m.storeAsked, []ids.StoreID{idfixture.Store(700)}) {
		t.Fatalf("filter = %+v, asked %v for stores %v", f.m.filter, f.acting.asked, f.m.storeAsked)
	}
	if len(f.delegated.calls) != 0 {
		t.Fatal("an owner read must not be recorded as delegated")
	}
}

func TestDelegatedReadsAreScopedToTheSessionStoreAndMasked(t *testing.T) {
	f := newQueryFixture(t)
	client := f.client(t)
	list, err := client.ListSellerOrders(t.Context(), delegatedRequest(&pb.ListSellerOrdersRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	requireMasked(t, list.Msg.GetOrders()[0].GetRecipient())
	detail, err := client.GetSellerOrder(t.Context(), delegatedRequest(&pb.GetSellerOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	requireMasked(t, detail.Msg.GetOrder().GetRecipient())
	if note := detail.Msg.GetOrder().GetBuyerNote(); note != "" {
		t.Fatalf("delegated detail carries the buyer note %q", note)
	}
	counts, err := client.GetSellerOrderStatusCounts(t.Context(), delegatedRequest(&pb.GetSellerOrderStatusCountsRequest{}))
	if err != nil || counts.Msg.GetAftersales() != 3 {
		t.Fatalf("counts = %v, %v", counts, err)
	}
	if !slices.Equal(f.m.storeAsked, []ids.StoreID{idfixture.Store(900), idfixture.Store(900), idfixture.Store(900)}) {
		t.Fatalf("stores = %v", f.m.storeAsked)
	}
	for _, c := range f.delegated.calls {
		if c.Method.Capability != moddelegation.CapabilityOrdersRead || c.Method.Action != moddelegation.AuditOrderRead {
			t.Errorf("method = %+v", c.Method)
		}
	}
}

func TestDelegatedKeywordNeverMatchesTheRecipientName(t *testing.T) {
	f := newQueryFixture(t)
	if _, err := f.client(t).ListSellerOrders(t.Context(), delegatedRequest(&pb.ListSellerOrdersRequest{Keyword: "王小明"})); err != nil {
		t.Fatal(err)
	}
	if f.m.filter.Keyword != "王小明" || f.m.filter.MatchRecipient {
		t.Fatalf("delegated filter = %+v", f.m.filter)
	}
}

func TestRevealRecipientContactIsDelegatedOnlyAndWithheldWhenNotAudited(t *testing.T) {
	f := newQueryFixture(t)
	client := f.client(t)
	_, err := client.RevealRecipientContact(t.Context(), connect.NewRequest(&pb.RevealRecipientContactRequest{OrderNo: "O1"}))
	if connect.CodeOf(err) != connect.CodePermissionDenied || len(f.m.storeAsked) != 0 {
		t.Fatalf("owner reveal = %v", err)
	}
	res, err := client.RevealRecipientContact(t.Context(), delegatedRequest(&pb.RevealRecipientContactRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	requireUnmasked(t, res.Msg.GetRecipient())
	if res.Msg.GetBuyerNote() != sampleBuyerNote {
		t.Fatalf("delegated reveal note = %q", res.Msg.GetBuyerNote())
	}
	if last := f.delegated.calls[len(f.delegated.calls)-1]; last.Method.Action != moddelegation.AuditOrderPIIReveal || f.delegated.ids[len(f.delegated.ids)-1] != "O1" {
		t.Fatalf("audit = %+v %v", last.Method, f.delegated.ids)
	}
	f.delegated.auditErr = errors.New("audit down")
	res, err = client.RevealRecipientContact(t.Context(), delegatedRequest(&pb.RevealRecipientContactRequest{OrderNo: "O1"}))
	if err == nil || res != nil {
		t.Fatalf("unaudited reveal returned %v, %v", res, err)
	}
}

func TestDelegatedReadsOfAnotherStoresOrderAreNotFoundAndNamedToTheAudit(t *testing.T) {
	f := newQueryFixture(t)
	f.m.viewErr = modordering.ErrOrderNotFound
	client := f.client(t)
	_, getErr := client.GetSellerOrder(t.Context(), delegatedRequest(&pb.GetSellerOrderRequest{OrderNo: "O9"}))
	_, revealErr := client.RevealRecipientContact(t.Context(), delegatedRequest(&pb.RevealRecipientContactRequest{OrderNo: "O9"}))
	if connect.CodeOf(getErr) != connect.CodeNotFound || connect.CodeOf(revealErr) != connect.CodeNotFound {
		t.Fatalf("get = %v, reveal = %v", getErr, revealErr)
	}
	if !slices.Equal(f.delegated.ids, []string{"O9", "O9"}) {
		t.Fatalf("audited order numbers = %v", f.delegated.ids)
	}
}

func TestAdminOrderDetailMasksTheNameAndOmitsTheBuyerNote(t *testing.T) {
	reads := &fakeReads{admin: modordering.AdminOrderDetail{OrderDetail: modordering.OrderDetail{Order: sampleOrder()}}}
	h := newAdminFixture(t, reads, &fakeAdminPayments{}, fakeDisplays{})
	res, err := h.GetOrder(accessCtx("GetOrder", adminCtx()), connect.NewRequest(&adminpb.GetOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	requireMasked(t, res.Msg.GetOrder().GetRecipient())
	if note := res.Msg.GetOrder().GetBuyerNote(); note != "" {
		t.Fatalf("admin detail carries the buyer note %q", note)
	}
}

func TestOwnerAndBuyerDetailsKeepTheBuyerNote(t *testing.T) {
	f := newQueryFixture(t)
	owner, err := f.app.GetSellerOrder(accessCtx("GetSellerOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.GetSellerOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	buyer, err := f.app.GetOrder(accessCtx("GetOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.GetOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	requireUnmasked(t, owner.Msg.GetOrder().GetRecipient())
	if owner.Msg.GetOrder().GetBuyerNote() != sampleBuyerNote || buyer.Msg.GetOrder().GetBuyerNote() != sampleBuyerNote {
		t.Fatalf("owner note = %q, buyer note = %q", owner.Msg.GetOrder().GetBuyerNote(), buyer.Msg.GetOrder().GetBuyerNote())
	}
}

func TestAdminRevealRecipientContactRequiresAKnownReason(t *testing.T) {
	reads := &fakeReads{}
	h := newAdminFixture(t, reads, &fakeAdminPayments{}, fakeDisplays{})
	for name, msg := range map[string]*adminpb.RevealRecipientContactRequest{
		"no reason":      {OrderNo: "O1"},
		"unknown reason": {OrderNo: "O1", Reason: adminpb.RecipientRevealReason(99)},
		"bad case reference": {
			OrderNo: "O1", Reason: adminpb.RecipientRevealReason_RECIPIENT_REVEAL_REASON_LEGAL_REQUEST, CaseReference: " HK-1",
		},
	} {
		res, err := h.RevealRecipientContact(accessCtx("RevealRecipientContact", adminCtx()), connect.NewRequest(msg))
		if apperr.KindOf(err) != apperr.KindInvalidInput || res != nil || len(reads.revealed) != 0 {
			t.Errorf("%s: %v, %v", name, res, err)
		}
	}
}

func TestRevealReasonsMatchTheContract(t *testing.T) {
	if got := rpc.EnumMismatches[adminpb.RecipientRevealReason](modordering.RevealReasons()); len(got) != 0 {
		t.Fatal(got)
	}
}

func newAdminFixture(t *testing.T, reads *fakeReads, payments *fakeAdminPayments, displays fakeDisplays) *Admin {
	t.Helper()
	images, err := rpc.NewImages("https://img.example")
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewAdmin(reads, payments, displays, &fakeCards{}, &fakeProducts{}, images, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func adminCtx() context.Context {
	return rpc.WithPrincipal(accountCtx(idfixture.Account(5)), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(1)})
}

func TestAdminRevealRecipientContactNamesTheAdminAndWithholdsOnFailure(t *testing.T) {
	o := sampleOrder()
	reads := &fakeReads{admin: modordering.AdminOrderDetail{OrderDetail: modordering.OrderDetail{Order: o}}}
	h := newAdminFixture(t, reads, &fakeAdminPayments{}, fakeDisplays{})
	req := func() *connect.Request[adminpb.RevealRecipientContactRequest] {
		return connect.NewRequest(&adminpb.RevealRecipientContactRequest{
			OrderNo: "O1", Reason: adminpb.RecipientRevealReason_RECIPIENT_REVEAL_REASON_DELIVERY_DISPUTE, CaseReference: "HK-2026-1",
		})
	}
	if _, err := h.RevealRecipientContact(accessCtx("RevealRecipientContact", accountCtx(idfixture.Account(5))), req()); err == nil || len(reads.revealed) != 0 {
		t.Fatalf("account reveal = %v, %v", err, reads.revealed)
	}
	res, err := h.RevealRecipientContact(accessCtx("RevealRecipientContact", adminCtx()), req())
	if err != nil {
		t.Fatal(err)
	}
	requireUnmasked(t, res.Msg.GetRecipient())
	want := modordering.RevealGrounds{Reason: modordering.RevealReasonDeliveryDispute, CaseReference: "HK-2026-1"}
	if res.Msg.GetBuyerNote() != sampleBuyerNote || !slices.Equal(reads.grounds, []modordering.RevealGrounds{want}) {
		t.Fatalf("note = %q, grounds = %+v", res.Msg.GetBuyerNote(), reads.grounds)
	}
	if len(reads.revealed) != 1 || reads.revealed[0].AdminID != idfixture.Admin(1) {
		t.Fatalf("revealed by %+v", reads.revealed)
	}
	reads.revealErr = errors.New("audit down")
	res, err = h.RevealRecipientContact(accessCtx("RevealRecipientContact", adminCtx()), req())
	if err == nil || res != nil {
		t.Fatalf("unaudited reveal returned %v, %v", res, err)
	}
}

func TestOrderBuyerSaysWhenTheAccountIsDeleted(t *testing.T) {
	o := sampleOrder()
	reads := &fakeReads{
		page:  modordering.OrderPage{Orders: []modordering.Order{o}},
		admin: modordering.AdminOrderDetail{OrderDetail: modordering.OrderDetail{Order: o}},
	}
	for _, deleted := range []bool{false, true} {
		h := newAdminFixture(t, reads, &fakeAdminPayments{}, fakeDisplays{deleted: deleted})
		list, err := h.SearchOrders(adminCtx(), connect.NewRequest(&adminpb.SearchOrdersRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		detail, err := h.GetOrder(accessCtx("GetOrder", adminCtx()), connect.NewRequest(&adminpb.GetOrderRequest{OrderNo: "O1"}))
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range []*pb.OrderBuyer{list.Msg.GetOrders()[0].GetBuyer(), detail.Msg.GetOrder().GetBuyer()} {
			if b.GetDeleted() != deleted || (b.GetDisplayName() == "") != deleted {
				t.Fatalf("deleted=%v buyer = %v", deleted, b)
			}
		}
	}
}

func TestAdminAfterSaleDetailsStayMaskedUntilRevealed(t *testing.T) {
	o := sampleOrder()
	o.Status = modordering.StatusShipped
	returnID, sellerRefundID, claim, inspection := ids.New[ids.ReturnRequestID](uuid.NewV7), ids.New[ids.SellerRefundID](uuid.NewV7), ids.New[ids.AfterSaleEvidenceID](uuid.NewV7), ids.New[ids.AfterSaleEvidenceID](uuid.NewV7)
	reads := &fakeReads{
		refunds: map[ids.OrderID][]modordering.OrderRefund{o.ID: {
			{SourceID: returnID.UUID(), State: modordering.RefundStateNotCompleted, Amount: 40},
			{SourceID: sellerRefundID.UUID(), State: modordering.RefundStateInProgress, Amount: 5},
		}},
		admin: modordering.AdminOrderDetail{OrderDetail: modordering.OrderDetail{Order: o}, AfterSales: modordering.AfterSales{
			ReturnRequests: []modordering.ReturnRequest{{
				ID: returnID, Status: modordering.ReturnReceived, Reason: modordering.ReturnReasonDefective,
				ReturnAddress: &modordering.ShippingRecipient{ReceiverName: o.Recipient.Name, ReceiverPhone: o.Recipient.Phone, Destination: o.Recipient.Address},
				ShippingPayer: modordering.ShippingPaidBySeller,
				Evidence: []modordering.AfterSaleEvidence{
					{ID: claim, Role: modordering.EvidenceBuyerClaim}, {ID: inspection, Role: modordering.EvidenceSellerInspection},
				},
			}},
			SellerRefunds: []modordering.SellerRefund{{ID: sellerRefundID, Amount: 5, Reason: "少一件"}},
		}},
	}
	h := newAdminFixture(t, reads, &fakeAdminPayments{}, fakeDisplays{})
	res, err := h.GetOrder(accessCtx("GetOrder", adminCtx()), connect.NewRequest(&adminpb.GetOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	got := res.Msg.GetReturnRequests()[0]
	if got.GetBuyerEvidenceCount() != 1 || got.GetSellerEvidenceCount() != 1 || got.GetReturnAddress().GetReceiverName() == o.Recipient.Name ||
		got.GetReturnAddress().GetReceiverPhone() == o.Recipient.Phone || got.GetRefund().GetState() != pb.OrderRefundState_ORDER_REFUND_STATE_NOT_COMPLETED ||
		got.GetShippingPayer() != pb.ReturnShippingPayer_RETURN_SHIPPING_PAYER_SELLER {
		t.Fatalf("return request = %v", got)
	}
	if got.GetHasReturnLabel() || strings.Contains(res.Msg.String(), claim.String()) || strings.Contains(res.Msg.String(), inspection.String()) {
		t.Fatalf("the order read must not carry evidence identifiers: %v", res.Msg)
	}
	seller := res.Msg.GetSellerRefunds()
	if len(seller) != 1 || seller[0].GetReason() != "少一件" || seller[0].GetRefund().GetState() != pb.OrderRefundState_ORDER_REFUND_STATE_IN_PROGRESS {
		t.Fatalf("seller refunds = %v", seller)
	}

	req := func(reason adminpb.RecipientRevealReason) *connect.Request[adminpb.RevealReturnDetailsRequest] {
		return connect.NewRequest(&adminpb.RevealReturnDetailsRequest{ReturnRequestId: returnID.String(), Reason: reason})
	}
	if _, err := h.RevealReturnDetails(adminCtx(), req(adminpb.RecipientRevealReason_RECIPIENT_REVEAL_REASON_UNSPECIFIED)); apperr.KindOf(err) != apperr.KindInvalidInput || len(reads.revealed) != 0 {
		t.Fatalf("a reveal without a reason = %v, %v", err, reads.revealed)
	}
	if _, err := h.RevealReturnDetails(accountCtx(idfixture.Account(5)), req(adminpb.RecipientRevealReason_RECIPIENT_REVEAL_REASON_LEGAL_REQUEST)); err == nil || len(reads.revealed) != 0 {
		t.Fatalf("an account revealed: %v", err)
	}
	revealed, err := h.RevealReturnDetails(adminCtx(), req(adminpb.RecipientRevealReason_RECIPIENT_REVEAL_REASON_LEGAL_REQUEST))
	if err != nil {
		t.Fatal(err)
	}
	urls := revealed.Msg.GetEvidence()
	if revealed.Msg.GetReturnAddress().GetReceiverPhone() != o.Recipient.Phone || len(urls) != 2 ||
		urls[0].GetUrl() != "/api/files/admin/ordering/after_sale_evidence/"+claim.String() || len(reads.revealed) != 1 || reads.revealed[0].AdminID != idfixture.Admin(1) {
		t.Fatalf("revealed = %v by %+v", revealed.Msg, reads.revealed)
	}
	if revealed.Msg.GetReturnLabelUrl() != "" {
		t.Fatalf("no label, url = %q", revealed.Msg.GetReturnLabelUrl())
	}

	label := ids.New[ids.AfterSaleEvidenceID](uuid.NewV7)
	reads.admin.ReturnRequests[0].Label = &modordering.AfterSaleEvidence{ID: label, Role: modordering.EvidenceReturnLabel}
	res, err = h.GetOrder(accessCtx("GetOrder", adminCtx()), connect.NewRequest(&adminpb.GetOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	got = res.Msg.GetReturnRequests()[0]
	if !got.GetHasReturnLabel() || got.GetBuyerEvidenceCount() != 1 || got.GetSellerEvidenceCount() != 1 || strings.Contains(res.Msg.String(), label.String()) {
		t.Fatalf("with a label = %v", got)
	}
	revealed, err = h.RevealReturnDetails(adminCtx(), req(adminpb.RecipientRevealReason_RECIPIENT_REVEAL_REASON_LEGAL_REQUEST))
	if err != nil {
		t.Fatal(err)
	}
	if revealed.Msg.GetReturnLabelUrl() != "/api/files/admin/ordering/after_sale_evidence/"+label.String() || len(revealed.Msg.GetEvidence()) != 2 {
		t.Fatalf("revealed with a label = %v", revealed.Msg)
	}
}

type fakeAdminPayments struct{ pages int }

func (f *fakeAdminPayments) ListPaymentRefunds(_ context.Context, filter payment.RefundFilter, after *payment.RecordCursor[ids.RefundID], _ int32) (payment.RefundRecordPage, error) {
	f.pages++
	record := payment.RefundRecord{OrderNo: filter.OrderNo}
	record.Currency = "TWD"
	page := payment.RefundRecordPage{Records: []payment.RefundRecord{record}}
	if after == nil {
		page.Next = &payment.RecordCursor[ids.RefundID]{ID: ids.New[ids.RefundID](uuid.NewV7)}
	}
	return page, nil
}

func (f *fakeAdminPayments) ListPaymentMovements(_ context.Context, filter payment.MovementFilter, _ *payment.RecordCursor[ids.MovementID], _ int32) (payment.MovementRecordPage, error) {
	record := payment.MovementRecord{OrderNo: filter.OrderNo}
	record.Currency = "TWD"
	return payment.MovementRecordPage{Records: []payment.MovementRecord{record}}, nil
}

func TestAdminOrderReadsIncludeAfterSalesAndPaymentRecords(t *testing.T) {
	images, err := rpc.NewImages("https://img.example")
	if err != nil {
		t.Fatal(err)
	}
	o := sampleOrder()
	refund := int64(30)
	reads := &fakeReads{page: modordering.OrderPage{Orders: []modordering.Order{o}}, admin: modordering.AdminOrderDetail{
		OrderDetail: modordering.OrderDetail{Order: o},
		AfterSales: modordering.AfterSales{ReturnRequests: []modordering.ReturnRequest{{Status: modordering.ReturnReceived, Reason: modordering.ReturnReasonDefective, RefundAmount: &refund}},
			NotReceivedReports: []modordering.NotReceivedReport{{Status: modordering.NotReceivedRejected}}},
	}}
	payments := &fakeAdminPayments{}
	h, err := NewAdmin(reads, payments, fakeDisplays{}, &fakeCards{}, &fakeProducts{}, images, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	ctx := rpc.WithPrincipal(accountCtx(idfixture.Account(5)), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(1)})
	res, err := h.GetOrder(accessCtx("GetOrder", ctx), connect.NewRequest(&adminpb.GetOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	m := res.Msg
	if m.GetReturnRequests()[0].GetRefundAmount().GetUnits() != 30 || m.GetReturnRequests()[0].GetStatus() != pb.ReturnRequestStatus_RETURN_REQUEST_STATUS_RECEIVED ||
		m.GetNotReceivedReports()[0].GetStatus() != pb.NotReceivedReportStatus_NOT_RECEIVED_REPORT_STATUS_REJECTED ||
		len(m.GetRefunds()) != 2 || payments.pages != 2 || len(m.GetMovements()) != 1 || m.GetRefunds()[0].GetOrderNo() != "O1" {
		t.Fatalf("admin order = %v", m)
	}
	requireMasked(t, m.GetOrder().GetRecipient())
	if _, err := h.SearchOrders(ctx, connect.NewRequest(&adminpb.SearchOrdersRequest{StoreId: idfixture.Store(700).String(), BuyerId: idfixture.Buyer(50).String(), OrderNo: "O1"})); err != nil {
		t.Fatal(err)
	}
	if reads.search.StoreID != idfixture.Store(700) || reads.search.BuyerID != idfixture.Buyer(50) || reads.search.OrderNo != "O1" {
		t.Fatalf("search = %+v", reads.search)
	}
	if _, err := h.SearchOrders(accountCtx(idfixture.Account(5)), connect.NewRequest(&adminpb.SearchOrdersRequest{})); err == nil {
		t.Fatal("an account must not search all orders")
	}
}

func (f *fakeReads) StoreOrder(context.Context, ids.StoreID, string) (modordering.Order, error) {
	return f.detail.Order, f.viewErr
}

func TestWaiveOrderRefundPassesTheRefundReasonAndCallingAdmin(t *testing.T) {
	id := ids.MustParse[ids.RefundID]("01930000-0000-7000-8000-0000000000a1")
	m := &fakeReads{}
	h := &Admin{m: m}
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(77)})
	if _, err := h.WaiveOrderRefund(ctx, connect.NewRequest(&adminpb.WaiveOrderRefundRequest{RefundId: id.String(), Reason: "退貨原因不成立"})); err != nil {
		t.Fatal(err)
	}
	if len(m.waived) != 1 || m.waived[0].actor.AdminID != idfixture.Admin(77) || m.waived[0].id != id || m.waived[0].reason != "退貨原因不成立" {
		t.Fatalf("waived = %+v", m.waived)
	}
	_, err := h.WaiveOrderRefund(ctx, connect.NewRequest(&adminpb.WaiveOrderRefundRequest{RefundId: "1", Reason: "r"}))
	if connect.CodeOf(rpc.ConnectError(context.Background(), err)) != connect.CodeInvalidArgument || len(m.waived) != 1 {
		t.Fatalf("err = %v, waived = %d", err, len(m.waived))
	}
}
