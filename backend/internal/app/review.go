package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeReview(bus *events.Bus, m *review.Module) {
	events.SubscribeNamed(bus, "review.buyer_deletion_requested", m.OnBuyerDeletionRequested)
	events.SubscribeNamed(bus, "review.buyer_deleted", m.OnBuyerDeleted)
	events.SubscribeNamed(bus, "review.buyer_erasable", m.OnBuyerErasable)
	events.SubscribeNamed(bus, "review.measure_created", m.OnMeasureCreated)
	events.SubscribeNamed(bus, "review.content_released", m.OnContentReleased)
}
