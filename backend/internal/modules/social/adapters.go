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
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/actor"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/post"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/readcache"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/screen"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

type fingerprintReader interface {
	ImageFingerprints(context.Context, db.DBTX, []uuid.UUID) (map[uuid.UUID]media.ImageFingerprint, error)
}

type contentMatcher interface {
	Register(context.Context, db.DBTX, contentmatch.Registration) error
}

type measureLinkedAccountIDs func(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error)

type ports struct {
	DB     *db.DB
	Events *events.Bus

	Media                   model.Media
	Fingerprints            fingerprintReader
	ContentMatch            contentMatcher
	MeasureLinkedAccountIDs measureLinkedAccountIDs
	Jobs                    jobs.Enqueuer
	HasOpenMatchReview      func(context.Context, uuid.UUID) (bool, error)
	MatchCandidates         screen.CandidateSource
	AssessRepost            func(context.Context, seller.AssessRepostInput) (seller.AssessRepostResult, error)
	StoreAccount            func(context.Context, int64) (int64, error)
	Buyers                  actor.Buyers
	Stores                  readcache.Stores
	Parties                 preservation.PartyAccounts

	StoreBlocks actor.StoreBlocks
	Products    post.ProductVerifier

	NewID func() uuid.UUID

	Now    func() time.Time
	Logger *slog.Logger
}

func portsOf(d Deps) ports {
	return ports{
		DB: d.DB, Events: d.Events, NewID: d.NewID, Now: d.Now, Logger: d.Logger,
		Parties: preservation.PartyAccounts{Buyers: buyer.AccountLookup(d.DB), Stores: seller.AccountLookup(d.DB)},
		Media:   d.Media, Fingerprints: d.Media, ContentMatch: d.ContentMatch, MatchCandidates: d.ContentMatch,
		Jobs: d.Jobs, Buyers: d.Buyers, Products: catalogProducts{d.Catalog}, Stores: d.Sellers, StoreBlocks: d.Sellers,
		MeasureLinkedAccountIDs: d.Sellers.MeasureLinkedAccountIDs, AssessRepost: d.Sellers.AssessRepostInTx,
		HasOpenMatchReview: func(ctx context.Context, postID uuid.UUID) (bool, error) {
			return d.Sellers.HasOpenMatchReview(ctx, seller.ContentRef{Kind: seller.ContentPost, ID: postID})
		},
		StoreAccount: func(ctx context.Context, storeID int64) (int64, error) {
			st, err := d.Sellers.Store(ctx, storeID)
			return st.AccountID, err
		},
	}
}

type productLinks interface {
	VerifyLinkable(ctx context.Context, productID uuid.UUID, storeID int64) error
}

type catalogProducts struct{ catalog productLinks }

func (a catalogProducts) VerifyProduct(ctx context.Context, productID uuid.UUID, storeID int64) error {
	err := a.catalog.VerifyLinkable(ctx, productID, storeID)
	switch {
	case errors.Is(err, catalog.ErrLinkProductUnavailable):
		return ErrProductNotAvailable
	case errors.Is(err, catalog.ErrLinkProductNotOwned):
		return ErrProductNotOwned
	}
	return err
}
