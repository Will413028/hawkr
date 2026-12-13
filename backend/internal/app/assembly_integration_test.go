//go:build integration

package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/legacy/gen/coupon/couponconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/product/productconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/rabbitmq"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

type assemblyJobArgs struct{ name string }

func (a assemblyJobArgs) Kind() string { return a.name }

type assemblySender struct{}

func (assemblySender) Publish(context.Context, string, string, []byte) error { return nil }

func builderTestOptions(t *testing.T) appOptions {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	key := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	env := config.FromMap(map[string]string{
		"DATABASE_URL":               pg.NewURL(t, testdb.Jobs(), testdb.Migrations(migrations()...)),
		"DEV_AUTH_KEY_FILE":          writeDevKey(t),
		"KYC_HASH_KEYS":              "test1:" + key,
		"MEDIA_ORIGIN":               "https://media.example.test",
		"PUBLIC_WEB_ORIGIN":          "https://web.example.test",
		"GATEWAY_URL":                "http://127.0.0.1:9900",
		"LEGACY_GRPC_ADDR":           "127.0.0.1:0",
		"ORDER_SERVICE_ADDR":         "127.0.0.1:9",
		"INVOICE_SERVICE_ADDR":       "127.0.0.1:9",
		"RABBITMQ_URL":               "amqp://127.0.0.1:5672/%2F",
		"MEDIA_STORAGE":              "s3compat",
		"MEDIA_S3_ENDPOINT":          "http://127.0.0.1:9000",
		"MEDIA_S3_REGION":            "test",
		"MEDIA_S3_BUCKET":            "media",
		"MEDIA_S3_ACCESS_KEY_ID":     "id",
		"MEDIA_S3_SECRET_ACCESS_KEY": "secret",
		"MEDIA_KEKS":                 "test1:" + key,
	})
	options := productionAppOptions(env)
	options.logger = logger
	options.bus = events.NewBus()
	options.openMediaStore = func(media.StoreConfig) (media.ObjectStore, error) {
		return media.NewMemoryStore(), nil
	}
	options.newPublisher = func(string) (rabbitmq.Sender, func() error, error) {
		return assemblySender{}, func() error { return nil }, nil
	}
	options.newLLMModel = func(role llm.Role, _ llm.Config, _ *slog.Logger) llm.Model {
		return llm.New(role, llm.Config{}, logger)
	}
	options.newImageGenerator = func(llm.Config, *slog.Logger) llm.ImageGenerator { return llm.DisabledImage().Generator() }
	options.listen = func(context.Context, string, string) (net.Listener, error) {
		return nil, errors.New("builder attempted to open a listener")
	}
	return options
}

func TestServeAppBuilderRegistersCouponRouteAndSubscriptions(t *testing.T) {
	options := builderTestOptions(t)
	app, err := buildServeApp(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.close(); err != nil {
			t.Errorf("close serve app: %v", err)
		}
	})
	if !events.HasNamed[buyer.BuyerDeleted](options.bus, "coupon.buyer_deleted") {
		t.Fatal("serve app is missing coupon BuyerDeleted subscriber")
	}
	if !events.HasNamed[buyer.BuyerDeleted](options.bus, "cart.buyer_deleted") {
		t.Fatal("serve app is missing cart BuyerDeleted subscriber")
	}
	if !events.HasNamed[seller.MeasureRevoked](options.bus, "contentmatch.measure_revoked") {
		t.Fatal("serve app is missing the content match measure subscriber")
	}
	if !events.HasNamed[bizcalendar.CalendarImported](options.bus, "bizcalendar.relay_imported") {
		t.Fatal("serve app is missing the calendar import relay subscriber")
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, couponconnect.CouponServiceValidateCouponProcedure, strings.NewReader("{"))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Connect-Protocol-Version", "1")
	response := httptest.NewRecorder()
	app.graph.legacyMux.ServeHTTP(response, request)
	if response.Code == http.StatusNotFound || response.Code == http.StatusOK {
		t.Fatalf("coupon Connect procedure returned %d: %s", response.Code, response.Body.String())
	}
	if app.graph.handler == nil || app.graph.hub == nil {
		t.Fatalf("serve graph handler=%T hub=%T", app.graph.handler, app.graph.hub)
	}
}

