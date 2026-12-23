package ordering

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/blocks"
	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1/orderingv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/postal"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
)

type Module interface {
	Reads
	PreviewCheckout(ctx context.Context, in modordering.PreviewCheckoutInput) (modordering.PreviewCheckoutResult, error)
	ConfirmCheckout(ctx context.Context, in modordering.ConfirmCheckoutInput) (modordering.ConfirmCheckoutResult, error)
	ShipOrder(ctx context.Context, in modordering.ShipOrderInput) (modordering.ShipOrderResult, error)
	ConfirmReceipt(ctx context.Context, buyerID int64, orderNo string) (modordering.ConfirmReceiptResult, error)
	CancelOrder(ctx context.Context, buyerID int64, orderNo string) (modordering.CancelOrderResult, error)
	CancelSellerOrder(ctx context.Context, in modordering.CancelSellerOrderInput) (modordering.CancelOrderResult, error)
	OrderRefunds(ctx context.Context, orders []modordering.Order) (map[uuid.UUID][]modordering.OrderRefund, error)
	AfterSales
}

type ReviewStates interface {
	ItemStates(ctx context.Context, buyerID int64, items []review.StateCandidate) (map[uuid.UUID]review.ItemState, error)
}

type ActingStores interface {
	ActingStore(ctx context.Context, accountID int64, c seller.Capability) (seller.Store, error)
}

type StoreCards interface {
	StoreCards(ctx context.Context, storeIDs []int64) ([]seller.StoreCard, error)
}

type App struct {
	m         Module
	buyers    rpc.BuyerLookup
	cards     StoreCards
	stores    ActingStores
	images    rpc.Images
	delegated Delegated
	views     views
	reviews   ReviewStates
	idem      rpc.IdempotencyStore
	log       *slog.Logger

	publishableKey string
}

var _ orderingv1alpha1connect.OrderingAppServiceHandler = (*App)(nil)

func NewApp(m Module, buyers rpc.BuyerLookup, cards StoreCards, stores ActingStores, images rpc.Images,
	displays blocks.BuyerDisplays, products ProductCards, delegated Delegated, reviews ReviewStates, publishableKey string,
	now func() time.Time, idem rpc.IdempotencyStore, log *slog.Logger) (*App, error) {
	switch {
	case m == nil:
		return nil, fmt.Errorf("httpapi/ordering：需要 ordering 模組")
	case buyers == nil:
		return nil, fmt.Errorf("httpapi/ordering：需要 BuyerLookup")
	case cards == nil:
		return nil, fmt.Errorf("httpapi/ordering：需要 StoreCards")
	case stores == nil:
		return nil, fmt.Errorf("httpapi/ordering：需要賣家的店家來源")
	case displays == nil || products == nil || delegated == nil || reviews == nil || now == nil:
		return nil, fmt.Errorf("httpapi/ordering: needs buyer displays, product cards, delegation, reviews and a clock")
	case idem == nil || log == nil:
		return nil, fmt.Errorf("httpapi/ordering: ShipOrder needs idempotency and a logger")
	}
	return &App{
		m: m, buyers: buyers, cards: cards, stores: stores, images: images, delegated: delegated,
		views:   views{images: images, products: products, buyers: displays, cards: cards, now: now},
		reviews: reviews, idem: idem, log: log, publishableKey: publishableKey,
	}, nil
}

var (
	previewPaths = postal.Merge(rpc.FieldPaths{
		"items":                                     "items",
		"items[].sku_id":                            "items[].sku_id",
		"items[].quantity":                          "items[].quantity",
		"items[].expected_unit_price":               "items[].expected_unit_price",
		"store_selections":                          "store_selections",
		"store_selections[].store_id":               "store_selections[].store_id",
		"store_selections[].shipping_option_handle": "store_selections[].shipping_option_handle",
		"voucher_id":                                "voucher_id",
	}, postal.Paths("destination", "destination"))

	confirmPaths = postal.Merge(rpc.FieldPaths{
		"idempotency_key":             "idempotency_key",
		"items":                       "items",
		"items[].sku_id":              "items[].sku_id",
		"items[].quantity":            "items[].quantity",
		"items[].expected_unit_price": "items[].expected_unit_price",
		"receiver_name":               "receiver_name",
		"receiver_phone":              "receiver_phone",
		"store_selections":            "store_selections",
		"store_selections[].store_id": "store_selections[].store_id",
		"store_selections[].shipping_option_handle": "store_selections[].shipping_option_handle",
		"store_selections[].expected_shipping_fee":  "store_selections[].expected_shipping_fee",
		"store_selections[].buyer_note":             "store_selections[].buyer_note",
		"voucher_id":                                "voucher_id",
	}, postal.Paths("destination", "destination"))
)

