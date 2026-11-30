// Package app composes the monolith's modules, handlers, workers, consumers, and infrastructure.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	httpbuyer "github.com/Will413028/hawkr/backend/internal/httpapi/buyer"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/legacy/accountservice"
	"github.com/Will413028/hawkr/backend/internal/legacy/bizcalendarrelay"
	"github.com/Will413028/hawkr/backend/internal/legacy/buyerconsumer"
	"github.com/Will413028/hawkr/backend/internal/legacy/buyerrelay"
	"github.com/Will413028/hawkr/backend/internal/legacy/buyerserver"
	"github.com/Will413028/hawkr/backend/internal/legacy/couponconsumer"
	"github.com/Will413028/hawkr/backend/internal/legacy/couponserver"
	"github.com/Will413028/hawkr/backend/internal/legacy/crmconsumer"
	"github.com/Will413028/hawkr/backend/internal/legacy/delegationservice"
	"github.com/Will413028/hawkr/backend/internal/legacy/gatewayproxy"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/account/accountconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/buyer/buyerconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/coupon/couponconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/payment/paymentconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/seller/sellerconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/invoiceservice"
	"github.com/Will413028/hawkr/backend/internal/legacy/orderservice"
	"github.com/Will413028/hawkr/backend/internal/legacy/paymentserver"
	"github.com/Will413028/hawkr/backend/internal/legacy/rabbitmq"
	"github.com/Will413028/hawkr/backend/internal/legacy/reviewrelay"
	"github.com/Will413028/hawkr/backend/internal/legacy/sellerrelay"
	"github.com/Will413028/hawkr/backend/internal/legacy/sellerserver"
	"github.com/Will413028/hawkr/backend/internal/modules/accountdeletion"
	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/content"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
)

const shutdownTimeout = 30 * time.Second

const usage = "可用的子命令：serve、worker、migrate、dev-token、dev-seed、reannounce-exposures、delegation-eligibility、admin-role、admin-audit、social-recount"

type ServeApp struct {
	run      func(context.Context) error
	shutdown func(context.Context) error
	cleanup  func()
}

type serveRunner struct {
	name string
	run  func(context.Context) error
}

type procurementHubRunner interface {
	RunHub(context.Context) error
}

type serveComposition struct {
	stopHub func()
	runners []serveRunner
}

func newServeRunners(imRun, notificationRun func(context.Context) error) []serveRunner {
	return []serveRunner{{name: "im", run: imRun}, {name: "notification", run: notificationRun}}
}

type serveGraph struct {
	bus             *events.Bus
	handler         http.Handler
	legacyMux       *http.ServeMux
	connectHandlers []http.Handler
	workers         *river.Workers
	periodic        []*river.PeriodicJob
	hub             procurementHubRunner
	procurement     *procurement.Module
	procurementDeps procurement.Deps
	handlerDeps     httpapi.Deps
	composition     serveComposition
}

type serveAssemblyDeps struct {
	Events          appEventWiring
	Coupon          *coupon.Module
	Buyer           *buyer.Module
	Seller          *seller.Module
	CRM             *crm.Module
	DB              *db.DB
	Jobs            procurement.JobQueue
	Logger          *slog.Logger
	HandlerDeps     httpapi.Deps
	IMRun           func(context.Context) error
	NotificationRun func(context.Context) error
	MountLegacy     func(*http.ServeMux)
}

func assembleServeGraph(deps serveAssemblyDeps) (serveGraph, error) {
	subscribeAppEvents(deps.Events)
	procurementDeps := procurementServeDeps(deps.DB, deps.Jobs, deps.Buyer, deps.Seller, deps.Events.Bus, deps.Logger)
	procurementModule := procurement.New(procurementDeps)
	deps.HandlerDeps.Procurement = procurementModule
	deps.HandlerDeps.BuyerPorts.CRM = deps.CRM
	handler, err := httpapi.NewHandler(deps.HandlerDeps)
	if err != nil {
		return serveGraph{}, err
	}
	path, couponHandler := couponconnect.NewCouponServiceHandler(couponserver.New(deps.Coupon, deps.Logger))
	legacyMux := http.NewServeMux()
	legacyMux.Handle(path, couponHandler)
	deps.MountLegacy(legacyMux)
	return serveGraph{
		bus: deps.Events.Bus, handler: handler, legacyMux: legacyMux,
		connectHandlers: []http.Handler{couponHandler}, workers: river.NewWorkers(), hub: procurementModule, procurement: procurementModule,
		procurementDeps: procurementDeps, handlerDeps: deps.HandlerDeps,
		composition: serveComposition{
			runners: newServeRunners(deps.IMRun, deps.NotificationRun),
		},
	}, nil
}

