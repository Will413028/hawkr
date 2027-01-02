package identity

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestBinaryCursorGolden(t *testing.T) {
	goldentest.Check(t, "binary_cursor.golden.json", map[string]any{
		"account": goldentest.Call(t, encodeAccountCursor),
		"admin":   goldentest.Call(t, encodeAdminCursor),
		"time_id": goldentest.Call(t, rpc.EncodeTimeIDKey),
	})
}
