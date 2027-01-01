package httpapi

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/Will413028/hawkr/backend/internal/httpapi/adminauth"
	httpassistant "github.com/Will413028/hawkr/backend/internal/httpapi/assistant"
	httpbizcalendar "github.com/Will413028/hawkr/backend/internal/httpapi/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/httpapi/blocks"
	httpbuyer "github.com/Will413028/hawkr/backend/internal/httpapi/buyer"
	httpbuyerprocurement "github.com/Will413028/hawkr/backend/internal/httpapi/buyerprocurement"
	httpcart "github.com/Will413028/hawkr/backend/internal/httpapi/cart"
	httpcatalog "github.com/Will413028/hawkr/backend/internal/httpapi/catalog"
	httpchat "github.com/Will413028/hawkr/backend/internal/httpapi/chat"
	httpcontent "github.com/Will413028/hawkr/backend/internal/httpapi/content"
	httpcoupon "github.com/Will413028/hawkr/backend/internal/httpapi/coupon"
	httpcrm "github.com/Will413028/hawkr/backend/internal/httpapi/crm"
	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	httpdiscovery "github.com/Will413028/hawkr/backend/internal/httpapi/discovery"
	adminbizcalendarconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/bizcalendar/v1alpha1/bizcalendarv1alpha1connect"
	adminbuyerconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/buyer/v1alpha1/buyerv1alpha1connect"
	admincatalogconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1alpha1/catalogv1alpha1connect"
	admincontentconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/content/v1alpha1/contentv1alpha1connect"
	admincouponconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/coupon/v1alpha1/couponv1alpha1connect"
	admindelegationconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/delegation/v1alpha1/delegationv1alpha1connect"
	admindiscoveryconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/discovery/v1alpha1/discoveryv1alpha1connect"
	adminidentityconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/identity/v1alpha1/identityv1alpha1connect"
	adminimageaiconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/imageai/v1alpha1/imageaiv1alpha1connect"
	adminmoderationconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1/moderationv1alpha1connect"
	adminnotificationconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/notification/v1alpha1/notificationv1alpha1connect"
	adminorderingconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/ordering/v1alpha1/orderingv1alpha1connect"
	adminpaymentconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/payment/v1alpha1/paymentv1alpha1connect"
	adminreviewqueueconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/reviewqueue/v1alpha1/reviewqueuev1alpha1connect"
	adminsellerconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1alpha1/sellerv1alpha1connect"
	adminsocialconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/social/v1alpha1/socialv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/assistant/v1alpha1/assistantv1alpha1connect"
	buyerconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1alpha1/buyerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/cart/v1alpha1/cartv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1/catalogv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/chat/v1alpha1/chatv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/content/v1alpha1/contentv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1alpha1/couponv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/crm/v1alpha1/crmv1alpha1connect"
	delegationv1alpha1connect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1alpha1/delegationv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/discovery/v1alpha1/discoveryv1alpha1connect"
	identityconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/identity/v1alpha1/identityv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/imageai/v1alpha1/imageaiv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/media/v1alpha1/mediav1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1/moderationv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/notification/v1alpha1/notificationv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1/orderingv1alpha1connect"
	paymentconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1alpha1/paymentv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1alpha1/procurementv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1alpha1/reviewv1alpha1connect"
	sellerconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1/socialv1alpha1connect"
	httpidentity "github.com/Will413028/hawkr/backend/internal/httpapi/identity"
	httpimageai "github.com/Will413028/hawkr/backend/internal/httpapi/imageai"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
	httpmedia "github.com/Will413028/hawkr/backend/internal/httpapi/media"
	httpmoderation "github.com/Will413028/hawkr/backend/internal/httpapi/moderation"
	httpnotification "github.com/Will413028/hawkr/backend/internal/httpapi/notification"
	httpordering "github.com/Will413028/hawkr/backend/internal/httpapi/ordering"
	httppayment "github.com/Will413028/hawkr/backend/internal/httpapi/payment"
	httpreview "github.com/Will413028/hawkr/backend/internal/httpapi/review"
	httpreviewqueue "github.com/Will413028/hawkr/backend/internal/httpapi/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	httpsellerprocurement "github.com/Will413028/hawkr/backend/internal/httpapi/sellerprocurement"
	httpsocial "github.com/Will413028/hawkr/backend/internal/httpapi/social"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	modcatalog "github.com/Will413028/hawkr/backend/internal/modules/catalog"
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
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

