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
	"github.com/Will413028/hawkr/backend/internal/legacy/buyerconsumer"
	"github.com/Will413028/hawkr/backend/internal/legacy/buyerserver"
	"github.com/Will413028/hawkr/backend/internal/legacy/catalogconsumer"
	"github.com/Will413028/hawkr/backend/internal/legacy/catalogserver"
	"github.com/Will413028/hawkr/backend/internal/legacy/couponconsumer"
	"github.com/Will413028/hawkr/backend/internal/legacy/couponserver"
	"github.com/Will413028/hawkr/backend/internal/legacy/crmconsumer"
	"github.com/Will413028/hawkr/backend/internal/legacy/delegationservice"
	"github.com/Will413028/hawkr/backend/internal/legacy/gatewayproxy"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/account/accountconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/buyer/buyerconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/coupon/couponconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/payment/paymentconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/product/productconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/seller/sellerconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/paymentserver"
	"github.com/Will413028/hawkr/backend/internal/legacy/rabbitmq"
	"github.com/Will413028/hawkr/backend/internal/legacy/reviewrelay"
	"github.com/Will413028/hawkr/backend/internal/legacy/sellerrelay"
	"github.com/Will413028/hawkr/backend/internal/legacy/sellerserver"
	"github.com/Will413028/hawkr/backend/internal/modules/accountdeletion"
	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/content"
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
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
)

const shutdownTimeout = 30 * time.Second

const usage = "可用的子命令：serve、worker、migrate、dev-token、dev-seed、delegation-eligibility、admin-role、admin-audit、social-recount"

type ServeApp struct {
	run      func(context.Context) error
	shutdown func(context.Context) error
	cleanup  func()
	graph    serveGraph
}

type serveRunner struct {
	name string
	run  func(context.Context) error
}

type procurementHubRunner interface {
	RunHub(context.Context) error
}

type serveComposition struct {
	runners []serveRunner
}

func newServeRunners(imRun, notificationRun func(context.Context) error) []serveRunner {
	return []serveRunner{{name: "im", run: imRun}, {name: "notification", run: notificationRun}}
}

type serveGraph struct {
	handler     http.Handler
	legacyMux   *http.ServeMux
	hub         procurementHubRunner
	composition serveComposition
}

type serveAssemblyDeps struct {
	Events          appEventWiring
	Coupon          *coupon.Module
	Buyer           *buyer.Module
	Seller          *seller.Module
	CRM             *crm.Module
	Ordering        *ordering.Module
	DB              *db.DB
	Jobs            procurement.JobQueue
	Logger          *slog.Logger
	HandlerDeps     httpapi.Deps
	IMRun           func(context.Context) error
	NotificationRun func(context.Context) error
	MountLegacy     func(*http.ServeMux)
}

func assembleServeGraph(deps serveAssemblyDeps) (serveGraph, error) {
	if err := deps.validate(); err != nil {
		return serveGraph{}, err
	}
	if err := subscribeAppEvents(deps.Events); err != nil {
		return serveGraph{}, err
	}
	procurementDeps := procurementServeDeps(deps.DB, deps.Jobs, deps.Buyer, deps.Seller, deps.Events.Bus, deps.Logger)
	if err := validateServeProcurementDeps(procurementDeps); err != nil {
		return serveGraph{}, err
	}
	procurementModule := procurement.New(procurementDeps)
	deps.HandlerDeps.Procurement = procurementModule
	deps.HandlerDeps.BuyerPorts.CRM = deps.CRM
	if deps.HandlerDeps.BuyerPorts.CRM == nil {
		return serveGraph{}, errors.New("app: missing required serve dependency HandlerDeps.BuyerPorts.CRM")
	}
	handler, err := httpapi.NewHandler(deps.HandlerDeps)
	if err != nil {
		return serveGraph{}, err
	}
	path, couponHandler := couponconnect.NewCouponServiceHandler(couponserver.New(deps.Coupon, deps.Seller, deps.Logger, rpc.ReasonSentence))
	legacyMux := http.NewServeMux()
	legacyMux.Handle(path, couponHandler)
	deps.MountLegacy(legacyMux)
	return serveGraph{
		handler: handler, legacyMux: legacyMux, hub: procurementModule,
		composition: serveComposition{
			runners: newServeRunners(deps.IMRun, deps.NotificationRun),
		},
	}, nil
}

