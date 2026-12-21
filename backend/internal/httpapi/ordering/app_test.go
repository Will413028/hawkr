package ordering

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type fakeModule struct {
	previewIn  *modordering.PreviewCheckoutInput
	previewRes modordering.PreviewCheckoutResult
	previewErr error
	confirmIn  *modordering.ConfirmCheckoutInput
	confirmRes modordering.ConfirmCheckoutResult
	confirmErr error
}

func (m *fakeModule) PreviewCheckout(_ context.Context, in modordering.PreviewCheckoutInput) (modordering.PreviewCheckoutResult, error) {
	m.previewIn = &in
	return m.previewRes, m.previewErr
}

func (m *fakeModule) ConfirmCheckout(_ context.Context, in modordering.ConfirmCheckoutInput) (modordering.ConfirmCheckoutResult, error) {
	m.confirmIn = &in
	return m.confirmRes, m.confirmErr
}

type fakeBuyers map[int64]int64

func (b fakeBuyers) CurrentBuyerID(_ context.Context, accountID int64) (int64, error) {
	id, ok := b[accountID]
	if !ok {
		return 0, errors.New("no buyer")
	}
	return id, nil
}

type fakeCards struct {
	cards []seller.StoreCard
	asked [][]int64
}

func (c *fakeCards) StoreCards(_ context.Context, ids []int64) ([]seller.StoreCard, error) {
	c.asked = append(c.asked, ids)
	var out []seller.StoreCard
	for _, card := range c.cards {
		if slices.Contains(ids, card.StoreID) {
			out = append(out, card)
		}
	}
	return out, nil
}

func accountCtx(id int64) context.Context {
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, ID: id})
	return uitext.WithLocale(ctx, uitext.ZhTW)
}

