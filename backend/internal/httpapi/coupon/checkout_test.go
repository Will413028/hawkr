package coupon

import (
	"slices"
	"strconv"
	"testing"

	"connectrpc.com/connect"
	moneypb "google.golang.org/genproto/googleapis/type/money"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func oneStore(storeID string, amount *moneypb.Money) *pb.Checkout {
	return &pb.Checkout{Stores: []*pb.CheckoutStoreAmount{{StoreId: storeID, OrderAmount: amount}}}
}

func storesCheckout(amounts ...*pb.CheckoutStoreAmount) *pb.Checkout {
	return &pb.Checkout{Stores: amounts}
}

func storeAmount(storeID string, amount *moneypb.Money) *pb.CheckoutStoreAmount {
	return &pb.CheckoutStoreAmount{StoreId: storeID, OrderAmount: amount}
}

func TestListMyVouchersPassesEveryStoreToTheModuleSortedByStore(t *testing.T) {
	r := newRig(t)
	co := storesCheckout(storeAmount(idfixture.Store(12).String(), twd(200)), storeAmount(idfixture.Store(11).String(), twd(300)))
	if _, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{Checkout: co})); err != nil {
		t.Fatal(err)
	}
	want := []coupon.StoreAmount{{StoreID: idfixture.Store(11), Amount: 300}, {StoreID: idfixture.Store(12), Amount: 200}}
	if in := r.module.voucherIn.Checkout; in == nil || in.OrderCurrency != "TWD" || !slices.Equal(in.Stores, want) {
		t.Fatalf("交給模組的 checkout = %+v", in)
	}
}

func TestListMyVouchersRejectsBadStoreLists(t *testing.T) {
	tooMany := make([]*pb.CheckoutStoreAmount, coupon.MaxCheckoutStores+1)
	for i := range tooMany {
		tooMany[i] = storeAmount(strconv.Itoa(i+1), twd(1))
	}
	for name, c := range map[string]struct {
		co    *pb.Checkout
		field string
	}{
		"沒有店":    {storesCheckout(), "checkout.stores"},
		"店數超過上限": {storesCheckout(tooMany...), "checkout.stores"},
		"重複的店":   {storesCheckout(storeAmount(idfixture.Store(11).String(), twd(1)), storeAmount(idfixture.Store(11).String(), twd(2))), "checkout.stores[1].store_id"},
		"混幣別":    {storesCheckout(storeAmount(idfixture.Store(11).String(), twd(1)), storeAmount(idfixture.Store(12).String(), &moneypb.Money{CurrencyCode: "JPY", Units: 1})), "checkout.stores[1].order_amount"},
		"合計超過上限": {storesCheckout(storeAmount(idfixture.Store(11).String(), twd(coupon.MaxOrderAmount)), storeAmount(idfixture.Store(12).String(), twd(1))), "checkout.stores[1].order_amount"},
		"金額是零":   {storesCheckout(storeAmount(idfixture.Store(11).String(), twd(1)), storeAmount(idfixture.Store(12).String(), twd(0))), "checkout.stores[1].order_amount"},
	} {
		r := newRig(t)
		_, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{Checkout: c.co}))
		_, fields := reasonAndFields(err)
		if codeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fields, []string{c.field}) || len(r.module.calls) != 0 {
			t.Errorf("%s：code=%v fields=%v calls=%v", name, codeOf(err), fields, r.module.calls)
		}
	}
}

func TestListMyVouchersPageTokenBindsTheWholeStoreListRegardlessOfOrder(t *testing.T) {
	r := newRig(t)
	r.module.vouchers = coupon.VoucherPage{
		Vouchers: []coupon.VoucherView{{Voucher: coupon.Voucher{ID: voucherA, Status: coupon.VoucherAvailable, CreatedAt: now}, Campaign: campaign(), EstimatedDiscount: 50}},
		Next:     &coupon.Cursor{At: now, ID: voucherA.UUID()},
	}
	list := func(token string, co *pb.Checkout) (string, error) {
		res, err := r.app.ListMyVouchers(declared(signedIn(), "ListMyVouchers"), connect.NewRequest(&pb.ListMyVouchersRequest{Checkout: co, PageToken: token}))
		if err != nil {
			return "", err
		}
		return res.Msg.GetNextPageToken(), nil
	}
	token, err := list("", storesCheckout(storeAmount(idfixture.Store(11).String(), twd(300)), storeAmount(idfixture.Store(12).String(), twd(200))))
	if err != nil || token == "" {
		t.Fatalf("err=%v token=%q", err, token)
	}
	if _, err := list(token, storesCheckout(storeAmount(idfixture.Store(12).String(), twd(200)), storeAmount(idfixture.Store(11).String(), twd(300)))); err != nil {
		t.Fatalf("同一份清單換順序的 token：%v", err)
	}
	for name, co := range map[string]*pb.Checkout{
		"第二家店金額不同": storesCheckout(storeAmount(idfixture.Store(11).String(), twd(300)), storeAmount(idfixture.Store(12).String(), twd(201))),
		"少一家店":     storesCheckout(storeAmount(idfixture.Store(11).String(), twd(300))),
	} {
		if _, err := list(token, co); codeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s 的 token：%v", name, err)
		}
	}
}
