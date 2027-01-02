package cart

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/cart/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeModule struct {
	cart     cart.Cart
	err      error
	owners   []cart.Owner
	buyers   []ids.BuyerID
	selected []ids.SkuID
	skus     []ids.SkuID
	qty      []int32
	picked   struct {
		buyer  ids.BuyerID
		store  ids.StoreID
		handle string
	}
}

func (m *fakeModule) SetShippingSelection(_ context.Context, buyerID ids.BuyerID, storeID ids.StoreID, handle string, selected []ids.SkuID) (cart.Cart, error) {
	m.picked.buyer, m.picked.store, m.picked.handle, m.selected = buyerID, storeID, handle, selected
	return m.cart, m.err
}

func (m *fakeModule) Cart(_ context.Context, buyerID ids.BuyerID, selected []ids.SkuID) (cart.Cart, error) {
	m.buyers, m.selected = append(m.buyers, buyerID), selected
	return m.cart, m.err
}

func (m *fakeModule) AddItem(_ context.Context, o cart.Owner, sku ids.SkuID, q int32) (cart.Cart, error) {
	m.owners, m.skus, m.qty = append(m.owners, o), append(m.skus, sku), append(m.qty, q)
	return m.cart, m.err
}

func (m *fakeModule) SetItemQuantity(_ context.Context, o cart.Owner, sku ids.SkuID, q int32) (cart.Cart, error) {
	m.owners, m.skus, m.qty = append(m.owners, o), append(m.skus, sku), append(m.qty, q)
	return m.cart, m.err
}

func (m *fakeModule) RemoveItems(_ context.Context, buyerID ids.BuyerID, ids []ids.SkuID) (cart.Cart, error) {
	m.buyers, m.skus = append(m.buyers, buyerID), ids
	return m.cart, m.err
}

type fakeBuyers map[ids.AccountID]uuid.UUID

func (b fakeBuyers) CurrentBuyerID(_ context.Context, accountID ids.AccountID) (ids.BuyerID, error) {
	id, ok := b[accountID]
	if !ok {
		return ids.BuyerID{}, errors.New("沒有買家")
	}
	return ids.From[ids.BuyerID](id), nil
}

type fakeCards struct {
	cards []seller.StoreCard
	asked [][]ids.StoreID
}

func (c *fakeCards) StoreCards(_ context.Context, ids []ids.StoreID) ([]seller.StoreCard, error) {
	c.asked = append(c.asked, ids)
	var out []seller.StoreCard
	for _, card := range c.cards {
		for _, id := range ids {
			if card.StoreID == id {
				out = append(out, card)
			}
		}
	}
	return out, nil
}

var testAccess = map[string]rpc.Access{
	"/hawkr.cart.v1.CartAppService/AddCartItem":            {Identities: rpc.CallerAccount | rpc.CallerBuyer},
	"/hawkr.cart.v1.CartAppService/GetCart":                {Identities: rpc.CallerBuyer},
	"/hawkr.cart.v1.CartAppService/RemoveCartItems":        {Identities: rpc.CallerBuyer},
	"/hawkr.cart.v1.CartAppService/SetShippingSelection":   {Identities: rpc.CallerBuyer},
	"/hawkr.cart.v1.CartAppService/UpdateCartItemQuantity": {Identities: rpc.CallerAccount | rpc.CallerBuyer},
}

func declared(ctx context.Context, method string) context.Context {
	procedure := "/hawkr.cart.v1.CartAppService/" + method
	return rpc.WithAccess(ctx, procedure, testAccess[procedure])
}

func accountCtx(id ids.AccountID) context.Context {
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: id})
	return uitext.WithLocale(ctx, uitext.ZhTW)
}

