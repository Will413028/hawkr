//go:build integration

package characterization

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	adminmoderationconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1/moderationv1connect"
	buyerconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1/buyerv1connect"
	sellerconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1/socialv1connect"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/httpapi/httpapitest"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	httpbuyer "github.com/Will413028/hawkr/backend/internal/httpapi/buyer"
	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	catalogmod "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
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
	uploads    *httpapitest.Uploads
	db         *db.DB
	identity   *identity.Module
	srv        *httptest.Server
	adminToken string
	delegation *delegation.Module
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
	id, buyers, sellers, socialModule, delegations := stack.Identity, stack.Buyer, stack.Seller, stack.Social, stack.Delegation
	events.Subscribe(bus, buyers.OnAccountCreated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, delegations.OnPostCreated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, delegations.OnPostPublished)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, delegations.OnPostScheduled)
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	h, err := httpapi.NewHandler(httpapi.Deps{Prospect: &prospect.Module{}, Idempotency: stack.Idempotency, Procurement: &procurement.Module{}, Catalog: &catalogmod.Module{}, ImageAI: &imageai.Module{}, Assistant: &assistant.Module{},
		Ready: d.Ping, Identity: id, Seller: sellers, Shipping: stack.Shipping, Social: socialModule, Buyer: buyers, Images: images, Logger: log, Deletion: stack.Offboarding,
		Delegation: delegations, Stats: ch.Stats(t), WebOrigin: ch.WebOrigin(t), ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardOrders: noDashboardOrders{}, DashboardBudget: time.Minute,
		Discovery: &discovery.Module{}, ReviewQueue: &reviewqueue.Module{}, Review: &review.Module{}, CRM: &crm.Module{}, Coupon: &coupon.Module{}, Cart: &cart.Module{}, Ordering: &ordering.Module{}, IM: stack.IM, BizCalendar: &bizcalendar.Store{}, Payment: &payment.Module{}, Moderation: stack.Moderation, Notification: &notification.Module{},
		BuyerPorts: httpbuyer.Ports{Stores: sellers},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	adminToken, err := dev.AdminToken("dev_admin_characterization")
	if err != nil {
		t.Fatal(err)
	}
	ch.GrantAdminOwner(t, id, adminToken)
	return &monolith{uploads: httpapitest.NewUploads(d, stack.Media), db: d, identity: id, srv: srv, adminToken: adminToken, delegation: delegations}
}

func (m *monolith) newCustomer(t *testing.T, withStore bool) string {
	t.Helper()
	account, token, err := m.identity.DevNewSession(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if withStore {
		exposableStore(t, m.db, account)
	}
	return token
}

func TestMonolith(t *testing.T) {
	m := startMonolith(t)
	for _, sc := range scenarios {
		tokens := map[ch.Caller]string{ch.Admin: m.adminToken}
		for _, c := range []ch.Caller{ch.Buyer, ch.Buyer2, ch.Seller, ch.Seller2} {
			tokens[c] = m.newCustomer(t, c == ch.Seller || c == ch.Seller2)
		}
		driver := newConnectDriver(m.srv.Client(), m.srv.URL, tokens)
		driver.stage = func(c ch.Caller, name string) string {
			if c == ch.Anonymous || c == ch.Admin {
				return name
			}
			return m.image(t, tokens[c], name)
		}
		ch.Run[*connectDriver](t, driver, []ch.Scenario[*connectDriver]{sc})
	}
}

func (m *monolith) image(t *testing.T, token, name string) string {
	t.Helper()
	a, err := m.identity.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return m.uploads.Public(t, media.Uploader{AccountID: a.Principal.AccountID}, name).Token
}

func newConnectDriver(httpClient *http.Client, base string, tokens map[ch.Caller]string) *connectDriver {
	d := &connectDriver{
		clients: map[ch.Caller]*connectClients{},
		etag:    map[string]string{}, postOf: map[string]string{}, parent: map[string]string{}, storeOf: map[string]string{},
		measureOf: map[string]string{}, measureEtag: map[string]string{},
	}
	for _, c := range []ch.Caller{ch.Anonymous, ch.Buyer, ch.Buyer2, ch.Seller, ch.Seller2, ch.Admin} {
		token := tokens[c]
		auth := connect.WithInterceptors(connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
			return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
				if token != "" {
					req.Header().Set("Authorization", "Bearer "+token)
				}
				return next(ctx, req)
			}
		}))
		d.clients[c] = &connectClients{
			public:     socialv1connect.NewSocialPublicServiceClient(httpClient, base, auth),
			app:        socialv1connect.NewSocialAppServiceClient(httpClient, base, auth),
			buyer:      buyerconnect.NewBuyerAppServiceClient(httpClient, base, auth),
			seller:     sellerconnect.NewSellerAppServiceClient(httpClient, base, auth),
			governance: adminmoderationconnect.NewModerationAdminServiceClient(httpClient, base, auth),
		}
	}
	return d
}
