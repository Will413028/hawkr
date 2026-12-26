//go:build integration

package characterization

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	httpbuyer "github.com/Will413028/hawkr/backend/internal/httpapi/buyer"
	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	catalogmod "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type noProducts struct{}

func (noProducts) StoreIDs(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error) {
	return nil, nil
}

type noRegistry struct{}

func (noRegistry) Lookup(context.Context, string) (gcis.Registration, bool, error) {
	return gcis.Registration{}, false, nil
}

type noDashboardOrders struct{}

func (noDashboardOrders) SalesStats(context.Context, int64, []httpseller.SalesWindow) ([]httpseller.SalesStats, error) {
	return nil, errors.New("not used")
}

func (noDashboardOrders) StatusCounts(context.Context, int64) (httpseller.OrderStatusCounts, error) {
	return httpseller.OrderStatusCounts{}, errors.New("not used")
}

func newMedia() *mediatest.Fake { return mediatest.NewFake() }

func exposableStore(t *testing.T, d *db.DB, accountID int64) {
	t.Helper()
	if _, err := sellerfixture.ExposableStore(context.Background(), d, accountID, time.Now()); err != nil {
		t.Fatal(err)
	}
}

type monolith struct {
	db         *db.DB
	identity   *identity.Module
	srv        *httptest.Server
	adminToken string
	delegation *delegation.Module
}

func startMonolith(t *testing.T) *monolith {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		sellerfixture.MediaMigration(),
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()}, migrate.Module{Name: "payment", Dir: payment.Migrations()},
		migrate.Module{Name: "offboarding", Dir: offboarding.Migrations()},
		migrate.Module{Name: "delegation", Dir: delegation.Migrations()},
		migrate.Module{Name: "preservation", Dir: preservation.Migrations()},
		migrate.Module{Name: "social", Dir: social.Migrations()},
		migrate.Module{Name: "moderation", Dir: moderation.Migrations()},
		migrate.Module{Name: "review", Dir: review.Migrations()},
		migrate.Module{Name: "im", Dir: im.Migrations()},
		migrate.Module{Name: idempotency.Schema, Dir: idempotency.Migrations()},
	))
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	dev, err := identity.NewDevAuth(nil)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	bus := events.NewBus()
	id := identity.New(identity.Deps{DB: d, Events: bus, Providers: identity.Providers{Admin: dev.Admins()}, Now: time.Now, Logger: log})
	buyers := buyer.New(buyer.Deps{DB: d, Events: bus, Now: time.Now, Logger: log})
	events.Subscribe(bus, buyers.OnAccountCreated)
	fakeMedia := newMedia()
	sellers := sellerfixture.SellerWithFakes(seller.Deps{DB: d, Events: bus, Identity: id, KYCMAC: sealtest.MAC(t), ProductStores: noProducts{}, Now: time.Now, Logger: log, Payment: sellerfixture.PaymentWithQueue(payment.Deps{DB: d, Audit: adminaudit.New(d, time.Now), Events: bus, Now: time.Now, Logger: log}, queue)}, sellerfixture.SellerFakes{Jobs: queue, Media: fakeMedia, Registry: noRegistry{}})
	deletion := offboarding.NewWithPorts(offboarding.Ports{DB: d, Identity: id, Buyer: buyers, Seller: sellers, Orders: noAccountOrders{}, Ordering: noAccountOrders{}, Events: bus, Jobs: queue, Now: time.Now, Logger: log})
	delegationDeps := delegation.Deps{DB: d, Events: bus, Identity: id, Seller: seller.NewReader(d, time.Now), NewID: uuid.NewV7, Now: time.Now, Logger: log}
	socialPorts := social.PortsOf(social.Deps{DB: d, Events: bus, NewID: uuid.NewV7, Now: time.Now, Logger: log})
	socialPorts.Parties = partyfixture.DB(d)
	socialPorts.Media = ownerMedia{}
	socialPorts.Fingerprints = fakeMedia
	socialPorts.Jobs = queue
	socialPorts.Buyers = buyers
	socialPorts.Stores = sellers
	socialPorts.StoreBlocks = sellers
	socialPorts.HasOpenMatchReview = func(ctx context.Context, postID uuid.UUID) (bool, error) {
		return sellers.HasOpenMatchReview(ctx, seller.ContentRef{Kind: seller.ContentPost, ID: postID})
	}
	socialModule := social.NewWithPorts(socialPorts)
	delegationDeps.Social = socialModule
	delegationPorts := delegation.PortsOf(delegationDeps)
	delegationPorts.Jobs = queue
	delegations := delegation.NewWithPorts(delegationPorts)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, delegations.OnPostCreated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, delegations.OnPostPublished)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, delegations.OnPostScheduled)
	events.Subscribe(bus, socialModule.OnMeasureCreated)
	events.Subscribe(bus, socialModule.OnMeasureRevoked)
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	h, err := httpapi.NewHandler(httpapi.Deps{Idempotency: idempotency.NewStore(idempotency.Deps{DB: d, Now: time.Now}), Procurement: &procurement.Module{}, Catalog: &catalogmod.Module{}, ImageAI: &imageai.Module{}, Assistant: &assistant.Module{},
		Ready: d.Ping, Identity: id, Seller: sellers, Social: socialModule, Buyer: buyers, Images: images, Logger: log, Deletion: deletion,
		Delegation: delegations, Stats: ch.Stats(t), WebOrigin: ch.WebOrigin(t), ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardOrders: noDashboardOrders{}, DashboardBudget: time.Minute,
		Discovery: &discovery.Module{}, ReviewQueue: &reviewqueue.Module{}, Review: &review.Module{}, CRM: &crm.Module{}, Coupon: &coupon.Module{}, Cart: &cart.Module{}, Ordering: &ordering.Module{}, IM: im.New(im.Deps{DB: d, Orders: ordering.NewReader(d, time.Now), Buyers: buyers, Stores: sellers, Now: time.Now, NewID: uuid.NewV7}), BizCalendar: &bizcalendar.Store{}, Payment: &payment.Module{}, Moderation: &moderation.Module{}, Notification: &notification.Module{},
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
	return &monolith{db: d, identity: id, srv: srv, adminToken: adminToken, delegation: delegations}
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
		ch.Run[Driver](t, newConnectDriver(m.srv.Client(), m.srv.URL, tokens), []ch.Scenario[Driver]{sc})
	}
}

type noAccountOrders struct{}

func (noAccountOrders) OpenOrderBetween(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (noAccountOrders) HasUnsettledOrders(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (noAccountOrders) ListPaidStoreOrderIDs(context.Context, int64, uuid.UUID, int) ([]uuid.UUID, error) {
	return nil, nil
}

func (noAccountOrders) CancelTerminatedStoreOrder(context.Context, int64, uuid.UUID) error {
	return nil
}

type ownerMedia struct{}

func (ownerMedia) Confirm(_ context.Context, _ media.Uploader, token string, _ media.Visibility) (media.ConfirmedAsset, error) {
	return media.ConfirmedAsset{ID: uuid.NewV7(), ObjectKey: "post/" + token + ".jpg", Visibility: media.VisibilityPublic}, nil
}

func (ownerMedia) MarkDeleted(context.Context, []uuid.UUID) error { return nil }

func (ownerMedia) CopyToSecure(context.Context, media.Uploader, uuid.UUID) (uuid.UUID, error) {
	return uuid.NewV7(), nil
}
