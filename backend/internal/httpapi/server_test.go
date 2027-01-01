package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"

	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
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
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"log/slog"
)

func TestHealthAndReadiness(t *testing.T) {
	ready := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("db down") }
	cases := []struct {
		name   string
		ready  func(context.Context) error
		method string
		path   string
		want   int
	}{
		{"liveness 不看依賴", down, http.MethodGet, "/healthz", http.StatusNoContent},
		{"liveness 只接受 GET", ready, http.MethodPost, "/healthz", http.StatusMethodNotAllowed},
		{"依賴可用時 ready", ready, http.MethodGet, "/readyz", http.StatusNoContent},
		{"依賴不可用時 not ready", down, http.MethodGet, "/readyz", http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h, err := assemble(Deps{Ready: c.ready, Logger: slog.New(slog.DiscardHandler)}, nil)
			if err != nil {
				t.Fatal(err)
			}
			h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), c.method, c.path, nil))
			if rec.Code != c.want {
				t.Errorf("%s %s = %d，預期 %d", c.method, c.path, rec.Code, c.want)
			}
		})
	}
}

func TestNewHandlerRequiresDelegation(t *testing.T) {
	if _, err := NewHandler(Deps{Logger: slog.New(slog.DiscardHandler), Ready: func(context.Context) error { return nil }}); err == nil {
		t.Fatal("缺少 Delegation 時應回傳組裝錯誤")
	}
}

func TestNewHandlerRequiresSeller(t *testing.T) {
	if _, err := NewHandler(Deps{Logger: slog.New(slog.DiscardHandler), Delegation: delegation.New(delegation.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Identity: &identity.Module{}, Jobs: jobs.NewDiscard(), Now: time.Now, Events: events.NewBus(), NewID: uuid.NewV7, Seller: &seller.Reader{}, Social: &social.Module{}}), Deletion: &offboarding.Module{}}); err == nil {
		t.Fatal("缺少 Seller 時應回傳組裝錯誤")
	}
}

func TestNewHandlerRequiresDeletion(t *testing.T) {
	if _, err := NewHandler(Deps{Logger: slog.New(slog.DiscardHandler), Delegation: delegation.New(delegation.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Identity: &identity.Module{}, Jobs: jobs.NewDiscard(), Now: time.Now, Events: events.NewBus(), NewID: uuid.NewV7, Seller: &seller.Reader{}, Social: &social.Module{}})}); err == nil {
		t.Fatal("缺少 Deletion 時應回傳組裝錯誤")
	}
}

func TestAssembledHandlerHasNoLegacyRoutes(t *testing.T) {
	del := delegation.New(delegation.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Identity: &identity.Module{}, Jobs: jobs.NewDiscard(), Now: time.Now, Events: events.NewBus(), NewID: uuid.NewV7, Seller: &seller.Reader{}, Social: &social.Module{}})
	h, err := NewHandler(Deps{Prospect: &prospect.Module{}, Idempotency: &idempotency.Store{},
		Ready: func(context.Context) error { return nil }, Identity: &identity.Module{}, Delegation: del, Media: &media.Module{}, Logger: slog.New(slog.DiscardHandler),
		Procurement: &procurement.Module{}, Catalog: &catalog.Module{}, ImageAI: &imageai.Module{}, Assistant: &assistant.Module{}, Review: &review.Module{}, CRM: &crm.Module{}, Coupon: &coupon.Module{}, Cart: &cart.Module{}, Ordering: &ordering.Module{}, IM: &im.Module{}, BizCalendar: &bizcalendar.Store{},
		Buyer: &buyer.Module{}, Deletion: &offboarding.Module{}, Seller: &seller.Module{}, Shipping: &shipping.Module{}, Discovery: &discovery.Module{},
		ReviewQueue: &reviewqueue.Module{}, Payment: &payment.Module{}, Moderation: &moderation.Module{}, Notification: &notification.Module{}, Social: &social.Module{}, Stats: characterize.Stats(t), WebOrigin: characterize.WebOrigin(t), Images: characterize.Images(t), ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardOrders: struct{ httpseller.DashboardOrders }{},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, path := range []string{"/api/v1/x", "/store_map/return", "/.well-known/x"} {
			rec := do(h, httptest.NewRequestWithContext(t.Context(), method, path, nil))
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s = %d，預期 404", method, path, rec.Code)
			}
		}
	}
}
