package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeOrderingBuyerLifecycle(bus *events.Bus, m *ordering.Module) {
	events.SubscribeNamed(bus, "ordering.buyer_deleted", m.OnBuyerDeleted)
	events.SubscribeNamed(bus, "ordering.buyer_erasable", m.OnBuyerErasable)
}
