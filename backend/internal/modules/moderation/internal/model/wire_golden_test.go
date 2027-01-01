package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestEventWireGolden(t *testing.T) {
	goldentest.Types(t, "event_wire.golden.json",
		CaseClosedEvent{},
		ReportMarkedInsufficient{},
		ReportReceived{},
	)
}

func TestCursorWireGolden(t *testing.T) {
	goldentest.Types(t, "cursor_wire.golden.json",
		CaseCursor{},
		ReportCursor{},
	)
}