func runServeRunners(ctx context.Context, runners []serveRunner) error {
	runs := make([]func(context.Context) error, len(runners))
	for i, runner := range runners {
		runs[i] = runner.run
	}
	return joinRuns(runs...)(ctx)
}

func (a *ServeApp) Run(ctx context.Context) error {
	serveErr := a.run(ctx)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	shutdownErr := a.shutdown(shutdownCtx)
	a.cleanup()
	return errors.Join(serveErr, shutdownErr)
}

func RunMain() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "hawkr:", err)
		return 1
	}
	return 0
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("缺少子命令（" + usage + "）")
	}
	switch args[0] {
	case "serve":
		return runServe(ctx)
	case "worker":
		return runWorker(ctx)
	case "migrate":
		return runMigrate(ctx)
	case "dev-token":
		return runDevToken(ctx, args[1:], os.Stdout, os.Stderr)
	case "dev-seed":
		return runDevSeed(ctx, args[1:], os.Stdout)
	case "reannounce-exposures":
		return runReannounceExposures(ctx, args[1:], os.Stdout)
	case "delegation-eligibility":
		return runDelegationEligibility(ctx, args[1:])
	case "admin-role":
		return runAdminRole(ctx, args[1:], os.Stdout)
	case "admin-audit":
		return runAdminAudit(ctx, args[1:], os.Stdout)
	case "social-recount":
		return runSocialRecount(ctx, os.Stdout)
	default:
		return fmt.Errorf("未知的子命令 %q（%s）", args[0], usage)
	}
}

func dbConfig(e *config.Env) db.Config {
	return db.Config{
		URL:                e.String("DATABASE_URL"),
		MaxConns:           e.Int32("DB_MAX_CONNS", 10),
		ConnectRetryBudget: e.Duration("DB_CONNECT_RETRY_BUDGET", 60*time.Second),
	}
}

func runServe(ctx context.Context) error {
	app, err := NewServeApp(ctx)
	if err != nil {
		return err
	}
	return app.Run(ctx)
}

