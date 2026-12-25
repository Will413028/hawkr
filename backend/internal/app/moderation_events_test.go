package app

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestConstructedBusRegistersModerationRetentionHandlers(t *testing.T) {
	bus := events.NewBus()
	subscribeModeration(bus, new(moderation.Retention))
	if !events.HasNamed[buyer.BuyerErasable](bus, "moderation.buyer_erasable") {
		t.Fatal("moderation does not receive BuyerErasable")
	}
	if events.HasNamed[buyer.BuyerDeletionRequested](bus, "moderation.buyer_deletion_requested") || events.HasNamed[buyer.BuyerDeleted](bus, "moderation.buyer_deleted") {
		t.Fatal("moderation must not clear reporter data on deactivation")
	}
	if !events.HasNamed[seller.StoreRetired](bus, "moderation.store_retired") {
		t.Fatal("moderation does not receive StoreRetired")
	}
}
