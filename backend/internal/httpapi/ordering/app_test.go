package ordering

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeModule struct {
	fakeReads
	previewIn    *modordering.PreviewCheckoutInput
	previewRes   modordering.PreviewCheckoutResult
	previewErr   error
	confirmIn    *modordering.ConfirmCheckoutInput
	confirmRes   modordering.ConfirmCheckoutResult
	confirmErr   error
	shipIn       *modordering.ShipOrderInput
	shipRes      modordering.ShipOrderResult
	shipErr      error
	shipCount    int
	receiptBuyer ids.BuyerID
	receiptNo    string
	receiptRes   modordering.ConfirmReceiptResult
	receiptErr   error
	cancelBuyer  ids.BuyerID
	cancelNo     string
	cancelRes    modordering.CancelOrderResult
	cancelErr    error
	sellerCancel *modordering.CancelSellerOrderInput
	cancelCount  int
}

func (m *fakeModule) CancelOrder(_ context.Context, buyerID ids.BuyerID, orderNo string) (modordering.CancelOrderResult, error) {
	m.cancelBuyer, m.cancelNo = buyerID, orderNo
	return m.cancelRes, m.cancelErr
}

func (m *fakeModule) CancelSellerOrder(_ context.Context, in modordering.CancelSellerOrderInput) (modordering.CancelOrderResult, error) {
	m.sellerCancel = &in
	m.cancelCount++
	return m.cancelRes, m.cancelErr
}

func (m *fakeModule) ShipOrder(_ context.Context, in modordering.ShipOrderInput) (modordering.ShipOrderResult, error) {
	m.shipIn = &in
	m.shipCount++
	return m.shipRes, m.shipErr
}

func (m *fakeModule) ConfirmReceipt(_ context.Context, buyerID ids.BuyerID, orderNo string) (modordering.ConfirmReceiptResult, error) {
	m.receiptBuyer, m.receiptNo = buyerID, orderNo
	return m.receiptRes, m.receiptErr
}

type fakeActing struct {
	storeID  ids.StoreID
	err      error
	asked    seller.Capability
	accounts []ids.AccountID
}

func (a *fakeActing) ActingStore(_ context.Context, accountID ids.AccountID, c seller.Capability) (seller.Store, error) {
	a.asked = c
	a.accounts = append(a.accounts, accountID)
	return seller.Store{StoreID: a.storeID}, a.err
}

func (*fakeActing) CurrentStore(context.Context, ids.AccountID) (seller.Store, error) {
	return seller.Store{}, errors.New("this package resolves the acting store, not the current one")
}

func (m *fakeModule) PreviewCheckout(_ context.Context, in modordering.PreviewCheckoutInput) (modordering.PreviewCheckoutResult, error) {
	m.previewIn = &in
	return m.previewRes, m.previewErr
}

func (m *fakeModule) ConfirmCheckout(_ context.Context, in modordering.ConfirmCheckoutInput) (modordering.ConfirmCheckoutResult, error) {
	m.confirmIn = &in
	return m.confirmRes, m.confirmErr
}

type fakeReviews struct {
	states map[ids.OrderItemID]review.ItemState
	buyers []ids.BuyerID
	asked  [][]review.StateCandidate
	err    error
}

func (f *fakeReviews) ItemStates(_ context.Context, buyerID ids.BuyerID, items []review.StateCandidate) (map[ids.OrderItemID]review.ItemState, error) {
	f.buyers, f.asked = append(f.buyers, buyerID), append(f.asked, items)
	return f.states, f.err
}

type fakeBuyers map[ids.AccountID]ids.BuyerID

func (b fakeBuyers) CurrentBuyerID(_ context.Context, accountID ids.AccountID) (ids.BuyerID, error) {
	id, ok := b[accountID]
	if !ok {
		return ids.BuyerID{}, errors.New("no buyer")
	}
	return id, nil
}

type fakeCards struct {
	cards []seller.StoreCard
	asked [][]ids.StoreID
}

