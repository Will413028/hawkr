package governance

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestGovernanceRequestHashGolden(t *testing.T) {
	goldentest.Check(t, "request_hash.golden.json", map[string]any{
		"authority_order": goldentest.Call(t, authorityRequestHash),
		"case_inquiry":    goldentest.Call(t, inquiryRequestHash),
	})
}