type Deps struct {
	Ready      func(context.Context) error
	DB         *db.DB
	Content    *content.Module
	Buyer      *buyer.Module
	BuyerPorts httpbuyer.Ports

	SocialProducts httpsocial.Products
	Deletion       *offboarding.Module
	Delegation     *delegation.Module
	Idempotency    *idempotency.Store
	Discovery      *discovery.Module

	ReviewQueue *reviewqueue.Module
	Identity    *identity.Module

	WebLogin *httpidentity.WebLogin

	AppLogin *httpidentity.AppLogin
	Seller   *seller.Module
	Shipping *shipping.Module

	Payment *payment.Module

	PaymentPublishableKey string

	BizCalendar *bizcalendar.Store

	Social *social.Module

	Review *review.Module

	IM *im.Module

	Coupon *coupon.Module

	Cart *cart.Module

	Ordering *ordering.Module

	Catalog *modcatalog.Module

	CRM *crm.Module

	Moderation *moderation.Module

	Media *media.Module

	Notification *notification.Module

	Assistant *assistant.Module

	Procurement *procurement.Module

	ImageAI *imageai.Module

	Prospect *prospect.Module

	Stats *httpseller.StatsSource

	DashboardOrders httpseller.DashboardOrders

	ClosingOrders httpseller.ClosingOrders

	DashboardBudget time.Duration

	Images rpc.Images

	WebOrigin rpc.WebOrigin

	Origins []string

	OriginAuth OriginAuth
	ClientIP   ClientIP

	Now    func() time.Time
	Logger *slog.Logger

	Tracer trace.TracerProvider

	Meter metric.MeterProvider

	restrictions buyerRestrictions
}

const maxRequestBytes = 2 << 20

const imageAIMaxRequestBytes = 3 << 20

const compressMinBytes = 1 << 10

