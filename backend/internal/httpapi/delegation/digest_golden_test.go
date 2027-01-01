package delegation

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestIdempotencyMethodScopeGolden(t *testing.T) {
	goldentest.Check(t, "idempotency_method.golden.json", map[string]any{
		"actor_scoped": goldentest.Call(t, actorScoped),
	})
}
