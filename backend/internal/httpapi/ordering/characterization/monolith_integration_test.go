//go:build integration

package characterization

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	httpbuyer "github.com/Will413028/hawkr/backend/internal/httpapi/buyer"
	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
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
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/jobsfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type noRestock struct{}

func (noRestock) NotifyRestocked(context.Context, catalog.RestockedSKU) error { return nil }
func (noRestock) PurgeSKUSubscriptions(context.Context, []uuid.UUID) error {
	return nil
}
func (noRestock) SubscribedSKUs(context.Context, uuid.UUID, int) ([]uuid.UUID, error) {
	return nil, nil
}

type noMatches struct{}

func (noMatches) Candidates(context.Context, db.DBTX, time.Time, int64, contentkind.Kind) ([]contentmatch.Candidate, error) {
	return nil, nil
}

type noOwners struct{}

func (noOwners) ContactEmail(context.Context, int64) (identity.ContactEmail, bool, error) {
	return identity.ContactEmail{}, false, nil
}

type noReviewOrders struct{}

func (noReviewOrders) OrderForReview(context.Context, string) (review.OrderForReview, error) {
	return review.OrderForReview{}, review.ErrOrderNotFound
}

type couponStores struct{ sellers *seller.Module }

func (s couponStores) StoreFacts(ctx context.Context, storeID int64) (coupon.StoreFact, error) {
	f, err := s.sellers.StoreFacts(ctx, storeID)
	if err != nil {
		return coupon.StoreFact{}, err
	}
	return coupon.StoreFact{
		StoreID: f.StoreID, Currency: f.Currency, Exists: f.Exists, Closed: f.Closed,
		FirstExposed: f.FirstExposed, Suspended: f.Suspended, Closing: f.Closing,
	}, nil
}

type couponBuyers struct{ buyers *buyer.Module }

func (b couponBuyers) LockExisting(ctx context.Context, ids []int64) ([]int64, error) {
	return b.buyers.LockExisting(ctx, ids)
}

func (b couponBuyers) Existing(ctx context.Context, ids []int64) ([]int64, error) {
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
	db       *db.DB
	identity *identity.Module
	buyers   *buyer.Module
	sellers  *seller.Module
	catalog  *catalog.Module
	ordering *ordering.Module
	payments *payment.Module
	charge   *payment.ChargeFake
	offset   atomic.Int64
	srv      *httptest.Server
}

func (m *monolith) now() time.Time { return time.Now().Add(time.Duration(m.offset.Load())) }

func calendarCSV(year int) string {
	var b strings.Builder
	b.WriteString("西元日期,星期,是否放假,備註\n")
	for d := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC); d.Year() == year; d = d.AddDate(0, 0, 1) {
		flag := "0"
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			flag = "2"
		}
		fmt.Fprintf(&b, "%s,一,%s,\n", d.Format("20060102"), flag)
	}
	return b.String()
}

