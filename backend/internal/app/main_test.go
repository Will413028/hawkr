package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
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
)

func TestRunRejectsUnknownSubcommand(t *testing.T) {
	for _, args := range [][]string{nil, {"bogus"}} {
		err := run(context.Background(), args)
		if err == nil || !strings.Contains(err.Error(), "子命令") {
			t.Errorf("run(%q) = %v，預期子命令錯誤", args, err)
		}
	}
}

func TestEveryRoleRequiresADatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	for _, role := range []string{"serve", "worker", "migrate"} {
		err := run(context.Background(), []string{role})
		if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
			t.Errorf("%s 缺少 DATABASE_URL 時回傳 %v，預期指出 DATABASE_URL", role, err)
		}
	}
}

func TestServeAnswersUntilContextEnds(t *testing.T) {
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	ready := func(context.Context) error { return nil }
	h, err := httpapi.NewHandler(httpapi.Deps{Logger: slog.New(slog.DiscardHandler), Prospect: &prospect.Module{}, Idempotency: &idempotency.Store{}, Procurement: &procurement.Module{}, ImageAI: &imageai.Module{}, Assistant: &assistant.Module{}, CRM: &crm.Module{}, Coupon: &coupon.Module{}, Cart: &cart.Module{}, Ordering: &ordering.Module{}, Buyer: &buyer.Module{}, Social: &social.Module{}, Moderation: &moderation.Module{}, Notification: &notification.Module{}, Ready: ready, Delegation: delegation.New(delegation.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Identity: &identity.Module{}, Jobs: jobs.NewDiscard(), Now: time.Now, Events: events.NewBus(), NewID: uuid.NewV7, Seller: &seller.Reader{}, Social: &social.Module{}}), Deletion: &offboarding.Module{}, Seller: &seller.Module{}, Shipping: &shipping.Module{}, Stats: characterize.Stats(t), WebOrigin: characterize.WebOrigin(t), Images: characterize.Images(t), ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardOrders: noDashboardOrders{}, Discovery: &discovery.Module{}, ReviewQueue: &reviewqueue.Module{}, Review: &review.Module{}, IM: &im.Module{}, Identity: &identity.Module{}, BizCalendar: &bizcalendar.Store{}, Payment: &payment.Module{}})
	if err != nil {
		t.Fatal(err)
	}
	go func() { done <- serve(ctx, ln, h, slog.New(slog.DiscardHandler)) }()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+ln.Addr().String()+"/healthz", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("/healthz = %d，預期 204", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve 回傳 %v，預期 nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ctx 結束後 serve 沒有停止")
	}
}

type noDashboardOrders struct{}

func (noDashboardOrders) SalesStats(context.Context, ids.StoreID, []httpseller.SalesWindow) ([]httpseller.SalesStats, error) {
	return nil, errors.New("not used")
}

func (noDashboardOrders) StatusCounts(context.Context, ids.StoreID) (httpseller.OrderStatusCounts, error) {
	return httpseller.OrderStatusCounts{}, errors.New("not used")
}

func TestServeAcceptsUnencryptedHTTP2(t *testing.T) {
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(r.Proto)) })
	go func() { done <- serve(ctx, ln, h, slog.New(slog.DiscardHandler)) }()

	tr := &http.Transport{Protocols: new(http.Protocols)}
	tr.Protocols.SetUnencryptedHTTP2(true)
	defer tr.CloseIdleConnections()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+ln.Addr().String()+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if resp.ProtoMajor != 2 || string(body) != "HTTP/2.0" {
		t.Fatalf("proto = %s，server 看到 %q，預期 HTTP/2", resp.Proto, body)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve 回傳 %v，預期 nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ctx 結束後 serve 沒有停止")
	}
}
