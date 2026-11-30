//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	"github.com/Will413028/hawkr/backend/internal/legacy/bizcalendarrelay"
	"github.com/Will413028/hawkr/backend/internal/legacy/buyerconsumer"
	"github.com/Will413028/hawkr/backend/internal/legacy/crmconsumer"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/coupon/couponconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/invoiceservice"
	"github.com/Will413028/hawkr/backend/internal/modules/accountdeletion"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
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
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

type assemblyFixture struct {
	db     *db.DB
	bus    *events.Bus
	queue  *jobs.Client
	buyer  *buyer.Module
	seller *seller.Module
	coupon *coupon.Module
	crm    *crm.Module
	logger *slog.Logger
}

type assemblyJobArgs struct{ name string }

func (a assemblyJobArgs) Kind() string { return a.name }

func newAssemblyFixture(t *testing.T) assemblyFixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	buyers := buyer.New(buyer.Deps{DB: d, Events: bus, Now: time.Now, Logger: logger})
	sellers := new(seller.Module)
	coupons := newCoupon(d, sellers, buyers, bus)
	crmModule := newCRM(d, bus, queue, buyers, sellers, logger)
	return assemblyFixture{db: d, bus: bus, queue: queue, buyer: buyers, seller: sellers, coupon: coupons, crm: crmModule, logger: logger}
}

func (f assemblyFixture) events(calendarRelay bool) appEventWiring {
	return appEventWiring{
		moduleEventWiring: moduleEventWiring{
			Bus: f.bus, DB: f.db, Logger: f.logger, Jobs: f.queue, Coupon: f.coupon, Review: new(review.Module),
			IM: new(im.Module), CRM: f.crm, Social: new(social.Module), ImageAI: new(imageai.Module),
			Delegation: new(delegation.Module), Moderation: new(moderation.Retention), Notification: new(notification.Module),
		},
		Buyer: f.buyer, Seller: f.seller, Catalog: new(catalog.Module), CalendarRelay: calendarRelay,
	}
}

func testHandlerDeps(t *testing.T, f assemblyFixture) httpapi.Deps {
	return httpapi.Deps{
		ImageAI: new(imageai.Module), Assistant: new(assistant.Module), CRM: f.crm, Coupon: f.coupon, Buyer: f.buyer,
		Social: new(social.Module), Moderation: new(moderation.Module), Notification: new(notification.Module), Procurement: nil,
		Ready:      func(context.Context) error { return nil },
		Delegation: delegation.New(delegation.Deps{Seller: f.seller, Social: new(social.Module)}),
		Deletion:   new(accountdeletion.Module), Seller: f.seller, Stats: characterize.Stats(t),
		WebOrigin: characterize.WebOrigin(t), Images: characterize.Images(t), DashboardOrders: noDashboardOrders{},
		Discovery: new(discovery.Module), ReviewQueue: new(reviewqueue.Module), Review: new(review.Module),
		IM: new(im.Module), Identity: new(identity.Module), BizCalendar: new(bizcalendar.Store), Payment: new(payment.Module),
	}
}

