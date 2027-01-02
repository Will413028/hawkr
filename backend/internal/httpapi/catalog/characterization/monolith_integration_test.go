//go:build integration

package characterization

import (
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/httpapi/httpapitest"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	httpbuyer "github.com/Will413028/hawkr/backend/internal/httpapi/buyer"
	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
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
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type noDashboardOrders struct{}

func (noDashboardOrders) SalesStats(context.Context, ids.StoreID, []httpseller.SalesWindow) ([]httpseller.SalesStats, error) {
	return nil, errors.New("not used")
}

func (noDashboardOrders) StatusCounts(context.Context, ids.StoreID) (httpseller.OrderStatusCounts, error) {
	return httpseller.OrderStatusCounts{}, errors.New("not used")
}

type monolith struct {
	db         *db.DB
	identity   *identity.Module
	buyers     *buyer.Module
	sellers    *seller.Module
	srv        *httptest.Server
	adminToken string
	delegation *delegation.Module
	uploads    *httpapitest.Uploads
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
	id, buyers, sellers := stack.Identity, stack.Buyer, stack.Seller
	events.Subscribe(bus, buyers.OnAccountCreated)
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	delegations := stack.Delegation
	subscribeProductAudit(bus, delegations)
	h, err := httpapi.NewHandler(httpapi.Deps{Prospect: &prospect.Module{}, Idempotency: stack.Idempotency, Procurement: &procurement.Module{}, Catalog: stack.Catalog, ImageAI: &imageai.Module{}, Assistant: &assistant.Module{},
		Ready: d.Ping, Identity: id, Seller: sellers, Shipping: stack.Shipping, Social: &social.Module{}, Buyer: buyers, Images: images, Logger: log, Deletion: stack.Offboarding,
		Delegation: delegations,
		Stats:      ch.Stats(t), WebOrigin: ch.WebOrigin(t), ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardOrders: noDashboardOrders{}, DashboardBudget: time.Minute,
		Discovery: &discovery.Module{}, ReviewQueue: &reviewqueue.Module{}, Review: &review.Module{}, CRM: &crm.Module{}, Coupon: &coupon.Module{}, Cart: &cart.Module{}, Ordering: &ordering.Module{},
		IM: &im.Module{}, BizCalendar: &bizcalendar.Store{}, Payment: &payment.Module{}, Moderation: &moderation.Module{}, Notification: &notification.Module{},
		BuyerPorts: httpbuyer.Ports{Stores: sellers},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	adminToken, err := dev.AdminToken("dev_admin_catalog")
	if err != nil {
		t.Fatal(err)
	}
	ch.GrantAdminOwner(t, id, adminToken)
	return &monolith{uploads: httpapitest.NewUploads(d, stack.Media), db: d, identity: id, buyers: buyers, sellers: sellers, srv: srv, adminToken: adminToken, delegation: delegations}
}

func (m *monolith) newCustomer(t *testing.T, withStore bool) (token, storeID string) {
	t.Helper()
	ctx := t.Context()
	account, token, err := m.identity.DevNewSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if withStore {
		httpapitest.SellingStore(t, m.db, account, time.Now())
		st, err := m.sellers.CurrentStore(ctx, account)
		if err != nil {
			t.Fatal(err)
		}
		storeID = st.StoreID.String()
	}
	return token, storeID
}

func (m *monolith) image(t *testing.T, token string) string {
	t.Helper()
	a, err := m.identity.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return m.uploads.Public(t, media.Uploader{AccountID: a.Principal.AccountID}, newImageName()).Token
}

func TestMonolith(t *testing.T) {
	m := startMonolith(t)
	for _, sc := range scenarios {
		tokens := map[ch.Caller]string{}
		stores := map[ch.Caller]string{}
		for _, c := range []ch.Caller{ch.Buyer, ch.Buyer2, ch.Seller, ch.Seller2} {
			tokens[c], stores[c] = m.newCustomer(t, c == ch.Seller || c == ch.Seller2)
		}
		tokens[ch.Admin] = m.adminToken
		d := newConnectDriver(m.srv.Client(), m.srv.URL, tokens, stores)
		d.image = func(c ch.Caller) string {
			if c == ch.Anonymous || c == ch.Admin {
				return newImageName()
			}
			return m.image(t, tokens[c])
		}
		ch.Run[*connectDriver](t, d, []ch.Scenario[*connectDriver]{sc})
	}
}
