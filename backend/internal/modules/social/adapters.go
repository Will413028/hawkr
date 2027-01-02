package social

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/actor"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/evidence"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/post"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/readcache"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

type fingerprintReader interface {
	ImageFingerprints(context.Context, db.DBTX, []ids.AssetID) (map[ids.AssetID]media.ImageFingerprint, error)
}

type contentMatcher interface {
	evidence.ContentMatcher
	post.Matcher
}

type measureLinkedAccountIDs func(context.Context, db.DBTX, ids.AccountID) ([]ids.AccountID, error)

type ports struct {
	DB     *db.DB
	Events *events.Bus

	Media                   model.Media
	Fingerprints            fingerprintReader
	ContentMatch            contentMatcher
	MeasureLinkedAccountIDs measureLinkedAccountIDs
	Jobs                    jobs.Enqueuer
	StoreAccount            func(context.Context, ids.StoreID) (ids.AccountID, error)
	StoreIDsByAccount       func(context.Context, ids.AccountID) ([]ids.StoreID, error)
	Buyers                  actor.Buyers
	Stores                  readcache.Stores
	Parties                 retention.PartyAccounts

	StoreBlocks actor.StoreBlocks
	Products    post.ProductVerifier

	NewID func() uuid.UUID

	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

func portsOf(d Deps) ports {
	return ports{
		Preservation: d.Preservation,
		DB:           d.DB, Events: d.Events, NewID: d.NewID, Now: d.Now, Logger: d.Logger,
		Parties: retention.PartyAccounts{Buyers: buyer.AccountLookup(d.DB), Stores: seller.AccountLookup(d.DB)},
		Media:   d.Media, Fingerprints: d.Media, ContentMatch: d.ContentMatch, StoreIDsByAccount: d.Sellers.StoreIDsByAccount,
		Jobs: d.Jobs, Buyers: d.Buyers, Products: catalogProducts{d.Catalog}, Stores: d.Sellers, StoreBlocks: d.Sellers,
		MeasureLinkedAccountIDs: d.Sellers.MeasureLinkedAccountIDs,
		StoreAccount: func(ctx context.Context, storeID ids.StoreID) (ids.AccountID, error) {
			st, err := d.Sellers.Store(ctx, storeID)
			return st.AccountID, err
		},
	}
}

type productLinks interface {
	VerifyLinkable(ctx context.Context, productID ids.ProductID, storeID ids.StoreID) error
}

type catalogProducts struct{ catalog productLinks }

func (a catalogProducts) VerifyProduct(ctx context.Context, productID ids.ProductID, storeID ids.StoreID) error {
	err := a.catalog.VerifyLinkable(ctx, productID, storeID)
	switch {
	case errors.Is(err, catalog.ErrLinkProductUnavailable):
		return ErrProductNotAvailable
	case errors.Is(err, catalog.ErrLinkProductNotOwned):
		return ErrProductNotOwned
	}
	return err
}