func (h *App) owner(ctx context.Context) (modordering.Owner, error) {
	p, err := rpc.RequireAccount(ctx)
	if err != nil {
		return modordering.Owner{}, err
	}
	id, err := h.buyers.CurrentBuyerID(ctx, p.ID)
	if err != nil {
		return modordering.Owner{}, rpc.BuyerInvariant(p.ID, err)
	}
	return modordering.Owner{BuyerID: id, AccountID: p.ID}, nil
}

func (h *App) PreviewCheckout(ctx context.Context, req *connect.Request[pb.PreviewCheckoutRequest]) (*connect.Response[pb.PreviewCheckoutResponse], error) {
	o, err := h.owner(ctx)
	if err != nil {
		return nil, err
	}
	in, err := buildPreviewInput(o, req.Msg)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, previewPaths)
	}
	res, err := h.m.PreviewCheckout(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, previewPaths)
	}
	out, err := h.toPreviewResponse(ctx, res)
	if err != nil {
		return nil, err
	}
	out.PaymentPublishableKey = h.publishableKey
	return connect.NewResponse(out), nil
}

func (h *App) ConfirmCheckout(ctx context.Context, req *connect.Request[pb.ConfirmCheckoutRequest]) (*connect.Response[pb.ConfirmCheckoutResponse], error) {
	o, err := h.owner(ctx)
	if err != nil {
		return nil, err
	}
	in, err := buildConfirmInput(o, req.Msg)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, confirmPaths)
	}
	res, err := h.m.ConfirmCheckout(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, confirmPaths)
	}
	out, err := toConfirmResponse(res)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

var (
	shipPaths = rpc.FieldPaths{
		"order_no":     "order_no",
		"carrier":      "carrier",
		"carrier_name": "carrier_name",
		"tracking_no":  "tracking_no",
	}
	receiptPaths      = rpc.FieldPaths{"order_no": "order_no"}
	cancelPaths       = rpc.FieldPaths{"order_no": "order_no"}
	cancelSellerPaths = rpc.FieldPaths{"order_no": "order_no", "remark": "remark"}
)