func NewServeApp(ctx context.Context) (*ServeApp, error) {
	e := config.NewEnv()
	addr := e.StringOr("HTTP_ADDR", ":8080")
	dbc := dbConfig(e)
	internalSecret := e.StringOr("INTERNAL_SERVICE_HMAC_SECRET", "")
	mediaOrigin := e.String("MEDIA_ORIGIN")
	webOrigin := e.String("PUBLIC_WEB_ORIGIN")
	gatewayURL := e.String("GATEWAY_URL")
	legacyAddr := e.String("LEGACY_GRPC_ADDR")
	orderAddr := e.String("ORDER_SERVICE_ADDR")
	origins := e.List("CORS_ALLOWED_ORIGINS")
	originAuth := httpapi.OriginAuth{
		Main: []byte(e.StringOr("ORIGIN_AUTH_SECRET", "")),
		Prev: []byte(e.StringOr("ORIGIN_AUTH_SECRET_PREV", "")),
		CI:   []byte(e.StringOr("ORIGIN_AUTH_CI_SECRET", "")),
	}
	clientIP := httpapi.ClientIP{Header: e.StringOr("CLIENT_IP_HEADER", "")}
	log := newLogger()
	verifierCtx, stopVerifiers := context.WithCancel(context.WithoutCancel(ctx))
	var d *db.DB
	var stopProcurementHub func()
	var stopAssistant func() bool
	var assistantModule *assistant.Module
	var ln net.Listener
	var legacyLn net.Listener
	transferred := false
	cleanup := func() {
		if stopAssistant != nil {
			stopAssistant()
		}
		if stopProcurementHub != nil {
			stopProcurementHub()
		}
		stopVerifiers()
		if d != nil {
			d.Close()
		}
		if ln != nil {
			_ = ln.Close()
		}
		if legacyLn != nil {
			_ = legacyLn.Close()
		}
	}
	defer func() {
		if transferred {
			return
		}
		if assistantModule != nil {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
			_ = assistantModule.Shutdown(shutdownCtx)
			cancel()
		}
		cleanup()
	}()
	idc := readIdentityConfig(verifierCtx, e)
	kycMAC := readKYCHashKeys(e)
	paymentProvider := readPayment(e, log)
	chargeProvider := readCharge(e, log)
	paymentPublishableKey := e.StringOr("STRIPE_PUBLISHABLE_KEY", "")
	notificationConfig := readNotificationProviders(ctx, e, log)
	registry := readGCIS(e)
	mediaCfg := readMedia(e)
	llmConfig := llm.ReadConfig(e)
	imageAIConfig := imageai.ReadConfig(e)
	if err := e.Err(); err != nil {
		return nil, err
	}
	images, err := rpc.NewImages(mediaOrigin)
	if err != nil {
		return nil, err
	}
	web, err := rpc.NewWebOrigin(webOrigin)
	if err != nil {
		return nil, err
	}
	d, err = db.Open(ctx, dbc)
	if err != nil {
		return nil, err
	}
	jc, err := jobs.NewInsertOnly(d)
	if err != nil {
		return nil, err
	}
	med, err := newMedia(mediaCfg, d, jc, log)
	if err != nil {
		return nil, err
	}
	orders, err := orderservice.New(orderAddr, internalSecret)
	if err != nil {
		return nil, err
	}
	bus := events.NewBus()
	calendar := bizcalendar.New(d, adminaudit.New(d, time.Now), bus)
	id := newIdentity(d, bus, idc, log)
	webLogin, err := newWebLogin(verifierCtx, id, web, idc, log)
	if err != nil {
		return nil, err
	}
	appLogin, err := newAppLogin(verifierCtx, id, idc)
	if err != nil {
		return nil, err
	}
	buyerModule := buyer.New(buyer.Deps{
		DB: d, Events: bus,
		Media: med, Now: time.Now, Logger: log,
	})
	measureLookup := &sellerMeasureLookup{}
	catalogModule := newCatalog(d, bus, med, buyerModule, measureLookup.hasActive)
	box := newInbox(d, jc, log)
	payments, owners := newPayment(d, bus, jc, box, paymentProvider, chargeProvider, paymentOrders{client: orders}, log)
	sellerModule := newSeller(d, bus, jc, id, med, orders, sellerProducts{catalog: catalogModule}, kycMAC, payments, registry, log)
	measureLookup.bind(sellerModule)
	owners.bind(sellerModule)
	if err := sellerModule.CheckKYCKeys(ctx); err != nil {
		return nil, err
	}
	if n, err := sellerModule.RehashKYCIdentities(ctx); err != nil {
		return nil, err
	} else if n > 0 {
		log.Info("KYC 身分比對 hash 已補算金鑰輪替後缺的列", "applications", n)
	}
	delegationDeps := delegation.Deps{DB: d, Identity: id, Seller: sellerModule, NewID: uuid.NewV7, Now: time.Now, Logger: log}
	couponModule := newCoupon(d, sellerModule, buyerModule, bus)
	socialModule := newSocial(d, bus, jc, buyerModule, sellerModule, med, socialProducts{catalog: catalogModule}, delegation.NewScheduleAuthorizer(delegationDeps), log)
	reviewModule := newReview(d, bus, jc, buyerModule, sellerModule, catalogModule, med, orders, log)
	ratingPorts := newAppRatingPorts(reviewModule)
	imModule := newIM(d, bus, jc, buyerModule, sellerModule, med, orders, log)
	crmModule := newCRM(d, bus, jc, buyerModule, sellerModule, log)
	delegationDeps.Social = socialModule
	del := newDelegation(bus, delegationDeps)
	suspension := accountsuspension.New(accountsuspension.Deps{DB: d, Events: bus, Identity: id, Seller: sellerModule, Logger: log})
	moderationModule := newModeration(d, bus, socialModule, reviewModule, imModule, sellerModule, buyerModule, suspension, med, log)
	imageAIModule := newImageAI(d, imageAIConfig, sellerModule, llm.NewImage(llmConfig, log).Generator(), med, log)
	notificationModule := newNotification(d, id, buyerModule, sellerModule, couponModule, moderationModule, jc, box, notificationConfig, images, log)
	eventWiring := appEventWiring{
		moduleEventWiring: moduleEventWiring{
			Bus: bus, DB: d, Logger: log, Jobs: jc, Coupon: couponModule, Review: reviewModule, IM: imModule,
			CRM: crmModule, Social: socialModule, ImageAI: imageAIModule, Delegation: del,
			Moderation: moderationModule.Retention(), Notification: notificationModule,
		},
		Buyer: buyerModule, Seller: sellerModule, Catalog: catalogModule, CalendarRelay: true,
	}
	discoveryModule := newDiscovery(d, orders, catalogModule, ratingPorts.discovery.client, sellerModule, log)
	gateway, err := gatewayproxy.New(gatewayURL, func(ctx context.Context) (gatewayproxy.Caller, bool) {
		p, ok := rpc.PrincipalFrom(ctx)
		return gatewayproxy.Caller{Principal: p}, ok
	}, buyerModule, sellerModule, nil, log)
	if err != nil {
		return nil, err
	}
	stats, err := httpseller.NewStatsSource(buyerModule, ratingPorts.seller, log)
	if err != nil {
		return nil, err
	}
	deletion := accountdeletion.New(accountdeletion.Deps{DB: d, Buyer: buyerModule, Seller: sellerModule, Identity: id, Orders: orders, Now: time.Now, NewID: uuid.NewV7, Logger: log})
	assistantModule = assistant.New(assistant.Deps{DB: d, LLM: llm.New(llm.Assistant, llmConfig, log).LLM(), Orders: assistantOrders{orders}, Now: time.Now})
	stopAssistant = context.AfterFunc(ctx, func() {
		sc, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		_ = assistantModule.Shutdown(sc)
	})

	handlerDeps := httpapi.Deps{
		Assistant:    assistantModule,
		ImageAI:      imageAIModule,
		Ready:        d.Ping,
		Social:       socialModule,
		Review:       reviewModule,
		IM:           imModule,
		CRM:          crmModule,
		Coupon:       couponModule,
		Moderation:   moderationModule,
		Notification: notificationModule,
		Procurement:  nil,
		Content: content.New(content.Deps{
			DB:       d,
			Social:   socialModule,
			Products: catalogModule,
			Media:    med,
			NewID:    uuid.NewV7,
			Now:      time.Now,
			Logger:   log,
		}),
		Media:                 med,
		Identity:              id,
		WebLogin:              webLogin,
		AppLogin:              appLogin,
		Buyer:                 buyerModule,
		Seller:                sellerModule,
		Payment:               payments,
		PaymentPublishableKey: paymentPublishableKey,
		BizCalendar:           calendar,
		Discovery:             discoveryModule,
		ReviewQueue:           reviewqueue.New(reviewqueue.Deps{DB: d}),
		Stats:                 stats,
		DashboardOrders:       sellerDashboardOrders{orders},
		SocialProducts:        socialCards{catalogModule},
		BuyerPorts:            httpbuyer.Ports{Products: buyerProducts{catalogModule}, Skus: buyerSkus{catalogModule}, Stores: sellerModule, Orders: buyerOrders{orders}},
		Deletion:              deletion,
		Delegation:            del,
		Images:                images,
		WebOrigin:             web,
		Origins:               origins,
		OriginAuth:            originAuth,
		ClientIP:              clientIP,
		Legacy:                gateway,
		LegacyPrefixes:        gatewayproxy.Prefixes,
		Now:                   time.Now,
		Logger:                log,
	}
	serveGraph, err := assembleServeGraph(serveAssemblyDeps{
		Events: eventWiring, Coupon: couponModule, Buyer: buyerModule, Seller: sellerModule, CRM: crmModule,
		DB: d, Jobs: jc, Logger: log, HandlerDeps: handlerDeps, IMRun: imModule.Run, NotificationRun: notificationModule.Run,
		MountLegacy: func(mux *http.ServeMux) {
			mux.Handle(accountconnect.NewAccountServiceHandler(accountservice.New(id, log)))
			mux.Handle(buyerconnect.NewBuyerServiceHandler(buyerserver.New(buyerModule)))
			mux.Handle(paymentconnect.NewPaymentServiceHandler(paymentserver.New(payments)))
			mux.Handle(sellerconnect.NewSellerServiceHandler(sellerserver.New(sellerModule, ratingPorts.legacy, buyerModule, log)))
			mux.Handle(accountconnect.NewDelegationServiceHandler(delegationservice.New(del, log)))
		},
	})
	if err != nil {
		return nil, err
	}
	if serveGraph.workers == nil || len(serveGraph.periodic) != 0 {
		return nil, errors.New("serve graph cannot register River workers or periodic jobs")
	}
	serveGraph.composition.stopHub = startProcurementHub(ctx, serveGraph.hub, log)
	stopProcurementHub = serveGraph.composition.stopHub
	ln, err = new(net.ListenConfig).Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	legacyLn, err = new(net.ListenConfig).Listen(ctx, "tcp", legacyAddr)
	if err != nil {
		return nil, err
	}
	servers := []listening{{ln, newServer(serveGraph.handler)}, {legacyLn, newServer(serveGraph.legacyMux)}}
	transferred = true
	return &ServeApp{
		run: func(ctx context.Context) error {
			return serveWithRun(ctx, func(ctx context.Context) error { return runServeRunners(ctx, serveGraph.composition.runners) }, servers...)
		},
		shutdown: assistantModule.Shutdown,
		cleanup:  cleanup,
	}, nil
}

