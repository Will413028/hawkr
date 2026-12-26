//go:build integration

package characterization

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	moneypb "google.golang.org/genproto/googleapis/type/money"

	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	buyerpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1alpha1/buyerv1alpha1connect"
	cartpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/cart/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/cart/v1alpha1/cartv1alpha1connect"
	catalogpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1/catalogv1alpha1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
)

type connectDriver struct {
	image    func(ch.Caller) string
	carts    map[ch.Caller]cartv1alpha1connect.CartAppServiceClient
	buyers   map[ch.Caller]buyerv1alpha1connect.BuyerAppServiceClient
	sellers  map[ch.Caller]catalogv1alpha1connect.SellerCatalogAppServiceClient
	public   catalogv1alpha1connect.CatalogPublicServiceClient
	stores   map[ch.Caller]string
	category string
}

var _ Driver = (*connectDriver)(nil)

func newConnectDriver(httpClient *http.Client, base string, tokens, stores map[ch.Caller]string) *connectDriver {
	d := &connectDriver{
		carts:   map[ch.Caller]cartv1alpha1connect.CartAppServiceClient{},
		buyers:  map[ch.Caller]buyerv1alpha1connect.BuyerAppServiceClient{},
		sellers: map[ch.Caller]catalogv1alpha1connect.SellerCatalogAppServiceClient{},
		stores:  stores,
	}
	for _, c := range []ch.Caller{ch.Anonymous, ch.Buyer, ch.Buyer2, ch.Seller, ch.Seller2} {
		token := tokens[c]
		auth := connect.WithInterceptors(connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
			return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
				if token != "" {
					req.Header().Set("Authorization", "Bearer "+token)
				}
				return next(ctx, req)
			}
		}))
		d.carts[c] = cartv1alpha1connect.NewCartAppServiceClient(httpClient, base, auth)
		d.buyers[c] = buyerv1alpha1connect.NewBuyerAppServiceClient(httpClient, base, auth)
		d.sellers[c] = catalogv1alpha1connect.NewSellerCatalogAppServiceClient(httpClient, base, auth)
	}
	d.public = catalogv1alpha1connect.NewCatalogPublicServiceClient(httpClient, base)
	return d
}

func (d *connectDriver) leafCategory(ctx context.Context) (string, error) {
	if d.category != "" {
		return d.category, nil
	}
	res, err := d.public.ListCategories(ctx, connect.NewRequest(&catalogpb.ListCategoriesRequest{}))
	if err != nil {
		return "", err
	}
	var walk func(nodes []*catalogpb.Category) string
	walk = func(nodes []*catalogpb.Category) string {
		for _, n := range nodes {
			if len(n.GetChildren()) == 0 {
				return n.GetId()
			}
			if id := walk(n.GetChildren()); id != "" {
				return id
			}
		}
		return ""
	}
	d.category = walk(res.Msg.GetCategories())
	if d.category == "" {
		return "", errors.New("沒有可掛商品的分類")
	}
	return d.category, nil
}

