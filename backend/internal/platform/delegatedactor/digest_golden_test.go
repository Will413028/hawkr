package delegatedactor_test

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestDerivedAuditIDGolden(t *testing.T) {
	var a delegatedactor.Actor
	goldentest.Fill(t, &a)
	goldentest.Check(t, "audit_id.golden.json", map[string]any{
		"derived": a.ForEvent("kind").AuditID,
		"zero":    (&delegatedactor.Actor{}).ForEvent("kind").AuditID,
	})
}
