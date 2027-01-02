package cart

import (
	"context"
	"fmt"
	"strconv"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/cart/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/cart/v1/cartv1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Module interface {
	Cart(ctx context.Context, buyerID ids.BuyerID, selected []ids.SkuID) (cart.Cart, error)
	AddItem(ctx context.Context, owner cart.Owner, skuID ids.SkuID, quantity int32) (cart.Cart, error)
	SetItemQuantity(ctx context.Context, owner cart.Owner, skuID ids.SkuID, quantity int32) (cart.Cart, error)
	RemoveItems(ctx context.Context, buyerID ids.BuyerID, skuIDs []ids.SkuID) (cart.Cart, error)
	SetShippingSelection(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID, handle string, selected []ids.SkuID) (cart.Cart, error)
}

type StoreCards interface {
	StoreCards(ctx context.Context, storeIDs []ids.StoreID) ([]seller.StoreCard, error)
}

type App struct {
	m       Module
	callers rpc.Caller
	cards   StoreCards
	images  rpc.Images
}

var _ cartv1connect.CartAppServiceHandler = (*App)(nil)

func NewApp(m Module, callers rpc.Caller, cards StoreCards, images rpc.Images) (*App, error) {
	switch {
	case m == nil:
		return nil, fmt.Errorf("httpapi/cart：需要 cart 模組")
	case cards == nil:
		return nil, fmt.Errorf("httpapi/cart：需要 StoreCards")
	}
	return &App{m: m, callers: callers, cards: cards, images: images}, nil
}

func (h *App) owner(ctx context.Context) (cart.Owner, error) {
	p, err := h.callers.Account(ctx)
	if err != nil {
		return cart.Owner{}, err
	}
	id, err := h.callers.BuyerOf(ctx, p.AccountID)
	if err != nil {
		return cart.Owner{}, err
	}
	return cart.Owner{BuyerID: id, AccountID: p.AccountID}, nil
}

func parseSkuIDs(path string, raw []string) ([]ids.SkuID, error) {
	out := make([]ids.SkuID, len(raw))
	for i, r := range raw {
		id, err := rpc.ParseEntityUUID[ids.SkuID](path+"["+strconv.Itoa(i)+"]", r)
		if err != nil {
			return nil, err
		}
		out[i] = id
	}
	return out, nil
}

func (h *App) GetCart(ctx context.Context, req *connect.Request[pb.GetCartRequest]) (*connect.Response[pb.GetCartResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	selected, err := parseSkuIDs("selected_sku_ids", req.Msg.GetSelectedSkuIds())
	if err != nil {
		return nil, err
	}
	c, err := h.m.Cart(ctx, buyerID, selected)
	if err != nil {
		return nil, err
	}
	out, err := h.toCart(ctx, c)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetCartResponse{Cart: out}), nil
}

func (h *App) AddCartItem(ctx context.Context, req *connect.Request[pb.AddCartItemRequest]) (*connect.Response[pb.AddCartItemResponse], error) {
	o, err := h.owner(ctx)
	if err != nil {
		return nil, err
	}
	sku, err := rpc.ParseEntityUUID[ids.SkuID]("sku_id", req.Msg.GetSkuId())
	if err != nil {
		return nil, err
	}
	c, err := h.m.AddItem(ctx, o, sku, req.Msg.GetQuantity())
	if err != nil {
		return nil, err
	}
	out, err := h.toCart(ctx, c)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.AddCartItemResponse{Cart: out}), nil
}

func (h *App) UpdateCartItemQuantity(ctx context.Context, req *connect.Request[pb.UpdateCartItemQuantityRequest]) (*connect.Response[pb.UpdateCartItemQuantityResponse], error) {
	o, err := h.owner(ctx)
	if err != nil {
		return nil, err
	}
	sku, err := rpc.ParseEntityUUID[ids.SkuID]("sku_id", req.Msg.GetSkuId())
	if err != nil {
		return nil, err
	}
	c, err := h.m.SetItemQuantity(ctx, o, sku, req.Msg.GetQuantity())
	if err != nil {
		return nil, err
	}
	out, err := h.toCart(ctx, c)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.UpdateCartItemQuantityResponse{Cart: out}), nil
}

func (h *App) RemoveCartItems(ctx context.Context, req *connect.Request[pb.RemoveCartItemsRequest]) (*connect.Response[pb.RemoveCartItemsResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	idList, err := parseSkuIDs("sku_ids", req.Msg.GetSkuIds())
	if err != nil {
		return nil, err
	}
	c, err := h.m.RemoveItems(ctx, buyerID, idList)
	if err != nil {
		return nil, err
	}
	out, err := h.toCart(ctx, c)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RemoveCartItemsResponse{Cart: out}), nil
}

func (h *App) SetShippingSelection(ctx context.Context, req *connect.Request[pb.SetShippingSelectionRequest]) (*connect.Response[pb.SetShippingSelectionResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	if req.Msg.GetOptionHandle() == "" {
		return nil, rpc.DeveloperFieldError("option_handle", "option_handle is required")
	}
	selected, err := parseSkuIDs("selected_sku_ids", req.Msg.GetSelectedSkuIds())
	if err != nil {
		return nil, err
	}
	c, err := h.m.SetShippingSelection(ctx, buyerID, storeID, req.Msg.GetOptionHandle(), selected)
	if err != nil {
		return nil, err
	}
	out, err := h.toCart(ctx, c)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.SetShippingSelectionResponse{Cart: out}), nil
}