func NewHandler(deps Deps) (http.Handler, error) {
	if deps.Delegation == nil {
		return nil, fmt.Errorf("httpapi：IdentityAdminService 需要 Delegation")
	}
	if deps.Idempotency == nil {
		return nil, fmt.Errorf("httpapi：店家寫入需要 Idempotency")
	}
	if deps.Deletion == nil {
		return nil, fmt.Errorf("httpapi：IdentityAppService 需要 Deletion")
	}
	if deps.Seller == nil {
		return nil, fmt.Errorf("httpapi：SellerAppService 需要 Seller")
	}
	if deps.Shipping == nil {
		return nil, fmt.Errorf("httpapi：SellerAppService 需要 Shipping")
	}
	if deps.Discovery == nil {
		return nil, fmt.Errorf("httpapi：DiscoveryPublicService 需要 Discovery")
	}
	if deps.Stats == nil {
		return nil, fmt.Errorf("httpapi：店家統計與卡片評分需要 Stats")
	}
	if deps.DashboardOrders == nil {
		return nil, fmt.Errorf("httpapi：SellerAppService.GetMyDashboard 需要 DashboardOrders")
	}
	if deps.ClosingOrders == nil {
		return nil, fmt.Errorf("httpapi：SellerAppService.GetMyStore 需要 ClosingOrders")
	}
	if deps.ReviewQueue == nil {
		return nil, fmt.Errorf("httpapi：ReviewQueueAdminService 需要 ReviewQueue")
	}
	if deps.Payment == nil {
		return nil, fmt.Errorf("httpapi：PaymentAdminService 與收款 webhook 需要 Payment")
	}
	if deps.BizCalendar == nil {
		return nil, fmt.Errorf("httpapi：BizCalendarAdminService 需要 BizCalendar")
	}
	if deps.Social == nil {
		return nil, fmt.Errorf("httpapi：ModerationAdminService 需要 Social")
	}
	if deps.Buyer == nil {
		return nil, fmt.Errorf("httpapi：BuyerAppService 與 IdentityAppService.GetSession 需要 Buyer")
	}
	if deps.Prospect == nil {
		return nil, fmt.Errorf("httpapi：SellerProspectAdminService 需要 Prospect")
	}
	if deps.Review == nil {
		return nil, fmt.Errorf("httpapi：ReviewPublicService、ReviewAppService 與封鎖入口的評價參照需要 Review")
	}
	if deps.IM == nil {
		return nil, fmt.Errorf("httpapi：ChatAppService 需要 IM")
	}
	if deps.Identity == nil {
		return nil, fmt.Errorf("httpapi：ChatAppService 串流的重新驗證需要 Identity")
	}
	if deps.Coupon == nil {
		return nil, fmt.Errorf("httpapi：CouponAppService 需要 Coupon")
	}
	if deps.Cart == nil {
		return nil, fmt.Errorf("httpapi：CartAppService 需要 Cart")
	}
	if deps.Ordering == nil {
		return nil, fmt.Errorf("httpapi：OrderingAppService 需要 Ordering")
	}
	if deps.CRM == nil {
		return nil, fmt.Errorf("httpapi：CrmAppService 需要 CRM")
	}
	if deps.Moderation == nil {
		return nil, fmt.Errorf("httpapi：ModerationAppService、ModerationAdminService 與 SocialAdminService 需要 Moderation")
	}
	if deps.Notification == nil {
		return nil, fmt.Errorf("httpapi：NotificationAppService 與 NotificationAdminService 需要 Notification")
	}
	if deps.Assistant == nil {
		return nil, fmt.Errorf("httpapi：AssistantAppService 需要 Assistant")
	}
	if deps.Procurement == nil {
		return nil, fmt.Errorf("httpapi：BuyerProcurementAppService 需要 Procurement")
	}
	if deps.ImageAI == nil {
		return nil, fmt.Errorf("httpapi：ImageAiAppService 需要 ImageAI")
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	required.Deps("httpapi.NewHandler", map[string]bool{"Logger": deps.Logger == nil})
	opts, err := observedHandlerOptions(deps.Logger, deps.Meter)
	if err != nil {
		return nil, err
	}
	services, err := connectServices(deps, opts...)
	if err != nil {
		return nil, err
	}
	return assemble(deps, services, fileRoutes(deps)...)
}

func delegableProcedures() []string {
	return slices.Concat(httpcatalog.DelegatedDeclaration.Procedures(), httpsocial.DelegatedDeclaration.Procedures(), httpmedia.DelegatedDeclaration.Procedures(), httpseller.DelegatedDeclaration.Procedures(), httpordering.DelegatedDeclaration.Procedures())
}

func observedHandlerOptions(log *slog.Logger, meters metric.MeterProvider) ([]connect.HandlerOption, error) {
	if meters == nil {
		meters = metricnoop.NewMeterProvider()
	}
	measured, err := rpc.NewMetricsInterceptor(meters)
	if err != nil {
		return nil, err
	}
	return append([]connect.HandlerOption{connect.WithInterceptors(measured)}, handlerOptions(log)...), nil
}

func handlerOptions(log *slog.Logger) []connect.HandlerOption {
	return []connect.HandlerOption{
		connect.WithInterceptors(rpc.NewInterceptor(log, delegableProcedures()...), adminauth.NewInterceptor(log)),
		connect.WithReadMaxBytes(maxRequestBytes),
		connect.WithCompressMinBytes(compressMinBytes),
	}
}

type fileRoute struct {
	pattern    string
	handler    http.Handler
	permission adminperm.Permission
	tier       rateTier
	customer   *fileDeclaration
}

type fileDeclaration struct {
	identities rpc.CallerIdentity
	fields     fields
	seller     rpc.SellerAccess
}

func (d fileDeclaration) access() rpc.Access {
	return rpc.Access{Identities: d.identities, Seller: d.seller}
}

func customerFileRoute(pattern string) *fileDeclaration {
	d, ok := customerFileRoutes[pattern]
	if !ok {
		return nil
	}
	return &d
}

func fileRoutes(deps Deps) []fileRoute {
	routes := sellerFileRoutes(deps)
	if deps.Ordering != nil {
		routes = append(routes, fileRoute{
			pattern:    httpordering.AdminEvidenceRoute,
			handler:    httpordering.NewAdminEvidenceFiles(deps.Ordering, deps.Logger),
			permission: adminperm.OrderingReturnDetailsReveal,
		})
	}
	if deps.Ordering != nil && deps.Buyer != nil && deps.Seller != nil {
		routes = append(routes, fileRoute{
			pattern:  httpordering.EvidenceRoute,
			handler:  httpordering.NewEvidenceFiles(deps.Ordering, newCaller(deps), deps.Logger),
			customer: customerFileRoute(httpordering.EvidenceRoute),
		})
	}
	if deps.Media != nil {
		secure := httpmedia.NewSecureUploads(deps.Media, newCaller(deps), deps.Logger)
		routes = append(routes,
			fileRoute{pattern: httpmedia.ChunkRoute, handler: secure.Chunk(), customer: customerFileRoute(httpmedia.ChunkRoute)},
			fileRoute{pattern: httpmedia.PreviewRoute, handler: secure.Preview(), customer: customerFileRoute(httpmedia.PreviewRoute)})
	}
	return routes
}

func sellerFileRoutes(deps Deps) []fileRoute {
	if deps.Seller == nil {
		return nil
	}
	return []fileRoute{{
		pattern:  httpseller.OwnDocumentRoute,
		handler:  httpseller.NewOwnDocuments(deps.Seller, newCaller(deps), deps.Logger),
		customer: customerFileRoute(httpseller.OwnDocumentRoute),
	}, {
		pattern:    httpseller.DocumentRoute,
		handler:    httpseller.NewAdminDocuments(deps.Seller, deps.Logger),
		permission: adminperm.SellerKYCDocumentsGet,
	}, {
		pattern:    httpmoderation.EvidenceReportRoute,
		handler:    httpmoderation.NewAdminEvidence(deps.Moderation, moderation.EvidenceReport, deps.Logger),
		permission: adminperm.ModerationReportEvidenceGet,
	}, {
		pattern:    httpmoderation.EvidenceRequestRoute,
		handler:    httpmoderation.NewAdminEvidence(deps.Moderation, moderation.EvidenceRequest, deps.Logger),
		permission: adminperm.ModerationMeasureRequestEvidenceGet,
	}, {
		pattern:    httpmoderation.EvidenceInquiryRoute,
		handler:    httpmoderation.NewAdminEvidence(deps.Moderation, moderation.EvidenceInquiry, deps.Logger),
		permission: adminperm.ModerationCaseInquiryEvidenceGet,
	}, {
		pattern:    httpmoderation.EvidenceImageRoute,
		handler:    httpmoderation.NewAdminEvidenceImage(deps.Moderation, deps.Logger),
		permission: adminperm.ModerationEvidenceSnapshotImagesGet,
		tier:       tierEvidenceImage,
	}}
}

func assemble(deps Deps, services []service, files ...fileRoute) (http.Handler, error) {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	required.Deps("httpapi.assemble", map[string]bool{"Logger": deps.Logger == nil})
	csrf, err := newCSRF(deps.Origins)
	if err != nil {
		return nil, err
	}
	limiter := newRateLimiter(deps.Now)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := deps.Ready(ctx); err != nil {
			rpc.RecordFrom(r.Context()).Fail(err)
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	for _, svc := range services {
		mount(mux, svc.path, withRateLimit(limiter, svc.handler))
	}
	for _, f := range files {
		if err := checkFileRoute(f.pattern, f.customer); err != nil {
			return nil, err
		}
		handler := f.handler
		if f.customer != nil {
			handler = withFileAccess(f.pattern, f.customer.access(), handler)
		}
		h, err := adminauth.GuardFile(f.pattern, f.permission, handler, deps.Logger)
		if err != nil {
			return nil, err
		}
		mux.Handle(f.pattern, withFileRateLimit(limiter, cmp.Or(f.tier, tierDefault), h))
	}
	if deps.WebLogin != nil {
		for _, route := range deps.WebLogin.Routes() {
			mux.Handle(route.Pattern, withAuthRateLimit(limiter, route.Handler))
		}
	}
	var h http.Handler = mux
	h = withSubject(deps.OriginAuth, deps.ClientIP, deps.Now, h)
	h = withSession(deps.Identity, h)
	h = withCookieCSRF(cookieCSRFOrigins(deps.WebOrigin, deps.Origins), h)
	h = csrf.Handler(h)
	h = withPaymentWebhook(deps.Payment, h)
	h = withChargeWebhook(deps.Payment, h)
	h = withResendWebhook(deps.Notification, h)
	logged := requestLogger{
		log:      deps.Logger,
		routes:   newRouteTable(mux, services, httppayment.WebhookRoute, httppayment.ChargeWebhookRoute, httpnotification.ResendWebhookRoute),
		keys:     deps.OriginAuth,
		clientIP: deps.ClientIP,
		now:      deps.Now,
	}
	return withTracing(deps.Tracer, logged.wrap(h)), nil
}

func withFileAccess(pattern string, access rpc.Access, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(rpc.WithAccess(r.Context(), pattern, access)))
	})
}

