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
	"strings"
	"testing"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/legacy/gen/account/accountconnect"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

type assemblyJobArgs struct{ name string }

func (a assemblyJobArgs) Kind() string { return a.name }

func builderTestOptions(t *testing.T, extra ...map[string]string) appOptions {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	key := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	env := config.FromMap(mergeEnv(append([]map[string]string{{
		"DATABASE_URL":               pg.NewURL(t, testdb.Jobs(), testdb.Migrations(migrations()...)),
		"HAWKR_DEV":                  "1",
		"DEV_AUTH_KEY_FILE":          writeDevKey(t),
		"KYC_HASH_KEYS":              "test1:" + key,
		"MEDIA_ORIGIN":               "https://media.example.test",
		"PUBLIC_WEB_ORIGIN":          "https://web.example.test",
		"GATEWAY_URL":                "http://127.0.0.1:9900",
		"LEGACY_GRPC_ADDR":           "127.0.0.1:0",
		"MEDIA_STORAGE":              "s3compat",
		"MEDIA_S3_ENDPOINT":          "http://127.0.0.1:9000",
		"MEDIA_S3_REGION":            "test",
		"MEDIA_S3_BUCKET":            "media",
		"MEDIA_S3_ACCESS_KEY_ID":     "id",
		"MEDIA_S3_SECRET_ACCESS_KEY": "secret",
		"MEDIA_KEKS":                 "test1:" + key,
	}}, extra...)...))
	options := productionAppOptions(env)
	options.logger = logger
	options.bus = events.NewBus()
	options.openMediaStore = func(media.StoreConfig) (*media.ObjectStore, error) {
		return mediatest.NewMemoryStore().ObjectStore(), nil
	}
	options.newLLMModel = func(role llm.Role, _ llm.Config, _ *slog.Logger) llm.Model {
		return llm.New(role, llm.Config{}, logger)
	}
	options.newImageModel = func(llm.Config, *slog.Logger) llm.ImageModel { return llm.DisabledImage() }
	options.listen = func(context.Context, string, string) (net.Listener, error) {
		return nil, errors.New("builder attempted to open a listener")
	}
	return options
}

