package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestEventWireGolden(t *testing.T) {
	goldentest.Types(t, "event_wire.golden.json",
		BuyerDeleted{},
		BuyerDeletionRequested{},
		BuyerErasable{},
		FavoriteAdded{},
		FavoriteRemoved{},
		SellerFollowed{},
	)
}

func TestCursorWireGolden(t *testing.T) {
	goldentest.Types(t, "cursor_wire.golden.json",
		AddressCursor{},
		BlockedBuyerCursor{},
		BlockedStoreCursor{},
		Cursor{},
		ProductCursor{},
	)
}
