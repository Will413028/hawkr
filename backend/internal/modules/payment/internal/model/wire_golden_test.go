package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestEventWireGolden(t *testing.T) {
	goldentest.Types(t, "event_wire.golden.json",
		AutoRefundCompleted{},
		PaymentChanged{},
		PayoutAccountChanged{},
		PayoutDeadlineApproaching{},
		RefundChanged{},
		RefundWaiverVoided{},
		TransferSucceeded{},
	)
}

func TestCursorWireGolden(t *testing.T) {
	type paymentRecords = RecordCursor[ids.PaymentID]
	type earningsEntries = TimeCursor[ids.EarningsEntryID]
	type RecordCursor paymentRecords
	type TimeCursor earningsEntries
	goldentest.Types(t, "cursor_wire.golden.json",
		BlockedCursor{},
		RecordCursor{},
		TimeCursor{},
	)
}
