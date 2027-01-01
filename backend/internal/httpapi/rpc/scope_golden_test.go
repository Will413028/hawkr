package rpc_test

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestPageScopeGolden(t *testing.T) {
	goldentest.Check(t, "page_scope.golden.json", map[string]any{
		"owner": goldentest.Call(t, func(procedure string, ownerID uuid.UUID) string { return rpc.PageScope(procedure, ownerID) }),
	})
}
