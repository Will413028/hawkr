package account

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func TestAWriteAfterTheProviderCallWaitsForLocksAsLongAsItsOwnDeadline(t *testing.T) {
	parent, stop := context.WithCancel(context.Background())
	stop()

	ctx, cancel := detachedWrite(parent)
	defer cancel()

	if got, ok := db.LockWaitFrom(ctx); !ok || got != writeTimeout || ctx.Err() != nil {
		t.Fatalf("等鎖上限 = %s、ctx = %v，預期 %s 而且不受請求取消影響", got, ctx.Err(), writeTimeout)
	}
}
