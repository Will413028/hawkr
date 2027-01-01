package app

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/logging"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
	"github.com/Will413028/hawkr/backend/internal/platform/stripe"
)

func TestSecretHoldingTypesLogAsMask(t *testing.T) {
	const secret = "topsecretvalue"
	values := map[string]any{
		"stripe":        stripe.Config{SecretKey: secret, WebhookSecret: secret},
		"resend":        resend.Config{APIKey: secret},
		"llm":           llm.Config{GeminiAPIKey: secret, DeepSeekAPIKey: secret},
		"revalidate":    revalidate.Config{Secret: secret},
		"fcm":           fcm.Config{},
		"db":            db.Config{},
		"origin_auth":   httpapi.OriginAuth{},
		"charge_stripe": chargeStripeConfig{SecretKey: secret, WebhookSecret: secret},
		"identity":      identityConfig{},
		"pointer":       &stripe.Config{SecretKey: secret},
	}
	for name, value := range values {
		var out bytes.Buffer
		logging.New(&out, "test").InfoContext(t.Context(), "test.config", "config", value)
		if strings.Contains(out.String(), secret) || !strings.Contains(out.String(), `"config":"***"`) {
			t.Errorf("%s: %s", name, out.String())
		}
	}
}
