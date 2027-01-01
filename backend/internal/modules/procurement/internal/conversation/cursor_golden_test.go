package conversation

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestTokenGolden(t *testing.T) {
	goldentest.Check(t, "page_token.golden.json", map[string]any{
		"conversation": goldentest.Call(t, encodeToken),
	})
}
