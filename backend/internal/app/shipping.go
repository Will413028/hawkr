package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeShippingStoreOpened(bus *events.Bus, module *shipping.Module) {
	events.SubscribeNamed(bus, seller.StoreOpenedShippingSubscriber, module.OnStoreOpened)
}
