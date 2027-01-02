//go:build integration

package characterization

import (
	"context"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"
	"uuid"

	"connectrpc.com/connect"

	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1/orderingv1connect"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

type who struct {
	Account ids.AccountID
	Buyer   ids.BuyerID
	Store   ids.StoreID
}

type connectDriver struct {
	m       *monolith
	clients map[ch.Caller]orderingv1connect.OrderingAppServiceClient
	ids     map[ch.Caller]who
}

func newConnectDriver(httpClient *http.Client, m *monolith, tokens map[ch.Caller]string, ids map[ch.Caller]who) *connectDriver {
	d := &connectDriver{m: m, ids: ids, clients: map[ch.Caller]orderingv1connect.OrderingAppServiceClient{}}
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
		d.clients[c] = orderingv1connect.NewOrderingAppServiceClient(httpClient, m.srv.URL, auth)
	}
	return d
}

func (d *connectDriver) Client(c ch.Caller) orderingv1connect.OrderingAppServiceClient {
	return d.clients[c]
}

func (d *connectDriver) BuyerID(c ch.Caller) string { return d.ids[c].Buyer.String() }

var productSeq atomic.Int64

func (d *connectDriver) NewProduct(ctx context.Context, t ch.T, seller ch.Caller, price int64, stock int32) Product {
	t.Helper()
	w := d.ids[seller]
	cats := ch.Must(t, ch.Ret(d.m.catalog.Categories(ctx)))
	var leaf uuid.UUID
	for _, c := range cats {
		if c.IsLeaf() {
			leaf = c.ID
			break
		}
	}
	n := productSeq.Add(1)
	p := ch.Must(t, ch.Ret(d.m.catalog.CreateProduct(ctx, w.Store, media.Uploader{AccountID: w.Account}, catalog.ProductInput{
		Title:      "特性測試商品" + strconv.FormatInt(n, 10),
		CategoryID: leaf,
		Gallery:    []catalog.Image{{Token: d.m.uploads.Public(t, media.Uploader{AccountID: w.Account}, "tok-characterize-"+strconv.FormatInt(n, 10)).Token}},
		Skus:       []catalog.SkuInput{{Currency: "TWD", Price: price, StockQty: stock}},
	}, nil)))
	p = ch.Must(t, ch.Ret(d.m.catalog.SetProductStatus(ctx, w.Store, p.ID, p.Version, catalog.StatusActive, nil)))
	return Product{StoreID: w.Store.String(), SkuID: p.Skus[0].ID, Price: price, Stock: stock}
}

func (d *connectDriver) Pay(ctx context.Context, t ch.T, buyer ch.Caller, orderNo string) {
	t.Helper()
	p := ch.Must(t, ch.Ret(d.m.ordering.CreatePayment(ctx, d.ids[buyer].Buyer, []string{orderNo})))
	var external string
	if err := d.m.db.Pool().QueryRow(ctx, `SELECT external_payment_id FROM payment.payments WHERE id = $1`, p.ID).Scan(&external); err != nil {
		t.Fatalf("讀付款的 provider ID：%v", err)
	}
	if err := d.m.charge.Settle(external, payment.PaymentStateSucceeded, d.m.now()); err != nil {
		t.Fatalf("假 provider 收款：%v", err)
	}
	if _, err := d.m.payments.SyncPayment(ctx, p.ID); err != nil {
		t.Fatalf("同步付款：%v", err)
	}
}

func (d *connectDriver) Advance(by time.Duration) { d.m.offset.Add(int64(by)) }

func (d *connectDriver) CancelExpiredPayments(ctx context.Context, t ch.T) {
	t.Helper()
	if err := d.m.ordering.CancelExpiredPayments(ctx); err != nil {
		t.Fatalf("取消逾期未付款：%v", err)
	}
}

func (d *connectDriver) CompleteDueOrders(ctx context.Context, t ch.T) {
	t.Helper()
	if err := d.m.ordering.CompleteDueOrders(ctx); err != nil {
		t.Fatalf("完成到期訂單：%v", err)
	}
}

func exposableStore(ctx context.Context, m *monolith, account ids.AccountID) (ids.StoreID, error) {
	return sellerfixture.ExposableStoreNamed(ctx, m.db, account, time.Now(), "特性測試店"+account.String(), shippingfixture.DefaultProfile(m.db, func() time.Time { return time.Now() }))
}
