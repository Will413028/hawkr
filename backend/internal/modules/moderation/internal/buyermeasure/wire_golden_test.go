package buyermeasure

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestJobArgsWireGolden(t *testing.T) {
	goldentest.Types(t, "job_wire.golden.json",
		CloseDeletedArgs{},
	)
}

func TestEventWireGolden(t *testing.T) {
	goldentest.Types(t, "event_wire.golden.json",
		BuyerMeasureCreated{},
		BuyerMeasureEnded{},
		BuyerMeasureRevised{},
		EnforcementAppealDecided{},
	)
}

func TestCursorWireGolden(t *testing.T) {
	goldentest.Types(t, "cursor_wire.golden.json",
		EnforcedCursor{},
		EnforcementCursor{},
	)
}
