//go:build integration

package refusal_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	httpbuyer "github.com/Will413028/hawkr/backend/internal/httpapi/buyer"
	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/assistant/v1alpha1/assistantv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1alpha1/buyerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/chat/v1alpha1/chatv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/identity/v1alpha1/identityv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1alpha1/paymentv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1alpha1/procurementv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/httpapitest"
	httpidentity "github.com/Will413028/hawkr/backend/internal/httpapi/identity"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
)

type actor struct {
	token   string
	account uuid.UUID
	buyer   uuid.UUID
	store   uuid.UUID
}

type world struct {
	d       *db.DB
	stack   *httpapitest.Modules
	uploads *httpapitest.Uploads
	idp     *fakeIDProvider
	dev     *identity.DevAuth
	http    *http.Client
	base    string

	buyer          buyerv1alpha1connect.BuyerAppServiceClient
	chat           chatv1alpha1connect.ChatAppServiceClient
	identity       identityv1alpha1connect.IdentityAppServiceClient
	identityPublic identityv1alpha1connect.IdentityPublicServiceClient
	payment        paymentv1alpha1connect.PaymentAppServiceClient
	assistant      assistantv1alpha1connect.AssistantAppServiceClient
	procurement    procurementv1alpha1connect.BuyerProcurementAppServiceClient
}

type fakeIDProvider struct {
	mu     sync.Mutex
	tokens map[string]fakeIDToken
}

type fakeIDToken struct{ subject, nonce string }

func (p *fakeIDProvider) Provider() identity.Provider { return identity.ProviderGoogle }

func (p *fakeIDProvider) Verify(_ context.Context, idToken, wantNonce string) (identity.ProviderIdentity, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	got, found := p.tokens[idToken]
	if !found || got.nonce != wantNonce {
		return identity.ProviderIdentity{}, fmt.Errorf("fake：ID token 不符：%w", identity.ErrInvalidToken)
	}
	return identity.ProviderIdentity{Provider: identity.ProviderGoogle, Subject: got.subject, Name: got.subject}, nil
}

func (p *fakeIDProvider) issue(subject, forNonce string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	token := "idtoken-" + nonce()
	p.tokens[token] = fakeIDToken{subject: subject, nonce: forNonce}
	return token
}

type noDashboardOrders struct{}

func (noDashboardOrders) SalesStats(context.Context, uuid.UUID, []httpseller.SalesWindow) ([]httpseller.SalesStats, error) {
	return nil, errors.New("not used")
}

func (noDashboardOrders) StatusCounts(context.Context, uuid.UUID) (httpseller.OrderStatusCounts, error) {
	return httpseller.OrderStatusCounts{}, errors.New("not used")
}

