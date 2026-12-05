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
	if !events.HasNamed[buyer.BuyerDeletionRequested](bus, "moderation.buyer_deletion_requested") {
		t.Fatal("moderation does not receive BuyerDeletionRequested")
	}
	if !events.HasNamed[buyer.BuyerDeleted](bus, "moderation.buyer_deleted") {
		t.Fatal("moderation does not receive BuyerDeleted")
	}
	if !events.HasNamed[seller.StoreRetired](bus, "moderation.store_retired") {
		t.Fatal("moderation does not receive StoreRetired")
	}
}
