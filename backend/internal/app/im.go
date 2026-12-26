package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeIM(bus *events.Bus, m *im.Module) {
	events.Subscribe(bus, m.OnBuyerDeleted)
	events.SubscribeNamed(bus, "im.buyer_erasable", m.OnBuyerErasable)
	events.Subscribe(bus, m.OnStoreRetired)
	events.Subscribe(bus, m.OnMeasureCreated)
	events.Subscribe(bus, m.OnContentReleased)
}