func TestServeAppLegacyListenerServesCatalogStockProcedures(t *testing.T) {
	options := builderTestOptions(t)
	app, err := buildServeApp(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.close(); err != nil {
			t.Errorf("close serve app: %v", err)
		}
	})
	for _, procedure := range []string{
		productconnect.ProductServiceDeductStockProcedure,
		productconnect.ProductServiceRestoreStockProcedure,
		productconnect.ProductServiceBatchGetProductForCheckoutProcedure,
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, procedure, strings.NewReader("{"))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Connect-Protocol-Version", "1")
		response := httptest.NewRecorder()
		app.graph.legacyMux.ServeHTTP(response, request)
		if response.Code == http.StatusNotFound || response.Code == http.StatusOK {
			t.Fatalf("%s returned %d: %s", procedure, response.Code, response.Body.String())
		}
	}
}

func TestWorkerAppBuilderRegistersRiverKindsPeriodicsAndConsumers(t *testing.T) {
	options := builderTestOptions(t)
	app, err := buildWorkerApp(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.cleanup)
	if !events.HasNamed[buyer.BuyerDeleted](options.bus, "coupon.buyer_deleted") {
		t.Fatal("worker app is missing coupon BuyerDeleted subscriber")
	}
	if !events.HasNamed[buyer.BuyerDeleted](options.bus, "cart.buyer_deleted") {
		t.Fatal("worker app is missing cart BuyerDeleted subscriber")
	}
	if !events.HasNamed[seller.StoreRetired](options.bus, "crm.store_retired") {
		t.Fatal("worker app is missing the CRM store retirement subscriber")
	}
	if !events.HasNamed[review.ReviewCreated](options.bus, "review.relay_created") {
		t.Fatal("worker app is missing the review relay subscriber")
	}
	if !events.HasNamed[seller.MeasureRevised](options.bus, "contentmatch.measure_revised") ||
		!events.HasNamed[seller.MeasureEnded](options.bus, "contentmatch.measure_ended") ||
		!events.HasNamed[seller.MeasureRevoked](options.bus, "contentmatch.measure_revoked") {
		t.Fatal("worker app is missing the content match measure subscribers")
	}
	if !events.HasNamed[seller.StoreRetired](options.bus, "catalog.store_retired") {
		t.Fatal("worker app is missing the catalog store retirement subscriber")
	}
	if got := len(app.graph.periodic); got != 45 {
		t.Fatalf("worker app periodic jobs = %d, want 45", got)
	}
	wantKinds := []string{
		"coupon.expiry_reminder", "procurement.run", "procurement.order_provisioning", "crm.erase_party", "crm.erase_sweep",
		"review.purge_author", "legacy.review_created", "legacy.bizcalendar_push", "legacy.buyer_order_completed",
		"legacy.crm_order_completed", "legacy.crm_refund_completed", "contentmatch.cleanup_expired_bank_entries",
		"catalog.restock_run", "catalog.purge_retired_store", "cart.expire",
	}
	for _, kind := range wantKinds {
		if err := app.client.Enqueue(t.Context(), assemblyJobArgs{name: kind}, &river.InsertOpts{Queue: river.QueueDefault}); err != nil {
			t.Errorf("River rejected registered kind %q: %v", kind, err)
		}
	}
	wantConsumers := []string{"buyer", "crm", "coupon", "catalog"}
	gotConsumers := make([]string, 0, len(app.graph.consumers))
	for _, consumer := range app.graph.consumers {
		gotConsumers = append(gotConsumers, consumer.name)
	}
	if !slices.Equal(gotConsumers, wantConsumers) {
		t.Fatalf("consumer registrations = %v, want %v", gotConsumers, wantConsumers)
	}
}