func newTestApp(t *testing.T, m *fakeModule, cards *fakeCards) *App {
	t.Helper()
	images, err := rpc.NewImages("https://img.example")
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewApp(m, rpc.NewCaller(fakeBuyers{idfixture.Account(5): idfixture.Buyer(50).UUID()}, nil), cards, images)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

var (
	skuA    = ids.From[ids.SkuID](uuid.UUID{15: 1})
	skuB    = ids.From[ids.SkuID](uuid.UUID{15: 2})
	skuGone = ids.From[ids.SkuID](uuid.UUID{15: 3})
	product = ids.From[ids.ProductID](uuid.UUID{15: 9})
)

func sampleCart() cart.Cart {
	compare := int64(150)
	a := catalog.SkuSnapshot{SkuID: skuA, ProductID: product, StoreID: idfixture.Store(7), ProductTitle: "手工皂", SkuName: "薰衣草 / 大", CoverKey: "img/1", Price: 120, CompareAtPrice: &compare, Currency: "TWD", StockQty: 5, Status: catalog.StatusActive, Active: true}
	b := catalog.SkuSnapshot{SkuID: skuB, ProductID: product, StoreID: idfixture.Store(7), ProductTitle: "手工皂", Price: 80, Currency: "TWD", StockQty: 1, Status: catalog.StatusActive, Active: true}
	aMessage := cart.TextInsufficientStock(uitext.ZhTW, 5)
	return cart.Cart{TotalQuantity: 6, Groups: []cart.StoreGroup{
		{StoreID: idfixture.Store(7), Currency: "TWD", SelectedSubtotal: 240, ShippingFee: &cart.ShippingFeePreview{State: cart.ShippingFeeAmount, Fee: 60}, Lines: []cart.LineView{
			{Line: cart.Line{SkuID: skuA, Quantity: 2}, Sku: &a, Purchase: a.Purchase(2), MaxQuantity: 5, MaxQuantityMessage: &aMessage},
			{Line: cart.Line{SkuID: skuB, Quantity: 3}, Sku: &b, Purchase: b.Purchase(3), MaxQuantity: 1},
		}},
		{StoreID: idfixture.Store(8), Currency: "TWD", ShippingFee: &cart.ShippingFeePreview{}, Lines: nil},
		{StoreID: idfixture.Store(9), Currency: "TWD", Lines: []cart.LineView{{Line: cart.Line{SkuID: skuGone, Quantity: 1}, Purchase: catalog.Purchase{Status: catalog.PurchaseNotPurchasable}}}},
	}}
}

func TestGetCartRendersEveryShippingPreviewStateAndTheDestination(t *testing.T) {
	c := cart.Cart{
		ShippingDestination: &cart.ShippingDestination{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000010"},
		Groups: []cart.StoreGroup{
			{StoreID: idfixture.Store(1), Currency: "TWD", ShippingFee: &cart.ShippingFeePreview{State: cart.ShippingFeeAddressRequired}},
			{StoreID: idfixture.Store(2), Currency: "TWD", ShippingFee: &cart.ShippingFeePreview{State: cart.ShippingFeeNotServed}},
			{StoreID: idfixture.Store(3), Currency: "TWD", ShippingFee: &cart.ShippingFeePreview{State: cart.ShippingFeeAmount}},
			{StoreID: idfixture.Store(4), Currency: "TWD", ShippingFee: &cart.ShippingFeePreview{State: cart.ShippingFeeNotConfigured}},
		},
	}
	h := newTestApp(t, &fakeModule{cart: c}, &fakeCards{})
	res, err := h.GetCart(declared(accountCtx(idfixture.Account(5)), "GetCart"), connect.NewRequest(&pb.GetCartRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	got := res.Msg.GetCart()
	if d := got.GetShippingDestination(); d.GetRegionCode() != "TW" || d.GetAdministrativeArea() != "63000" || d.GetLocality() != "63000010" || len(d.GetAddressLines()) != 0 || d.GetPostalCode() != "" {
		t.Fatalf("destination=%v", d)
	}
	g := got.GetGroups()
	if !g[0].GetShippingFeePreview().GetAddressRequired() || !g[1].GetShippingFeePreview().GetNotServed() ||
		g[2].GetShippingFeePreview().GetAmount() == nil || g[2].GetShippingFeePreview().GetAmount().GetUnits() != 0 || !g[3].GetShippingFeePreview().GetNotConfigured() {
		t.Fatalf("previews=%v %v %v %v", g[0].GetShippingFeePreview(), g[1].GetShippingFeePreview(), g[2].GetShippingFeePreview(), g[3].GetShippingFeePreview())
	}
	none, err := newTestApp(t, &fakeModule{cart: cart.Cart{}}, &fakeCards{}).GetCart(declared(accountCtx(idfixture.Account(5)), "GetCart"), connect.NewRequest(&pb.GetCartRequest{}))
	if err != nil || none.Msg.GetCart().ShippingDestination != nil {
		t.Fatalf("destination without default address=%v err=%v", none.Msg.GetCart().GetShippingDestination(), err)
	}
}

func TestGetCartUsesTheCallersBuyerAndPassesTheSelection(t *testing.T) {
	m := &fakeModule{cart: sampleCart()}
	cards := &fakeCards{}
	h := newTestApp(t, m, cards)
	if _, err := h.GetCart(declared(accountCtx(idfixture.Account(5)), "GetCart"), connect.NewRequest(&pb.GetCartRequest{SelectedSkuIds: []string{skuA.String()}})); err != nil {
		t.Fatal(err)
	}
	if len(m.buyers) != 1 || m.buyers[0] != idfixture.Buyer(50) || len(m.selected) != 1 || m.selected[0] != skuA {
		t.Fatalf("buyers=%v selected=%v", m.buyers, m.selected)
	}
	if len(cards.asked) != 1 || !slices.Equal(cards.asked[0], []ids.StoreID{idfixture.Store(7), idfixture.Store(8), idfixture.Store(9)}) {
		t.Fatalf("每一組的店家都查卡片：%v", cards.asked)
	}
}

func TestGetCartRendersLinesGroupsAndUnavailability(t *testing.T) {
	name := "小店"
	h := newTestApp(t, &fakeModule{cart: sampleCart()}, &fakeCards{cards: []seller.StoreCard{{StoreID: idfixture.Store(7), StoreCode: 70, Name: &name, Status: seller.CardOpen}}})
	res, err := h.GetCart(declared(accountCtx(idfixture.Account(5)), "GetCart"), connect.NewRequest(&pb.GetCartRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	c := res.Msg.GetCart()
	if c.GetTotalQuantity() != 6 || len(c.GetGroups()) != 3 {
		t.Fatalf("cart=%v", c)
	}
	g := c.GetGroups()[0]
	if g.GetStore().GetId() != idfixture.Store(7).String() || g.GetSelectedSubtotal().GetUnits() != 240 || g.GetSelectedSubtotal().GetCurrencyCode() != "TWD" || g.GetShippingFeePreview().GetAmount().GetUnits() != 60 || g.GetShippingFeePreview().GetAmount().GetCurrencyCode() != "TWD" {
		t.Fatalf("group=%v", g)
	}
	a := g.GetLines()[0]
	if a.GetSkuId() != skuA.String() || a.GetProductId() != product.String() || a.GetTitle() != "手工皂" || a.GetSkuName() != "薰衣草 / 大" ||
		a.GetPrice().GetUnits() != 120 || a.GetPrice().GetCurrencyCode() != "TWD" || a.GetCompareAtPrice().GetUnits() != 150 || a.GetQuantity() != 2 || a.GetAvailableQuantity() != 5 ||
		a.GetMaxQuantity() != 5 || a.GetMaxQuantityMessage().GetMessage() != "這個商品規格目前只剩 5 件" ||
		!strings.Contains(a.GetImage().GetUriTemplate(), "img/1") || a.Unavailability != nil {
		t.Fatalf("可買的列=%v", a)
	}
	b := g.GetLines()[1]
	if b.CompareAtPrice != nil || b.Image != nil || b.GetAvailableQuantity() != 1 || b.GetMaxQuantity() != 1 ||
		b.MaxQuantityMessage != nil ||
		b.GetUnavailability().GetReason() != pb.CartLineUnavailableReason_CART_LINE_UNAVAILABLE_REASON_INSUFFICIENT_STOCK ||
		b.GetUnavailability().GetMessage().GetMessage() != "這個商品規格目前只剩 1 件" || b.GetUnavailability().GetMessage().GetLocale() != "zh-TW" {
		t.Fatalf("庫存不足的列=%v", b)
	}
	if p := c.GetGroups()[1]; p.Store != nil || !p.GetShippingFeePreview().GetNotConfigured() {
		t.Fatalf("讀不到卡片的店、未設定運費=%v", p)
	}
	gone := c.GetGroups()[2]
	if gone.Store != nil || gone.ShippingFeePreview != nil {
		t.Fatalf("已刪規格所在、讀不到卡片的店=%v", gone)
	}
	l := gone.GetLines()[0]
	if l.GetProductId() != "" || l.GetTitle() != "" || l.Price != nil || l.GetAvailableQuantity() != 0 ||
		l.GetMaxQuantity() != 0 || l.MaxQuantityMessage != nil ||
		l.GetUnavailability().GetReason() != pb.CartLineUnavailableReason_CART_LINE_UNAVAILABLE_REASON_NOT_PURCHASABLE ||
		l.GetUnavailability().GetMessage().GetMessage() != "這件商品目前無法購買" {
		t.Fatalf("已刪規格的列=%v", l)
	}
}

func TestOutOfStockLineHasItsOwnReason(t *testing.T) {
	s := catalog.SkuSnapshot{SkuID: skuA, StoreID: idfixture.Store(7), Currency: "TWD", Status: catalog.StatusActive, Active: true}
	m := &fakeModule{cart: cart.Cart{Groups: []cart.StoreGroup{{StoreID: idfixture.Store(7), Currency: "TWD", Lines: []cart.LineView{{Line: cart.Line{SkuID: skuA, Quantity: 1}, Sku: &s, Purchase: s.Purchase(1)}}}}}}
	res, err := newTestApp(t, m, &fakeCards{}).GetCart(declared(accountCtx(idfixture.Account(5)), "GetCart"), connect.NewRequest(&pb.GetCartRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	u := res.Msg.GetCart().GetGroups()[0].GetLines()[0].GetUnavailability()
	if u.GetReason() != pb.CartLineUnavailableReason_CART_LINE_UNAVAILABLE_REASON_OUT_OF_STOCK || u.GetMessage().GetMessage() != "這個商品規格已經售完" {
		t.Fatalf("u=%v", u)
	}
}

func TestWritesPassTheCallersAccountAndBuyer(t *testing.T) {
	m := &fakeModule{}
	h := newTestApp(t, m, &fakeCards{})
	ctx := accountCtx(idfixture.Account(5))
	if _, err := h.AddCartItem(declared(ctx, "AddCartItem"), connect.NewRequest(&pb.AddCartItemRequest{SkuId: skuA.String(), Quantity: 2})); err != nil {
		t.Fatal(err)
	}
	if _, err := h.UpdateCartItemQuantity(declared(ctx, "UpdateCartItemQuantity"), connect.NewRequest(&pb.UpdateCartItemQuantityRequest{SkuId: skuB.String(), Quantity: 4})); err != nil {
		t.Fatal(err)
	}
	want := cart.Owner{BuyerID: idfixture.Buyer(50), AccountID: idfixture.Account(5)}
	if len(m.owners) != 2 || m.owners[0] != want || m.owners[1] != want || m.skus[0] != skuA || m.skus[1] != skuB || m.qty[0] != 2 || m.qty[1] != 4 {
		t.Fatalf("owners=%v skus=%v qty=%v", m.owners, m.skus, m.qty)
	}
	if _, err := h.RemoveCartItems(declared(ctx, "RemoveCartItems"), connect.NewRequest(&pb.RemoveCartItemsRequest{SkuIds: []string{skuA.String(), skuB.String()}})); err != nil {
		t.Fatal(err)
	}
	if m.buyers[len(m.buyers)-1] != idfixture.Buyer(50) || len(m.skus) != 2 || m.skus[0] != skuA || m.skus[1] != skuB {
		t.Fatalf("remove buyers=%v skus=%v", m.buyers, m.skus)
	}
}

func TestMalformedSkuIDsAreInvalidArgumentOnTheirField(t *testing.T) {
	m := &fakeModule{}
	h := newTestApp(t, m, &fakeCards{})
	ctx := accountCtx(idfixture.Account(5))
	for name, call := range map[string]func() error{
		"add": func() error {
			_, err := h.AddCartItem(declared(ctx, "AddCartItem"), connect.NewRequest(&pb.AddCartItemRequest{SkuId: "x", Quantity: 1}))
			return err
		},
		"update": func() error {
			_, err := h.UpdateCartItemQuantity(declared(ctx, "UpdateCartItemQuantity"), connect.NewRequest(&pb.UpdateCartItemQuantityRequest{SkuId: "", Quantity: 1}))
			return err
		},
		"remove": func() error {
			_, err := h.RemoveCartItems(declared(ctx, "RemoveCartItems"), connect.NewRequest(&pb.RemoveCartItemsRequest{SkuIds: []string{skuA.String(), "1"}}))
			return err
		},
		"get": func() error {
			_, err := h.GetCart(declared(ctx, "GetCart"), connect.NewRequest(&pb.GetCartRequest{SelectedSkuIds: []string{"1"}}))
			return err
		},
	} {
		if err := call(); err == nil {
			t.Errorf("%s：不合法的 ID 應該失敗", name)
		}
	}
	if len(m.owners)+len(m.buyers) != 0 {
		t.Fatal("ID 不合法時不應呼叫模組")
	}
}

func TestCallerWithoutAccountIsRejected(t *testing.T) {
	m := &fakeModule{}
	if _, err := newTestApp(t, m, &fakeCards{}).GetCart(declared(context.Background(), "GetCart"), connect.NewRequest(&pb.GetCartRequest{})); err == nil || len(m.buyers) != 0 {
		t.Fatalf("err=%v", err)
	}
}

func TestOnlyAddCartItemIsNotSafeToRetry(t *testing.T) {
	want := map[protoreflect.Name]descriptorpb.MethodOptions_IdempotencyLevel{
		"GetCart":                descriptorpb.MethodOptions_NO_SIDE_EFFECTS,
		"AddCartItem":            descriptorpb.MethodOptions_IDEMPOTENCY_UNKNOWN,
		"UpdateCartItemQuantity": descriptorpb.MethodOptions_IDEMPOTENT,
		"RemoveCartItems":        descriptorpb.MethodOptions_IDEMPOTENT,
		"SetShippingSelection":   descriptorpb.MethodOptions_IDEMPOTENT,
	}
	methods := pb.File_hawkr_cart_v1_cart_proto.Services().ByName("CartAppService").Methods()
	if methods.Len() != len(want) {
		t.Fatalf("方法數 %d", methods.Len())
	}
	for i := range methods.Len() {
		m := methods.Get(i)
		if got := m.Options().(*descriptorpb.MethodOptions).GetIdempotencyLevel(); got != want[m.Name()] {
			t.Errorf("%s：%v，要 %v", m.Name(), got, want[m.Name()])
		}
	}
}

func TestGetCartRendersEveryShippingOptionTheSelectionAndTheChangedFlag(t *testing.T) {
	c := cart.Cart{Groups: []cart.StoreGroup{{
		StoreID: idfixture.Store(3), Currency: "TWD",
		ShippingFee: &cart.ShippingFeePreview{
			State: cart.ShippingFeeAmount, Fee: 150, SelectedHandle: "6", SelectionChanged: true,
			Options: []cart.ShippingOption{{Handle: "4", Name: "標準運費", Fee: 60}, {Handle: "6", Name: "快遞", Fee: 150}},
		},
	}}}
	res, err := newTestApp(t, &fakeModule{cart: c}, &fakeCards{}).GetCart(declared(accountCtx(idfixture.Account(5)), "GetCart"), connect.NewRequest(&pb.GetCartRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	p := res.Msg.GetCart().GetGroups()[0].GetShippingFeePreview()
	if p.GetAmount().GetUnits() != 150 || p.GetSelectedOptionHandle() != "6" || !p.GetSelectionChanged() || len(p.GetOptions()) != 2 {
		t.Fatalf("preview = %v", p)
	}
	if o := p.GetOptions()[0]; o.GetHandle() != "4" || o.GetName() != "標準運費" || o.GetAmount().GetUnits() != 60 || o.GetAmount().GetCurrencyCode() != "TWD" {
		t.Fatalf("option = %v", o)
	}
}

func TestSetShippingSelectionPassesTheBuyerStoreHandleAndSelectedSkus(t *testing.T) {
	m := &fakeModule{cart: sampleCart()}
	h := newTestApp(t, m, &fakeCards{})
	res, err := h.SetShippingSelection(declared(accountCtx(idfixture.Account(5)), "SetShippingSelection"), connect.NewRequest(&pb.SetShippingSelectionRequest{StoreId: idfixture.Store(7).String(), OptionHandle: "combined", SelectedSkuIds: []string{skuA.String()}}))
	if err != nil {
		t.Fatal(err)
	}
	if m.picked.buyer != idfixture.Buyer(50) || m.picked.store != idfixture.Store(7) || m.picked.handle != "combined" || len(m.selected) != 1 || m.selected[0] != skuA || len(res.Msg.GetCart().GetGroups()) != 3 {
		t.Fatalf("picked=%+v selected=%v", m.picked, m.selected)
	}
}

func TestSetShippingSelectionRejectsBadInputBeforeTheModule(t *testing.T) {
	m := &fakeModule{}
	h := newTestApp(t, m, &fakeCards{})
	for name, req := range map[string]*pb.SetShippingSelectionRequest{
		"沒有店家":      {OptionHandle: "4"},
		"壞的店家":      {StoreId: "x", OptionHandle: "4"},
		"沒有 handle": {StoreId: idfixture.Store(7).String()},
		"壞的規格":      {StoreId: idfixture.Store(7).String(), OptionHandle: "4", SelectedSkuIds: []string{"1"}},
	} {
		if _, err := h.SetShippingSelection(declared(accountCtx(idfixture.Account(5)), "SetShippingSelection"), connect.NewRequest(req)); err == nil {
			t.Errorf("%s：應該失敗", name)
		}
	}
	if m.picked.handle != "" {
		t.Fatal("不合法的請求送到了模組")
	}
}
