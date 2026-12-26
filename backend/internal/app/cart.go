package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeCartEvents(bus *events.Bus, m *cart.Module) {
	events.SubscribeNamed(bus, "cart.buyer_erasable", m.OnBuyerErasable)
}
