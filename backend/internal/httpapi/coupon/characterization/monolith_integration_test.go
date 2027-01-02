//go:build integration

package characterization

import (
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	httpbuyer "github.com/Will413028/hawkr/backend/internal/httpapi/buyer"
	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	"github.com/Will413028/hawkr/backend/internal/httpapi/httpapitest"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	catalogmod "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type noDashboardOrders struct{}

func (noDashboardOrders) SalesStats(context.Context, uuid.UUID, []httpseller.SalesWindow) ([]httpseller.SalesStats, error) {
	return nil, errors.New("not used")
}

func (noDashboardOrders) StatusCounts(context.Context, uuid.UUID) (httpseller.OrderStatusCounts, error) {
	return httpseller.OrderStatusCounts{}, errors.New("not used")
}

func exposableStore(t *testing.T, d *db.DB, accountID ids.AccountID) {
	t.Helper()
	if _, err := sellerfixture.ExposableStore(context.Background(), d, accountID, time.Now(), shippingfixture.DefaultProfile(d, func() time.Time { return time.Now() })); err != nil {
		t.Fatal(err)
	}
}

type monolith struct {
	db         *db.DB
	identity   *identity.Module
	buyers     *buyer.Module
	sellers    *seller.Module
	coupon     *coupon.Module
	srv        *httptest.Server
	adminToken string
}

func startMonolith(t *testing.T) *monolith {
	t.Helper()
	d := pg.NewDB(t, httpapitest.Migrations()...)
	dev, err := identity.NewDevAuth(nil)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	bus := events.NewBus()
	stack := httpapitest.New(t, d, bus, httpapitest.Options{Providers: identity.Providers{Admin: dev.Admins()}, Logger: log})
	id, buyers, sellers, crmModule, couponModule := stack.Identity, stack.Buyer, stack.Seller, stack.CRM, stack.Coupon
	events.Subscribe(bus, buyers.OnAccountCreated)
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	h, err := httpapi.NewHandler(httpapi.Deps{Prospect: &prospect.Module{}, Idempotency: &idempotency.Store{}, Procurement: &procurement.Module{}, Catalog: &catalogmod.Module{}, ImageAI: &imageai.Module{}, Assistant: &assistant.Module{},
		Ready: d.Ping, Identity: id, Seller: sellers, Shipping: stack.Shipping, Social: &social.Module{}, Buyer: buyers, Images: images, Logger: log, Deletion: stack.Offboarding,
		Delegation: stack.Delegation,
		Stats:      ch.Stats(t), WebOrigin: ch.WebOrigin(t), ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardOrders: noDashboardOrders{}, DashboardBudget: time.Minute,
		Discovery: &discovery.Module{}, ReviewQueue: &reviewqueue.Module{}, Review: &review.Module{}, CRM: crmModule, Coupon: couponModule, Ordering: stack.Ordering, Cart: &cart.Module{},
		IM: &im.Module{}, BizCalendar: &bizcalendar.Store{}, Payment: &payment.Module{}, Moderation: &moderation.Module{}, Notification: &notification.Module{},
		BuyerPorts: httpbuyer.Ports{Stores: sellers},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	adminToken, err := dev.AdminToken("dev_admin_coupon")
	if err != nil {
		t.Fatal(err)
	}
	ch.GrantAdminOwner(t, id, adminToken)
	return &monolith{db: d, identity: id, buyers: buyers, sellers: sellers, coupon: couponModule, srv: srv, adminToken: adminToken}
}

func (m *monolith) newCustomer(t *testing.T, withStore bool) (string, who) {
	t.Helper()
	ctx := t.Context()
	account, token, err := m.identity.DevNewSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w := who{Account: account.String()}
	buyerID, err := m.buyers.CurrentBuyerID(ctx, account)
	if err != nil {
		t.Fatal(err)
	}
	w.Buyer = buyerID.String()
	if withStore {
		exposableStore(t, m.db, account)
		st, err := m.sellers.CurrentStore(ctx, account)
		if err != nil {
			t.Fatal(err)
		}
		w.Store = st.StoreID.String()
	}
	return token, w
}

func TestMonolith(t *testing.T) {
	m := startMonolith(t)
	for _, sc := range scenarios {
		tokens := map[ch.Caller]string{}
		ids := map[ch.Caller]who{}
		for _, c := range []ch.Caller{ch.Buyer, ch.Buyer2, ch.Seller, ch.Seller2} {
			tokens[c], ids[c] = m.newCustomer(t, c == ch.Seller || c == ch.Seller2)
		}
		tokens[ch.Admin] = m.adminToken
		d := newConnectDriver(m.srv.Client(), m.srv.URL, tokens, ids, m.db)
		ch.Run[*connectDriver](t, d, []ch.Scenario[*connectDriver]{sc})
	}
}
