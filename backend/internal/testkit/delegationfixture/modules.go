//go:build integration

package delegationfixture

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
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

type productStores struct{ catalog *catalog.Reader }

func (p productStores) StoreIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]int64, error) {
	return p.catalog.ProductStoreIDs(ctx, ids)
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
	matches := contentmatch.New(c.DB, c.Now, uuid.NewV7)
	buyers := buyer.New(buyer.Deps{SKUs: partyfixture.SKUs{}, DB: c.DB, Events: c.Events, Media: media, Jobs: c.Jobs, Now: c.Now, Logger: c.Logger})
	sellers := seller.New(seller.Deps{
		Calendar: bizcalendar.New(c.DB, adminaudit.New(c.DB, c.Now)),
		DB:       c.DB, Events: c.Events, Jobs: c.Jobs, Identity: sellerfixture.NewIdentity(c.DB, c.Events, c.Jobs, c.Now, c.Logger), Media: media, KYCMAC: c.KYCMAC,
		Payment:  sellerfixture.NewPayment(c.DB, c.Events, c.Jobs, c.Now, c.Logger),
		Registry: registry, ContentMatch: matches, ProductStores: productStores{catalog.NewReader(c.DB, c.Now)}, Now: c.Now, Logger: c.Logger,
	})
	products := catalog.New(catalog.Deps{DB: c.DB, Events: c.Events, Jobs: c.Jobs, Media: media, ContentMatch: matches, Buyer: buyers, Seller: sellers, NewID: uuid.NewV7, Now: c.Now, Logger: c.Logger})
	return Modules{
		Seller:       sellers,
		SellerReader: seller.NewReader(c.DB, c.Now),
		Catalog:      products,
		Social:       social.New(social.Deps{DB: c.DB, Events: c.Events, Media: media, ContentMatch: matches, Jobs: c.Jobs, Buyers: buyers, Sellers: sellers, Catalog: products, NewID: uuid.NewV7, Now: c.Now, Logger: c.Logger}),
	}, nil
}
