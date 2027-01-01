package buyermeasure

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestBuyerMeasureRequestHashGolden(t *testing.T) {
	var in CreateInput
	goldentest.Fill(t, &in)
	goldentest.Check(t, "request_hash.golden.json", map[string]any{
		"filled": goldentest.Hex(requestHash(in)),
		"zero":   goldentest.Hex(requestHash(CreateInput{})),
	})
}
