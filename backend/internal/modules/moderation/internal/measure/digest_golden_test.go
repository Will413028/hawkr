package measure

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestMeasureRequestHashGolden(t *testing.T) {
	var in sanction.CreateMeasureInput
	goldentest.Fill(t, &in)
	goldentest.Check(t, "request_hash.golden.json", map[string]any{
		"filled": goldentest.Hex(requestHash(in)),
		"zero":   goldentest.Hex(requestHash(sanction.CreateMeasureInput{})),
	})
}