func startMonolith(t *testing.T) *monolith {
	t.Helper()
	d, checker := pg.NewDBWithChecker(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: bizcalendar.Schema, Dir: bizcalendar.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
		migrate.Module{Name: contentmatch.Schema, Dir: contentmatch.Migrations()},
		migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()},
		migrate.Module{Name: idempotency.Schema, Dir: idempotency.Migrations()},
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "delegation", Dir: delegation.Migrations()},
		migrate.Module{Name: "payment", Dir: payment.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "offboarding", Dir: offboarding.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		migrate.Module{Name: "review", Dir: review.Migrations()},
		migrate.Module{Name: "catalog", Dir: catalog.Migrations()},
		migrate.Module{Name: "cart", Dir: cart.Migrations()},
		migrate.Module{Name: "coupon", Dir: coupon.Migrations()},
		migrate.Module{Name: "ordering", Dir: ordering.Migrations()},
	))
	t.Cleanup(func() {
		if errs := checker.Errors(); len(errs) != 0 {
			t.Errorf("lockorder checker 無法分析 SQL：%v", errs)
		}
		if violations := checker.Violations(); len(violations) != 0 {
			t.Errorf("鎖順序倒退：%v", violations)
		}
	})
	m := &monolith{db: d, charge: payment.NewChargeFake()}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	bus := events.NewBus()
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	id := identity.New(identity.Deps{DB: d, Events: bus, Now: time.Now, Logger: log})
	buyers := buyer.New(buyer.Deps{DB: d, Events: bus, Now: m.now, Logger: log})
	events.Subscribe(bus, buyers.OnAccountCreated)
	med := mediatest.NewFake()
	audit := adminaudit.New(d, m.now)
	calendar := bizcalendar.New(d, audit)
	for y := time.Now().Year(); y <= time.Now().Year()+2; y++ {
		if _, err := calendar.Import(t.Context(), adminaudit.Actor{AdminID: 1, Action: "seed"}, y, calendarCSV(y)); err != nil {
			t.Fatal(err)
		}
	}
	sellers, err := sellerfixture.NewModuleWithEvents(d, bus, m.now)
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.NewWithPorts(catalog.Ports{
		StoreAccounts: partyfixture.DB(d).Stores,
		DB:            d, NewID: uuid.NewV7, Now: m.now, Media: med, Fingerprints: med, ContentMatch: contentmatch.New(d, m.now, uuid.NewV7),
		MeasureLinkedAccountIDs: func(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error) { return nil, nil },
		Events:                  bus,
		HasActiveMeasure:        func(context.Context, uuid.UUID) (bool, error) { return false, nil },
		HasOpenMatchReview:      func(context.Context, uuid.UUID) (bool, error) { return false, nil },
		ShippingFeeConfigured:   sellers.ShippingFeeConfigured,
		ShippingProfileInStore:  sellers.ShippingProfileInStore,
		StoreAccount: func(ctx context.Context, storeID int64) (int64, error) {
			s, err := sellers.Store(ctx, storeID)
			return s.AccountID, err
		},
		LockStoreNotRetired: sellers.LockNotRetired,
		StoreCurrency:       sellers.StoreCurrency,
		Jobs:                queue,
		MatchCandidates:     noMatches{},
		AssessRepost: func(context.Context, seller.AssessRepostInput) (seller.AssessRepostResult, error) {
			return seller.AssessRepostResult{}, nil
		},
		Restock: noRestock{},
		Logger:  log,
	})
	crt := cart.New(cart.Deps{BuyerAccounts: partyfixture.DB(d).Buyers, DB: d, Catalog: cat, Stores: sellers, Jobs: jobsfixture.Discard{}, Buyers: buyers, Now: m.now})
	coup := coupon.New(coupon.Deps{Parties: partyfixture.DB(d), DB: d, StoreFacts: couponStores{sellers}, Spending: ordering.NewReader(d, m.now), Buyers: couponBuyers{buyers}, Events: bus, NewID: uuid.NewV7, Now: m.now})
	payments := payment.New(payment.Deps{
		DB: d, Events: bus, Jobs: queue, Inbox: inbox.New(inbox.Deps{DB: d, Jobs: queue, Now: m.now, Logger: log}), Audit: audit,
		Provider: payment.NewFake(), Identity: noOwners{}, Charge: m.charge, Now: m.now, Logger: log,
	})
	ord := ordering.NewWithPorts(ordering.Ports{
		Parties: partyfixture.DB(d),
		DB:      d, Events: bus, Jobs: queue, Calendar: calendar, Buyers: buyers, Stores: sellers, Catalog: cat, Cart: crt, Coupon: coup,
		Payments: payments, Media: med, NewID: uuid.NewV7, Now: m.now, Logger: log,
	})
	events.Subscribe(bus, ord.OnPaymentChanged)
	events.SubscribeNamed(bus, ordering.SellerOrdersChangedSubscriber, func(context.Context, ordering.SellerOrdersChanged) error { return nil })
	reviews := review.New(review.Deps{
		Parties: partyfixture.DB(d),
		DB:      d, Events: bus, Media: med, Jobs: queue, Buyers: buyers, Stores: sellers, Orders: noReviewOrders{}, Catalog: cat,
		NewID: uuid.NewV7, Now: m.now, Logger: log,
	})

	workers := river.NewWorkers()
	ord.AddWorkers(workers)
	payments.AddWorkers(workers)
	runner, err := jobs.NewWorker(d, workers, map[string]int{river.QueueDefault: 4}, nil, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	runCtx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = runner.Run(runCtx)
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})

	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	deletion := offboarding.New(offboarding.Deps{DB: d, Identity: id, Buyer: buyers, Seller: sellers, Orders: ordering.NewReader(d, m.now), Ordering: ord, Events: bus, Jobs: queue, Now: m.now, Logger: log})
	h, err := httpapi.NewHandler(httpapi.Deps{
		Ready: d.Ping, Identity: id, Buyer: buyers, Seller: sellers, Catalog: cat, Ordering: ord, Payment: payments, Review: reviews, Cart: crt, Coupon: coup,
		Idempotency: idempotency.NewStore(idempotency.Deps{DB: d, Now: m.now}), Images: images, Logger: log, Deletion: deletion,
		Delegation: delegation.New(delegation.Deps{StoreAccounts: partyfixture.DB(d).Stores, Events: events.NewBus(), NewID: uuid.NewV7, DB: d, Identity: id, Seller: sellers, Social: &social.Module{}, Now: m.now, Logger: log}),
		Stats:      ch.Stats(t), WebOrigin: ch.WebOrigin(t), ClosingOrders: ordering.NewReader(d, m.now), DashboardOrders: noDashboardOrders{}, DashboardBudget: time.Minute,
		BuyerPorts:  httpbuyer.Ports{Stores: sellers},
		Procurement: &procurement.Module{}, ImageAI: &imageai.Module{}, Assistant: &assistant.Module{}, Social: &social.Module{},
		Discovery: &discovery.Module{}, ReviewQueue: &reviewqueue.Module{}, CRM: &crm.Module{}, IM: &im.Module{},
		BizCalendar: calendar, Moderation: &moderation.Module{}, Notification: &notification.Module{},
	})
	if err != nil {
		t.Fatal(err)
	}
	m.identity, m.buyers, m.sellers, m.catalog, m.ordering, m.payments = id, buyers, sellers, cat, ord, payments
	m.srv = httptest.NewServer(h)
	t.Cleanup(m.srv.Close)
	return m
}

