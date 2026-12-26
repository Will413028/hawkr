package app

import (
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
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

func subscribeCatalogMeasures(bus *events.Bus, module *catalog.Module) {
	events.Subscribe(bus, module.OnMeasureCreated)
	events.Subscribe(bus, module.OnMatchReviewOpened)
	events.Subscribe(bus, module.OnMatchReviewClosed)
	events.Subscribe(bus, module.OnContentReleased)
}

func subscribeCatalogShippingProfiles(bus *events.Bus, module *catalog.Module) {
	events.SubscribeNamed(bus, shipping.ShippingProfileCatalogSubscriber, module.OnShippingProfileDeleted)
}

func subscribeCatalogAuthorityOrders(bus *events.Bus, module *catalog.Module) {
	events.SubscribeNamed(bus, seller.AuthorityOrderCatalogSubscriber, module.OnAuthorityOrderTargetsRecorded)
	events.SubscribeNamed(bus, seller.AuthorityOrderCatalogSubscriber, module.OnAuthorityOrderHoldExtended)
	events.SubscribeNamed(bus, seller.AuthorityOrderCatalogSubscriber, module.OnAuthorityOrderRevoked)
}
