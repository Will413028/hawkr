package account

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestJobArgsWireGolden(t *testing.T) {
	goldentest.Types(t, "job_wire.golden.json",
		EnsureArgs{},
		PurgeArgs{},
		ResolveArgs{},
		SyncArgs{},
	)
}
