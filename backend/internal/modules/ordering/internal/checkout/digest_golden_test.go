package checkout

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestConfirmRequestHashGolden(t *testing.T) {
	var in model.ConfirmCheckoutInput
	goldentest.Fill(t, &in)
	goldentest.Check(t, "request_hash.golden.json", map[string]any{
		"filled": goldentest.Hex(hashConfirmRequest(in)),
		"zero":   goldentest.Hex(hashConfirmRequest(model.ConfirmCheckoutInput{})),
	})
}
