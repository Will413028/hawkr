package sanction

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestJobArgsWireGolden(t *testing.T) {
	goldentest.Types(t, "job_wire.golden.json",
		ContentReassessArgs{},
		ContentRematchArgs{},
		RepostBackfillArgs{},
		RepostScreenArgs{},
	)
}

func TestEventWireGolden(t *testing.T) {
	goldentest.Types(t, "event_wire.golden.json",
		CaseInquiryCreated{},
		MeasureCreated{},
		MeasureEnded{},
		MeasureRequestClosed{},
		MeasureRequestDecided{},
		MeasureRequestSubmitted{},
		MeasureRevised{},
		MeasureRevoked{},
		TerminationTookEffect{},
	)
}

func TestCursorWireGolden(t *testing.T) {
	goldentest.Types(t, "cursor_wire.golden.json",
		AuthorityCursor{},
		InquiryCursor{},
		MeasureCursor{},
		NoteCursor{},
		ViolationCursor{},
	)
}
