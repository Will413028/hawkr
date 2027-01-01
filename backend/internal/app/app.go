package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/httpapi"
	httpbuyer "github.com/Will413028/hawkr/backend/internal/httpapi/buyer"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/legacy/accountservice"
	"github.com/Will413028/hawkr/backend/internal/legacy/buyerserver"
	"github.com/Will413028/hawkr/backend/internal/legacy/gatewayproxy"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/account/accountconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/buyer/buyerconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/seller/sellerconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/sellerserver"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
	"github.com/Will413028/hawkr/backend/internal/platform/telemetry"
)

const shutdownTimeout = 30 * time.Second

const usage = "可用的子命令：serve、worker、migrate、dev-token、dev-seed、admin-role、admin-audit、social-recount"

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

func assembleServeGraph(deps *assembly.Modules, serve *assembly.Serve, handlerDeps httpapi.Deps, mountLegacy func(*http.ServeMux)) (serveGraph, error) {
	subscribeAppEvents(deps, serve.Moderation.Retention(), serve.Moderation.Sanctions())
	if handlerDeps.BuyerPorts.Restocks == nil {
		return serveGraph{}, errors.New("app: missing required serve dependency HandlerDeps.BuyerPorts.Restocks")
	}
	if handlerDeps.BuyerPorts.CRM == nil {
		return serveGraph{}, errors.New("app: missing required serve dependency HandlerDeps.BuyerPorts.CRM")
	}
	handler, err := httpapi.NewHandler(handlerDeps)
	if err != nil {
		return serveGraph{}, err
	}
	legacyMux := http.NewServeMux()
	mountLegacy(legacyMux)
	return serveGraph{
		handler: handler, legacyMux: legacyMux, hub: serve.Procurement,
		composition: serveComposition{
			runners: newServeRunners(deps.IM.Run, deps.Notification.Run),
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
		return runDevSeed(ctx, args[1:], os.Stdout, media.OpenStore)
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

const (
	defaultMaxConns    = 10
	riverReservedConns = 5

	serveLockTimeout       = 5 * time.Second
	serveStatementTimeout  = 60 * time.Second
	workerStatementTimeout = time.Hour
)

func dbConfig(e *config.Env) db.Config {
	return dbConfigWithPool(e, defaultMaxConns)
}

func dbConfigWithPool(e *config.Env, maxConns int32) db.Config {
	return db.Config{
		URL:                e.String("DATABASE_URL"),
		MaxConns:           e.Int32("DB_MAX_CONNS", maxConns),
		ConnectRetryBudget: e.Duration("DB_CONNECT_RETRY_BUDGET", 60*time.Second),
	}
}

func serveDBConfig(e *config.Env) db.Config {
	c := dbConfig(e)
	c.LockTimeout, c.StatementTimeout = serveLockTimeout, serveStatementTimeout
	return c
}

func workerDBConfig(e *config.Env, queues map[string]int) (db.Config, error) {
	needed := riverReservedConns
	for _, n := range queues {
		needed += n
	}
	c := dbConfigWithPool(e, int32(needed))
	if int(c.MaxConns) < needed {
		return db.Config{}, fmt.Errorf("DB_MAX_CONNS=%d 小於 worker 需要的 %d：每個併發槽一條，另留 %d 條給 River", c.MaxConns, needed, riverReservedConns)
	}
	c.StatementTimeout = workerStatementTimeout
	return c, nil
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
	dbc := serveDBConfig(e)
	mediaOrigin := e.String("MEDIA_ORIGIN")
	webOrigin := e.String("PUBLIC_WEB_ORIGIN")
	gatewayURL := e.String("GATEWAY_URL")
	legacyAddr := e.String("LEGACY_GRPC_ADDR")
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
	var tel *telemetry.Providers
	transferred := false
	cleanup := func() {
		if stopProcurementHub != nil {
			stopProcurementHub()
		}
		stopVerifiers()
		if tel != nil {
			tel.Shutdown(context.Background())
		}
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
	requireDeployedServeSettings(e)
	idc := readIdentityConfig(verifierCtx, e)
	kycMAC := readKYCHashKeys(e)
	paymentProvider := readPayment(e, log)
	chargeProvider := readCharge(e, log)
	paymentPublishableKey := e.StringOr("STRIPE_PUBLISHABLE_KEY", "")
	notificationConfig := readNotificationProviders(ctx, e, log)
	registry := readGCIS(e)
	mediaCfg := readMedia(e)
	llmConfig := llm.ReadConfig(e)
	requireApprovedLLMProviders(e, llmConfig)
	imageAIConfig := imageai.ReadConfig(e)
	telemetryConfig := readTelemetry(e)
	if err := e.Err(); err != nil {
		return nil, err
	}
	tel, err := telemetry.Open(ctx, telemetryConfig, telemetry.RoleServe, log)
	if err != nil {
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
	mediaStore, keyring, err := openMedia(mediaCfg, options.openMediaStore)
	if err != nil {
		return nil, err
	}
	shared := assembly.New(assembly.Resources{
		CoreResources: assembly.CoreResources{
			DB: d, Bus: options.bus, Jobs: jc, Logger: log, Now: time.Now, IdentityNow: time.Now,
			MediaStore: mediaStore, MediaKeyring: keyring, Providers: idc.providers, KYCMAC: kycMAC,
			Registry: registry, Payment: paymentProvider, Charge: chargeProvider,
		},
		Images: options.newImageModel(llmConfig, log), ImageMaxConcurrent: imageAIConfig.MaxConcurrent,
		Push: notificationConfig.push, Mail: notificationConfig.mail, PushImagePrefix: images.Prefix(rpc.PushImagePreset),
		SuppressionKeys: notificationConfig.suppression, ResendWebhookSecret: notificationConfig.webhookSecret,
	})
	webLogin, err := newWebLogin(verifierCtx, shared.Identity, web, idc, log)
	if err != nil {
		return nil, err
	}
	appLogin, err := newAppLogin(verifierCtx, shared.Identity, idc)
	if err != nil {
		return nil, err
	}
	if err := prepareKYCIdentities(ctx, shared.Seller, log); err != nil {
		return nil, err
	}
	serveModules := assembly.NewServe(shared, assembly.ServeResources{AssistantModel: options.newLLMModel(llm.Assistant, llmConfig, log)})
	assistantModule = serveModules.Assistant
	ratingPorts := newAppRatingPorts(shared.Review)
	gateway, err := gatewayproxy.New(gatewayURL, func(ctx context.Context) (gatewayproxy.Caller, bool) {
		p, ok := rpc.PrincipalFrom(ctx)
		return gatewayproxy.Caller{Principal: p}, ok
	}, shared.Buyer, shared.Seller, nil, log)
	if err != nil {
		return nil, err
	}
	stats, err := httpseller.NewStatsSource(shared.Buyer, ratingPorts.seller, log)
	if err != nil {
		return nil, err
	}

	handlerDeps := httpapi.Deps{
		DB:                    d,
		Assistant:             serveModules.Assistant,
		ImageAI:               shared.ImageAI,
		Ready:                 d.Ping,
		Social:                shared.Social,
		Catalog:               shared.Catalog,
		Review:                shared.Review,
		IM:                    shared.IM,
		CRM:                   shared.CRM,
		Prospect:              shared.Prospect,
		Coupon:                shared.Coupon,
		Cart:                  shared.Cart,
		Ordering:              shared.Ordering,
		Moderation:            serveModules.Moderation,
		Notification:          shared.Notification,
		Procurement:           serveModules.Procurement,
		Content:               serveModules.Content,
		Media:                 shared.Media,
		Identity:              shared.Identity,
		WebLogin:              webLogin,
		AppLogin:              appLogin,
		Buyer:                 shared.Buyer,
		Seller:                shared.Seller,
		Shipping:              shared.Shipping,
		Payment:               shared.Payment,
		PaymentPublishableKey: paymentPublishableKey,
		BizCalendar:           shared.Calendar,
		Discovery:             shared.Discovery,
		ReviewQueue:           serveModules.ReviewQueue,
		Stats:                 stats,
		DashboardOrders:       sellerDashboardOrders{shared.OrderReads},
		ClosingOrders:         shared.OrderReads,
		SocialProducts:        socialCards{shared.Catalog},
		BuyerPorts:            httpbuyer.Ports{Products: buyerProducts{shared.Catalog}, Skus: buyerSkus{shared.Catalog}, Restocks: shared.Catalog, Stores: shared.Seller, Orders: buyerOrders{shared.OrderReads}, CRM: shared.CRM},
		Deletion:              shared.Offboarding,
		Delegation:            shared.Delegation,
		Idempotency:           shared.Idempotency,
		Images:                images,
		WebOrigin:             web,
		Origins:               origins,
		OriginAuth:            originAuth,
		ClientIP:              clientIP,
		Legacy:                gateway,
		LegacyPrefixes:        gatewayproxy.Prefixes,
		Now:                   time.Now,
		Logger:                log,
		Tracer:                tel.Tracer,
		Meter:                 tel.Meter,
	}
	serveGraph, err := assembleServeGraph(shared, serveModules, handlerDeps, func(mux *http.ServeMux) {
		mux.Handle(accountconnect.NewAccountServiceHandler(accountservice.New(shared.Identity, log)))
		mux.Handle(buyerconnect.NewBuyerServiceHandler(buyerserver.New(shared.Buyer, shared.Catalog)))
		mux.Handle(sellerconnect.NewSellerServiceHandler(sellerserver.New(shared.Seller, ratingPorts.legacy, shared.Buyer, log)))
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

func registerCouponWorkers(registry *workerRegistry, module *coupon.Module) {
	registry.addWorkers(module.AddWorkers)
	registry.addPeriodic(module.PeriodicJobs())
}

func registerProcurementWorkers(registry *workerRegistry, module *procurement.Module) {
	registry.addWorkers(module.AddWorkers)
	registry.addPeriodic(module.PeriodicJobs())
}

type workerGraph struct {
	workers  *river.Workers
	periodic []*river.PeriodicJob
}

func assembleWorkerGraph(deps *assembly.Modules, worker *assembly.Worker, revalidation *revalidate.Worker) workerGraph {
	subscribeAppEvents(deps, worker.Moderation, worker.Sanctions)
	registry := newWorkerRegistry()
	river.AddWorker(registry.workers, revalidation)
	registry.addWorkers(deps.Media.AddWorkers)
	registry.addWorkers(deps.ContentMatch.AddWorkers)
	registry.addWorkers(deps.Catalog.AddWorkers)
	registry.addWorkers(deps.Catalog.AddEvidenceWorkers)
	registry.addWorkers(worker.Repost.AddWorkers)
	registry.addWorkers(deps.Buyer.AddWorkers)
	registry.addWorkers(deps.Seller.AddWorkers)
	registry.addWorkers(deps.Payment.AddWorkers)
	registry.addWorkers(deps.Inbox.AddWorkers)
	registry.addWorkers(deps.Idempotency.AddWorkers)
	registry.addWorkers(deps.ViewerKeys.AddWorkers)
	registry.addWorkers(deps.Social.AddWorkers)
	registry.addWorkers(deps.Review.AddWorkers)
	registry.addWorkers(deps.IM.AddWorkers)
	registry.addWorkers(worker.Moderation.AddWorkers)
	registry.addWorkers(worker.Sanctions.AddWorkers)
	registry.addWorkers(deps.Notification.AddWorkers)
	registry.addWorkers(deps.Delegation.AddWorkers)
	registry.addPeriodic(deps.Delegation.PeriodicJobs())
	registry.addWorkers(deps.Discovery.AddWorkers)
	registry.addWorkers(deps.Offboarding.AddWorkers)
	registerProcurementWorkers(registry, worker.Procurement)
	registry.addWorkers(deps.CRM.AddWorkers)
	registry.addPeriodic(deps.CRM.PeriodicJobs())
	registry.addWorkers(deps.Cart.AddWorkers)
	registry.addPeriodic(deps.Cart.PeriodicJobs())
	registry.addWorkers(deps.Ordering.AddWorkers)
	registry.addPeriodic(deps.Ordering.PeriodicJobs())
	registerCouponWorkers(registry, deps.Coupon)
	registry.addWorkers(deps.Identity.AddWorkers)
	registry.addPeriodic(deps.Identity.PeriodicJobs())
	registry.addPeriodic(deps.Buyer.PeriodicJobs())
	registry.addPeriodic(deps.Offboarding.PeriodicJobs())
	registry.addPeriodic(deps.Seller.PeriodicJobs())
	registry.addPeriodic(deps.Payment.PeriodicJobs())
	registry.addPeriodic(deps.Inbox.PeriodicJobs())
	registry.addPeriodic(deps.Idempotency.PeriodicJobs())
	registry.addPeriodic(deps.ViewerKeys.PeriodicJobs())
	registry.addPeriodic(deps.Social.PeriodicJobs())
	registry.addPeriodic(deps.Review.PeriodicJobs())
	registry.addPeriodic(deps.IM.PeriodicJobs())
	registry.addPeriodic(worker.Moderation.PeriodicJobs())
	registry.addPeriodic(worker.Sanctions.PeriodicJobs())
	registry.addWorkers(deps.AssistantRetention.AddWorkers)
	registry.addPeriodic(deps.AssistantRetention.PeriodicJobs())
	registry.addPeriodic(deps.Notification.PeriodicJobs())
	registry.addPeriodic(deps.Discovery.PeriodicJobs())
	registry.addPeriodic(deps.Media.PeriodicJobs())
	registry.addPeriodic(deps.Catalog.PeriodicJobs())
	registry.addPeriodic(deps.Catalog.EvidencePeriodicJobs())
	registry.addPeriodic(deps.ContentMatch.PeriodicJobs())
	return workerGraph{
		workers: registry.workers, periodic: registry.periodic,
	}
}

type WorkerApp struct {
	graph   workerGraph
	client  *jobs.Client
	cleanup func()
}

func (a *WorkerApp) Run(ctx context.Context) error {
	defer a.cleanup()
	return a.client.Run(ctx)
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
	queues, err := workerQueues(workerConcurrency, media.Queues())
	if err != nil {
		return nil, err
	}
	dbc, err := workerDBConfig(e, queues)
	if err != nil {
		return nil, err
	}
	rv := revalidate.Config{
		BaseURL: e.StringOr("WEB_REVALIDATE_BASE_URL", ""),
		Secret:  e.StringOr("WEB_REVALIDATE_SECRET", ""),
	}
	log := options.logger
	verifierCtx, stopVerifiers := context.WithCancel(context.WithoutCancel(ctx))
	var d *db.DB
	var tel *telemetry.Providers
	transferred := false
	defer func() {
		if transferred {
			return
		}
		if tel != nil {
			tel.Shutdown(context.Background())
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
	requireApprovedLLMProviders(e, llmConfig)
	imageAIConfig := imageai.ReadConfig(e)
	telemetryConfig := readTelemetry(e)
	if err := e.Err(); err != nil {
		return nil, err
	}
	tel, err = telemetry.Open(ctx, telemetryConfig, telemetry.RoleWorker, log)
	if err != nil {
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
	jc, err := jobs.NewInsertOnly(d)
	if err != nil {
		return nil, err
	}
	mediaStore, keyring, err := openMedia(mediaCfg, options.openMediaStore)
	if err != nil {
		return nil, err
	}
	shared := assembly.New(assembly.Resources{
		CoreResources: assembly.CoreResources{
			DB: d, Bus: options.bus, Jobs: jc, Logger: log, Now: time.Now, IdentityNow: time.Now,
			MediaStore: mediaStore, MediaKeyring: keyring, Providers: idc.providers, KYCMAC: kycMAC,
			Registry: registry, Payment: paymentProvider, Charge: chargeProvider,
		},
		Images: llm.DisabledImage(), ImageMaxConcurrent: imageAIConfig.MaxConcurrent,
		Push: notificationConfig.push, Mail: notificationConfig.mail, PushImagePrefix: images.Prefix(rpc.PushImagePreset),
		SuppressionKeys: notificationConfig.suppression, ResendWebhookSecret: notificationConfig.webhookSecret,
	})
	if err := prepareKYCIdentities(ctx, shared.Seller, log); err != nil {
		return nil, err
	}
	workerModules := assembly.NewWorker(shared, assembly.WorkerResources{ProcurementModel: options.newLLMModel(llm.Procurement, llmConfig, log)})
	workerGraph := assembleWorkerGraph(shared, workerModules, revalidate.NewWorker(rv, log))
	c, err := jobs.NewWorker(d, workerGraph.workers, queues, workerGraph.periodic, log)
	if err != nil {
		return nil, err
	}
	if err := jobs.RegisterQueueMetrics(tel.Meter, d, slices.Collect(maps.Keys(queues))); err != nil {
		return nil, err
	}
	transferred = true
	return &WorkerApp{
		graph:  workerGraph,
		client: c,
		cleanup: func() {
			tel.Shutdown(context.Background())
			d.Close()
			stopVerifiers()
		},
	}, nil
}

func prepareKYCIdentities(ctx context.Context, sellers *seller.Module, log *slog.Logger) error {
	if err := sellers.CheckKYCKeys(ctx); err != nil {
		return err
	}
	n, err := sellers.RehashKYCIdentities(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		log.Info("KYC 身分比對 hash 已補算金鑰輪替後缺的列", "applications", n)
	}
	return nil
}

func readTelemetry(e *config.Env) telemetry.Config {
	dev, _ := devMode(e)
	return telemetry.ReadConfig(e, dev)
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
