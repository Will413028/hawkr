package social

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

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

type OfflineDeps struct {
	DB     *db.DB
	Events *events.Bus
	Jobs   *jobs.Client
	NewID  func() uuid.UUID
	Now    func() time.Time
	Logger *slog.Logger
}

func (d Deps) validate() error {
	for name, missing := range map[string]bool{
		"Media": d.Media == nil, "ContentMatch": d.ContentMatch == nil, "Jobs": d.Jobs == nil,
		"Buyers": d.Buyers == nil, "Sellers": d.Sellers == nil, "Catalog": d.Catalog == nil,
	} {
		if missing {
			return fmt.Errorf("social: Deps.%s 必填", name)
		}
	}
	return nil
}

func offlinePortsOf(d OfflineDeps) ports {
	return portsOf(Deps{DB: d.DB, Events: d.Events, Jobs: d.Jobs, NewID: d.NewID, Now: d.Now, Logger: d.Logger})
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
	none := unassembled{}
	p := ports{
		DB: d.DB, Events: d.Events, NewID: d.NewID, Now: d.Now, Logger: d.Logger,
		Parties: preservation.PartyAccounts{Buyers: buyer.AccountLookup(d.DB), Stores: seller.AccountLookup(d.DB)},
		Media:   none, Jobs: none, Buyers: none, Stores: none, StoreBlocks: none, Products: none,
	}
	if d.Media != nil {
		p.Media, p.Fingerprints = d.Media, d.Media
	}
	if d.ContentMatch != nil {
		p.ContentMatch, p.MatchCandidates = d.ContentMatch, d.ContentMatch
	}
	if d.Jobs != nil {
		p.Jobs = d.Jobs
	}
	if d.Buyers != nil {
		p.Buyers = d.Buyers
	}
	if d.Catalog != nil {
		p.Products = catalogProducts{d.Catalog}
	}
	if sellers := d.Sellers; sellers != nil {
		p.Stores, p.StoreBlocks = sellers, sellers
		p.MeasureLinkedAccountIDs, p.AssessRepost = sellers.MeasureLinkedAccountIDs, sellers.AssessRepostInTx
		p.HasOpenMatchReview = func(ctx context.Context, postID uuid.UUID) (bool, error) {
			return sellers.HasOpenMatchReview(ctx, seller.ContentRef{Kind: seller.ContentPost, ID: postID})
		}
		p.StoreAccount = func(ctx context.Context, storeID int64) (int64, error) {
			st, err := sellers.Store(ctx, storeID)
			return st.AccountID, err
		}
	}
	return p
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

var errUnassembled = errors.New("social：這個組裝沒有接上這項依賴")

type unassembled struct{}

func (unassembled) Confirm(context.Context, media.Uploader, string, media.Visibility) (media.ConfirmedAsset, error) {
	return media.ConfirmedAsset{}, errUnassembled
}

func (unassembled) MarkDeleted(context.Context, []uuid.UUID) error { return errUnassembled }

func (unassembled) CopyToSecure(context.Context, media.Uploader, uuid.UUID) (uuid.UUID, error) {
	return uuid.UUID{}, errUnassembled
}

func (unassembled) Enqueue(context.Context, river.JobArgs, *river.InsertOpts) error {
	return errUnassembled
}

func (unassembled) LockActive(context.Context, int64) error { return errUnassembled }

func (unassembled) AccountIDByBuyerID(context.Context, int64) (int64, error) {
	return 0, errUnassembled
}

func (unassembled) Store(context.Context, int64) (seller.Store, error) {
	return seller.Store{}, errUnassembled
}

func (unassembled) StoreBlocksBuyer(context.Context, int64, int64) (bool, error) {
	return false, errUnassembled
}

func (unassembled) VerifyProduct(context.Context, uuid.UUID, int64) error { return errUnassembled }