func (d *connectDriver) Listed(ctx context.Context, seller ch.Caller, price int64, stock int32) (Sku, error) {
	cat, err := d.leafCategory(ctx)
	if err != nil {
		return Sku{}, err
	}
	title := ch.Nonce() + " 購物車商品"
	created, err := d.sellers[seller].CreateProduct(ctx, connect.NewRequest(&catalogpb.CreateProductRequest{
		RequestId: uuid.NewV4().String(),
		Product: &catalogpb.ProductInput{
			Title: title, CategoryId: cat,
			Skus:    []*catalogpb.SkuInput{{Price: &moneypb.Money{CurrencyCode: "TWD", Units: price}, InitialStock: stock}},
			Gallery: []*catalogpb.ImageInput{{Source: &catalogpb.ImageInput_StagedToken{StagedToken: d.image(seller)}}},
		},
	}))
	if err != nil {
		return Sku{}, fmt.Errorf("建立商品：%w", err)
	}
	p := created.Msg.GetProduct()
	if p.GetStatus() != catalogpb.ProductStatus_PRODUCT_STATUS_ACTIVE {
		if _, err := d.sellers[seller].SetProductStatus(ctx, connect.NewRequest(&catalogpb.SetProductStatusRequest{
			ProductId: p.GetId(), Status: catalogpb.ProductStatus_PRODUCT_STATUS_ACTIVE, Etag: p.GetEtag(), RequestId: uuid.NewV4().String(),
		})); err != nil {
			return Sku{}, fmt.Errorf("上架：%w", err)
		}
	}
	if len(p.GetSkus()) != 1 {
		return Sku{}, fmt.Errorf("商品有 %d 個規格，預期 1 個", len(p.GetSkus()))
	}
	return Sku{SkuID: p.GetSkus()[0].GetId(), ProductID: p.GetId(), StoreID: d.stores[seller], Title: title, Price: price}, nil
}

func (d *connectDriver) SetStock(ctx context.Context, seller ch.Caller, sku Sku, quantity int32) error {
	cur, err := d.sellers[seller].GetMyProduct(ctx, connect.NewRequest(&catalogpb.GetMyProductRequest{ProductId: sku.ProductID}))
	if err != nil {
		return err
	}
	skus := cur.Msg.GetProduct().GetSkus()
	if len(skus) != 1 {
		return fmt.Errorf("商品有 %d 個規格，預期 1 個", len(skus))
	}
	_, err = d.sellers[seller].SetStock(ctx, connect.NewRequest(&catalogpb.SetStockRequest{
		SkuId: sku.SkuID, Quantity: quantity, ExpectedQuantity: skus[0].GetStockQty(), RequestId: uuid.NewV4().String(),
	}))
	return err
}

func (d *connectDriver) Unlist(ctx context.Context, seller ch.Caller, sku Sku) error {
	cur, err := d.sellers[seller].GetMyProduct(ctx, connect.NewRequest(&catalogpb.GetMyProductRequest{ProductId: sku.ProductID}))
	if err != nil {
		return err
	}
	_, err = d.sellers[seller].SetProductStatus(ctx, connect.NewRequest(&catalogpb.SetProductStatusRequest{
		ProductId: sku.ProductID, Status: catalogpb.ProductStatus_PRODUCT_STATUS_ARCHIVED, Etag: cur.Msg.GetProduct().GetEtag(), RequestId: uuid.NewV4().String(),
	}))
	return err
}

