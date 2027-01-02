//go:build integration

package characterization

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/media/v1/mediav1connect"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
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
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func monolith(t *testing.T) *connectDriver {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "delegation", Dir: delegation.Migrations()},
		migrate.Module{Name: "media", Dir: media.Migrations()},
	))
	log := slog.New(slog.DiscardHandler)
	auth := ch.DevAuth(t)
	id := identity.New(identity.Deps{
		NewID:        uuid.NewV7,
		Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}),
		Jobs:         jobs.NewDiscard(),
		DB:           d, Events: events.NewBus(), Providers: auth.Providers,
		Now: time.Now, Logger: log,
	})
	del := delegation.New(delegation.Deps{Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), Jobs: jobs.NewDiscard(), Events: events.NewBus(), NewID: uuid.NewV7, DB: d, Identity: id, Seller: seller.NewReader(d, time.Now, slog.New(slog.DiscardHandler)), Social: &social.Module{}, Now: time.Now, Logger: log})
	jc, err := jobs.NewInsertOnly(d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	kek := base64.StdEncoding.EncodeToString(make([]byte, 32))
	keyring, err := media.ParseKeyring("characterize:" + kek)
	if err != nil {
		t.Fatal(err)
	}
	mediaModule := media.New(media.Deps{
		DB: d, Jobs: jc, Store: mediatest.NewMemoryStore().ObjectStore(), NewID: uuid.NewV7, Now: time.Now, Logger: log, Keyring: keyring,
	})
	h, err := httpapi.NewHandler(httpapi.Deps{Prospect: &prospect.Module{}, Idempotency: &idempotency.Store{},
		Ready: d.Ping, Identity: id, Delegation: del, Media: mediaModule, Logger: log,
		Procurement: &procurement.Module{}, Catalog: &catalogmod.Module{}, ImageAI: &imageai.Module{}, Assistant: &assistant.Module{}, Review: &review.Module{}, CRM: &crm.Module{}, Coupon: &coupon.Module{}, Cart: &cart.Module{}, Ordering: &ordering.Module{}, IM: &im.Module{}, BizCalendar: &bizcalendar.Store{},
		Buyer: &buyer.Module{}, Deletion: &offboarding.Module{}, Seller: &seller.Module{}, Shipping: &shipping.Module{}, Discovery: &discovery.Module{},
		ReviewQueue: &reviewqueue.Module{}, Payment: &payment.Module{}, Moderation: &moderation.Module{}, Notification: &notification.Module{}, Social: &social.Module{}, Stats: ch.Stats(t), WebOrigin: ch.WebOrigin(t), Images: ch.Images(t), ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardOrders: noDashboardOrders{},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	tokens := map[ch.Caller]string{ch.Buyer: ch.BuyerSession(t, id), ch.Buyer2: ch.BuyerSession(t, id)}
	return newConnectDriver(srv.Client(), srv.URL, ch.Bearer(tokens))
}

func TestMonolith(t *testing.T) {
	ch.Run[*connectDriver](t, monolith(t), scenarios)
}

func TestMonolithSecure(t *testing.T) {
	ch.Run[*connectDriver](t, monolith(t), monolithScenarios)
}

type noDashboardOrders struct{}

func (noDashboardOrders) SalesStats(context.Context, ids.StoreID, []httpseller.SalesWindow) ([]httpseller.SalesStats, error) {
	return nil, errors.New("not used")
}

func (noDashboardOrders) StatusCounts(context.Context, ids.StoreID) (httpseller.OrderStatusCounts, error) {
	return httpseller.OrderStatusCounts{}, errors.New("not used")
}

func newConnectDriver(httpClient *http.Client, base string, auth func(ch.Caller, http.Header)) *connectDriver {
	d := &connectDriver{http: httpClient, base: base, auth: auth, clients: map[ch.Caller]mediav1connect.MediaAppServiceClient{}}
	for _, c := range []ch.Caller{ch.Anonymous, ch.Buyer, ch.Buyer2, ch.Admin} {
		interceptor := connect.WithInterceptors(connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
			return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
				auth(c, req.Header())
				return next(ctx, req)
			}
		}))
		d.clients[c] = mediav1connect.NewMediaAppServiceClient(httpClient, base, interceptor)
	}
	return d
}