func withPaymentWebhook(events httppayment.Events, next http.Handler) http.Handler {
	root := http.NewServeMux()
	root.Handle(httppayment.WebhookRoute, httppayment.NewWebhook(events))
	root.Handle("/", next)
	return root
}

func withChargeWebhook(events httppayment.ChargeEvents, next http.Handler) http.Handler {
	root := http.NewServeMux()
	root.Handle(httppayment.ChargeWebhookRoute, httppayment.NewChargeWebhook(events))
	root.Handle("/", next)
	return root
}

func withResendWebhook(events httpnotification.ResendEvents, next http.Handler) http.Handler {
	root := http.NewServeMux()
	root.Handle(httpnotification.ResendWebhookRoute, httpnotification.NewResendWebhook(events))
	root.Handle("/", next)
	return root
}

type service struct {
	path    string
	handler http.Handler
}

func newCaller(deps Deps) rpc.Caller {
	return rpc.NewCaller(deps.Buyer, deps.Seller)
}

func connectServices(deps Deps, opts ...connect.HandlerOption) ([]service, error) {
	var out []service
	add := func(path string, h http.Handler) { out = append(out, service{path, h}) }
	now := deps.Now
	if now == nil {
		now = time.Now
	}
	caller := newCaller(deps)
	stats := deps.Stats
	restrictions := deps.restrictions
	if restrictions == nil {
		restrictions = deps.Buyer
	}
	opts = append(slices.Clone(opts), connect.WithInterceptors(rpc.NewAccessInterceptor(accessTable(customerProcedures, sellerDeclarations()))))
	opts = append(slices.Clone(opts), connect.WithInterceptors(buyerRestrictionInterceptor{buyers: restrictions}))
	add(contentv1alpha1connect.NewContentPublicServiceHandler(httpcontent.NewPublic(deps.Content, deps.Images), opts...))
	add(admincontentconnect.NewContentAdminServiceHandler(httpcontent.NewAdmin(deps.Content, deps.Images), opts...))
	socialPublic, err := httpsocial.NewPublic(deps.Social, deps.Social, caller, deps.Buyer, deps.Seller, deps.SocialProducts, deps.Images, deps.WebOrigin, deps.Now, deps.Logger)
	if err != nil {
		return nil, err
	}
	add(socialv1alpha1connect.NewSocialPublicServiceHandler(socialPublic, opts...))
	socialApp, err := httpsocial.NewApp(deps.Social, deps.Social, deps.Delegation, deps.Idempotency, caller, deps.Buyer, deps.Seller, deps.SocialProducts, deps.Images, deps.WebOrigin, deps.Logger)
	if err != nil {
		return nil, err
	}
	socialDelegated, err := httpdelegation.NewInterceptor(deps.Delegation, deps.Logger, httpsocial.DelegatedDeclaration)
	if err != nil {
		return nil, err
	}
	add(socialv1alpha1connect.NewSocialAppServiceHandler(socialApp, append(slices.Clone(opts), connect.WithInterceptors(socialDelegated))...))
	mediaDelegated, err := httpdelegation.NewInterceptor(deps.Delegation, deps.Logger, httpmedia.DelegatedDeclaration)
	if err != nil {
		return nil, err
	}
	add(mediav1alpha1connect.NewMediaAppServiceHandler(httpmedia.NewApp(deps.Media, caller, deps.Delegation, deps.Logger), append(slices.Clone(opts), connect.WithInterceptors(mediaDelegated))...))
	reviewPublic, err := httpreview.NewPublic(deps.Review, caller, deps.Buyer, deps.Catalog, deps.Images, deps.Logger)
	if err != nil {
		return nil, err
	}
	add(reviewv1alpha1connect.NewReviewPublicServiceHandler(reviewPublic, opts...))
	reviewApp, err := httpreview.NewApp(deps.Review, deps.Review, caller, deps.Buyer, deps.Seller, deps.Catalog, deps.Images, deps.Logger)
	if err != nil {
		return nil, err
	}
	add(reviewv1alpha1connect.NewReviewAppServiceHandler(reviewApp, opts...))
	chatApp, err := httpchat.NewApp(deps.IM, deps.IM, httpchat.ModuleStreams(deps.IM), deps.Identity, caller, deps.Buyer, deps.Seller, deps.Images, deps.Logger)
	if err != nil {
		return nil, err
	}
	chatPath, chatHandler := chatv1alpha1connect.NewChatAppServiceHandler(chatApp, opts...)
	add(chatPath, httpchat.WithStreamWriter(chatHandler))
	crmApp, err := httpcrm.NewApp(deps.CRM, deps.CRM, deps.Buyer, caller, deps.Images, deps.Logger)
	if err != nil {
		return nil, err
	}
	add(crmv1alpha1connect.NewCrmAppServiceHandler(crmApp, opts...))
	couponApp, err := httpcoupon.NewApp(deps.Coupon, caller, deps.Buyer, deps.CRM, deps.Seller, deps.Ordering, deps.Images, deps.Logger)
	if err != nil {
		return nil, err
	}
	add(couponv1alpha1connect.NewCouponAppServiceHandler(couponApp, opts...))
	couponPublic, err := httpcoupon.NewPublic(deps.Coupon, caller, deps.Seller, deps.Ordering, deps.Images, deps.Logger)
	if err != nil {
		return nil, err
	}
	add(couponv1alpha1connect.NewCouponPublicServiceHandler(couponPublic, opts...))
	cartApp, err := httpcart.NewApp(deps.Cart, caller, deps.Seller, deps.Images)
	if err != nil {
		return nil, err
	}
	add(cartv1alpha1connect.NewCartAppServiceHandler(cartApp, opts...))
	orderingApp, err := httpordering.NewApp(deps.Ordering, caller, deps.Seller, deps.Images, deps.Buyer, deps.Catalog, deps.Delegation, deps.Review, deps.PaymentPublishableKey, time.Now, deps.Idempotency, deps.Logger)
	if err != nil {
		return nil, err
	}
	orderingDelegated, err := httpdelegation.NewInterceptor(deps.Delegation, deps.Logger, httpordering.DelegatedDeclaration)
	if err != nil {
		return nil, err
	}
	add(orderingv1alpha1connect.NewOrderingAppServiceHandler(orderingApp, append(slices.Clone(opts), connect.WithInterceptors(orderingDelegated))...))
	orderingAdmin, err := httpordering.NewAdmin(deps.Ordering, deps.Payment, deps.Buyer, deps.Seller, deps.Catalog, deps.Images, time.Now)
	if err != nil {
		return nil, err
	}
	add(adminorderingconnect.NewOrderingAdminServiceHandler(orderingAdmin, opts...))
	add(admincouponconnect.NewCouponAdminServiceHandler(httpcoupon.NewAdmin(deps.Coupon, deps.Seller, deps.Images, deps.Logger), opts...))
	accounts := newAccountLimiter(deps.Now)
	moderationApp, err := httpmoderation.NewApp(deps.Moderation, caller, deps.IM,
		deps.Moderation, httpmoderation.HiddenOwners{Social: deps.Social, Review: deps.Review, IM: deps.IM}, accounts, deps.Logger)
	if err != nil {
		return nil, err
	}
	add(moderationv1alpha1connect.NewModerationAppServiceHandler(moderationApp, opts...))
	notificationApp, err := httpnotification.NewApp(deps.Notification, caller, deps.Images, deps.Logger)
	if err != nil {
		return nil, err
	}
	add(notificationv1alpha1connect.NewNotificationAppServiceHandler(notificationApp, opts...))
	add(admindelegationconnect.NewDelegationAdminServiceHandler(httpdelegation.NewAdmin(deps.Delegation, deps.DB, deps.Idempotency), opts...))
	add(delegationv1alpha1connect.NewDelegationAppServiceHandler(httpdelegation.NewApp(deps.Delegation, caller), opts...))
	add(adminnotificationconnect.NewNotificationAdminServiceHandler(httpnotification.NewAdmin(deps.Notification), opts...))
	socialAdmin, err := httpsocial.NewAdmin(deps.Social, deps.Moderation, deps.Images)
	if err != nil {
		return nil, err
	}
	add(adminsocialconnect.NewSocialAdminServiceHandler(socialAdmin, opts...))
	blocking := blocks.Sources{Authors: deps.Social, Reviews: deps.Review, Messages: deps.IM, Identities: blocks.Identities{Buyers: deps.Buyer, Stores: deps.Seller}}
	buyerPorts := deps.BuyerPorts
	catalogPresenter, err := httpcatalog.NewPresenter(deps.Seller, stats, deps.Images)
	if err != nil {
		return nil, err
	}
	buyerPorts.Followed = httpbuyer.FollowedProducts{Follows: deps.Buyer, Catalog: deps.Catalog, Cards: catalogPresenter, Now: now}
	catalogPublic, err := httpcatalog.NewPublic(deps.Catalog, catalogPresenter, now)
	if err != nil {
		return nil, err
	}
	add(catalogv1alpha1connect.NewCatalogPublicServiceHandler(catalogPublic, opts...))
	catalogApp, err := httpcatalog.NewApp(deps.Catalog, caller, deps.Delegation, deps.Idempotency, deps.Images, deps.Logger)
	if err != nil {
		return nil, err
	}
	catalogDelegated, err := httpdelegation.NewInterceptor(deps.Delegation, deps.Logger, httpcatalog.DelegatedDeclaration)
	if err != nil {
		return nil, err
	}
	add(catalogv1alpha1connect.NewSellerCatalogAppServiceHandler(catalogApp, append(slices.Clone(opts), connect.WithInterceptors(catalogDelegated))...))
	catalogAdmin, err := httpcatalog.NewAdmin(deps.Catalog, deps.Images)
	if err != nil {
		return nil, err
	}
	add(admincatalogconnect.NewCatalogAdminServiceHandler(catalogAdmin, opts...))
	discoveryAdmin, err := httpdiscovery.NewAdmin(deps.Discovery)
	if err != nil {
		return nil, err
	}
	add(admindiscoveryconnect.NewDiscoveryAdminServiceHandler(discoveryAdmin, opts...))
	buyerApp, err := httpbuyer.NewApp(deps.Buyer, caller, deps.Images, buyerPorts, stats, blocking)
	if err != nil {
		return nil, err
	}
	add(buyerconnect.NewBuyerAppServiceHandler(buyerApp, opts...))
	add(adminbuyerconnect.NewBuyerAdminServiceHandler(httpbuyer.NewAdmin(deps.Buyer), opts...))
	appLogin := deps.AppLogin
	if appLogin == nil {
		if appLogin, err = httpidentity.NewAppLogin(deps.Identity); err != nil {
			return nil, err
		}
	}
	add(identityconnect.NewIdentityPublicServiceHandler(httpidentity.NewPublic(appLogin), opts...))
	identityApp, err := httpidentity.NewApp(deps.Identity, caller, deps.Deletion, appLogin, now, deps.Buyer, deps.Moderation, deps.Images, deps.Logger)
	if err != nil {
		return nil, err
	}
	add(identityconnect.NewIdentityAppServiceHandler(identityApp, opts...))
	add(adminidentityconnect.NewIdentityAdminServiceHandler(httpidentity.NewAdmin(deps.Identity, deps.Delegation, deps.Deletion, deps.Buyer, deps.Moderation), opts...))
	acting, err := httpseller.NewInterceptor(deps.Seller, accounts)
	if err != nil {
		return nil, err
	}
	dashboard := httpseller.Dashboard{Orders: deps.DashboardOrders, Views: deps.Catalog, Followers: deps.Buyer, Now: deps.Now, Budget: deps.DashboardBudget, Log: deps.Logger}
	discoveryPublic, err := httpdiscovery.NewPublic(deps.Discovery, deps.Discovery, catalogPublic, deps.Seller, deps.Buyer, stats, deps.Images, deps.Logger)
	if err != nil {
		return nil, err
	}
	add(discoveryv1alpha1connect.NewDiscoveryPublicServiceHandler(discoveryPublic, opts...))
	sellerPublic, err := httpseller.NewPublic(deps.Seller, caller, deps.Catalog, stats, deps.Images, deps.WebOrigin)
	if err != nil {
		return nil, err
	}
	contentSource := measurepb.NewContentSource(deps.Social, deps.IM, deps.Review, deps.Catalog)
	sellerApp, err := httpseller.NewApp(deps.Seller, caller, deps.Moderation, deps.Shipping, deps.Catalog, deps.Payment, deps.ClosingOrders, deps.Buyer, deps.Images, dashboard, stats, contentSource, deps.WebOrigin, blocking, deps.Delegation, deps.Idempotency, deps.Logger)
	if err != nil {
		return nil, err
	}
	sellerDelegated, err := httpdelegation.NewInterceptor(deps.Delegation, deps.Logger, httpseller.DelegatedDeclaration)
	if err != nil {
		return nil, err
	}
	add(adminsellerconnect.NewSellerAdminServiceHandler(httpseller.NewAdmin(deps.Seller, deps.Moderation, deps.Shipping, deps.Images, deps.Payment, contentSource, deps.Logger), opts...))
	add(sellerconnect.NewSellerPublicServiceHandler(sellerPublic, opts...))
	add(sellerconnect.NewSellerAppServiceHandler(sellerApp, append(slices.Clone(opts), connect.WithInterceptors(sellerDelegated, acting))...))
	moderationAdmin, err := httpmoderation.NewAdmin(httpmoderation.AdminDeps{
		Module:        deps.Moderation,
		Accounts:      deps.Identity,
		Evidence:      httpmoderation.EvidenceOwners{Social: deps.Social, Buyer: deps.Buyer, Review: deps.Review, IM: deps.IM, Catalog: deps.Catalog, Seller: deps.Seller},
		ContentOwners: deps.Social,
		Links:         contentSource,
		Images:        deps.Images,
	})
	if err != nil {
		return nil, err
	}
	add(adminmoderationconnect.NewModerationAdminServiceHandler(moderationAdmin, opts...))
	add(adminsellerconnect.NewSellerProspectAdminServiceHandler(httpseller.NewProspects(deps.Prospect, deps.Images), opts...))
	add(adminpaymentconnect.NewPaymentAdminServiceHandler(httppayment.NewAdmin(deps.Payment), opts...))
	add(paymentconnect.NewPaymentAppServiceHandler(httppayment.NewApp(deps.Ordering, deps.Payment, caller, deps.PaymentPublishableKey), opts...))
	add(adminbizcalendarconnect.NewBizCalendarAdminServiceHandler(httpbizcalendar.NewAdmin(deps.BizCalendar, deps.Now), opts...))
	add(adminreviewqueueconnect.NewReviewQueueAdminServiceHandler(httpreviewqueue.NewAdmin(deps.ReviewQueue, sellerStoreNames{deps.Seller}, deps.Payment, deps.Now), opts...))
	add(assistantv1alpha1connect.NewAssistantAppServiceHandler(httpassistant.NewApp(deps.Assistant, caller, deps.Logger), opts...))
	add(procurementv1alpha1connect.NewBuyerProcurementAppServiceHandler(httpbuyerprocurement.NewApp(deps.Procurement, caller, deps.Seller, deps.Images, deps.PaymentPublishableKey, deps.Logger), opts...))
	sellerProcurementApp, err := httpsellerprocurement.NewApp(deps.Procurement, caller, deps.Images, deps.Logger)
	if err != nil {
		return nil, err
	}
	add(procurementv1alpha1connect.NewSellerProcurementAppServiceHandler(sellerProcurementApp, opts...))
	add(imageaiv1alpha1connect.NewImageAiAppServiceHandler(httpimageai.NewApp(deps.ImageAI, caller, deps.Images, deps.Logger), append(slices.Clone(opts), connect.WithReadMaxBytes(imageAIMaxRequestBytes))...))
	add(adminimageaiconnect.NewImageAiAdminServiceHandler(httpimageai.NewAdmin(deps.ImageAI, deps.Images), opts...))
	if err := checkAdminDeclarations(out); err != nil {
		return nil, err
	}
	if err := checkCustomerProcedures(out); err != nil {
		return nil, err
	}
	return out, nil
}