func (h *App) toCart(ctx context.Context, c cart.Cart) (*pb.Cart, error) {
	var storeIDs []ids.StoreID
	for _, g := range c.Groups {
		storeIDs = append(storeIDs, g.StoreID)
	}
	cards, err := h.storeCards(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	loc := uitext.LocaleFrom(ctx)
	out := &pb.Cart{TotalQuantity: c.TotalQuantity, Groups: make([]*pb.CartStoreGroup, len(c.Groups))}
	if d := c.ShippingDestination; d != nil {
		out.ShippingDestination = &commonpb.PostalAddress{RegionCode: d.RegionCode, AdministrativeArea: d.AdministrativeArea, Locality: d.Locality}
	}
	for i, g := range c.Groups {
		amounts := rpc.NewAmounts(g.Currency)
		group := &pb.CartStoreGroup{Store: cards[g.StoreID], SelectedSubtotal: amounts.Of(g.SelectedSubtotal), Lines: make([]*pb.CartLine, len(g.Lines))}
		if g.ShippingFee != nil {
			group.ShippingFeePreview = toPreview(amounts, *g.ShippingFee)
		}
		if err := amounts.Err(); err != nil {
			return nil, err
		}
		for j, l := range g.Lines {
			line, err := h.toLine(loc, l)
			if err != nil {
				return nil, err
			}
			group.Lines[j] = line
		}
		out.Groups[i] = group
	}
	return out, nil
}

func toPreview(amounts *rpc.Amounts, p cart.ShippingFeePreview) *pb.ShippingFeePreview {
	switch p.State {
	case cart.ShippingFeeAmount:
		out := &pb.ShippingFeePreview{
			Fee: &pb.ShippingFeePreview_Amount{Amount: amounts.Of(p.Fee)}, SelectedOptionHandle: p.SelectedHandle, SelectionChanged: p.SelectionChanged,
		}
		for _, o := range p.Options {
			out.Options = append(out.Options, &pb.ShippingOptionPreview{Handle: o.Handle, Name: o.Name, Amount: amounts.Of(o.Fee)})
		}
		return out
	case cart.ShippingFeeAddressRequired:
		return &pb.ShippingFeePreview{Fee: &pb.ShippingFeePreview_AddressRequired{AddressRequired: true}}
	case cart.ShippingFeeNotServed:
		return &pb.ShippingFeePreview{Fee: &pb.ShippingFeePreview_NotServed{NotServed: true}}
	case cart.ShippingFeeNotConfigured:
	}
	return &pb.ShippingFeePreview{Fee: &pb.ShippingFeePreview_NotConfigured{NotConfigured: true}}
}

func (h *App) toLine(loc uitext.Locale, l cart.LineView) (*pb.CartLine, error) {
	out := &pb.CartLine{SkuId: l.SkuID.String(), Quantity: l.Quantity, AvailableQuantity: l.Purchase.Available, MaxQuantity: l.MaxQuantity}
	if l.MaxQuantityMessage != nil {
		out.MaxQuantityMessage = rpc.LocalizedMessage(*l.MaxQuantityMessage)
	}
	if s := l.Sku; s != nil {
		out.ProductId, out.Title, out.SkuName = s.ProductID.String(), s.ProductTitle, s.SkuName
		amounts := rpc.NewAmounts(s.Currency)
		out.Price, out.CompareAtPrice = amounts.Of(s.Price), amounts.Opt(s.CompareAtPrice)
		if err := amounts.Err(); err != nil {
			return nil, err
		}
		if s.CoverKey != "" {
			if err := rpc.ObjectKey(s.CoverKey); err != nil {
				return nil, err
			}
			out.Image = h.images.Image(s.CoverKey)
		}
	}
	out.Unavailability = unavailability(loc, l.Purchase)
	return out, nil
}

func unavailability(loc uitext.Locale, p catalog.Purchase) *pb.CartLineUnavailability {
	var reason pb.CartLineUnavailableReason
	var m uitext.Message
	switch p.Status {
	case catalog.PurchaseOK:
		return nil
	case catalog.PurchaseOutOfStock:
		reason, m = pb.CartLineUnavailableReason_CART_LINE_UNAVAILABLE_REASON_OUT_OF_STOCK, cart.TextOutOfStock(loc)
	case catalog.PurchaseInsufficientStock:
		reason, m = pb.CartLineUnavailableReason_CART_LINE_UNAVAILABLE_REASON_INSUFFICIENT_STOCK, cart.TextInsufficientStock(loc, p.Available)
	case catalog.PurchaseNotPurchasable:
		reason, m = pb.CartLineUnavailableReason_CART_LINE_UNAVAILABLE_REASON_NOT_PURCHASABLE, cart.TextNotPurchasable(loc)
	default:
		reason, m = pb.CartLineUnavailableReason_CART_LINE_UNAVAILABLE_REASON_NOT_PURCHASABLE, cart.TextNotPurchasable(loc)
	}
	return &pb.CartLineUnavailability{Reason: reason, Message: rpc.LocalizedMessage(m)}
}

func (h *App) storeCards(ctx context.Context, matched []ids.StoreID) (map[ids.StoreID]*commonpb.StoreCard, error) {
	out := make(map[ids.StoreID]*commonpb.StoreCard, len(matched))
	for start := 0; start < len(matched); start += seller.MaxBatchSize {
		end := min(start+seller.MaxBatchSize, len(matched))
		rows, err := h.cards.StoreCards(ctx, matched[start:end])
		if err != nil {
			return nil, fmt.Errorf("httpapi/cart：讀店家卡片：%w", err)
		}
		for _, c := range rows {
			card, err := httpseller.ToStoreCard(h.images, c)
			if err != nil {
				return nil, err
			}
			out[c.StoreID] = card
		}
	}
	return out, nil
}