func validateServeProcurementDeps(deps procurement.Deps) error {
	if deps.Entitlements == nil {
		return errors.New("app: missing required serve procurement dependency Entitlements")
	}
	if deps.Sellers == nil {
		return errors.New("app: missing required serve procurement dependency Sellers")
	}
	if deps.Stores == nil {
		return errors.New("app: missing required serve procurement dependency Stores")
	}
	return nil
}

func (deps serveAssemblyDeps) validate() error {
	if deps.DB == nil {
		return errors.New("app: missing required serve dependency DB")
	}
	if deps.Coupon == nil {
		return errors.New("app: missing required serve dependency Coupon")
	}
	if deps.Buyer == nil {
		return errors.New("app: missing required serve dependency Buyer")
	}
	if deps.Seller == nil {
		return errors.New("app: missing required serve dependency Seller")
	}
	if deps.CRM == nil {
		return errors.New("app: missing required serve dependency CRM")
	}
	if deps.Ordering == nil {
		return errors.New("app: missing required serve dependency Ordering")
	}
	if deps.Jobs == nil {
		return errors.New("app: missing required serve dependency Jobs")
	}
	if deps.Logger == nil {
		return errors.New("app: missing required serve dependency Logger")
	}
	if deps.IMRun == nil {
		return errors.New("app: missing required serve dependency IMRun")
	}
	if deps.NotificationRun == nil {
		return errors.New("app: missing required serve dependency NotificationRun")
	}
	if deps.MountLegacy == nil {
		return errors.New("app: missing required serve dependency MountLegacy")
	}
	return validateAppEventWiring(deps.Events)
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
	return errors.Join(serveErr, a.close())
}

func (a *ServeApp) close() error {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	shutdownErr := a.shutdown(shutdownCtx)
	a.cleanup()
	return shutdownErr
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
	return buildServeApp(ctx, productionAppOptions(config.NewEnv()))
}