func adminServiceDescriptors(services []service) ([]protoreflect.ServiceDescriptor, error) {
	return serviceDescriptors(services, "admin", func(a rpc.Audience) bool { return a == rpc.AudienceAdmin })
}

func serviceDescriptors(services []service, label string, want func(rpc.Audience) bool) ([]protoreflect.ServiceDescriptor, error) {
	var out []protoreflect.ServiceDescriptor
	for _, svc := range services {
		if audience, _ := rpc.AudienceOf(svc.path); !want(audience) {
			continue
		}
		name := protoreflect.FullName(strings.Trim(svc.path, "/"))
		d, err := protoregistry.GlobalFiles.FindDescriptorByName(name)
		if err != nil {
			return nil, fmt.Errorf("httpapi：找不到 %s service %s 的 descriptor：%w", label, name, err)
		}
		sd, ok := d.(protoreflect.ServiceDescriptor)
		if !ok {
			return nil, fmt.Errorf("httpapi：%s 不是 service", name)
		}
		out = append(out, sd)
	}
	return out, nil
}

func checkAdminDeclarations(services []service) error {
	descriptors, err := adminServiceDescriptors(services)
	if err != nil {
		return err
	}
	return adminauth.Check(descriptors)
}

func mount(mux *http.ServeMux, path string, h http.Handler) {
	audience, ok := rpc.AudienceOf(path)
	if !ok {
		panic(fmt.Sprintf("httpapi：%s 不符合 service 的命名規則（<模組>PublicService、<模組>AppService、hawkr.admin.* 的 <模組>AdminService）", path))
	}
	mux.Handle(path, cachePolicy(audience, isViewerDependent, h))
}