func (c *fakeCards) StoreCards(_ context.Context, ids []ids.StoreID) ([]seller.StoreCard, error) {
	c.asked = append(c.asked, ids)
	var out []seller.StoreCard
	for _, card := range c.cards {
		if slices.Contains(ids, card.StoreID) {
			out = append(out, card)
		}
	}
	return out, nil
}

func accountCtx(id ids.AccountID) context.Context {
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: id})
	return uitext.WithLocale(ctx, uitext.ZhTW)
}

func newTestApp(t *testing.T, m *fakeModule, cards *fakeCards) *App {
	t.Helper()
	return newTestAppWithActing(t, m, cards, &fakeActing{storeID: idfixture.Store(700)})
}

func newTestAppWithActing(t *testing.T, m *fakeModule, cards *fakeCards, acting *fakeActing) *App {
	t.Helper()
	images, err := rpc.NewImages("https://img.example")
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewApp(m, rpc.NewCaller(fakeBuyers{idfixture.Account(5): idfixture.Buyer(50)}, acting), cards, images, fakeDisplays{}, &fakeProducts{}, &fakeDelegated{}, &fakeReviews{}, "pk_test_preview", time.Now, &fakeIdem{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func errorInfoOf(t *testing.T, err error) (connect.Code, *errdetails.ErrorInfo) {
	t.Helper()
	ce := rpc.ConnectError(accountCtx(idfixture.Account(5)), err)
	for _, d := range ce.Details() {
		v, err := d.Value()
		if err != nil {
			continue
		}
		if info, ok := v.(*errdetails.ErrorInfo); ok {
			return ce.Code(), info
		}
	}
	return ce.Code(), nil
}

func fieldViolationPaths(t *testing.T, err error) []string {
	t.Helper()
	ce := rpc.ConnectError(accountCtx(idfixture.Account(5)), err)
	var fields []string
	for _, d := range ce.Details() {
		v, err := d.Value()
		if err != nil {
			continue
		}
		if br, ok := v.(*errdetails.BadRequest); ok {
			for _, fv := range br.GetFieldViolations() {
				fields = append(fields, fv.GetField())
			}
		}
	}
	return fields
}

func TestFieldPathsMatchProtoDescriptors(t *testing.T) {
	t.Parallel()
	if missing := rpc.CheckFieldPaths((&pb.PreviewCheckoutRequest{}).ProtoReflect().Descriptor(), previewPaths); len(missing) > 0 {
		t.Fatalf("previewPaths missing: %v", missing)
	}
	if missing := rpc.CheckFieldPaths((&pb.ConfirmCheckoutRequest{}).ProtoReflect().Descriptor(), confirmPaths); len(missing) > 0 {
		t.Fatalf("confirmPaths missing: %v", missing)
	}
	if missing := rpc.CheckFieldPaths((&pb.CancelSellerOrderRequest{}).ProtoReflect().Descriptor(), cancelSellerPaths); len(missing) > 0 {
		t.Fatalf("cancelSellerPaths missing: %v", missing)
	}
}

func TestProtoIdempotencyLevels(t *testing.T) {
	t.Parallel()
	want := map[protoreflect.Name]descriptorpb.MethodOptions_IdempotencyLevel{
		"PreviewCheckout":      descriptorpb.MethodOptions_IDEMPOTENCY_UNKNOWN,
		"ConfirmCheckout":      descriptorpb.MethodOptions_IDEMPOTENT,
		"ShipOrder":            descriptorpb.MethodOptions_IDEMPOTENCY_UNKNOWN,
		"ConfirmReceipt":       descriptorpb.MethodOptions_IDEMPOTENT,
		"CancelOrder":          descriptorpb.MethodOptions_IDEMPOTENT,
		"CancelSellerOrder":    descriptorpb.MethodOptions_IDEMPOTENT,
		"ListOrders":           descriptorpb.MethodOptions_NO_SIDE_EFFECTS,
		"GetOrder":             descriptorpb.MethodOptions_NO_SIDE_EFFECTS,
		"GetOrderStatusCounts": descriptorpb.MethodOptions_NO_SIDE_EFFECTS,

		"ListSellerOrders":            descriptorpb.MethodOptions_IDEMPOTENCY_UNKNOWN,
		"GetSellerOrder":              descriptorpb.MethodOptions_IDEMPOTENCY_UNKNOWN,
		"GetSellerOrderStatusCounts":  descriptorpb.MethodOptions_IDEMPOTENCY_UNKNOWN,
		"RevealRecipientContact":      descriptorpb.MethodOptions_IDEMPOTENCY_UNKNOWN,
		"CreateReturnRequest":         descriptorpb.MethodOptions_IDEMPOTENT,
		"ReportNotReceived":           descriptorpb.MethodOptions_IDEMPOTENT,
		"WithdrawAfterSale":           descriptorpb.MethodOptions_IDEMPOTENT,
		"ShipReturn":                  descriptorpb.MethodOptions_IDEMPOTENT,
		"ApproveReturnRequest":        descriptorpb.MethodOptions_IDEMPOTENT,
		"RejectReturnRequest":         descriptorpb.MethodOptions_IDEMPOTENT,
		"RefundReturnWithoutShipping": descriptorpb.MethodOptions_IDEMPOTENT,
		"ConfirmReturnReceipt":        descriptorpb.MethodOptions_IDEMPOTENT,
		"ExtendReturnConfirmation":    descriptorpb.MethodOptions_IDEMPOTENT,
		"ApproveNotReceivedReport":    descriptorpb.MethodOptions_IDEMPOTENT,
		"RejectNotReceivedReport":     descriptorpb.MethodOptions_IDEMPOTENT,
		"RefundSellerOrder":           descriptorpb.MethodOptions_IDEMPOTENT,
		"ListAfterSales":              descriptorpb.MethodOptions_NO_SIDE_EFFECTS,
		"GetAfterSale":                descriptorpb.MethodOptions_NO_SIDE_EFFECTS,
		"ListSellerAfterSales":        descriptorpb.MethodOptions_IDEMPOTENCY_UNKNOWN,
		"GetSellerAfterSale":          descriptorpb.MethodOptions_IDEMPOTENCY_UNKNOWN,
	}
	methods := pb.File_hawkr_ordering_v1_ordering_proto.Services().ByName("OrderingAppService").Methods()
	if methods.Len() != len(want) {
		t.Fatalf("methods = %d", methods.Len())
	}
	for i := range methods.Len() {
		m := methods.Get(i)
		if got := m.Options().(*descriptorpb.MethodOptions).GetIdempotencyLevel(); got != want[m.Name()] {
			t.Errorf("%s: got %v, want %v", m.Name(), got, want[m.Name()])
		}
	}
}

func TestPreviewCheckoutMapsRequestAndResponseWithLiveCoverImage(t *testing.T) {
	t.Parallel()
	skuID := ids.New[ids.SkuID](uuid.NewV7)
	prodID := ids.New[ids.ProductID](uuid.NewV7)
	voucherID := ids.New[ids.VoucherID](uuid.NewV7)
	storeName := "好店"
	m := &fakeModule{
		previewRes: modordering.PreviewCheckoutResult{
			Currency: "TWD",
			Stores: []modordering.CheckoutStorePreview{{
				StoreID:  idfixture.Store(201),
				Currency: "TWD",
				Items: []modordering.CheckoutItemPreview{{
					SkuID: skuID, ProductID: prodID, ProductTitle: "手工皂", SkuName: "", CoverKey: "img/cover", Quantity: 2, UnitPrice: 250, LineTotal: 500,
				}},
				ItemsSubtotal:                500,
				ShippingOptions:              []modordering.CheckoutShippingOption{{Handle: "10", Name: "宅配", Fee: 80, TransitDaysMin: 2, TransitDaysMax: 3}},
				SelectedShippingOptionHandle: "10",
				ShippingFee:                  80,
				DiscountAmount:               50,
				PayableAmount:                530,
				HandlingDays:                 2,
			}},
			ItemsSubtotal:    500,
			ShippingFeeTotal: 80,
			DiscountTotal:    50,
			PayableTotal:     530,
		},
	}
	cards := &fakeCards{cards: []seller.StoreCard{{StoreID: idfixture.Store(201), StoreCode: 2010, Name: &storeName, Status: seller.CardOpen}}}
	h := newTestApp(t, m, cards)

	res, err := h.PreviewCheckout(accessCtx("PreviewCheckout", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.PreviewCheckoutRequest{
		Items: []*pb.CheckoutItemInput{{
			SkuId:             skuID.String(),
			Quantity:          2,
			ExpectedUnitPrice: &moneypb.Money{CurrencyCode: "TWD", Units: 250},
		}},
		Destination: &commonpb.PostalAddress{
			RegionCode: "TW", PostalCode: "106", AdministrativeArea: "63000", Locality: "63000030", AddressLines: []string{"信義路 1 號"},
		},
		StoreSelections: []*pb.PreviewCheckoutStoreSelection{{StoreId: idfixture.Store(201).String(), ShippingOptionHandle: "10"}},
		VoucherId:       voucherID.String(),
	}))
	if err != nil {
		t.Fatalf("PreviewCheckout() error = %v", err)
	}
	if res.Msg.GetPaymentPublishableKey() != "pk_test_preview" {
		t.Fatalf("payment_publishable_key = %q", res.Msg.GetPaymentPublishableKey())
	}
	if m.previewIn == nil || m.previewIn.Owner != (modordering.Owner{BuyerID: idfixture.Buyer(50), AccountID: idfixture.Account(5)}) || *m.previewIn.VoucherID != voucherID {
		t.Fatalf("unexpected preview input: %+v", m.previewIn)
	}
	if len(res.Msg.GetStores()) != 1 || res.Msg.GetStores()[0].GetStore().GetId() != idfixture.Store(201).String() ||
		res.Msg.GetStores()[0].GetItems()[0].GetImage().GetUriTemplate() == "" ||
		res.Msg.GetPayableTotal().GetUnits() != 530 {
		t.Fatalf("unexpected preview response: %+v", res.Msg)
	}
}

func TestConfirmCheckoutMapsOrdersStatusesAndErrors(t *testing.T) {
	t.Parallel()
	skuID := ids.New[ids.SkuID](uuid.NewV7)
	checkoutID := ids.New[ids.CheckoutID](uuid.NewV7)
	orderID := ids.New[ids.OrderID](uuid.NewV7)
	due := time.Date(2026, 12, 10, 8, 30, 0, 0, time.UTC)

	for status, wantProto := range map[modordering.Status]pb.OrderStatus{
		modordering.StatusPendingPayment: pb.OrderStatus_ORDER_STATUS_PENDING_PAYMENT,
		modordering.StatusPaid:           pb.OrderStatus_ORDER_STATUS_PAID,
	} {
		m := &fakeModule{
			confirmRes: modordering.ConfirmCheckoutResult{
				CheckoutID:   checkoutID,
				Currency:     "TWD",
				PayableTotal: 330,
				Orders: []modordering.CreatedOrder{{
					OrderID: orderID, OrderNo: "O000000000001", StoreID: idfixture.Store(201), Status: status, Currency: "TWD",
					ItemsSubtotal: 250, ShippingFee: 80, PayableAmount: 330, PaymentDueAt: due,
				}},
			},
		}
		h := newTestApp(t, m, &fakeCards{})
		res, err := h.ConfirmCheckout(accessCtx("ConfirmCheckout", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.ConfirmCheckoutRequest{
			IdempotencyKey: "k-1",
			Items: []*pb.CheckoutItemInput{{
				SkuId: skuID.String(), Quantity: 1, ExpectedUnitPrice: &moneypb.Money{CurrencyCode: "TWD", Units: 250},
			}},
			ReceiverName:  "王小明",
			ReceiverPhone: "0912345678",
			Destination: &commonpb.PostalAddress{
				RegionCode: "TW", PostalCode: "106", AdministrativeArea: "63000", Locality: "63000030", AddressLines: []string{"信義路 1 號"},
			},
			StoreSelections: []*pb.CheckoutStoreSelectionInput{{
				StoreId: idfixture.Store(201).String(), ShippingOptionHandle: "10", ExpectedShippingFee: &moneypb.Money{CurrencyCode: "TWD", Units: 80}, BuyerNote: "放門口",
			}},
		}))
		if err != nil {
			t.Fatalf("ConfirmCheckout(%s) err = %v", status, err)
		}
		if res.Msg.GetCheckoutId() != checkoutID.String() || res.Msg.GetOrders()[0].GetStatus() != wantProto ||
			!res.Msg.GetOrders()[0].GetPaymentDueAt().AsTime().Equal(due) {
			t.Fatalf("ConfirmCheckout(%s) = %+v", status, res.Msg)
		}
	}

	reasons := []struct {
		name string
		err  error
		meta string
	}{
		{"CHECKOUT_PRICE_CHANGED", apperr.DeveloperOnly(apperr.KindFailedPrecondition, "price").WithReason(apperr.ReasonCheckoutPriceChanged), ""},
		{"IDEMPOTENCY_KEY_REUSED", apperr.DeveloperOnly(apperr.KindFailedPrecondition, "reused").WithReason(apperr.ReasonIdempotencyKeyReused), ""},
		{"INSUFFICIENT_STOCK", apperr.DeveloperOnly(apperr.KindFailedPrecondition, "stock").WithReason(apperr.ReasonInsufficientStock).WithMetadata("availableQuantity", "2"), "2"},
		{"OUT_OF_STOCK", apperr.DeveloperOnly(apperr.KindFailedPrecondition, "empty").WithReason(apperr.ReasonOutOfStock), ""},
		{"CHECKOUT_CALENDAR_NOT_COVERED", apperr.DeveloperOnly(apperr.KindFailedPrecondition, "cal").WithReason(apperr.ReasonCheckoutCalendarNotCovered), ""},
		{"CHECKOUT_VOUCHER_UNAVAILABLE", apperr.DeveloperOnly(apperr.KindFailedPrecondition, "voucher").WithReason(apperr.ReasonCheckoutVoucherUnavailable), ""},
		{"DESTINATION_NOT_SERVED", apperr.DeveloperOnly(apperr.KindFailedPrecondition, "dest").WithReason(apperr.ReasonDestinationNotServed), ""},
	}
	for _, tc := range reasons {
		h := newTestApp(t, &fakeModule{confirmErr: tc.err}, &fakeCards{})
		_, err := h.ConfirmCheckout(accessCtx("ConfirmCheckout", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.ConfirmCheckoutRequest{
			IdempotencyKey: "k-err",
			Items: []*pb.CheckoutItemInput{{
				SkuId: skuID.String(), Quantity: 1, ExpectedUnitPrice: &moneypb.Money{CurrencyCode: "TWD", Units: 250},
			}},
			ReceiverName:  "王小明",
			ReceiverPhone: "0912345678",
			Destination:   &commonpb.PostalAddress{RegionCode: "TW"},
			StoreSelections: []*pb.CheckoutStoreSelectionInput{{
				StoreId: idfixture.Store(201).String(), ShippingOptionHandle: "10", ExpectedShippingFee: &moneypb.Money{CurrencyCode: "TWD", Units: 80},
			}},
		}))
		code, info := errorInfoOf(t, err)
		if code != connect.CodeFailedPrecondition || info == nil || info.GetReason() != tc.name {
			t.Fatalf("%s: code=%v info=%v", tc.name, code, info)
		}
		if tc.meta != "" && info.GetMetadata()["availableQuantity"] != tc.meta {
			t.Fatalf("%s: metadata=%v", tc.name, info.GetMetadata())
		}
	}
}

func TestCheckoutRejectsUnauthenticatedAndMapsFieldViolations(t *testing.T) {
	t.Parallel()
	skuID := ids.New[ids.SkuID](uuid.NewV7)
	m := &fakeModule{
		previewErr: apperr.DeveloperOnly(apperr.KindInvalidInput, "postal code required").On("destination.postal_code"),
	}
	h := newTestApp(t, m, &fakeCards{})

	if _, err := h.PreviewCheckout(accessCtx("PreviewCheckout", context.Background()), connect.NewRequest(&pb.PreviewCheckoutRequest{})); err == nil || m.previewIn != nil {
		t.Fatalf("expected unauthenticated failure, got %v", err)
	}
	if _, err := h.ConfirmCheckout(accessCtx("ConfirmCheckout", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.ConfirmCheckoutRequest{
		Items: []*pb.CheckoutItemInput{{SkuId: "not-a-uuid"}},
	})); !slices.Equal(fieldViolationPaths(t, err), []string{"items[0].sku_id"}) {
		t.Fatalf("expected items[0].sku_id violation, got %v (%v)", fieldViolationPaths(t, err), err)
	}
	_, err := h.PreviewCheckout(accessCtx("PreviewCheckout", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.PreviewCheckoutRequest{
		Items: []*pb.CheckoutItemInput{{SkuId: skuID.String(), Quantity: 1, ExpectedUnitPrice: &moneypb.Money{CurrencyCode: "TWD", Units: 10}}},
	}))
	if paths := fieldViolationPaths(t, err); !slices.Equal(paths, []string{"destination.postal_code"}) {
		t.Fatalf("expected destination.postal_code violation, got %v (%v)", paths, err)
	}
}

func TestShipOrderResolvesActingStoreWithFulfillCapabilityAndMapsResult(t *testing.T) {
	t.Parallel()
	shipped := time.Date(2026, 12, 21, 1, 0, 0, 0, time.UTC)
	m := &fakeModule{shipRes: modordering.ShipOrderResult{OrderNo: "O1", Status: modordering.StatusShipped, ShippedAt: shipped, CompletionDueAt: shipped.Add(14 * 24 * time.Hour)}}
	acting := &fakeActing{storeID: idfixture.Store(700)}
	h := newTestAppWithActing(t, m, &fakeCards{}, acting)
	resp, err := h.ShipOrder(accessCtx("ShipOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.ShipOrderRequest{OrderNo: "O1", Carrier: pb.Carrier_CARRIER_BLACK_CAT, TrackingNo: "T1", RequestId: shipRequestID}))
	if err != nil {
		t.Fatal(err)
	}
	if acting.asked != seller.CapOrderFulfill || m.shipIn == nil || m.shipIn.StoreID != idfixture.Store(700) || m.shipIn.Carrier != modordering.CarrierBlackCat || m.shipIn.TrackingNo != "T1" {
		t.Fatalf("acting=%v shipIn=%+v", acting.asked, m.shipIn)
	}
	if resp.Msg.GetStatus() != pb.OrderStatus_ORDER_STATUS_SHIPPED || !resp.Msg.GetCompletionDueAt().AsTime().Equal(shipped.Add(14*24*time.Hour)) {
		t.Fatalf("resp = %+v", resp.Msg)
	}
}

func TestShipOrderRejectsWhenActingStoreFailsAndSkipsModule(t *testing.T) {
	t.Parallel()
	m := &fakeModule{}
	h := newTestAppWithActing(t, m, &fakeCards{}, &fakeActing{err: apperr.DeveloperOnly(apperr.KindPermissionDenied, "no")})
	if _, err := h.ShipOrder(accessCtx("ShipOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.ShipOrderRequest{OrderNo: "O1", Carrier: pb.Carrier_CARRIER_BLACK_CAT, TrackingNo: "T1", RequestId: shipRequestID})); err == nil {
		t.Fatal("expected error")
	}
	if m.shipIn != nil {
		t.Fatal("module must not be called")
	}
}

func TestConfirmReceiptUsesCurrentBuyer(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 21, 1, 0, 0, 0, time.UTC)
	m := &fakeModule{receiptRes: modordering.ConfirmReceiptResult{OrderNo: "O1", Status: modordering.StatusShipped, ReceiptConfirmedAt: at, CompletionDueAt: at.Add(7 * 24 * time.Hour)}}
	h := newTestApp(t, m, &fakeCards{})
	resp, err := h.ConfirmReceipt(accessCtx("ConfirmReceipt", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.ConfirmReceiptRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	if m.receiptBuyer != idfixture.Buyer(50) || m.receiptNo != "O1" {
		t.Fatalf("buyer=%s no=%q", m.receiptBuyer, m.receiptNo)
	}
	if !resp.Msg.GetCompletionDueAt().AsTime().Equal(at.Add(7 * 24 * time.Hour)) {
		t.Fatalf("resp = %+v", resp.Msg)
	}
}

func TestEveryDeclaredCarrierMapsToAModuleCarrier(t *testing.T) {
	t.Parallel()
	values := pb.Carrier(0).Descriptor().Values()
	seen := map[modordering.Carrier]bool{}
	for i := range values.Len() {
		n := pb.Carrier(values.Get(i).Number())
		if n == pb.Carrier_CARRIER_UNSPECIFIED {
			if fromCarrier(n).Valid() {
				t.Fatal("UNSPECIFIED must not map to a valid carrier")
			}
			continue
		}
		c := fromCarrier(n)
		if !c.Valid() || seen[c] {
			t.Fatalf("%v maps to %q (valid=%v, duplicate=%v)", n, c, c.Valid(), seen[c])
		}
		seen[c] = true
	}
	if len(seen) != len(modordering.Carriers) {
		t.Fatalf("proto declares %d carriers, module %d", len(seen), len(modordering.Carriers))
	}
}

func TestCancelOrderUsesTheResolvedBuyerAndListsEveryCancelledOrder(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 23, 1, 0, 0, 0, time.UTC)
	m := &fakeModule{cancelRes: modordering.CancelOrderResult{OrderNo: "O1", Status: modordering.StatusCancelled, CancelledAt: at, CancelledOrderNos: []string{"O1", "O2"}}}
	h := newTestApp(t, m, &fakeCards{})
	resp, err := h.CancelOrder(accessCtx("CancelOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.CancelOrderRequest{OrderNo: "O1"}))
	if err != nil {
		t.Fatal(err)
	}
	if m.cancelBuyer != idfixture.Buyer(50) || m.cancelNo != "O1" || !slices.Equal(resp.Msg.GetCancelledOrderNos(), []string{"O1", "O2"}) || resp.Msg.GetStatus() != pb.OrderStatus_ORDER_STATUS_CANCELLED {
		t.Fatalf("buyer=%s no=%q resp=%v", m.cancelBuyer, m.cancelNo, resp.Msg)
	}
}

func TestCancelErrorsKeepTheirReasonAndFieldPath(t *testing.T) {
	t.Parallel()
	m := &fakeModule{cancelErr: apperr.DeveloperOnly(apperr.KindFailedPrecondition, "seller only").WithReason(apperr.ReasonQuoteOrderCancelBySellerOnly)}
	h := newTestApp(t, m, &fakeCards{})
	_, err := h.CancelOrder(accessCtx("CancelOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.CancelOrderRequest{OrderNo: "O1"}))
	code, info := errorInfoOf(t, err)
	if code != connect.CodeFailedPrecondition || info.GetReason() != "QUOTE_ORDER_CANCEL_BY_SELLER_ONLY" {
		t.Fatalf("code=%v info=%v", code, info)
	}
	m.cancelErr = apperr.DeveloperOnly(apperr.KindInvalidInput, "a cancellation reason is required").On("remark").WithReason(apperr.ReasonCancelReasonRequired)
	_, err = h.CancelSellerOrder(accessCtx("CancelSellerOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.CancelSellerOrderRequest{OrderNo: "O1", RequestId: cancelRequestID}))
	code, info = errorInfoOf(t, err)
	if code != connect.CodeInvalidArgument || info.GetReason() != "CANCEL_REASON_REQUIRED" || !slices.Equal(fieldViolationPaths(t, err), []string{"remark"}) {
		t.Fatalf("code=%v info=%v paths=%v", code, info, fieldViolationPaths(t, err))
	}
}

func TestCancelSellerOrderResolvesTheActingStoreWithContractCapability(t *testing.T) {
	t.Parallel()
	m := &fakeModule{cancelRes: modordering.CancelOrderResult{OrderNo: "O1", Status: modordering.StatusCancelled, CancelledAt: time.Date(2026, 12, 23, 1, 0, 0, 0, time.UTC)}}
	acting := &fakeActing{storeID: idfixture.Store(700)}
	h := newTestAppWithActing(t, m, &fakeCards{}, acting)
	if _, err := h.CancelSellerOrder(accessCtx("CancelSellerOrder", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.CancelSellerOrderRequest{OrderNo: "O1", Remark: "缺貨", RequestId: cancelRequestID})); err != nil {
		t.Fatal(err)
	}
	if acting.asked != seller.CapOrderContract || m.sellerCancel == nil || *m.sellerCancel != (modordering.CancelSellerOrderInput{StoreID: idfixture.Store(700), OrderNo: "O1", Remark: "缺貨"}) {
		t.Fatalf("acting=%v in=%+v", acting.asked, m.sellerCancel)
	}
	refused := &fakeModule{}
	denied := newTestAppWithActing(t, refused, &fakeCards{}, &fakeActing{err: apperr.DeveloperOnly(apperr.KindPermissionDenied, "no")})
	if _, err := denied.CancelSellerOrder(accountCtx(idfixture.Account(5)), connect.NewRequest(&pb.CancelSellerOrderRequest{OrderNo: "O1", Remark: "缺貨", RequestId: cancelRequestID})); err == nil {
		t.Fatal("expected error")
	}
	if refused.sellerCancel != nil {
		t.Fatal("module must not be called")
	}
}

func TestARestrictedBuyerSeesTheReasonFromConfirmCheckout(t *testing.T) {
	t.Parallel()
	m := &fakeModule{confirmErr: apperr.DeveloperOnly(apperr.KindPermissionDenied, "restricted").WithReason(apperr.ReasonBuyerRestricted)}
	_, err := newTestApp(t, m, &fakeCards{}).ConfirmCheckout(accessCtx("ConfirmCheckout", accountCtx(idfixture.Account(5))), connect.NewRequest(&pb.ConfirmCheckoutRequest{
		IdempotencyKey: "k-restricted",
		Items: []*pb.CheckoutItemInput{{
			SkuId: uuid.NewV7().String(), Quantity: 1, ExpectedUnitPrice: &moneypb.Money{CurrencyCode: "TWD", Units: 250},
		}},
		ReceiverName:  "王小明",
		ReceiverPhone: "0912345678",
		Destination: &commonpb.PostalAddress{
			RegionCode: "TW", PostalCode: "106", AdministrativeArea: "63000", Locality: "63000030", AddressLines: []string{"信義路 1 號"},
		},
		StoreSelections: []*pb.CheckoutStoreSelectionInput{{
			StoreId: idfixture.Store(201).String(), ShippingOptionHandle: "10", ExpectedShippingFee: &moneypb.Money{CurrencyCode: "TWD", Units: 80},
		}},
	}))
	code, info := errorInfoOf(t, err)
	if code != connect.CodePermissionDenied || info.GetReason() != "BUYER_RESTRICTED" || m.confirmIn == nil {
		t.Fatalf("code=%v info=%v", code, info)
	}
}
