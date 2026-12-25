package app

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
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
	events.Subscribe(bus, func(ctx context.Context, e buyer.FavoriteAdded) error {
		err := module.AddFavorite(ctx, e.ProductID)
		if errors.Is(err, catalog.ErrProductNotFound) {
			return apperr.DeveloperOnly(apperr.KindNotFound, "product not found")
		}
		return err
	})
	events.Subscribe(bus, func(ctx context.Context, e buyer.FavoriteRemoved) error {
		if err := module.RemoveFavorite(ctx, e.ProductID); err != nil && !errors.Is(err, catalog.ErrProductNotFound) {
			return err
		}
		return nil
	})
}

func subscribeCatalogStoreRetired(bus *events.Bus, module *catalog.Module) {
	events.SubscribeNamed(bus, "catalog.store_retired", module.OnStoreRetired)
}

func subscribeCatalogMeasures(bus *events.Bus, module *catalog.Module) {
	events.Subscribe(bus, func(ctx context.Context, event seller.MeasureCreated) error {
		return module.OnMeasureCreated(ctx, event)
	})
	events.Subscribe(bus, func(ctx context.Context, event seller.MatchReviewOpened) error {
		return module.OnMatchReviewOpened(ctx, event)
	})
	events.Subscribe(bus, func(ctx context.Context, event seller.MatchReviewClosed) error {
		return module.OnMatchReviewClosed(ctx, event)
	})
	events.Subscribe(bus, func(ctx context.Context, event seller.MeasureRevoked) error {
		return module.OnMeasureRevoked(ctx, event)
	})
}

func subscribeCatalogShippingProfiles(bus *events.Bus, module *catalog.Module) {
	events.SubscribeNamed(bus, seller.ShippingProfileCatalogSubscriber, module.OnShippingProfileDeleted)
}

func subscribeCatalogAuthorityOrders(bus *events.Bus, module *catalog.Module) {
	events.SubscribeNamed(bus, seller.AuthorityOrderCatalogSubscriber, func(ctx context.Context, event seller.AuthorityOrderTargetsRecorded) error {
		return module.OnAuthorityOrderTargetsRecorded(ctx, event)
	})
	events.SubscribeNamed(bus, seller.AuthorityOrderCatalogSubscriber, func(ctx context.Context, event seller.AuthorityOrderHoldExtended) error {
		return module.OnAuthorityOrderHoldExtended(ctx, event)
	})
	events.SubscribeNamed(bus, seller.AuthorityOrderCatalogSubscriber, func(ctx context.Context, event seller.AuthorityOrderRevoked) error {
		return module.OnAuthorityOrderRevoked(ctx, event)
	})
}
