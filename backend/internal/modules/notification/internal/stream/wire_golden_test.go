package stream

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestNotifyPayloadGolden(t *testing.T) {
	goldentest.Check(t, "notify_payload.golden.json", map[string]any{
		"payload": goldentest.Call(t, payload.encode),
	})
}