func withTracing(tp trace.TracerProvider, next http.Handler) http.Handler {
	if tp == nil {
		tp = sdktrace.NewTracerProvider()
	}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sc := trace.SpanContextFromContext(r.Context()); sc.HasTraceID() {
			w.Header().Set("X-Trace-Id", sc.TraceID().String())
		}
		next.ServeHTTP(w, r)
	})
	traced := otelhttp.NewHandler(restoreURL(h), "hawkr",
		otelhttp.WithTracerProvider(tp),
		otelhttp.WithMeterProvider(metricnoop.NewMeterProvider()),
		otelhttp.WithPropagators(propagation.NewCompositeTextMapPropagator()),
		otelhttp.WithSpanNameFormatter(spanName))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		red, hasToken := redactedTokenPath(r.URL.Path)
		if hasToken || r.URL.RawQuery != "" {
			rc := r.Clone(context.WithValue(r.Context(), realURLKey{}, r.URL))
			u := *r.URL
			u.RawQuery = ""
			if hasToken {
				u.Path, u.RawPath = red, ""
			}
			rc.URL = &u
			rc.RequestURI = u.RequestURI()
			r = rc
		}
		traced.ServeHTTP(w, r)
	})
}

type realURLKey struct{}

func restoreURL(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, ok := r.Context().Value(realURLKey{}).(*url.URL); ok {
			r = r.Clone(r.Context())
			r.URL = u
			r.RequestURI = u.RequestURI()
		}
		next.ServeHTTP(w, r)
	})
}

const secureUploadsPrefix = "/api/files/secure_uploads/"

func redactedTokenPath(path string) (string, bool) {
	if !strings.Contains(path, "secure_uploads") {
		return "", false
	}
	if rest, ok := strings.CutPrefix(path, secureUploadsPrefix); ok {
		_, tail, _ := strings.Cut(rest, "/")
		if idx, isChunk := strings.CutPrefix(tail, "chunks/"); tail == "" || isChunk && idx != "" && !strings.Contains(idx, "/") {
			return secureUploadsPrefix + "{token}" + strings.TrimSuffix("/"+tail, "/"), true
		}
		return secureUploadsPrefix + "{redacted}", true
	}
	return "/api/files/{redacted}", true
}

func spanName(_ string, r *http.Request) string {
	if _, ok := rpc.AudienceOf(r.URL.Path); ok {
		return r.URL.Path
	}
	return r.Method
}

type sellerStoreNames struct{ m *seller.Module }

func (s sellerStoreNames) StoreNames(ctx context.Context, storeIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	cards, err := s.m.StoreCards(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]string, len(cards))
	for _, c := range cards {
		if c.Name != nil {
			out[c.StoreID] = *c.Name
		}
	}
	return out, nil
}