const workerConcurrency = 10

type workerRegistry struct {
	workers  *river.Workers
	periodic []*river.PeriodicJob
}

func newWorkerRegistry() *workerRegistry {
	return &workerRegistry{workers: river.NewWorkers()}
}

func (r *workerRegistry) addWorkers(register func(*river.Workers)) {
	register(r.workers)
}

func (r *workerRegistry) addPeriodic(jobs []*river.PeriodicJob) {
	r.periodic = append(r.periodic, jobs...)
}

func registerCouponWorkers(registry *workerRegistry, module *coupon.Module) {
	registry.addWorkers(module.AddWorkers)
	registry.addPeriodic(module.PeriodicJobs())
}

func registerProcurementWorkers(registry *workerRegistry, module *procurement.Module) {
	registry.addWorkers(module.AddWorkers)
	registry.addWorkers(module.AddOrderWorkers)
	registry.addPeriodic(module.PeriodicJobs())
	registry.addPeriodic(module.OrderPeriodicJobs())
}

func registerBizCalendarWorkers(registry *workerRegistry, calendar bizcalendarrelay.Loader, invoices *invoiceservice.Client, log *slog.Logger) {
	registry.addWorkers(bizcalendarrelay.NewWorker(calendar, invoices, time.Now, log).AddWorkers)
	registry.addPeriodic(bizcalendarrelay.PeriodicJobs())
}