func (d *connectDriver) SetDefaultAddress(ctx context.Context, c ch.Caller) error {
	_, err := d.buyers[c].CreateAddress(ctx, connect.NewRequest(&buyerpb.CreateAddressRequest{Address: &buyerpb.Address{
		ReceiverName: "測試收件人", ReceiverPhone: "+886912345678", DefaultAddress: true,
		PostalAddress: &commonpb.PostalAddress{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", AddressLines: []string{"測試路一號"}},
	}}))
	return err
}

func (d *connectDriver) Get(ctx context.Context, c ch.Caller, selected ...string) (Cart, error) {
	res, err := d.carts[c].GetCart(ctx, connect.NewRequest(&cartpb.GetCartRequest{SelectedSkuIds: selected}))
	if err != nil {
		return Cart{}, cartErr(err)
	}
	return fromProto(res.Msg.GetCart()), nil
}

func (d *connectDriver) Add(ctx context.Context, c ch.Caller, sku string, quantity int32) (Cart, error) {
	res, err := d.carts[c].AddCartItem(ctx, connect.NewRequest(&cartpb.AddCartItemRequest{SkuId: sku, Quantity: quantity}))
	if err != nil {
		return Cart{}, cartErr(err)
	}
	return fromProto(res.Msg.GetCart()), nil
}

func (d *connectDriver) Update(ctx context.Context, c ch.Caller, sku string, quantity int32) (Cart, error) {
	res, err := d.carts[c].UpdateCartItemQuantity(ctx, connect.NewRequest(&cartpb.UpdateCartItemQuantityRequest{SkuId: sku, Quantity: quantity}))
	if err != nil {
		return Cart{}, cartErr(err)
	}
	return fromProto(res.Msg.GetCart()), nil
}

func (d *connectDriver) Remove(ctx context.Context, c ch.Caller, skus ...string) (Cart, error) {
	res, err := d.carts[c].RemoveCartItems(ctx, connect.NewRequest(&cartpb.RemoveCartItemsRequest{SkuIds: skus}))
	if err != nil {
		return Cart{}, cartErr(err)
	}
	return fromProto(res.Msg.GetCart()), nil
}

func cartErr(err error) error {
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != connect.CodeFailedPrecondition {
		return ch.ConnectKind(err)
	}
	for _, detail := range ce.Details() {
		v, derr := detail.Value()
		if derr != nil {
			continue
		}
		info, ok := v.(*errdetails.ErrorInfo)
		if !ok {
			continue
		}
		switch info.GetReason() {
		case "PRODUCT_NOT_PURCHASABLE":
			return fmt.Errorf("%w：%w", ErrNotPurchasable, err)
		case "OUT_OF_STOCK":
			return &StockError{Available: 0}
		case "INSUFFICIENT_STOCK":
			n, perr := strconv.ParseInt(info.GetMetadata()["availableQuantity"], 10, 64)
			if perr != nil {
				return fmt.Errorf("availableQuantity 不是整數：%w", err)
			}
			return &StockError{Available: n}
		}
	}
	return fmt.Errorf("%w：%w", ErrRejected, err)
}

var unavailableFromProto = map[cartpb.CartLineUnavailableReason]Unavailable{
	cartpb.CartLineUnavailableReason_CART_LINE_UNAVAILABLE_REASON_UNSPECIFIED:        UnspecifiedUnavail,
	cartpb.CartLineUnavailableReason_CART_LINE_UNAVAILABLE_REASON_NOT_PURCHASABLE:    NotPurchasable,
	cartpb.CartLineUnavailableReason_CART_LINE_UNAVAILABLE_REASON_OUT_OF_STOCK:       OutOfStock,
	cartpb.CartLineUnavailableReason_CART_LINE_UNAVAILABLE_REASON_INSUFFICIENT_STOCK: InsufficientStock,
}

func fromProto(c *cartpb.Cart) Cart {
	out := Cart{TotalQuantity: c.GetTotalQuantity(), Destination: c.GetShippingDestination().GetLocality()}
	for _, g := range c.GetGroups() {
		group := Group{
			StoreID: g.GetStore().GetId(), SelectedSubtotal: g.GetSelectedSubtotal().GetUnits(),
			HasFeePreview: g.GetShippingFeePreview() != nil, FeeNotConfigured: g.GetShippingFeePreview().GetNotConfigured(),
			FeeAddressNeeded: g.GetShippingFeePreview().GetAddressRequired(),
		}
		if a := g.GetShippingFeePreview().GetAmount(); a != nil {
			units := a.GetUnits()
			group.FeeAmount = &units
		}
		for _, l := range g.GetLines() {
			line := Line{
				SkuID: l.GetSkuId(), ProductID: l.GetProductId(), Title: l.GetTitle(), Price: optionalUnits(l.GetPrice()),
				Quantity: l.GetQuantity(), Available: l.GetAvailableQuantity(),
			}
			if u := l.GetUnavailability(); u != nil {
				line.Unavailable = unavailableFromProto[u.GetReason()]
				line.HasMessage = u.GetMessage().GetMessage() != ""
			}
			group.Lines = append(group.Lines, line)
		}
		out.Groups = append(out.Groups, group)
	}
	return out
}

func optionalUnits(m *moneypb.Money) *int64 {
	if m == nil {
		return nil
	}
	u := m.GetUnits()
	return &u
}