func TestServeAssemblyBuildsCouponRouteAndLifecycleGraph(t *testing.T) {
	f := newAssemblyFixture(t)
	graph, err := assembleServeGraph(serveAssemblyDeps{
		Events: f.events(true), Coupon: f.coupon, Buyer: f.buyer, Seller: f.seller, CRM: f.crm, DB: f.db, Jobs: f.queue,
		Logger: f.logger, HandlerDeps: testHandlerDeps(t, f), IMRun: func(context.Context) error { return nil },
		NotificationRun: func(context.Context) error { return nil }, MountLegacy: func(*http.ServeMux) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !events.HasNamed[buyer.BuyerDeleted](graph.bus, "coupon.buyer_deleted") {
		t.Fatal("serve graph is missing coupon BuyerDeleted subscriber")
	}
	if !events.HasNamed[bizcalendar.CalendarImported](graph.bus, "bizcalendar.relay_imported") {
		t.Fatal("serve graph is missing the calendar import relay subscriber")
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, couponconnect.CouponServiceValidateCouponProcedure, strings.NewReader("{"))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Connect-Protocol-Version", "1")
	response := httptest.NewRecorder()
	graph.legacyMux.ServeHTTP(response, request)
	if response.Code == http.StatusNotFound || response.Code == http.StatusOK {
		t.Fatalf("coupon Connect procedure returned %d: %s", response.Code, response.Body.String())
	}
	if graph.handler == nil || len(graph.connectHandlers) != 1 {
		t.Fatalf("serve handlers = %v, HTTP handler = %T", graph.connectHandlers, graph.handler)
	}
	if graph.handlerDeps.Procurement != graph.procurement || graph.handlerDeps.BuyerPorts.CRM != f.crm || graph.hub != graph.procurement {
		t.Fatal("serve graph did not wire procurement, its hub, and CRM buyer ports")
	}
	if graph.procurementDeps.DB != f.db || graph.procurementDeps.Jobs != f.queue || graph.procurementDeps.Entitlements != f.buyer ||
		graph.procurementDeps.Sellers != f.seller || graph.procurementDeps.Stores != f.seller || graph.procurementDeps.Events != f.bus {
		t.Fatal("serve procurement dependencies do not use the assembled DB, jobs, bus, buyer, and seller")
	}
	if len(graph.periodic) != 0 {
		t.Fatalf("serve scheduled worker periodic jobs: %v", graph.periodic)
	}
	serveClient, err := jobs.NewWorker(f.db, graph.workers, map[string]int{river.QueueDefault: 1}, graph.periodic)
	if err != nil {
		t.Fatal(err)
	}
	if err := serveClient.Enqueue(t.Context(), assemblyJobArgs{name: "procurement.order_provisioning"}, &river.InsertOpts{Queue: river.QueueDefault}); err == nil {
		t.Fatal("serve graph registered a procurement order worker")
	}
	runnerNames := []string{graph.composition.runners[0].name, graph.composition.runners[1].name}
	if !slices.Equal(runnerNames, []string{"im", "notification"}) {
		t.Fatalf("serve runners = %v", runnerNames)
	}
}

func TestWorkerAssemblyRegistersRiverKindsPeriodicsAndDistinctConsumers(t *testing.T) {
	f := newAssemblyFixture(t)
	var ran []string
	orderPort := procurementOrders{&fakeRfqOrders{}}
	graph := assembleWorkerGraph(workerAssemblyDeps{
		Events: f.events(false), DB: f.db, Queue: f.queue, Buyer: f.buyer, Model: llm.Model{},
		Catalog: new(catalog.Module), Sellers: f.seller, Orders: orderPort,
		Coupon: f.coupon, CRM: f.crm, Review: new(review.Module), Jobs: f.queue,
		Calendar: bizcalendar.New(f.db, adminaudit.New(f.db, time.Now), f.bus), Invoices: new(invoiceservice.Client), Logger: f.logger,
		BuyerConsumer: new(buyerconsumer.Consumer), CRMConsumer: new(crmconsumer.Consumer),
		BuyerConsumerRun:  func(context.Context) { ran = append(ran, "buyer") },
		CRMConsumerRun:    func(context.Context) { ran = append(ran, "crm") },
		CouponConsumerRun: func(context.Context) { ran = append(ran, "coupon") },
	})
	if !events.HasNamed[buyer.BuyerDeleted](graph.bus, "coupon.buyer_deleted") {
		t.Fatal("worker graph is missing coupon BuyerDeleted subscriber")
	}
	if !events.HasNamed[seller.StoreRetired](graph.bus, "crm.store_retired") {
		t.Fatal("worker graph is missing the CRM store retirement subscriber")
	}
	if !events.HasNamed[review.ReviewCreated](graph.bus, "review.relay_created") {
		t.Fatal("worker graph is missing the review relay subscriber")
	}
	if graph.procurementDeps.DB != f.db || graph.procurementDeps.Jobs != f.queue || graph.procurementDeps.Entitlements != f.buyer ||
		graph.procurementDeps.Sellers != f.seller || graph.procurementDeps.Orders != orderPort || graph.procurementDeps.Events != f.bus {
		t.Fatal("worker procurement dependencies do not use the assembled DB, jobs, bus, buyer, seller, and order port")
	}
	periodicWant := len(graph.procurement.PeriodicJobs()) + len(graph.procurement.OrderPeriodicJobs()) + len(f.crm.PeriodicJobs()) + len(f.coupon.PeriodicJobs()) + len(bizcalendarrelay.PeriodicJobs())
	if len(graph.periodic) != periodicWant {
		t.Fatalf("worker periodic jobs = %d, expected module schedules %d", len(graph.periodic), periodicWant)
	}
	queues := map[string]int{river.QueueDefault: 1}
	client, err := jobs.NewWorker(f.db, graph.workers, queues, graph.periodic)
	if err != nil {
		t.Fatal(err)
	}
	wantKinds := []string{
		"coupon.expiry_reminder", "procurement.run", "procurement.order_provisioning", "crm.erase_party", "crm.erase_sweep",
		"legacy.review_created", "legacy.bizcalendar_push", "legacy.buyer_order_completed",
		"legacy.crm_order_completed", "legacy.crm_refund_completed",
	}
	for _, kind := range wantKinds {
		if err := client.Enqueue(t.Context(), assemblyJobArgs{name: kind}, &river.InsertOpts{Queue: river.QueueDefault}); err != nil {
			t.Errorf("River rejected registered kind %q: %v", kind, err)
		}
	}
	wantConsumers := []string{"buyer", "crm", "coupon"}
	gotConsumers := make([]string, 0, len(graph.consumers))
	for _, consumer := range graph.consumers {
		gotConsumers = append(gotConsumers, consumer.name)
		consumer.run(t.Context())
	}
	if !slices.Equal(gotConsumers, wantConsumers) || !slices.Equal(ran, wantConsumers) {
		t.Fatalf("consumer registrations = %v, runs = %v", gotConsumers, ran)
	}
}

var _ procurement.OrderCreator = procurementOrders{}
