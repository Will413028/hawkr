package quote

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestAcceptRequestHashGolden(t *testing.T) {
	var in AcceptInput
	goldentest.Fill(t, &in)
	goldentest.Check(t, "request_hash.golden.json", map[string]any{
		"filled": goldentest.Hex(requestHash(in)),
		"zero":   goldentest.Hex(requestHash(AcceptInput{})),
	})
}