func registerReviewRelayWorkers(registry *workerRegistry, module *review.Module, queue jobs.Enqueuer, log *slog.Logger) {
	registry.addWorkers(reviewrelay.NewWorker(module, queue, log).AddWorkers)
}

func registerCRMConsumer(registry *workerRegistry, consumer *crmconsumer.Consumer) {
	registry.addWorkers(consumer.AddWorkers)
}

type workerConsumer struct {
	name string
	run  func(context.Context)
}

type workerGraph struct {
	bus             *events.Bus
	workers         *river.Workers
	periodic        []*river.PeriodicJob
	consumers       []workerConsumer
	procurement     *procurement.Module
	procurementDeps procurement.Deps
}

type workerAssemblyDeps struct {
	Events            appEventWiring
	BaseWorkers       []func(*river.Workers)
	BasePeriodic      [][]*river.PeriodicJob
	DB                *db.DB
	Queue             procurement.JobQueue
	Buyer             *buyer.Module
	Model             llm.Model
	Catalog           *catalog.Module
	Sellers           procurement.SellerStores
	Orders            procurement.OrderCreator
	Coupon            *coupon.Module
	CRM               *crm.Module
	Review            *review.Module
	Jobs              jobs.Enqueuer
	Calendar          bizcalendarrelay.Loader
	Invoices          *invoiceservice.Client
	Logger            *slog.Logger
	BuyerConsumer     *buyerconsumer.Consumer
	CRMConsumer       *crmconsumer.Consumer
	BuyerConsumerRun  func(context.Context)
	CRMConsumerRun    func(context.Context)
	CouponConsumerRun func(context.Context)
}

func assembleWorkerGraph(deps workerAssemblyDeps) workerGraph {
	subscribeAppEvents(deps.Events)
	procurementDeps := procurementWorkerDeps(deps.DB, deps.Queue, deps.Buyer, deps.Events.Bus, deps.Model, deps.Catalog, deps.Sellers, deps.Orders, deps.Logger)
	procurementModule := procurement.New(procurementDeps)
	registry := newWorkerRegistry()
	for _, register := range deps.BaseWorkers {
		registry.addWorkers(register)
	}
	registerProcurementWorkers(registry, procurementModule)
	registry.addWorkers(deps.CRM.AddWorkers)
	registerCouponWorkers(registry, deps.Coupon)
	registry.addWorkers(deps.BuyerConsumer.AddWorkers)
	registerCRMConsumer(registry, deps.CRMConsumer)
	registerReviewRelayWorkers(registry, deps.Review, deps.Jobs, deps.Logger)
	registerBizCalendarWorkers(registry, deps.Calendar, deps.Invoices, deps.Logger)
	registry.addPeriodic(deps.CRM.PeriodicJobs())
	for _, periodic := range deps.BasePeriodic {
		registry.addPeriodic(periodic)
	}
	return workerGraph{
		bus: deps.Events.Bus, workers: registry.workers, periodic: registry.periodic,
		procurement: procurementModule, procurementDeps: procurementDeps,
		consumers: newWorkerConsumers(deps.BuyerConsumerRun, deps.CRMConsumerRun, deps.CouponConsumerRun),
	}
}

