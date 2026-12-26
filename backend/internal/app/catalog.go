package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeCatalogFavorites(bus *events.Bus, module *catalog.Module) {
	events.Subscribe(bus, module.OnFavoriteAdded)
	events.Subscribe(bus, module.OnFavoriteRemoved)
}

func subscribeCatalogBuyerErasure(bus *events.Bus, module *catalog.Module) {
	events.SubscribeNamed(bus, "catalog.buyer_erasable", module.OnBuyerErasable)
}

func subscribeCatalogStoreRetired(bus *events.Bus, module *catalog.Module) {
	events.SubscribeNamed(bus, "catalog.store_retired", module.OnStoreRetired)
}

func subscribeCatalogShippingProfiles(bus *events.Bus, module *catalog.Module) {
	events.SubscribeNamed(bus, shipping.ShippingProfileCatalogSubscriber, module.OnShippingProfileDeleted)
}