func newTestApp(t *testing.T, m *fakeModule, cards *fakeCards) *App {
	t.Helper()
	images, err := rpc.NewImages("https://img.example")
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewApp(m, fakeBuyers{5: 50}, cards, images)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func errorInfoOf(t *testing.T, err error) (connect.Code, *errdetails.ErrorInfo) {
	t.Helper()
	ce := rpc.ConnectError(accountCtx(5), err)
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
	ce := rpc.ConnectError(accountCtx(5), err)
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
}

func TestProtoIdempotencyLevels(t *testing.T) {
	t.Parallel()
	want := map[protoreflect.Name]descriptorpb.MethodOptions_IdempotencyLevel{
		"PreviewCheckout": descriptorpb.MethodOptions_IDEMPOTENCY_UNKNOWN,
		"ConfirmCheckout": descriptorpb.MethodOptions_IDEMPOTENT,
	}
	methods := pb.File_hawkr_ordering_v1alpha1_ordering_proto.Services().ByName("OrderingAppService").Methods()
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
	skuID := uuid.NewV7()
	prodID := uuid.NewV7()
	voucherID := uuid.NewV7()
	storeName := "好店"
	m := &fakeModule{
		previewRes: modordering.PreviewCheckoutResult{
			Currency: "TWD",
			Stores: []modordering.CheckoutStorePreview{{
				StoreID:  201,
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
	cards := &fakeCards{cards: []seller.StoreCard{{StoreID: 201, StoreCode: 2010, Name: &storeName, Status: seller.CardOpen}}}
	h := newTestApp(t, m, cards)

	res, err := h.PreviewCheckout(accountCtx(5), connect.NewRequest(&pb.PreviewCheckoutRequest{
		Items: []*pb.CheckoutItemInput{{
			SkuId:             skuID.String(),
			Quantity:          2,
			ExpectedUnitPrice: &moneypb.Money{CurrencyCode: "TWD", Units: 250},
		}},
		Destination: &commonpb.PostalAddress{
			RegionCode: "TW", PostalCode: "106", AdministrativeArea: "63000", Locality: "63000030", AddressLines: []string{"信義路 1 號"},
		},
		StoreSelections: []*pb.PreviewCheckoutStoreSelection{{StoreId: "201", ShippingOptionHandle: "10"}},
		VoucherId:       voucherID.String(),
	}))
	if err != nil {
		t.Fatalf("PreviewCheckout() error = %v", err)
	}
	if m.previewIn == nil || m.previewIn.Owner != (modordering.Owner{BuyerID: 50, AccountID: 5}) || *m.previewIn.VoucherID != voucherID {
		t.Fatalf("unexpected preview input: %+v", m.previewIn)
	}
	if len(res.Msg.GetStores()) != 1 || res.Msg.GetStores()[0].GetStore().GetId() != "201" ||
		res.Msg.GetStores()[0].GetItems()[0].GetImage().GetUriTemplate() == "" ||
		res.Msg.GetPayableTotal().GetUnits() != 530 {
		t.Fatalf("unexpected preview response: %+v", res.Msg)
	}
}

func TestConfirmCheckoutMapsOrdersStatusesAndErrors(t *testing.T) {
	t.Parallel()
	skuID := uuid.NewV7()
	checkoutID := uuid.NewV7()
	orderID := uuid.NewV7()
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
					OrderID: orderID, OrderNo: "O000000000001", StoreID: 201, Status: status, Currency: "TWD",
					ItemsSubtotal: 250, ShippingFee: 80, PayableAmount: 330, PaymentDueAt: due,
				}},
			},
		}
		h := newTestApp(t, m, &fakeCards{})
		res, err := h.ConfirmCheckout(accountCtx(5), connect.NewRequest(&pb.ConfirmCheckoutRequest{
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
				StoreId: "201", ShippingOptionHandle: "10", ExpectedShippingFee: &moneypb.Money{CurrencyCode: "TWD", Units: 80}, BuyerNote: "放門口",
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
		{"CHECKOUT_PRICE_CHANGED", apperr.FailedPrecondition("price").WithReason(apperr.ReasonCheckoutPriceChanged), ""},
		{"IDEMPOTENCY_KEY_REUSED", apperr.FailedPrecondition("reused").WithReason(apperr.ReasonIdempotencyKeyReused), ""},
		{"INSUFFICIENT_STOCK", apperr.FailedPrecondition("stock").WithReason(apperr.ReasonInsufficientStock).WithMetadata("availableQuantity", "2"), "2"},
		{"OUT_OF_STOCK", apperr.FailedPrecondition("empty").WithReason(apperr.ReasonOutOfStock), ""},
		{"CHECKOUT_CALENDAR_NOT_COVERED", apperr.FailedPrecondition("cal").WithReason(apperr.ReasonCheckoutCalendarNotCovered), ""},
		{"CHECKOUT_VOUCHER_UNAVAILABLE", apperr.FailedPrecondition("voucher").WithReason(apperr.ReasonCheckoutVoucherUnavailable), ""},
		{"DESTINATION_NOT_SERVED", apperr.FailedPrecondition("dest").WithReason(apperr.ReasonDestinationNotServed), ""},
	}
	for _, tc := range reasons {
		h := newTestApp(t, &fakeModule{confirmErr: tc.err}, &fakeCards{})
		_, err := h.ConfirmCheckout(accountCtx(5), connect.NewRequest(&pb.ConfirmCheckoutRequest{
			IdempotencyKey: "k-err",
			Items: []*pb.CheckoutItemInput{{
				SkuId: skuID.String(), Quantity: 1, ExpectedUnitPrice: &moneypb.Money{CurrencyCode: "TWD", Units: 250},
			}},
			ReceiverName:  "王小明",
			ReceiverPhone: "0912345678",
			Destination:   &commonpb.PostalAddress{RegionCode: "TW"},
			StoreSelections: []*pb.CheckoutStoreSelectionInput{{
				StoreId: "201", ShippingOptionHandle: "10", ExpectedShippingFee: &moneypb.Money{CurrencyCode: "TWD", Units: 80},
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
	skuID := uuid.NewV7()
	m := &fakeModule{
		previewErr: apperr.InvalidInputOn([]string{"destination.postal_code"}, "postal code required"),
	}
	h := newTestApp(t, m, &fakeCards{})

	if _, err := h.PreviewCheckout(context.Background(), connect.NewRequest(&pb.PreviewCheckoutRequest{})); err == nil || m.previewIn != nil {
		t.Fatalf("expected unauthenticated failure, got %v", err)
	}
	if _, err := h.ConfirmCheckout(accountCtx(5), connect.NewRequest(&pb.ConfirmCheckoutRequest{
		Items: []*pb.CheckoutItemInput{{SkuId: "not-a-uuid"}},
	})); !slices.Equal(fieldViolationPaths(t, err), []string{"items[0].sku_id"}) {
		t.Fatalf("expected items[0].sku_id violation, got %v (%v)", fieldViolationPaths(t, err), err)
	}
	_, err := h.PreviewCheckout(accountCtx(5), connect.NewRequest(&pb.PreviewCheckoutRequest{
		Items: []*pb.CheckoutItemInput{{SkuId: skuID.String(), Quantity: 1, ExpectedUnitPrice: &moneypb.Money{CurrencyCode: "TWD", Units: 10}}},
	}))
	if paths := fieldViolationPaths(t, err); !slices.Equal(paths, []string{"destination.postal_code"}) {
		t.Fatalf("expected destination.postal_code violation, got %v (%v)", paths, err)
	}
}
