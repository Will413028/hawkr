package content

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestBannerCursorGolden(t *testing.T) {
	goldentest.Check(t, "banner_cursor.golden.json", map[string]any{
		"banner": goldentest.Call(t, encodeBannerCursor),
	})
}