func (h *App) ShipOrder(ctx context.Context, req *connect.Request[pb.ShipOrderRequest]) (*connect.Response[pb.ShipOrderResponse], error) {
	msg := req.Msg
	in := modordering.ShipOrderInput{
		OrderNo:     msg.GetOrderNo(),
		Carrier:     fromCarrier(msg.GetCarrier()),
		CarrierName: msg.GetCarrierName(),
		TrackingNo:  msg.GetTrackingNo(),
	}
	if c, err := httpdelegation.CallerFrom(ctx); err == nil {
		return h.shipDelegated(ctx, c, msg, in)
	}
	p, err := rpc.RequireAccount(ctx)
	if err != nil {
		return nil, err
	}
	requestID, err := httpdelegation.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	hash, err := rpc.RequestHash(msg)
	if err != nil {
		return nil, err
	}
	st, err := h.stores.ActingStore(ctx, p.ID, seller.CapOrderFulfill)
	if err != nil {
		return nil, err
	}
	in.StoreID = st.StoreID
	key := idempotency.Key{StoreID: st.StoreID, Method: orderingv1alpha1connect.OrderingAppServiceShipOrderProcedure, RequestID: requestID}
	out, _, err := rpc.Idempotent(ctx, h.idem, key, hash, newShipOrderResponse, func(ctx context.Context) (*pb.ShipOrderResponse, error) {
		return h.ship(ctx, in)
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) shipDelegated(ctx context.Context, c moddelegation.DelegatedCaller, msg *pb.ShipOrderRequest, in modordering.ShipOrderInput) (*connect.Response[pb.ShipOrderResponse], error) {
	requestID, err := httpdelegation.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	orderNo, err := parseOrderNo(msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	out, err := httpdelegation.IdempotentWrite(ctx, h.delegated, h.idem, h.log, c,
		httpdelegation.Write[*pb.ShipOrderResponse]{
			Procedure: orderingv1alpha1connect.OrderingAppServiceShipOrderProcedure, Request: msg, New: newShipOrderResponse,
			Audit: moddelegation.DelegatedWrite{
				RequestID: requestID, ResourceID: orderNo, ResourceName: orderNo,
				PayloadHash: moddelegation.DelegatedPayloadHash(moddelegation.AuditOrderShip, in.OrderNo, in.Carrier, in.CarrierName, in.TrackingNo),
			},
		},
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (*pb.ShipOrderResponse, error) {
			in.StoreID, in.Actor = st.StoreID, actor
			return h.ship(ctx, in)
		},
		func(_ context.Context, res *pb.ShipOrderResponse, _ moddelegation.DelegatedWriteResult) (*pb.ShipOrderResponse, error) {
			return res, nil
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func newShipOrderResponse() *pb.ShipOrderResponse { return &pb.ShipOrderResponse{} }

func (h *App) ship(ctx context.Context, in modordering.ShipOrderInput) (*pb.ShipOrderResponse, error) {
	res, err := h.m.ShipOrder(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, shipPaths)
	}
	return &pb.ShipOrderResponse{
		OrderNo:         res.OrderNo,
		Status:          toOrderStatus(res.Status),
		ShippedAt:       timestamppb.New(res.ShippedAt),
		CompletionDueAt: timestamppb.New(res.CompletionDueAt),
	}, nil
}

func (h *App) ConfirmReceipt(ctx context.Context, req *connect.Request[pb.ConfirmReceiptRequest]) (*connect.Response[pb.ConfirmReceiptResponse], error) {
	o, err := h.owner(ctx)
	if err != nil {
		return nil, err
	}
	res, err := h.m.ConfirmReceipt(ctx, o.BuyerID, req.Msg.GetOrderNo())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, receiptPaths)
	}
	return connect.NewResponse(&pb.ConfirmReceiptResponse{
		OrderNo:            res.OrderNo,
		Status:             toOrderStatus(res.Status),
		ReceiptConfirmedAt: timestamppb.New(res.ReceiptConfirmedAt),
		CompletionDueAt:    timestamppb.New(res.CompletionDueAt),
	}), nil
}

func (h *App) CancelOrder(ctx context.Context, req *connect.Request[pb.CancelOrderRequest]) (*connect.Response[pb.CancelOrderResponse], error) {
	o, err := h.owner(ctx)
	if err != nil {
		return nil, err
	}
	res, err := h.m.CancelOrder(ctx, o.BuyerID, req.Msg.GetOrderNo())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, cancelPaths)
	}
	return connect.NewResponse(&pb.CancelOrderResponse{
		OrderNo:           res.OrderNo,
		Status:            toOrderStatus(res.Status),
		CancelledOrderNos: res.CancelledOrderNos,
		CancelledAt:       timestamppb.New(res.CancelledAt),
	}), nil
}

func (h *App) CancelSellerOrder(ctx context.Context, req *connect.Request[pb.CancelSellerOrderRequest]) (*connect.Response[pb.CancelSellerOrderResponse], error) {
	msg := req.Msg
	in := modordering.CancelSellerOrderInput{OrderNo: msg.GetOrderNo(), Remark: msg.GetRemark()}
	if c, err := httpdelegation.CallerFrom(ctx); err == nil {
		return h.cancelDelegated(ctx, c, msg, in)
	}
	p, err := rpc.RequireAccount(ctx)
	if err != nil {
		return nil, err
	}
	requestID, err := httpdelegation.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	hash, err := rpc.RequestHash(msg)
	if err != nil {
		return nil, err
	}
	st, err := h.stores.ActingStore(ctx, p.ID, seller.CapOrderContract)
	if err != nil {
		return nil, err
	}
	in.StoreID = st.StoreID
	key := idempotency.Key{StoreID: st.StoreID, Method: orderingv1alpha1connect.OrderingAppServiceCancelSellerOrderProcedure, RequestID: requestID}
	out, _, err := rpc.Idempotent(ctx, h.idem, key, hash, newCancelSellerOrderResponse, func(ctx context.Context) (*pb.CancelSellerOrderResponse, error) {
		return h.cancelSeller(ctx, in)
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) cancelDelegated(ctx context.Context, c moddelegation.DelegatedCaller, msg *pb.CancelSellerOrderRequest, in modordering.CancelSellerOrderInput) (*connect.Response[pb.CancelSellerOrderResponse], error) {
	requestID, err := httpdelegation.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	orderNo, err := parseOrderNo(msg.GetOrderNo())
	if err != nil {
		return nil, err
	}
	out, err := httpdelegation.IdempotentWrite(ctx, h.delegated, h.idem, h.log, c,
		httpdelegation.Write[*pb.CancelSellerOrderResponse]{
			Procedure: orderingv1alpha1connect.OrderingAppServiceCancelSellerOrderProcedure, Request: msg, New: newCancelSellerOrderResponse,
			Audit: moddelegation.DelegatedWrite{
				RequestID: requestID, ResourceID: orderNo, ResourceName: orderNo,
				PayloadHash: moddelegation.DelegatedPayloadHash(moddelegation.AuditOrderCancel, in.OrderNo, in.Remark),
			},
		},
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (*pb.CancelSellerOrderResponse, error) {
			in.StoreID, in.Actor = st.StoreID, actor
			return h.cancelSeller(ctx, in)
		},
		func(_ context.Context, res *pb.CancelSellerOrderResponse, _ moddelegation.DelegatedWriteResult) (*pb.CancelSellerOrderResponse, error) {
			return res, nil
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func newCancelSellerOrderResponse() *pb.CancelSellerOrderResponse {
	return &pb.CancelSellerOrderResponse{}
}

func (h *App) cancelSeller(ctx context.Context, in modordering.CancelSellerOrderInput) (*pb.CancelSellerOrderResponse, error) {
	res, err := h.m.CancelSellerOrder(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, cancelSellerPaths)
	}
	return &pb.CancelSellerOrderResponse{
		OrderNo:     res.OrderNo,
		Status:      toOrderStatus(res.Status),
		CancelledAt: timestamppb.New(res.CancelledAt),
	}, nil
}

func buildPreviewInput(o modordering.Owner, msg *pb.PreviewCheckoutRequest) (modordering.PreviewCheckoutInput, error) {
	items, err := parseCheckoutItems(msg.GetItems())
	if err != nil {
		return modordering.PreviewCheckoutInput{}, err
	}
	sels := make([]modordering.PreviewStoreSelection, len(msg.GetStoreSelections()))
	for i, sel := range msg.GetStoreSelections() {
		storeID, err := rpc.ParseID(fmt.Sprintf("store_selections[%d].store_id", i), sel.GetStoreId())
		if err != nil {
			return modordering.PreviewCheckoutInput{}, err
		}
		sels[i] = modordering.PreviewStoreSelection{
			StoreID:              storeID,
			ShippingOptionHandle: sel.GetShippingOptionHandle(),
		}
	}
	voucherID, err := parseOptionalUUID("voucher_id", msg.GetVoucherId())
	if err != nil {
		return modordering.PreviewCheckoutInput{}, err
	}
	return modordering.PreviewCheckoutInput{
		Owner:           o,
		Items:           items,
		Destination:     postal.FromProto(msg.GetDestination()),
		StoreSelections: sels,
		VoucherID:       voucherID,
	}, nil
}

func buildConfirmInput(o modordering.Owner, msg *pb.ConfirmCheckoutRequest) (modordering.ConfirmCheckoutInput, error) {
	items, err := parseCheckoutItems(msg.GetItems())
	if err != nil {
		return modordering.ConfirmCheckoutInput{}, err
	}
	sels := make([]modordering.ConfirmStoreSelection, len(msg.GetStoreSelections()))
	for i, sel := range msg.GetStoreSelections() {
		at := fmt.Sprintf("store_selections[%d]", i)
		storeID, err := rpc.ParseID(at+".store_id", sel.GetStoreId())
		if err != nil {
			return modordering.ConfirmCheckoutInput{}, err
		}
		currency, fee, err := rpc.ParseMoney(at+".expected_shipping_fee", sel.GetExpectedShippingFee())
		if err != nil {
			return modordering.ConfirmCheckoutInput{}, err
		}
		sels[i] = modordering.ConfirmStoreSelection{
			StoreID:                  storeID,
			ShippingOptionHandle:     sel.GetShippingOptionHandle(),
			ExpectedShippingFee:      fee,
			ExpectedShippingCurrency: currency,
			BuyerNote:                sel.GetBuyerNote(),
		}
	}
	voucherID, err := parseOptionalUUID("voucher_id", msg.GetVoucherId())
	if err != nil {
		return modordering.ConfirmCheckoutInput{}, err
	}
	return modordering.ConfirmCheckoutInput{
		Owner:           o,
		IdempotencyKey:  msg.GetIdempotencyKey(),
		Items:           items,
		ReceiverName:    msg.GetReceiverName(),
		ReceiverPhone:   msg.GetReceiverPhone(),
		Destination:     postal.FromProto(msg.GetDestination()),
		StoreSelections: sels,
		VoucherID:       voucherID,
	}, nil
}

func parseCheckoutItems(raw []*pb.CheckoutItemInput) ([]modordering.CheckoutItemInput, error) {
	items := make([]modordering.CheckoutItemInput, len(raw))
	for i, it := range raw {
		at := fmt.Sprintf("items[%d]", i)
		skuID, err := rpc.ParseUUID(at+".sku_id", it.GetSkuId())
		if err != nil {
			return nil, err
		}
		currency, price, err := rpc.ParseMoney(at+".expected_unit_price", it.GetExpectedUnitPrice())
		if err != nil {
			return nil, err
		}
		items[i] = modordering.CheckoutItemInput{
			SkuID:             skuID,
			Quantity:          it.GetQuantity(),
			ExpectedUnitPrice: price,
			ExpectedCurrency:  currency,
		}
	}
	return items, nil
}

func parseOptionalUUID(path, raw string) (*uuid.UUID, error) {
	if raw == "" {
		return nil, nil
	}
	id, err := rpc.ParseUUID(path, raw)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func (h *App) toPreviewResponse(ctx context.Context, res modordering.PreviewCheckoutResult) (*pb.PreviewCheckoutResponse, error) {
	storeIDs := make([]int64, len(res.Stores))
	for i, s := range res.Stores {
		storeIDs[i] = s.StoreID
	}
	cards, err := storeCards(ctx, h.cards, h.images, storeIDs)
	if err != nil {
		return nil, err
	}
	totals := rpc.NewAmounts(res.Currency)
	stores := make([]*pb.CheckoutStorePreview, len(res.Stores))
	for i, st := range res.Stores {
		amounts := rpc.NewAmounts(st.Currency)
		items := make([]*pb.CheckoutItemPreview, len(st.Items))
		for j, it := range st.Items {
			var img *commonpb.Image
			if it.CoverKey != "" {
				if err := rpc.ObjectKey(it.CoverKey); err != nil {
					return nil, err
				}
				img = h.images.Image(it.CoverKey)
			}
			items[j] = &pb.CheckoutItemPreview{
				SkuId:        it.SkuID.String(),
				ProductId:    it.ProductID.String(),
				ProductTitle: it.ProductTitle,
				SkuName:      it.SkuName,
				Image:        img,
				Quantity:     it.Quantity,
				UnitPrice:    amounts.Of(it.UnitPrice),
				LineTotal:    amounts.Of(it.LineTotal),
			}
		}
		opts := make([]*pb.CheckoutShippingOption, len(st.ShippingOptions))
		for j, o := range st.ShippingOptions {
			opts[j] = &pb.CheckoutShippingOption{
				Handle:         o.Handle,
				Name:           o.Name,
				Combined:       o.Combined,
				Amount:         amounts.Of(o.Fee),
				TransitDaysMin: o.TransitDaysMin,
				TransitDaysMax: o.TransitDaysMax,
			}
		}
		if err := amounts.Err(); err != nil {
			return nil, err
		}
		stores[i] = &pb.CheckoutStorePreview{
			Store:                        cards[st.StoreID],
			Items:                        items,
			ItemsSubtotal:                amounts.Of(st.ItemsSubtotal),
			ShippingOptions:              opts,
			SelectedShippingOptionHandle: st.SelectedShippingOptionHandle,
			ShippingFee:                  amounts.Of(st.ShippingFee),
			DiscountAmount:               amounts.Of(st.DiscountAmount),
			PayableAmount:                amounts.Of(st.PayableAmount),
			HandlingDays:                 st.HandlingDays,
		}
		if err := amounts.Err(); err != nil {
			return nil, err
		}
	}
	out := &pb.PreviewCheckoutResponse{
		Stores:           stores,
		ItemsSubtotal:    totals.Of(res.ItemsSubtotal),
		ShippingFeeTotal: totals.Of(res.ShippingFeeTotal),
		DiscountTotal:    totals.Of(res.DiscountTotal),
		PayableTotal:     totals.Of(res.PayableTotal),
	}
	if err := totals.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func toConfirmResponse(res modordering.ConfirmCheckoutResult) (*pb.ConfirmCheckoutResponse, error) {
	totals := rpc.NewAmounts(res.Currency)
	orders := make([]*pb.CheckoutCreatedOrder, len(res.Orders))
	for i, o := range res.Orders {
		amounts := rpc.NewAmounts(o.Currency)
		orders[i] = &pb.CheckoutCreatedOrder{
			OrderId:        o.OrderID.String(),
			OrderNo:        o.OrderNo,
			StoreId:        strconv.FormatInt(o.StoreID, 10),
			Status:         toOrderStatus(o.Status),
			ItemsSubtotal:  amounts.Of(o.ItemsSubtotal),
			ShippingFee:    amounts.Of(o.ShippingFee),
			DiscountAmount: amounts.Of(o.DiscountAmount),
			PayableAmount:  amounts.Of(o.PayableAmount),
			PaymentDueAt:   timestamppb.New(o.PaymentDueAt),
		}
		if err := amounts.Err(); err != nil {
			return nil, err
		}
	}
	out := &pb.ConfirmCheckoutResponse{
		CheckoutId:   res.CheckoutID.String(),
		Orders:       orders,
		PayableTotal: totals.Of(res.PayableTotal),
	}
	if err := totals.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

var carriers = map[pb.Carrier]modordering.Carrier{
	pb.Carrier_CARRIER_BLACK_CAT:          modordering.CarrierBlackCat,
	pb.Carrier_CARRIER_HSINCHU_LOGISTICS:  modordering.CarrierHsinchuLogistics,
	pb.Carrier_CARRIER_CHUNGHWA_POST:      modordering.CarrierChunghwaPost,
	pb.Carrier_CARRIER_KERRY_TJ_LOGISTICS: modordering.CarrierKerryTJLogistics,
	pb.Carrier_CARRIER_ECAN:               modordering.CarrierEcan,
	pb.Carrier_CARRIER_SEVEN_ELEVEN:       modordering.CarrierSevenEleven,
	pb.Carrier_CARRIER_FAMILY_MART:        modordering.CarrierFamilyMart,
	pb.Carrier_CARRIER_HILIFE:             modordering.CarrierHiLife,
	pb.Carrier_CARRIER_OK_MART:            modordering.CarrierOKMart,
	pb.Carrier_CARRIER_OTHER:              modordering.CarrierOther,
}

func fromCarrier(c pb.Carrier) modordering.Carrier { return carriers[c] }

func toOrderStatus(s modordering.Status) pb.OrderStatus {
	switch s {
	case modordering.StatusPendingPayment:
		return pb.OrderStatus_ORDER_STATUS_PENDING_PAYMENT
	case modordering.StatusPaid:
		return pb.OrderStatus_ORDER_STATUS_PAID
	case modordering.StatusShipped:
		return pb.OrderStatus_ORDER_STATUS_SHIPPED
	case modordering.StatusCompleted:
		return pb.OrderStatus_ORDER_STATUS_COMPLETED
	case modordering.StatusCancelled:
		return pb.OrderStatus_ORDER_STATUS_CANCELLED
	default:
		return pb.OrderStatus_ORDER_STATUS_UNSPECIFIED
	}
}

func storeCards(ctx context.Context, source StoreCards, images rpc.Images, ids []int64) (map[int64]*commonpb.StoreCard, error) {
	out := make(map[int64]*commonpb.StoreCard, len(ids))
	for start := 0; start < len(ids); start += seller.MaxBatchSize {
		end := min(start+seller.MaxBatchSize, len(ids))
		rows, err := source.StoreCards(ctx, ids[start:end])
		if err != nil {
			return nil, fmt.Errorf("httpapi/ordering：讀店家卡片：%w", err)
		}
		for _, c := range rows {
			card, err := httpseller.ToStoreCard(images, c)
			if err != nil {
				return nil, err
			}
			out[c.StoreID] = card
		}
	}
	return out, nil
}