func (m *monolith) newCustomer(t *testing.T, withStore bool) (string, who) {
	t.Helper()
	ctx := t.Context()
	account, token, err := m.identity.DevNewSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w := who{Account: account}
	if w.Buyer, err = m.buyers.CurrentBuyerID(ctx, account); err != nil {
		t.Fatal(err)
	}
	if withStore {
		if w.Store, err = exposableStore(ctx, m, account); err != nil {
			t.Fatal(err)
		}
	}
	return token, w
}

func TestMonolith(t *testing.T) {
	m := startMonolith(t)
	for _, sc := range scenarios {
		m.offset.Store(0)
		tokens := map[ch.Caller]string{}
		ids := map[ch.Caller]who{}
		for _, c := range []ch.Caller{ch.Buyer, ch.Buyer2, ch.Seller, ch.Seller2} {
			tokens[c], ids[c] = m.newCustomer(t, c == ch.Seller || c == ch.Seller2)
		}
		ch.Run[Driver](t, newConnectDriver(m.srv.Client(), m, tokens, ids), []ch.Scenario[Driver]{sc})
	}
}

type noDashboardOrders struct{}

func (noDashboardOrders) SalesStats(context.Context, int64, []httpseller.SalesWindow) ([]httpseller.SalesStats, error) {
	return nil, errors.New("not used")
}

func (noDashboardOrders) StatusCounts(context.Context, int64) (httpseller.OrderStatusCounts, error) {
	return httpseller.OrderStatusCounts{}, errors.New("not used")
}
