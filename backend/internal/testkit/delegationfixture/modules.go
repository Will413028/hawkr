//go:build integration

package delegationfixture

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

type Config struct {
	DB      *db.DB
	Events  *events.Bus
	Jobs    *jobs.Client
	Objects *sellerfixture.MemoryStore
	KYCMAC  *seal.MAC
	Now     func() time.Time
	Logger  *slog.Logger
}

type Modules struct {
	Seller       *seller.Module
	SellerReader *seller.Reader
	Catalog      *catalog.Module
	Social       *social.Module
}

func New(c Config) (Modules, error) {
	media, err := sellerfixture.NewMedia(c.DB, c.Jobs, c.Objects, c.Now, c.Logger)
	if err != nil {
		return Modules{}, err
	}
	registry, err := sellerfixture.NewRegistry()
	if err != nil {
		return Modules{}, err
	}
	matches := contentmatch.New(contentmatch.Deps{DB: c.DB, Now: c.Now, NewID: uuid.NewV7})
	buyers := buyer.New(buyer.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: c.DB, Now: c.Now}), DB: c.DB, Events: c.Events, Media: media, Jobs: c.Jobs, Now: c.Now, Logger: c.Logger})
	sellers := seller.New(seller.Deps{NewID: uuid.NewV7,
		Preservation: preservation.New(preservation.Deps{DB: c.DB, Now: c.Now}),
		DB:           c.DB, Events: c.Events, Jobs: c.Jobs, Identity: sellerfixture.NewIdentity(c.DB, c.Events, c.Jobs, c.Now, c.Logger), Buyer: buyers, Media: media, KYCMAC: c.KYCMAC,
		Payment:  sellerfixture.NewPayment(c.DB, c.Events, c.Jobs, c.Now, c.Logger),
		Registry: registry, Now: c.Now, Logger: c.Logger,
	})
	shippings := shipping.New(shipping.Deps{DB: c.DB, Events: c.Events, Stores: sellers, Now: c.Now, NewID: uuid.NewV7})
	events.SubscribeNamed(c.Events, seller.StoreOpenedShippingSubscriber, shippings.OnStoreOpened)
	sellerfixture.FillStoreSubscribers(c.Events)
	events.SubscribeNamed(c.Events, catalog.ContentSubscriber, func(context.Context, catalog.ProductContentChanged) error { return nil })
	events.SubscribeNamed(c.Events, social.ContentSubscriber, func(context.Context, social.PostContentChanged) error { return nil })
	products := catalog.New(catalog.Deps{Preservation: preservation.New(preservation.Deps{DB: c.DB, Now: c.Now}), DB: c.DB, Events: c.Events, Jobs: c.Jobs, Media: media, ContentMatch: matches, Buyer: buyers, Seller: sellers, Shipping: shippings, NewID: uuid.NewV7, Now: c.Now, Logger: c.Logger})
	return Modules{
		Seller:       sellers,
		SellerReader: seller.NewReader(c.DB, c.Now, slog.New(slog.DiscardHandler)),
		Catalog:      products,
		Social:       social.New(social.Deps{Preservation: preservation.New(preservation.Deps{DB: c.DB, Now: c.Now}), DB: c.DB, Events: c.Events, Media: media, ContentMatch: matches, Jobs: c.Jobs, Buyers: buyers, Sellers: sellers, Catalog: products, NewID: uuid.NewV7, Now: c.Now, Logger: c.Logger}),
	}, nil
}

func DefaultProfile(d *db.DB, now func() time.Time) func(*events.Bus, *seller.Module) {
	return shippingfixture.DefaultProfile(d, now)
}

func ContentMatchMigration() migrate.Module {
	return migrate.Module{Name: contentmatch.Schema, Dir: contentmatch.Migrations()}
}

func ShippingMigration() migrate.Module {
	return shippingfixture.Migration()
}
