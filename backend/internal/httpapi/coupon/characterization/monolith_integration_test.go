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

func (noProducts) ProfileUsage(context.Context, int64) (map[int64]int64, error) {
	return map[int64]int64{}, nil
}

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

func newMedia() *media.Fake { return media.NewFake() }

func exposableStore(t *testing.T, d *db.DB, accountID int64) {
	t.Helper()
	if _, err := sellerfixture.ExposableStore(context.Background(), d, accountID, time.Now()); err != nil {
		t.Fatal(err)
	}
}

type sellerStores struct{ sellers *seller.Module }

func (s sellerStores) StoreFacts(ctx context.Context, storeID int64) (coupon.StoreFact, error) {
	facts, err := s.sellers.StoreFacts(ctx, storeID)
	if err != nil {
		return coupon.StoreFact{}, err
	}
	return coupon.StoreFact{
		StoreID: facts.StoreID, Currency: facts.Currency, Exists: facts.Exists, Closed: facts.Closed,
		FirstExposed: facts.FirstExposed, Suspended: facts.Suspended, Closing: facts.Closing,
	}, nil
}

type buyerExists struct{ buyers *buyer.Module }

func (b buyerExists) LockExisting(ctx context.Context, ids []int64) ([]int64, error) {
	return b.buyers.LockExisting(ctx, ids)
}

func (b buyerExists) Existing(ctx context.Context, ids []int64) ([]int64, error) {
	ps, err := b.buyers.BatchMeta(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]int64, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.BuyerID)
	}
	return out, nil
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
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()}, migrate.Module{Name: "payment", Dir: payment.Migrations()},
		migrate.Module{Name: "offboarding", Dir: offboarding.Migrations()},
		migrate.Module{Name: "delegation", Dir: delegation.Migrations()},
		migrate.Module{Name: "coupon", Dir: coupon.Migrations()},
		migrate.Module{Name: "crm", Dir: crm.Migrations()},
		migrate.Module{Name: "ordering", Dir: ordering.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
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
	sellers := seller.New(seller.Deps{
		Parties: partyfixture.DB(d),
		DB:      d, Events: bus, Jobs: queue, Identity: id, Media: newMedia(), KYCMAC: sealtest.MAC(t),
		ProductStores: noProducts{}, ProfileProducts: noProducts{}, Registry: noRegistry{}, Now: time.Now, Logger: log,
		Payment: payment.New(payment.Deps{Parties: partyfixture.DB(d), DB: d, Audit: adminaudit.New(d, time.Now), Events: bus, Jobs: queue, Now: time.Now, Logger: log}),
	})
	deletion := offboarding.New(offboarding.Deps{DB: d, Identity: id, Buyer: buyers, Seller: sellers, Orders: noAccountOrders{}, Ordering: noAccountOrders{}, Events: bus, Jobs: queue, Now: time.Now, Logger: log})
	crmModule := crm.New(crm.Deps{Parties: partyfixture.DB(d), DB: d, Jobs: queue, Buyers: buyers, Stores: sellers, NewID: uuid.NewV7, Now: time.Now, Logger: log})
	couponModule := coupon.New(coupon.Deps{Parties: partyfixture.DB(d), DB: d, StoreFacts: sellerStores{sellers}, Spending: ordering.NewReader(d, time.Now), Buyers: buyerExists{buyers}, NewID: uuid.NewV7, Now: time.Now})
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	h, err := httpapi.NewHandler(httpapi.Deps{Idempotency: &idempotency.Store{}, Procurement: &procurement.Module{}, Catalog: &catalogmod.Module{}, ImageAI: &imageai.Module{}, Assistant: &assistant.Module{},
		Ready: d.Ping, Identity: id, Seller: sellers, Social: &social.Module{}, Buyer: buyers, Images: images, Logger: log, Deletion: deletion,
		Delegation: delegation.New(delegation.Deps{Parties: partyfixture.DB(d), Events: events.NewBus(), NewID: uuid.NewV7, DB: d, Identity: id, Seller: sellers, Social: &social.Module{}, Now: time.Now, Logger: log}),
		Stats:      ch.Stats(t), WebOrigin: ch.WebOrigin(t), ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardOrders: noDashboardOrders{}, DashboardBudget: time.Minute,
		Discovery: &discovery.Module{}, ReviewQueue: &reviewqueue.Module{}, Review: &review.Module{}, CRM: crmModule, Coupon: couponModule, Cart: &cart.Module{}, Ordering: &ordering.Module{},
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
	w := who{Account: rpc.FormatID(account)}
	buyerID, err := m.buyers.CurrentBuyerID(ctx, account)
	if err != nil {
		t.Fatal(err)
	}
	w.Buyer = rpc.FormatID(buyerID)
	if withStore {
		exposableStore(t, m.db, account)
		st, err := m.sellers.CurrentStore(ctx, account)
		if err != nil {
			t.Fatal(err)
		}
		w.Store = rpc.FormatID(st.StoreID)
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
		ch.Run[Driver](t, d, []ch.Scenario[Driver]{sc})
	}
}

type noAccountOrders struct{}

func (noAccountOrders) HasUnsettledOrders(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (noAccountOrders) ListPaidStoreOrderIDs(context.Context, int64, uuid.UUID, int) ([]uuid.UUID, error) {
	return nil, nil
}

func (noAccountOrders) CancelTerminatedStoreOrder(context.Context, int64, uuid.UUID) error {
	return nil
}