func newWorld(t *testing.T, adjust ...func(*httpapitest.Options)) *world {
	t.Helper()
	d := pg.NewDB(t, httpapitest.Migrations()...)
	dev, err := identity.NewDevAuth(nil)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	bus := events.NewBus()
	options := httpapitest.Options{
		Providers: identity.Providers{Admin: dev.Admins()}, Logger: log,
		LLM:      llm.NewFakeModel(llm.NewFake().Reply("好的")),
		Payments: paymenttest.Provider(paymenttest.NewFake()), Charges: paymenttest.StripeNamedChargeProvider(paymenttest.NewChargeFake()),
	}
	for _, f := range adjust {
		f(&options)
	}
	stack := httpapitest.New(t, d, bus, options)
	t.Cleanup(func() { _ = stack.Assistant.Shutdown(context.Background()) })
	events.Subscribe(bus, stack.Buyer.OnAccountCreated)
	events.SubscribeNamed(bus, shipping.ShippingProfileCatalogSubscriber, stack.Catalog.OnShippingProfileDeleted)
	events.SubscribeNamed(bus, ordering.SellerOrdersChangedSubscriber, stack.Notification.OnSellerOrdersChanged)
	seedCalendar(t, d)
	idp := &fakeIDProvider{tokens: map[string]fakeIDToken{}}
	appLogin, err := httpidentity.NewAppLogin(stack.Identity, idp)
	if err != nil {
		t.Fatal(err)
	}
	h, err := httpapi.NewHandler(httpapi.Deps{
		DB: d, Ready: d.Ping, Logger: log, Images: characterize.Images(t), WebOrigin: characterize.WebOrigin(t),
		Content: stack.Content, Buyer: stack.Buyer, Deletion: stack.Offboarding, Delegation: stack.Delegation, Idempotency: stack.Idempotency,
		Discovery: stack.Discovery, ReviewQueue: stack.ReviewQueue, Identity: stack.Identity, AppLogin: appLogin, Seller: stack.Seller,
		Shipping: stack.Shipping, Payment: stack.Payment, PaymentPublishableKey: "pk_test_refusal", BizCalendar: stack.Calendar,
		Social: stack.Social, Review: stack.Review, IM: stack.IM, Coupon: stack.Coupon, Cart: stack.Cart, Ordering: stack.Ordering,
		Catalog: stack.Catalog, CRM: stack.CRM, Moderation: stack.Moderation, Media: stack.Media, Notification: stack.Notification,
		Assistant: stack.Assistant, Procurement: stack.Procurement, ImageAI: stack.ImageAI, Prospect: stack.Prospect,
		Stats: characterize.Stats(t), DashboardOrders: noDashboardOrders{}, ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardBudget: time.Minute,
		SocialProducts: socialProducts{catalog: stack.Catalog},
		BuyerPorts: httpbuyer.Ports{
			Products: struct{ httpbuyer.Products }{}, Skus: struct{ httpbuyer.Skus }{}, Restocks: stack.Catalog,
			Stores: stack.Seller, Orders: spending{Orders: struct{ httpbuyer.Orders }{}, reads: ordering.NewReader(d, time.Now)}, CRM: stack.CRM,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, base := srv.Client(), srv.URL
	return &world{
		d: d, stack: stack, idp: idp, uploads: httpapitest.NewUploads(d, stack.Media), dev: dev, http: c, base: base,
		buyer:          buyerv1alpha1connect.NewBuyerAppServiceClient(c, base),
		chat:           chatv1alpha1connect.NewChatAppServiceClient(c, base),
		identity:       identityv1alpha1connect.NewIdentityAppServiceClient(c, base),
		identityPublic: identityv1alpha1connect.NewIdentityPublicServiceClient(c, base),
		payment:        paymentv1alpha1connect.NewPaymentAppServiceClient(c, base),
		assistant:      assistantv1alpha1connect.NewAssistantAppServiceClient(c, base),
		procurement:    procurementv1alpha1connect.NewBuyerProcurementAppServiceClient(c, base),
	}
}

func seedCalendar(t *testing.T, d *db.DB) {
	t.Helper()
	if _, err := d.Pool().Exec(context.Background(), `INSERT INTO bizcalendar.days (day, holiday, note)
SELECT d::date, EXTRACT(ISODOW FROM d)::int IN (6, 7), ''
FROM generate_series(date_trunc('year', $1::date)::date, (date_trunc('year', $1::date) + interval '2 years - 1 day')::date, '1 day'::interval) AS d
ON CONFLICT (day) DO NOTHING`, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
}

func (w *world) customer(t *testing.T) actor {
	t.Helper()
	ctx := context.Background()
	account, token, err := w.stack.Identity.DevNewSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := w.stack.Buyer.Profile(ctx, account)
	if err != nil {
		t.Fatal(err)
	}
	return actor{token: token, account: account, buyer: profile.BuyerID}
}

func (w *world) merchant(t *testing.T) actor {
	t.Helper()
	a := w.customer(t)
	a.store = httpapitest.SellingStore(t, w.d, a.account, time.Now())
	return a
}

func (w *world) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := w.d.Pool().Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (w *world) text(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var out string
	if err := w.d.Pool().QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		t.Fatalf("%s：%v", sql, err)
	}
	return out
}

type selection struct {
	sql  string
	args []any
}

func from(sql string, args ...any) selection { return selection{sql: sql, args: args} }

func (w *world) snapshot(selections ...selection) func(t *testing.T) string {
	return func(t *testing.T) string {
		t.Helper()
		parts := make([]string, len(selections))
		for i, s := range selections {
			parts[i] = w.text(t, "SELECT coalesce(string_agg(x::text, ';' ORDER BY x::text), '') FROM (SELECT * FROM "+s.sql+") x", s.args...)
		}
		return strings.Join(parts, "\n")
	}
}
