package notification

import (
	"context"
	"log/slog"
	"net/http"

	httppayment "github.com/Will413028/hawkr/backend/internal/httpapi/payment"
)

const ResendWebhookRoute = "POST /webhooks/resend"

const maxResendWebhookBytes = 64 << 10

type ResendEvents interface {
	ReceiveResendEvent(ctx context.Context, header http.Header, body []byte) error
}

type resendEvents struct{ e ResendEvents }

func (r resendEvents) ReceiveEvent(ctx context.Context, header http.Header, body []byte) error {
	return r.e.ReceiveResendEvent(ctx, header, body)
}

func NewResendWebhook(events ResendEvents, log *slog.Logger) http.Handler {
	return httppayment.Webhook{Label: "Resend webhook", MaxBytes: maxResendWebhookBytes}.Handler(resendEvents{events}, log)
}
