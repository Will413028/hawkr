package evidence

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestContentHashGolden(t *testing.T) {
	goldentest.Check(t, "content_hash.golden.json", map[string]any{
		"product": goldentest.Call(t, contentHash),
	})
}
