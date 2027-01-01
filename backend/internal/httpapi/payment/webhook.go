package payment

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const WebhookRoute = "POST /webhooks/stripe"

const ChargeWebhookRoute = "POST /webhooks/stripe-payments"

const (
	maxAccountWebhookBytes = 64 << 10
	maxChargeWebhookBytes  = 256 << 10
)

type Webhook struct {
	MaxBytes int64
}

type Events interface {
	ReceiveEvent(ctx context.Context, header http.Header, body []byte) error
}

func NewWebhook(events Events) http.Handler {
	return Webhook{MaxBytes: maxAccountWebhookBytes}.Handler(events)
}

func (c Webhook) Handler(events Events) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, c.MaxBytes))
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		err = events.ReceiveEvent(r.Context(), r.Header, body)
		if err != nil {
			rpc.RecordFrom(r.Context()).Fail(err)
		}
		switch {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case apperr.KindOf(err) == apperr.KindInvalidInput:
			http.Error(w, "invalid event", http.StatusBadRequest)
		case apperr.KindOf(err) == apperr.KindFailedPrecondition:
			http.Error(w, "payment provider not configured", http.StatusServiceUnavailable)
		default:
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
	})
}

type ChargeEvents interface {
	ReceivePaymentEvent(ctx context.Context, header http.Header, body []byte) error
}

type chargeEvents struct{ e ChargeEvents }

func (c chargeEvents) ReceiveEvent(ctx context.Context, header http.Header, body []byte) error {
	return c.e.ReceivePaymentEvent(ctx, header, body)
}

func NewChargeWebhook(events ChargeEvents) http.Handler {
	return Webhook{MaxBytes: maxChargeWebhookBytes}.Handler(chargeEvents{events})
}