func newWorkerConsumers(buyerRun, crmRun, couponRun func(context.Context)) []workerConsumer {
	return []workerConsumer{{name: "buyer", run: buyerRun}, {name: "crm", run: crmRun}, {name: "coupon", run: couponRun}}
}

type WorkerApp struct {
	consumers []workerConsumer
	client    *jobs.Client
	cleanup   func()
}

func (a *WorkerApp) Run(ctx context.Context) error {
	defer a.cleanup()
	consumerCtx, stopConsumer := context.WithCancel(ctx)
	defer stopConsumer()
	done := make([]chan struct{}, len(a.consumers))
	for i, consumer := range a.consumers {
		done[i] = make(chan struct{})
		go func(finished chan struct{}, run func(context.Context)) {
			defer close(finished)
			run(consumerCtx)
		}(done[i], consumer.run)
	}
	err := a.client.Run(ctx)
	stopConsumer()
	for _, finished := range done {
		<-finished
	}
	return err
}

func runWorker(ctx context.Context) error {
	app, err := NewWorkerApp(ctx)
	if err != nil {
		return err
	}
	return app.Run(ctx)
}

func NewWorkerApp(ctx context.Context) (*WorkerApp, error) {
	e := config.NewEnv()
	dbc := dbConfig(e)
	rv := revalidate.Config{
		BaseURL: e.StringOr("WEB_REVALIDATE_BASE_URL", ""),
		Secret:  e.StringOr("WEB_REVALIDATE_SECRET", ""),
	}
	rabbitURL := e.String("RABBITMQ_URL")
	orderAddr := e.String("ORDER_SERVICE_ADDR")
	invoiceAddr := e.String("INVOICE_SERVICE_ADDR")
	internalSecret := e.StringOr("INTERNAL_SERVICE_HMAC_SECRET", "")
	log := newLogger()
	verifierCtx, stopVerifiers := context.WithCancel(context.WithoutCancel(ctx))
	var d *db.DB
	var closePublisher func()
	transferred := false
	defer func() {
		if transferred {
			return
		}
		if closePublisher != nil {
			closePublisher()
		}
		if d != nil {
			d.Close()
		}
		stopVerifiers()
	}()
	idc := readIdentityConfig(verifierCtx, e)
	kycMAC := readKYCHashKeys(e)
	paymentProvider := readPayment(e, log)
	chargeProvider := readCharge(e, log)
	notificationConfig := readNotificationProviders(ctx, e, log)
	mediaOrigin := e.String("MEDIA_ORIGIN")
	registry := readGCIS(e)
	mediaCfg := readMedia(e)
	llmConfig := llm.ReadConfig(e)
	imageAIConfig := imageai.ReadConfig(e)
	if err := e.Err(); err != nil {
		return nil, err
	}
	images, err := rpc.NewImages(mediaOrigin)
	if err != nil {
		return nil, err
	}
	d, err = db.Open(ctx, dbc)
	if err != nil {
		return nil, err
	}
	pub, err := rabbitmq.New(rabbitURL)
	if err != nil {
		return nil, err
	}
	closePublisher = func() {
		if err := pub.Close(); err != nil {
			log.ErrorContext(ctx, "rabbitmq：關閉 publisher 失敗", "error", err)
		}
	}
	orders, err := orderservice.New(orderAddr, internalSecret)
	if err != nil {
		return nil, err
	}
	invoices, err := invoiceservice.New(invoiceAddr, internalSecret)
	if err != nil {
		return nil, err
	}

	jc, err := jobs.NewInsertOnly(d)
	if err != nil {
		return nil, err
	}
	bus := events.NewBus()
	calendar := bizcalendar.New(d, adminaudit.New(d, time.Now), bus)
	id := newIdentity(d, bus, idc, log)
	med, err := newMedia(mediaCfg, d, jc, log)
	if err != nil {
		return nil, err
	}
	buyerModule := buyer.New(buyer.Deps{
		DB: d, Events: bus,
		Media: med, Now: time.Now, Logger: log,
	})
	measureLookup := &sellerMeasureLookup{}
	catalogModule := newCatalog(d, bus, med, buyerModule, measureLookup.hasActive)
	box := newInbox(d, jc, log)
	payments, owners := newPayment(d, bus, jc, box, paymentProvider, chargeProvider, paymentOrders{client: orders}, log)
	sellerModule := newSeller(d, bus, jc, id, med, orders, sellerProducts{catalog: catalogModule}, kycMAC, payments, registry, log)
	measureLookup.bind(sellerModule)
	owners.bind(sellerModule)
	if err := sellerModule.CheckKYCKeys(ctx); err != nil {
		return nil, err
	}
	if n, err := sellerModule.RehashKYCIdentities(ctx); err != nil {
		return nil, err
	} else if n > 0 {
		log.Info("KYC 身分比對 hash 已補算金鑰輪替後缺的列", "applications", n)
	}
	delegationDeps := delegation.Deps{DB: d, Identity: id, Seller: sellerModule, NewID: uuid.NewV7, Now: time.Now, Logger: log}
	couponModule := newCoupon(d, sellerModule, buyerModule, bus)
	socialModule := newSocial(d, bus, jc, buyerModule, sellerModule, med, socialProducts{catalog: catalogModule}, delegation.NewScheduleAuthorizer(delegationDeps), log)
	reviewModule := newReview(d, bus, jc, buyerModule, sellerModule, catalogModule, med, orders, log)
	ratingPorts := newAppRatingPorts(reviewModule)
	imModule := newIM(d, bus, jc, buyerModule, sellerModule, med, orders, log)
	crmModule := newCRM(d, bus, jc, buyerModule, sellerModule, log)
	delegationDeps.Social = socialModule
	del := newDelegation(bus, delegationDeps)
	discoveryModule := newDiscovery(d, orders, catalogModule, ratingPorts.discovery.client, sellerModule, log)
	deletion := accountdeletion.New(accountdeletion.Deps{DB: d, Buyer: buyerModule, Seller: sellerModule, Identity: id, Orders: orders, Now: time.Now, NewID: uuid.NewV7, Logger: log})
	consumer := buyerconsumer.Consumer{
		Buyer: buyerModule,
		Complete: func(ctx context.Context, accountID int64) error {
			_, err := deletion.CompletePending(ctx, accountID)
			return err
		},
		StoreAccount: func(ctx context.Context, storeID int64) (int64, error) {
			s, err := sellerModule.Store(ctx, storeID)
			return s.AccountID, err
		},
		AdvanceStore: sellerModule.AdvanceTerminations,
		Jobs:         jc,
	}
	moderationModule := newModerationRetention(d, buyerModule, sellerModule, med, log)
	imageAIModule := newImageAI(d, imageAIConfig, sellerModule, llm.DisabledImage().Generator(), med, log)
	notificationModule := newNotification(d, id, buyerModule, sellerModule, couponModule, moderation.NewCaseReader(d), jc, box, notificationConfig, images, log)
	eventWiring := appEventWiring{
		moduleEventWiring: moduleEventWiring{
			Bus: bus, DB: d, Logger: log, Jobs: jc, Coupon: couponModule, Review: reviewModule, IM: imModule,
			CRM: crmModule, Social: socialModule, ImageAI: imageAIModule, Delegation: del,
			Moderation: moderationModule, Notification: notificationModule,
		},
		Buyer: buyerModule, Seller: sellerModule, Catalog: catalogModule,
	}
	crmConsumer := crmconsumer.Consumer{CRM: crmModule, Orders: orders, Jobs: jc}
	couponConsumer := couponconsumer.Consumer{Coupon: couponModule}
	publisher := rabbitmq.NewWorker(pub)
	workerGraph := assembleWorkerGraph(workerAssemblyDeps{
		Events: eventWiring,
		BaseWorkers: []func(*river.Workers){
			func(workers *river.Workers) { river.AddWorker(workers, revalidate.NewWorker(rv, log)) },
			med.AddWorkers, catalogModule.AddEvidenceWorkers, buyerModule.AddWorkers, sellerModule.AddWorkers,
			payments.AddWorkers, box.AddWorkers, socialModule.AddWorkers, reviewModule.AddWorkers, imModule.AddWorkers,
			moderationModule.AddWorkers, notificationModule.AddWorkers, discoveryModule.AddWorkers, deletion.AddWorkers,
			func(workers *river.Workers) { river.AddWorker(workers, publisher) },
			buyerrelay.NewWorker(jc).AddWorkers, sellerrelay.NewWorker(sellerModule, jc, log).AddWorkers,
		},
		BasePeriodic: [][]*river.PeriodicJob{
			id.PeriodicJobs(), buyerModule.PeriodicJobs(), deletion.PeriodicJobs(), sellerModule.PeriodicJobs(), payments.PeriodicJobs(),
			box.PeriodicJobs(), socialModule.PeriodicJobs(), reviewModule.PeriodicJobs(), imModule.PeriodicJobs(),
			moderationModule.PeriodicJobs(), notificationModule.PeriodicJobs(), discoveryModule.PeriodicJobs(),
			med.PeriodicJobs(), catalogModule.EvidencePeriodicJobs(),
		},
		DB: d, Queue: jc, Buyer: buyerModule, Model: llm.New(llm.Procurement, llmConfig, log),
		Catalog: catalogModule, Sellers: sellerModule, Orders: procurementOrders{orders},
		Coupon: couponModule, CRM: crmModule, Review: reviewModule,
		Jobs: jc, Calendar: calendar, Invoices: invoices, Logger: log,
		BuyerConsumer: &consumer, CRMConsumer: &crmConsumer,
		BuyerConsumerRun:  func(ctx context.Context) { consumer.Run(ctx, rabbitURL, log) },
		CRMConsumerRun:    func(ctx context.Context) { crmConsumer.Run(ctx, rabbitURL, log) },
		CouponConsumerRun: func(ctx context.Context) { couponConsumer.Run(ctx, rabbitURL, log) },
	})
	queues, err := workerQueues(workerConcurrency, media.Queues())
	if err != nil {
		return nil, err
	}
	c, err := jobs.NewWorker(d, workerGraph.workers, queues, workerGraph.periodic)
	if err != nil {
		return nil, err
	}
	transferred = true
	return &WorkerApp{
		consumers: workerGraph.consumers,
		client:    c,
		cleanup: func() {
			closePublisher()
			d.Close()
			stopVerifiers()
		},
	}, nil
}

func newLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stderr, nil))
}

func runMigrate(ctx context.Context) error {
	e := config.NewEnv()
	dbc := dbConfig(e)
	if err := e.Err(); err != nil {
		return err
	}
	d, err := db.Open(ctx, dbc)
	if err != nil {
		return err
	}
	defer d.Close()

	if err := jobs.Migrate(ctx, d); err != nil {
		return err
	}
	return migrate.Apply(ctx, d, migrations())
}

func serve(ctx context.Context, ln net.Listener, h http.Handler) error {
	return serveAll(ctx, listening{ln, newServer(h)})
}

func newServer(h http.Handler) *http.Server {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, Protocols: new(http.Protocols)}
	srv.Protocols.SetHTTP1(true)
	srv.Protocols.SetUnencryptedHTTP2(true)
	return srv
}

func serveWithRun(ctx context.Context, run func(context.Context) error, servers ...listening) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	runDone := make(chan error, 1)
	go func() {
		err := run(ctx)
		switch {
		case ctx.Err() != nil && (err == nil || errors.Is(err, context.Canceled)):
			err = nil
		case err == nil:
			err = errors.New("背景元件在 ctx 結束前返回")
		}
		if err != nil {
			cancel()
		}
		runDone <- err
	}()
	serveErr := serveAllThen(ctx, cancel, servers...)
	cancel()
	return errors.Join(serveErr, <-runDone)
}