func buildServeApp(ctx context.Context, options appOptions) (*ServeApp, error) {
	if err := options.validate("serve"); err != nil {
		return nil, err
	}
	e := options.env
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
	log := options.logger
	verifierCtx, stopVerifiers := context.WithCancel(context.WithoutCancel(ctx))
	var d *db.DB
	var stopProcurementHub func()
	var assistantModule *assistant.Module
	var listeners []net.Listener
	transferred := false
	cleanup := func() {
		if stopProcurementHub != nil {
			stopProcurementHub()
		}
		stopVerifiers()
		if d != nil {
			d.Close()
		}
		for _, ln := range listeners {
			_ = ln.Close()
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
	images, err := options.newImages(mediaOrigin)
	if err != nil {
		return nil, err
	}
	web, err := options.newWebOrigin(webOrigin)
	if err != nil {
		return nil, err
	}
	d, err = options.openDB(ctx, dbc)
	if err != nil {
		return nil, err
	}
	jc, err := jobs.NewInsertOnly(d)
	if err != nil {
		return nil, err
	}
	mediaStore, err := options.openMediaStore(mediaCfg.store)
	if err != nil {
		return nil, err
	}
	med, err := newMediaWithStore(mediaCfg, mediaStore, d, jc, log)
	if err != nil {
		return nil, err
	}
	orders, err := options.newOrders(orderAddr, internalSecret)
	if err != nil {
		return nil, err
	}
	bus := options.bus
	audit := adminaudit.New(d, time.Now)
	calendar := bizcalendar.New(d, audit)
	contentMatch := contentmatch.New(d, time.Now, uuid.NewV7)
	id := newIdentity(d, bus, idc, log)
	webLogin, err := newWebLogin(verifierCtx, id, web, idc, log)
	if err != nil {
		return nil, err
	}
	appLogin, err := newAppLogin(verifierCtx, id, idc)
	if err != nil {
		return nil, err
	}
	skuGuard := &catalogSKUGuard{}
	buyerModule := buyer.New(buyer.Deps{
		DB: d, Events: bus,
		Media: med, SKUs: skuGuard, Now: time.Now, Logger: log,
	})
	measureLookup := &sellerMeasureLookup{}
	storeLookup := &sellerStoreAccountLookup{}
	catalogModule := newCatalogWithContentMatch(d, bus, med, buyerModule, jc, measureLookup, contentMatch, time.Now, storeLookup.accountID, storeLookup.lockNotRetired)
	skuGuard.bind(catalogModule)
	box := newInbox(d, jc, log)
	currencies := &sellerStoreCurrencies{}
	payOrders := &paymentOrders{client: orders, currencies: currencies}
	payments, owners := newPayment(d, bus, jc, box, paymentProvider, chargeProvider, payOrders, log)
	sellerModule := newSeller(d, bus, jc, id, med, orders, sellerProducts{catalog: catalogModule}, kycMAC, payments, registry, log, calendar, contentMatch, audit)
	measureLookup.bind(sellerModule)
	storeLookup.bind(sellerModule)
	currencies.bind(sellerModule)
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
	cartModule := newCart(d, catalogModule, sellerModule, buyerModule)
	orderingWorkspace := &sellerWorkspace{}
	orderingModule := newOrdering(d, bus, jc, calendar, buyerModule, sellerModule, catalogModule, cartModule, couponModule, payments, orderingWorkspace, log)
	payOrders.bindOrdering(orderingModule)
	socialModule := newSocial(d, bus, jc, buyerModule, sellerModule, med, contentMatch, socialProducts{catalog: catalogModule}, delegation.NewScheduleAuthorizer(delegationDeps), log)
	reviewModule := newReview(d, bus, jc, buyerModule, sellerModule, catalogModule, med, orders, log)
	ratingPorts := newAppRatingPorts(reviewModule)
	imModule := newIM(d, bus, jc, buyerModule, sellerModule, med, orders, log)
	crmModule := newCRM(d, bus, jc, buyerModule, sellerModule, log)
	delegationDeps.Social = socialModule
	del := newDelegation(bus, delegationDeps)
	idem := newIdempotency(d)
	suspension := accountsuspension.New(accountsuspension.Deps{DB: d, Events: bus, Identity: id, Seller: sellerModule, Logger: log})
	moderationModule := newModeration(d, bus, socialModule, reviewModule, imModule, sellerModule, buyerModule, suspension, log)
	imageAIModule := newImageAI(d, imageAIConfig, sellerModule, options.newImageGenerator(llmConfig, log), med, log)
	notificationModule := newNotification(d, id, buyerModule, sellerModule, couponModule, moderationModule, jc, box, notificationConfig, images, log)
	orderingWorkspace.bind(notificationModule)
	eventWiring := appEventWiring{
		moduleEventWiring: moduleEventWiring{
			Bus: bus, DB: d, Logger: log, Jobs: jc, Coupon: couponModule, Cart: cartModule, Review: reviewModule, IM: imModule,
			CRM: crmModule, Social: socialModule, ImageAI: imageAIModule, Delegation: del,
			Moderation: moderationModule.Retention(), Notification: notificationModule,
		},
		Buyer: buyerModule, Seller: sellerModule, Catalog: catalogModule, Ordering: orderingModule, ContentMatch: contentMatch,
	}
	discoveryModule := newDiscovery(d, orders, catalogModule, ratingPorts.discovery.client, sellerModule, audit, log)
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
	assistantModule = assistant.New(assistant.Deps{DB: d, LLM: options.newLLMModel(llm.Assistant, llmConfig, log).LLM(), Orders: assistantOrders{orders}, Now: time.Now})

	handlerDeps := httpapi.Deps{
		Assistant:    assistantModule,
		ImageAI:      imageAIModule,
		Ready:        d.Ping,
		Social:       socialModule,
		Catalog:      catalogModule,
		Review:       reviewModule,
		IM:           imModule,
		CRM:          crmModule,
		Coupon:       couponModule,
		Cart:         cartModule,
		Ordering:     orderingModule,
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
		Idempotency:           idem,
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
		Events: eventWiring, Coupon: couponModule, Buyer: buyerModule, Seller: sellerModule, CRM: crmModule, Ordering: orderingModule,
		DB: d, Jobs: jc, Logger: log, HandlerDeps: handlerDeps, IMRun: imModule.Run, NotificationRun: notificationModule.Run,
		MountLegacy: func(mux *http.ServeMux) {
			mux.Handle(accountconnect.NewAccountServiceHandler(accountservice.New(id, log)))
			mux.Handle(buyerconnect.NewBuyerServiceHandler(buyerserver.New(buyerModule)))
			mux.Handle(paymentconnect.NewPaymentServiceHandler(paymentserver.New(payments)))
			mux.Handle(productconnect.NewProductServiceHandler(catalogserver.New(catalogModule, log)))
			mux.Handle(sellerconnect.NewSellerServiceHandler(sellerserver.New(sellerModule, ratingPorts.legacy, buyerModule, log)))
			mux.Handle(accountconnect.NewDelegationServiceHandler(delegationservice.New(del, log)))
		},
	})
	if err != nil {
		return nil, err
	}
	transferred = true
	serveApp := &ServeApp{shutdown: assistantModule.Shutdown, cleanup: cleanup, graph: serveGraph}
	serveApp.run = func(ctx context.Context) error {
		stopProcurementHub = startProcurementHub(ctx, serveApp.graph.hub, log)
		ln, err := options.listen(ctx, "tcp", addr)
		if err != nil {
			return err
		}
		listeners = append(listeners, ln)
		legacyLn, err := options.listen(ctx, "tcp", legacyAddr)
		if err != nil {
			return err
		}
		listeners = append(listeners, legacyLn)
		servers := []listening{{ln, newServer(serveApp.graph.handler)}, {legacyLn, newServer(serveApp.graph.legacyMux)}}
		return serveWithRun(ctx, func(ctx context.Context) error { return runServeRunners(ctx, serveApp.graph.composition.runners) }, servers...)
	}
	return serveApp, nil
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

type consumerRunner interface {
	Run(context.Context, string, *slog.Logger)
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
	workers   *river.Workers
	periodic  []*river.PeriodicJob
	consumers []workerConsumer
}

type workerAssemblyDeps struct {
	Events            appEventWiring
	DB                *db.DB
	Queue             procurement.JobQueue
	Buyer             *buyer.Module
	Model             llm.Model
	Catalog           *catalog.Module
	Sellers           procurement.SellerStores
	SellerRelayStores sellerrelay.Stores
	Orders            procurement.OrderCreator
	Coupon            *coupon.Module
	CRM               *crm.Module
	Cart              *cart.Module
	Review            *review.Module
	Jobs              jobs.Enqueuer
	RabbitURL         string
	Logger            *slog.Logger
	BuyerConsumer     *buyerconsumer.Consumer
	CRMConsumer       *crmconsumer.Consumer
	CouponConsumer    consumerRunner
	CatalogConsumer   consumerRunner
	BuyerRunner       consumerRunner
	CRMRunner         consumerRunner
	Revalidate        *revalidate.Worker
	Media             *media.Module
	Seller            *seller.Module
	Payments          *payment.Module
	Inbox             *inbox.Inbox
	Idempotency       *idempotency.Store
	Social            *social.Module
	IM                *im.Module
	Moderation        *moderation.Retention
	Notification      *notification.Module
	Discovery         *discovery.Module
	Deletion          *accountdeletion.Module
	Publisher         *rabbitmq.Worker
	Identity          *identity.Module
	ContentMatch      *contentmatch.Module
	Delegation        *delegation.Module
	Ordering          *ordering.Module
}

func (deps workerAssemblyDeps) validate() error {
	if deps.DB == nil {
		return errors.New("app: missing required worker dependency DB")
	}
	if deps.Queue == nil {
		return errors.New("app: missing required worker dependency Queue")
	}
	if deps.Buyer == nil {
		return errors.New("app: missing required worker dependency Buyer")
	}
	if deps.Catalog == nil {
		return errors.New("app: missing required worker dependency Catalog")
	}
	if deps.ContentMatch == nil {
		return errors.New("app: missing required worker dependency ContentMatch")
	}
	if deps.Delegation == nil {
		return errors.New("app: missing required worker dependency Delegation")
	}
	if deps.Sellers == nil {
		return errors.New("app: missing required worker dependency Sellers")
	}
	if deps.SellerRelayStores == nil {
		return errors.New("app: missing required worker dependency SellerRelayStores")
	}
	if deps.Orders == nil {
		return errors.New("app: missing required worker dependency Orders")
	}
	if deps.Model.LLM() == nil {
		return errors.New("app: missing required worker dependency Model")
	}
	if deps.Coupon == nil {
		return errors.New("app: missing required worker dependency Coupon")
	}
	if deps.CRM == nil {
		return errors.New("app: missing required worker dependency CRM")
	}
	if deps.Cart == nil {
		return errors.New("app: missing required worker dependency Cart")
	}
	if deps.Review == nil {
		return errors.New("app: missing required worker dependency Review")
	}
	if deps.Jobs == nil {
		return errors.New("app: missing required worker dependency Jobs")
	}
	if deps.RabbitURL == "" {
		return errors.New("app: missing required worker dependency RabbitURL")
	}
	if deps.Logger == nil {
		return errors.New("app: missing required worker dependency Logger")
	}
	if deps.BuyerConsumer == nil {
		return errors.New("app: missing required worker dependency BuyerConsumer")
	}
	if deps.CRMConsumer == nil {
		return errors.New("app: missing required worker dependency CRMConsumer")
	}
	if deps.CouponConsumer == nil {
		return errors.New("app: missing required worker dependency CouponConsumer")
	}
	if deps.CatalogConsumer == nil {
		return errors.New("app: missing required worker dependency CatalogConsumer")
	}
	if deps.BuyerRunner == nil {
		return errors.New("app: missing required worker dependency BuyerRunner")
	}
	if deps.CRMRunner == nil {
		return errors.New("app: missing required worker dependency CRMRunner")
	}
	if deps.Revalidate == nil {
		return errors.New("app: missing required worker dependency Revalidate")
	}
	if deps.Media == nil {
		return errors.New("app: missing required worker dependency Media")
	}
	if deps.Seller == nil {
		return errors.New("app: missing required worker dependency Seller")
	}
	if deps.Payments == nil {
		return errors.New("app: missing required worker dependency Payments")
	}
	if deps.Inbox == nil {
		return errors.New("app: missing required worker dependency Inbox")
	}
	if deps.Idempotency == nil {
		return errors.New("app: missing required worker dependency Idempotency")
	}
	if deps.Social == nil {
		return errors.New("app: missing required worker dependency Social")
	}
	if deps.IM == nil {
		return errors.New("app: missing required worker dependency IM")
	}
	if deps.Moderation == nil {
		return errors.New("app: missing required worker dependency Moderation")
	}
	if deps.Notification == nil {
		return errors.New("app: missing required worker dependency Notification")
	}
	if deps.Discovery == nil {
		return errors.New("app: missing required worker dependency Discovery")
	}
	if deps.Deletion == nil {
		return errors.New("app: missing required worker dependency Deletion")
	}
	if deps.Publisher == nil {
		return errors.New("app: missing required worker dependency Publisher")
	}
	if deps.Identity == nil {
		return errors.New("app: missing required worker dependency Identity")
	}
	if deps.Ordering == nil {
		return errors.New("app: missing required worker dependency Ordering")
	}
	return validateAppEventWiring(deps.Events)
}

func assembleWorkerGraph(deps workerAssemblyDeps) (workerGraph, error) {
	if err := deps.validate(); err != nil {
		return workerGraph{}, err
	}
	if err := subscribeAppEvents(deps.Events); err != nil {
		return workerGraph{}, err
	}
	procurementDeps := procurementWorkerDeps(deps.DB, deps.Queue, deps.Buyer, deps.Events.Bus, deps.Model, deps.Catalog, deps.Sellers, deps.Orders, deps.Logger)
	if err := validateWorkerProcurementDeps(procurementDeps); err != nil {
		return workerGraph{}, err
	}
	procurementModule := procurement.New(procurementDeps)
	return workerRegistrations(deps, procurementModule), nil
}

func validateWorkerProcurementDeps(deps procurement.Deps) error {
	if deps.Entitlements == nil {
		return errors.New("app: missing required worker procurement dependency Entitlements")
	}
	if deps.Sellers == nil {
		return errors.New("app: missing required worker procurement dependency Sellers")
	}
	return nil
}

func workerRegistrations(deps workerAssemblyDeps, procurementModule *procurement.Module) workerGraph {
	registry := newWorkerRegistry()
	river.AddWorker(registry.workers, deps.Revalidate)
	registry.addWorkers(deps.Media.AddWorkers)
	registry.addWorkers(deps.ContentMatch.AddWorkers)
	registry.addWorkers(deps.Catalog.AddWorkers)
	registry.addWorkers(deps.Catalog.AddEvidenceWorkers)
	registry.addWorkers(deps.Catalog.AddScreenWorkers)
	registry.addWorkers(deps.Social.AddScreenWorkers)
	registry.addWorkers(deps.Buyer.AddWorkers)
	registry.addWorkers(deps.Seller.AddWorkers)
	registry.addWorkers(deps.Payments.AddWorkers)
	registry.addWorkers(deps.Inbox.AddWorkers)
	registry.addWorkers(deps.Idempotency.AddWorkers)
	registry.addWorkers(deps.Social.AddWorkers)
	registry.addWorkers(deps.Review.AddWorkers)
	registry.addWorkers(deps.IM.AddWorkers)
	registry.addWorkers(deps.Moderation.AddWorkers)
	registry.addWorkers(deps.Notification.AddWorkers)
	registry.addWorkers(deps.Delegation.AddWorkers)
	registry.addPeriodic(deps.Delegation.PeriodicJobs())
	registry.addWorkers(deps.Discovery.AddWorkers)
	registry.addWorkers(deps.Deletion.AddWorkers)
	river.AddWorker(registry.workers, deps.Publisher)
	registry.addWorkers(sellerrelay.NewWorker(deps.SellerRelayStores, deps.Jobs, deps.Logger).AddWorkers)
	registerProcurementWorkers(registry, procurementModule)
	registry.addWorkers(deps.CRM.AddWorkers)
	registry.addPeriodic(deps.CRM.PeriodicJobs())
	registry.addWorkers(deps.Cart.AddWorkers)
	registry.addPeriodic(deps.Cart.PeriodicJobs())
	registry.addWorkers(deps.Ordering.AddWorkers)
	registry.addPeriodic(deps.Ordering.PeriodicJobs())
	registerCouponWorkers(registry, deps.Coupon)
	registry.addWorkers(deps.BuyerConsumer.AddWorkers)
	registerCRMConsumer(registry, deps.CRMConsumer)
	registerReviewRelayWorkers(registry, deps.Review, deps.Jobs, deps.Logger)
	registry.addPeriodic(deps.Identity.PeriodicJobs())
	registry.addPeriodic(deps.Buyer.PeriodicJobs())
	registry.addPeriodic(deps.Deletion.PeriodicJobs())
	registry.addPeriodic(deps.Seller.PeriodicJobs())
	registry.addPeriodic(deps.Payments.PeriodicJobs())
	registry.addPeriodic(deps.Inbox.PeriodicJobs())
	registry.addPeriodic(deps.Idempotency.PeriodicJobs())
	registry.addPeriodic(deps.Social.PeriodicJobs())
	registry.addPeriodic(deps.Review.PeriodicJobs())
	registry.addPeriodic(deps.IM.PeriodicJobs())
	registry.addPeriodic(deps.Moderation.PeriodicJobs())
	registry.addPeriodic(deps.Notification.PeriodicJobs())
	registry.addPeriodic(deps.Discovery.PeriodicJobs())
	registry.addPeriodic(deps.Media.PeriodicJobs())
	registry.addPeriodic(deps.Catalog.PeriodicJobs())
	registry.addPeriodic(deps.Catalog.EvidencePeriodicJobs())
	registry.addPeriodic(deps.ContentMatch.PeriodicJobs())
	return workerGraph{
		workers: registry.workers, periodic: registry.periodic,
		consumers: newWorkerConsumers(deps.BuyerRunner, deps.CRMRunner, deps.CouponConsumer, deps.CatalogConsumer, deps.RabbitURL, deps.Logger),
	}
}

func newWorkerConsumers(buyer, crm, coupon, catalog consumerRunner, rabbitURL string, logger *slog.Logger) []workerConsumer {
	return []workerConsumer{
		{name: "buyer", run: func(ctx context.Context) { buyer.Run(ctx, rabbitURL, logger) }},
		{name: "crm", run: func(ctx context.Context) { crm.Run(ctx, rabbitURL, logger) }},
		{name: "coupon", run: func(ctx context.Context) { coupon.Run(ctx, rabbitURL, logger) }},
		{name: "catalog", run: func(ctx context.Context) { catalog.Run(ctx, rabbitURL, logger) }},
	}
}

type WorkerApp struct {
	graph   workerGraph
	client  *jobs.Client
	cleanup func()
}

func (a *WorkerApp) Run(ctx context.Context) error {
	defer a.cleanup()
	consumerCtx, stopConsumer := context.WithCancel(ctx)
	defer stopConsumer()
	done := make([]chan struct{}, len(a.graph.consumers))
	for i, consumer := range a.graph.consumers {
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
	return buildWorkerApp(ctx, productionAppOptions(config.NewEnv()))
}

func buildWorkerApp(ctx context.Context, options appOptions) (*WorkerApp, error) {
	if err := options.validate("worker"); err != nil {
		return nil, err
	}
	e := options.env
	dbc := dbConfig(e)
	rv := revalidate.Config{
		BaseURL: e.StringOr("WEB_REVALIDATE_BASE_URL", ""),
		Secret:  e.StringOr("WEB_REVALIDATE_SECRET", ""),
	}
	rabbitURL := e.String("RABBITMQ_URL")
	orderAddr := e.String("ORDER_SERVICE_ADDR")
	internalSecret := e.StringOr("INTERNAL_SERVICE_HMAC_SECRET", "")
	log := options.logger
	verifierCtx, stopVerifiers := context.WithCancel(context.WithoutCancel(ctx))
	var d *db.DB
	var closePublisher func() error
	transferred := false
	defer func() {
		if transferred {
			return
		}
		if closePublisher != nil {
			if err := closePublisher(); err != nil {
				log.ErrorContext(ctx, "rabbitmq：關閉 publisher 失敗", "error", err)
			}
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
	images, err := options.newImages(mediaOrigin)
	if err != nil {
		return nil, err
	}
	d, err = options.openDB(ctx, dbc)
	if err != nil {
		return nil, err
	}
	pub, closePub, err := options.newPublisher(rabbitURL)
	if err != nil {
		return nil, err
	}
	closePublisher = closePub
	if pub == nil {
		return nil, errors.New("app: NewPublisher returned a nil sender")
	}
	if closePub == nil {
		return nil, errors.New("app: NewPublisher returned a nil close function")
	}
	orders, err := options.newOrders(orderAddr, internalSecret)
	if err != nil {
		return nil, err
	}

	jc, err := jobs.NewInsertOnly(d)
	if err != nil {
		return nil, err
	}
	bus := options.bus
	audit := adminaudit.New(d, time.Now)
	calendar := bizcalendar.New(d, audit)
	contentMatch := contentmatch.New(d, time.Now, uuid.NewV7)
	id := newIdentity(d, bus, idc, log)
	mediaStore, err := options.openMediaStore(mediaCfg.store)
	if err != nil {
		return nil, err
	}
	med, err := newMediaWithStore(mediaCfg, mediaStore, d, jc, log)
	if err != nil {
		return nil, err
	}
	skuGuard := &catalogSKUGuard{}
	buyerModule := buyer.New(buyer.Deps{
		DB: d, Events: bus,
		Media: med, SKUs: skuGuard, Now: time.Now, Logger: log,
	})
	measureLookup := &sellerMeasureLookup{}
	storeLookup := &sellerStoreAccountLookup{}
	catalogModule := newCatalogWithContentMatch(d, bus, med, buyerModule, jc, measureLookup, contentMatch, time.Now, storeLookup.accountID, storeLookup.lockNotRetired)
	skuGuard.bind(catalogModule)
	box := newInbox(d, jc, log)
	currencies := &sellerStoreCurrencies{}
	payOrders := &paymentOrders{client: orders, currencies: currencies}
	payments, owners := newPayment(d, bus, jc, box, paymentProvider, chargeProvider, payOrders, log)
	sellerModule := newSeller(d, bus, jc, id, med, orders, sellerProducts{catalog: catalogModule}, kycMAC, payments, registry, log, calendar, contentMatch, audit)
	measureLookup.bind(sellerModule)
	storeLookup.bind(sellerModule)
	currencies.bind(sellerModule)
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
	cartModule := newCart(d, catalogModule, sellerModule, buyerModule)
	orderingWorkspace := &sellerWorkspace{}
	orderingModule := newOrdering(d, bus, jc, calendar, buyerModule, sellerModule, catalogModule, cartModule, couponModule, payments, orderingWorkspace, log)
	payOrders.bindOrdering(orderingModule)
	socialModule := newSocial(d, bus, jc, buyerModule, sellerModule, med, contentMatch, socialProducts{catalog: catalogModule}, delegation.NewScheduleAuthorizer(delegationDeps), log)
	reviewModule := newReview(d, bus, jc, buyerModule, sellerModule, catalogModule, med, orders, log)
	ratingPorts := newAppRatingPorts(reviewModule)
	imModule := newIM(d, bus, jc, buyerModule, sellerModule, med, orders, log)
	crmModule := newCRM(d, bus, jc, buyerModule, sellerModule, log)
	delegationDeps.Social = socialModule
	del := newDelegation(bus, delegationDeps)
	idem := newIdempotency(d)
	discoveryModule := newDiscovery(d, orders, catalogModule, ratingPorts.discovery.client, sellerModule, audit, log)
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
	moderationModule := newModerationRetention(d, buyerModule, log)
	imageAIModule := newImageAI(d, imageAIConfig, sellerModule, llm.DisabledImage().Generator(), med, log)
	notificationModule := newNotification(d, id, buyerModule, sellerModule, couponModule, moderation.NewCaseReader(d), jc, box, notificationConfig, images, log)
	orderingWorkspace.bind(notificationModule)
	eventWiring := appEventWiring{
		moduleEventWiring: moduleEventWiring{
			Bus: bus, DB: d, Logger: log, Jobs: jc, Coupon: couponModule, Cart: cartModule, Review: reviewModule, IM: imModule,
			CRM: crmModule, Social: socialModule, ImageAI: imageAIModule, Delegation: del,
			Moderation: moderationModule, Notification: notificationModule,
		},
		Buyer: buyerModule, Seller: sellerModule, Catalog: catalogModule, Ordering: orderingModule, ContentMatch: contentMatch,
	}
	crmConsumer := crmconsumer.Consumer{CRM: crmModule, Orders: orders, Jobs: jc}
	couponConsumer := couponconsumer.Consumer{Coupon: couponModule}
	catalogConsumer := catalogconsumer.Consumer{Catalog: catalogModule}
	publisher := rabbitmq.NewWorker(pub)
	workerGraph, err := assembleWorkerGraph(workerAssemblyDeps{
		Events: eventWiring,
		DB:     d, Queue: jc, Buyer: buyerModule, Model: options.newLLMModel(llm.Procurement, llmConfig, log),
		Catalog: catalogModule, Sellers: sellerModule, SellerRelayStores: sellerModule, Orders: procurementOrders{orders},
		Coupon: couponModule, CRM: crmModule, Cart: cartModule, Review: reviewModule,
		Jobs: jc, RabbitURL: rabbitURL, Logger: log,
		BuyerConsumer: &consumer, CRMConsumer: &crmConsumer,
		BuyerRunner: consumer, CRMRunner: crmConsumer, CouponConsumer: couponConsumer, CatalogConsumer: catalogConsumer,
		Revalidate: revalidate.NewWorker(rv, log), Media: med, Seller: sellerModule,
		Payments: payments, Inbox: box, Idempotency: idem, Social: socialModule, IM: imModule,
		Moderation: moderationModule, Notification: notificationModule, Discovery: discoveryModule,
		Deletion: deletion, Publisher: publisher, Identity: id, ContentMatch: contentMatch, Delegation: del, Ordering: orderingModule,
	})
	if err != nil {
		return nil, err
	}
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
		graph:  workerGraph,
		client: c,
		cleanup: func() {
			if err := closePublisher(); err != nil {
				log.ErrorContext(ctx, "rabbitmq：關閉 publisher 失敗", "error", err)
			}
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
