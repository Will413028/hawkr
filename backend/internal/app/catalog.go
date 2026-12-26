package app

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func newCatalog(d *db.DB, bus *events.Bus, jc *jobs.Client, med *media.Module, buyers *buyer.Module, sellers *seller.Module, matcher *contentmatch.Module, now func() time.Time) *catalog.Module {
	return catalog.New(catalog.Deps{
		DB: d, Events: bus, Jobs: jc, Media: med, Buyer: buyers, Seller: sellers, ContentMatch: matcher, NewID: uuid.NewV7, Now: now,
	})
}

func subscribeCatalogFavorites(bus *events.Bus, module *catalog.Module) {
	events.Subscribe(bus, module.OnFavoriteAdded)
	events.Subscribe(bus, module.OnFavoriteRemoved)
}

func subscribeCatalogStoreRetired(bus *events.Bus, module *catalog.Module) {
	events.SubscribeNamed(bus, "catalog.store_retired", module.OnStoreRetired)
}

func subscribeCatalogMeasures(bus *events.Bus, module *catalog.Module) {
	events.Subscribe(bus, module.OnMeasureCreated)
	events.Subscribe(bus, module.OnMatchReviewOpened)
	events.Subscribe(bus, module.OnMatchReviewClosed)
	events.Subscribe(bus, module.OnMeasureRevoked)
}

func subscribeCatalogShippingProfiles(bus *events.Bus, module *catalog.Module) {
	events.SubscribeNamed(bus, seller.ShippingProfileCatalogSubscriber, module.OnShippingProfileDeleted)
}

func subscribeCatalogAuthorityOrders(bus *events.Bus, module *catalog.Module) {
	events.SubscribeNamed(bus, seller.AuthorityOrderCatalogSubscriber, module.OnAuthorityOrderTargetsRecorded)
	events.SubscribeNamed(bus, seller.AuthorityOrderCatalogSubscriber, module.OnAuthorityOrderHoldExtended)
	events.SubscribeNamed(bus, seller.AuthorityOrderCatalogSubscriber, module.OnAuthorityOrderRevoked)
}