func joinRuns(runs ...func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		errs := make(chan error, len(runs))
		for _, run := range runs {
			go func() {
				err := run(ctx)
				if err == nil && ctx.Err() == nil {
					err = errors.New("背景元件在 ctx 結束前返回")
				}
				cancel()
				errs <- err
			}()
		}
		var all []error
		for range runs {
			if err := <-errs; err != nil && !errors.Is(err, context.Canceled) {
				all = append(all, err)
			}
		}
		return errors.Join(all...)
	}
}

type listening struct {
	ln  net.Listener
	srv *http.Server
}

func serveAll(ctx context.Context, servers ...listening) error {
	return serveAllThen(ctx, nil, servers...)
}

func serveAllThen(ctx context.Context, beforeShutdown func(), servers ...listening) error {
	errc := make(chan error, len(servers))
	for _, s := range servers {
		go func() { errc <- s.srv.Serve(s.ln) }()
	}
	var first error
	select {
	case first = <-errc:
	case <-ctx.Done():
	}
	if beforeShutdown != nil {
		beforeShutdown()
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	errs := []error{first}
	for _, s := range servers {
		errs = append(errs, s.srv.Shutdown(shutdownCtx))
	}
	remaining := len(servers)
	if first != nil {
		remaining--
	}
	for range remaining {
		if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
			errs = append(errs, err)
		}
	}
	if errors.Is(first, http.ErrServerClosed) {
		errs[0] = nil
	}
	return errors.Join(errs...)
}
