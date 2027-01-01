package intake

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestJobArgsWireGolden(t *testing.T) {
	goldentest.Types(t, "job_wire.golden.json",
		DeliverArgs{},
		FanoutArgs{},
		ProcessArgs{},
	)
}
