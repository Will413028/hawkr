package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeCRM(bus *events.Bus, m *crm.Module) {
	events.SubscribeNamed(bus, "crm.buyer_erasable", m.OnBuyerErasable)
	events.SubscribeNamed(bus, "crm.store_retired", m.OnStoreRetired)
}
