package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestEventWireGolden(t *testing.T) {
	goldentest.Types(t, "event_wire.golden.json",
		KYCApproved{},
		KYCCancelled{},
		KYCRejected{},
		KYCSubmitted{},
		StoreClosed{},
		StoreClosing{},
		StoreClosingReasonAdded{},
		StoreOpened{},
		StoreProfileUpdateRepeated{},
		StoreProfileUpdated{},
		StoreReopened{},
		StoreResumed{},
		StoreRetired{},
		StoreSuspended{},
		StoreUnsuspended{},
	)
}

func TestCursorWireGolden(t *testing.T) {
	goldentest.Types(t, "cursor_wire.golden.json",
		BlockedBuyerCursor{},
		KYCAuditCursor{},
		KYCCursor{},
		PublicStoreCursor{},
		StoreCursor{},
	)
}