func TestServeAppBuilderRegistersLegacyRouteAndSubscriptions(t *testing.T) {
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
	if !events.HasNamed[buyer.BuyerErasable](options.bus, "cart.buyer_erasable") ||
		!events.HasNamed[buyer.BuyerErasable](options.bus, "coupon.buyer_erasable") ||
		!events.HasNamed[buyer.BuyerErasable](options.bus, "assistant.buyer_erasable") ||
		!events.HasNamed[buyer.BuyerErasable](options.bus, "ordering.buyer_erasable") ||
		!events.HasNamed[buyer.BuyerErasable](options.bus, "procurement.buyer_erasable") {
		t.Fatal("serve app is missing a BuyerErasable subscriber")
	}
	if !events.HasNamed[buyer.BuyerDeleted](options.bus, "ordering.buyer_deleted") {
		t.Fatal("serve app is missing ordering BuyerDeleted subscriber")
	}
	if !events.HasNamed[seller.StoreOpened](options.bus, "moderation.measure_store_opened") ||
		!events.HasNamed[seller.StoreClosed](options.bus, "moderation.measure_store_closed") ||
		!events.HasNamed[seller.StoreRetired](options.bus, "moderation.measure_store_retired") ||
		!events.HasNamed[identity.AccountDeleted](options.bus, "moderation.account_deleted") {
		t.Fatal("serve app is missing the disposition subscribers")
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, accountconnect.AccountServiceGetAccountInfoProcedure, strings.NewReader("{"))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Connect-Protocol-Version", "1")
	response := httptest.NewRecorder()
	app.graph.legacyMux.ServeHTTP(response, request)
	if response.Code == http.StatusNotFound || response.Code == http.StatusOK {
		t.Fatalf("account Connect procedure returned %d: %s", response.Code, response.Body.String())
	}
	if app.graph.handler == nil || app.graph.hub == nil {
		t.Fatalf("serve graph handler=%T hub=%T", app.graph.handler, app.graph.hub)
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
	if !events.HasNamed[buyer.BuyerErasable](options.bus, "cart.buyer_erasable") ||
		!events.HasNamed[buyer.BuyerErasable](options.bus, "coupon.buyer_erasable") ||
		!events.HasNamed[buyer.BuyerErasable](options.bus, "assistant.buyer_erasable") ||
		!events.HasNamed[buyer.BuyerErasable](options.bus, "ordering.buyer_erasable") ||
		!events.HasNamed[buyer.BuyerErasable](options.bus, "procurement.buyer_erasable") {
		t.Fatal("worker app is missing a BuyerErasable subscriber")
	}
	if !events.HasNamed[buyer.BuyerDeleted](options.bus, "ordering.buyer_deleted") {
		t.Fatal("worker app is missing ordering BuyerDeleted subscriber")
	}
	if !events.HasNamed[ordering.OrderPersonalDataCleared](options.bus, "procurement.order_personal_data_cleared") {
		t.Fatal("worker app is missing procurement OrderPersonalDataCleared subscriber")
	}
	if !events.HasNamed[seller.StoreRetired](options.bus, "crm.store_retired") {
		t.Fatal("worker app is missing the CRM store retirement subscriber")
	}
	if !events.HasNamed[seller.StoreOpened](options.bus, "moderation.measure_store_opened") ||
		!events.HasNamed[seller.StoreClosed](options.bus, "moderation.measure_store_closed") ||
		!events.HasNamed[seller.StoreRetired](options.bus, "moderation.measure_store_retired") ||
		!events.HasNamed[identity.AccountDeleted](options.bus, "moderation.account_deleted") {
		t.Fatal("worker app is missing the disposition subscribers")
	}
	if !events.HasNamed[seller.StoreRetired](options.bus, "catalog.store_retired") {
		t.Fatal("worker app is missing the catalog store retirement subscriber")
	}
	if got := len(app.graph.periodic); got != 78 {
		t.Fatalf("worker app periodic jobs = %d, want 78", got)
	}
	wantKinds := []string{
		"coupon.expiry_reminder", "procurement.run", "procurement.clear_acceptance_data", "procurement.clear_acceptance_sweep", "crm.erase_party", "crm.erase_sweep",
		"review.purge_author", "review.hide_author", "review.hide_sweep", "im.hide_buyer", "im.hide_sweep", "moderation.erase_reporter", "moderation.erase_reporter_sweep", "moderation.close_deleted_account", "moderation.notify_measure_end", "moderation.notify_measure_end_sweep", "seller.clear_buyer_blocks", "seller.clear_buyer_blocks_sweep",
		"contentmatch.cleanup_expired_bank_entries", "viewerkey.purge", "seller.cleanup_evidence_snapshots", "catalog.product_views_purge",
		"social.notify_followers", "catalog.restock_run", "catalog.purge_retired_store", "catalog.retired_store_sweep", "catalog.restock_orphan_sweep", "catalog.restock_buyer_purge_sweep", "catalog.restock_purge_buyer", "notification.departed_sweep", "notification.purge_suspended_tokens", "cart.expire", "ordering.calendar_coverage_check", "ordering.cancel_expired_payments",
		"ordering.cancel_overdue_shipments", "ordering.warn_handling_due", "ordering.complete_due_orders", "ordering.resubmit_transfers", "ordering.resubmit_payment_commands", "ordering.submit_transfer",
		"ordering.respond_due_after_sales", "ordering.lapse_unshipped_returns", "ordering.confirm_due_returns", "ordering.purge_personal_data", "ordering.sync_recipient_visibility",
		"delegation.purge_audit_logs", "payment.earnings_check",
		"moderation.screen_content",
		"moderation.backfill_repost",
		"moderation.rematch_content",
		"moderation.reassess_content",
		"cart.purge_buyer", "cart.purge_sweep", "coupon.purge_buyer", "coupon.purge_sweep", "assistant.purge_buyer", "assistant.purge_buyer_sweep",
	}
	for _, kind := range wantKinds {
		if err := app.client.Enqueue(t.Context(), assemblyJobArgs{name: kind}, &river.InsertOpts{Queue: river.QueueDefault}); err != nil {
			t.Errorf("River rejected registered kind %q: %v", kind, err)
		}
	}
}

func TestServeAppSubscribesTheSellerOrdersSignal(t *testing.T) {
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
	if !events.HasNamed[ordering.SellerOrdersChanged](options.bus, ordering.SellerOrdersChangedSubscriber) {
		t.Fatal("serve app is missing the seller orders signal subscriber")
	}
	assertNamedSubscriptions(t, options.bus)
}

func TestWorkerAppSubscribesTheSellerOrdersSignal(t *testing.T) {
	options := builderTestOptions(t)
	app, err := buildWorkerApp(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.cleanup)
	if !events.HasNamed[ordering.SellerOrdersChanged](options.bus, ordering.SellerOrdersChangedSubscriber) {
		t.Fatal("worker app is missing the seller orders signal subscriber")
	}
	assertNamedSubscriptions(t, options.bus)
}
