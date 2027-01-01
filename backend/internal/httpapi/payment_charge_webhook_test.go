package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	httppayment "github.com/Will413028/hawkr/backend/internal/httpapi/payment"
)

type recordingChargeEvents struct {
	calls int
	body  string
	err   error
}

func (r *recordingChargeEvents) ReceivePaymentEvent(_ context.Context, _ http.Header, body []byte) error {
	r.calls++
	r.body = string(body)
	return r.err
}

func chargeWebhookRouter(charge *recordingChargeEvents) http.Handler {
	return withChargeWebhook(charge, http.NotFoundHandler())
}

func TestChargeWebhookAcceptsSnapshotSizedBodiesButStillCapsThem(t *testing.T) {
	charge := &recordingChargeEvents{}
	h := chargeWebhookRouter(charge)
	if rec := post(h, "/webhooks/stripe-payments", strings.Repeat("x", 100<<10)); rec.Code != http.StatusNoContent || charge.calls != 1 {
		t.Fatalf("100 KiB 的 snapshot：%d calls=%d", rec.Code, charge.calls)
	}
	if rec := post(h, "/webhooks/stripe-payments", strings.Repeat("x", 257<<10)); rec.Code != http.StatusRequestEntityTooLarge || charge.calls != 1 {
		t.Fatalf("257 KiB：%d calls=%d", rec.Code, charge.calls)
	}
}

func TestChargeWebhookFailureLogNamesThePaymentDestination(t *testing.T) {
	var logs bytes.Buffer
	logged := requestLogger{log: slog.New(slog.NewTextHandler(&logs, nil)), routes: newRouteTable(http.NewServeMux(), nil, httppayment.ChargeWebhookRoute, httppayment.WebhookRoute), now: time.Now}
	h := logged.wrap(chargeWebhookRouter(&recordingChargeEvents{err: errors.New("db down")}))
	if rec := post(h, "/webhooks/stripe-payments", "{}"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("%d", rec.Code)
	}
	if got := logs.String(); !strings.Contains(got, `route="POST /webhooks/stripe-payments"`) || !strings.Contains(got, `error="db down"`) || strings.Count(got, "\n") != 1 {
		t.Fatalf("log=%q", got)
	}
}

func TestChargeWebhookIsSeparateFromTheAccountWebhook(t *testing.T) {
	account, charge := &recordingEvents{}, &recordingChargeEvents{}
	csrf, err := newCSRF([]string{"https://app.test"})
	if err != nil {
		t.Fatal(err)
	}
	inner := 0
	chain := csrf.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { inner++; w.WriteHeader(http.StatusOK) }))
	h := withChargeWebhook(charge, withPaymentWebhook(account, chain))
	if rec := post(h, "/webhooks/stripe-payments", `{"id":"evt_p"}`); rec.Code != http.StatusNoContent || charge.calls != 1 || charge.body != `{"id":"evt_p"}` || account.calls != 0 || inner != 0 {
		t.Fatalf("付款 webhook：%d charge=%d account=%d inner=%d", rec.Code, charge.calls, account.calls, inner)
	}
	if rec := post(h, "/webhooks/stripe", `{"id":"evt_a"}`); rec.Code != http.StatusNoContent || charge.calls != 1 || account.calls != 1 {
		t.Fatalf("收款帳戶 webhook：%d charge=%d account=%d", rec.Code, charge.calls, account.calls)
	}
	if rec := post(h, "/api/connect/x", "{}"); rec.Code != http.StatusForbidden || inner != 0 {
		t.Fatalf("其他路徑：%d inner=%d", rec.Code, inner)
	}
}
