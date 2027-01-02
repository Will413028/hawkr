//go:build integration

package characterization

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	httpbuyer "github.com/Will413028/hawkr/backend/internal/httpapi/buyer"
	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	"github.com/Will413028/hawkr/backend/internal/httpapi/httpapitest"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type monolith struct {
	uploads  *httpapitest.Uploads
	db       *db.DB
	identity *identity.Module
	buyers   *buyer.Module
	sellers  *seller.Module
	catalog  *catalog.Module
	ordering *ordering.Module
	payments *payment.Module
	charge   *paymenttest.ChargeFake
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
	d, checker := pg.NewDBWithChecker(t, httpapitest.Migrations()...)
	t.Cleanup(func() {
		if errs := checker.Errors(); len(errs) != 0 {
			t.Errorf("lockorder checker 無法分析 SQL：%v", errs)
		}
		if violations := checker.Violations(); len(violations) != 0 {
			t.Errorf("鎖順序倒退：%v", violations)
		}
	})
	m := &monolith{db: d, charge: paymenttest.NewChargeFake()}
	log := slog.New(slog.DiscardHandler)
	bus := events.NewBus()
	stack := httpapitest.New(t, d, bus, httpapitest.Options{
		Now: m.now, IdentityNow: time.Now, Logger: log,
		Payments: paymenttest.Provider(paymenttest.NewFake()), Charges: paymenttest.ChargeProvider(m.charge),
	})
	id, buyers, sellers, cat, ord, payments := stack.Identity, stack.Buyer, stack.Seller, stack.Catalog, stack.Ordering, stack.Payment
	m.uploads = httpapitest.NewUploads(d, stack.Media)
	events.Subscribe(bus, buyers.OnAccountCreated)
	calendar := stack.Calendar
	for y := time.Now().Year(); y <= time.Now().Year()+2; y++ {
		if _, err := calendar.Import(t.Context(), adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "seed"}, y, calendarCSV(y)); err != nil {
			t.Fatal(err)
		}
	}
	events.Subscribe(bus, ord.OnPaymentChanged)
	events.SubscribeNamed(bus, ordering.SellerOrdersChangedSubscriber, func(context.Context, ordering.SellerOrdersChanged) error { return nil })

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
	h, err := httpapi.NewHandler(httpapi.Deps{
		Prospect: &prospect.Module{},
		Ready:    d.Ping, Identity: id, Buyer: buyers, Seller: sellers, Shipping: stack.Shipping, Catalog: cat, Ordering: ord, Payment: payments, Review: stack.Review, Cart: stack.Cart, Coupon: stack.Coupon,
		Idempotency: stack.Idempotency, Images: images, Logger: log, Deletion: stack.Offboarding,
		Delegation: stack.Delegation,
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
		ch.Run[*connectDriver](t, newConnectDriver(m.srv.Client(), m, tokens, ids), []ch.Scenario[*connectDriver]{sc})
	}
}

type noDashboardOrders struct{}

func (noDashboardOrders) SalesStats(context.Context, ids.StoreID, []httpseller.SalesWindow) ([]httpseller.SalesStats, error) {
	return nil, errors.New("not used")
}

func (noDashboardOrders) StatusCounts(context.Context, ids.StoreID) (httpseller.OrderStatusCounts, error) {
	return httpseller.OrderStatusCounts{}, errors.New("not used")
}
