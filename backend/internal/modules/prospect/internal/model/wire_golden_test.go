package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestCursorWireGolden(t *testing.T) {
	goldentest.Types(t, "cursor_wire.golden.json",
		DuplicateCursor{},
		ProspectCursor{},
		TaxIDMatchCursor{},
	)
}
