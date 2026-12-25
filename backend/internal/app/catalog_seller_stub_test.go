//go:build integration

package app

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type noCatalogSeller struct{}

func (noCatalogSeller) hasActive(context.Context, uuid.UUID) (bool, error)         { return false, nil }
func (noCatalogSeller) hasOpenReview(context.Context, uuid.UUID) (bool, error)     { return false, nil }
func (noCatalogSeller) shippingFeeConfigured(context.Context, int64) (bool, error) { return true, nil }
func (noCatalogSeller) shippingProfileInStore(context.Context, int64, int64) (bool, error) {
	return true, nil
}
func (noCatalogSeller) assessRepost(context.Context, seller.AssessRepostInput) (seller.AssessRepostResult, error) {
	return seller.AssessRepostResult{}, errors.New("app test: seller repost assessment is not wired")
}
func (noCatalogSeller) linkedAccountIDs(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error) {
	return nil, errors.New("app test: seller identity lookup is not wired")
}

func (noCatalogSeller) recordMissingEvidence(context.Context, uuid.UUID, []uuid.UUID) error {
	return nil
}

func (noCatalogSeller) storeCurrency(context.Context, int64) (string, error) { return "TWD", nil }

type noCatalogMatcher struct{}

func (noCatalogMatcher) Register(context.Context, db.DBTX, contentmatch.Registration) error {
	return nil
}

func (noCatalogMatcher) Candidates(context.Context, db.DBTX, time.Time, int64, contentkind.Kind) ([]contentmatch.Candidate, error) {
	return nil, nil
}

func noLockStore(context.Context, int64) error { return nil }

func noStoreAccount(context.Context, int64) (int64, error) { return 0, nil }

func withScreenStubs(d catalog.Ports) catalog.Ports {
	if fr, ok := d.Media.(catalog.FingerprintReader); ok && d.Fingerprints == nil {
		d.Fingerprints = fr
	}
	if d.MatchCandidates == nil {
		d.MatchCandidates = noCatalogMatcher{}
	}
	if d.StoreAccount == nil {
		d.StoreAccount = func(_ context.Context, storeID int64) (int64, error) { return storeID, nil }
	}
	if d.LockStoreNotRetired == nil {
		d.LockStoreNotRetired = func(context.Context, int64) error { return nil }
	}
	if d.StoreAccount == nil {
		d.StoreAccount = noStoreAccount
	}
	if d.ShippingProfileInStore == nil {
		d.ShippingProfileInStore = func(context.Context, int64, int64) (bool, error) { return true, nil }
	}
	if d.StoreCurrency == nil {
		d.StoreCurrency = noCatalogSeller{}.storeCurrency
	}
	if d.AssessRepost == nil {
		d.AssessRepost = noCatalogSeller{}.assessRepost
	}
	return d
}

func newCatalogWithFakes(d *db.DB, bus *events.Bus, med interface {
	catalog.Media
	catalog.FingerprintReader
}, buyers *buyer.Module, sellers *seller.Module, queue jobs.Enqueuer, matcher *contentmatch.Module, now func() time.Time) *catalog.Module {
	return catalog.NewWithPorts(catalogPorts(d, bus, med, buyers, sellers, queue, matcher, now))
}

func catalogPorts(d *db.DB, bus *events.Bus, med interface {
	catalog.Media
	catalog.FingerprintReader
}, buyers *buyer.Module, sellers *seller.Module, queue jobs.Enqueuer, matcher *contentmatch.Module, now func() time.Time) catalog.Ports {
	p := catalog.PortsOf(catalog.Deps{DB: d, Events: bus, Buyer: buyers, Seller: sellers, ContentMatch: matcher, NewID: uuid.NewV7, Now: now})
	p.Media, p.Fingerprints, p.Jobs = med, med, queue
	return p
}

func newCatalogWithoutSeller(d *db.DB, bus *events.Bus, med interface {
	catalog.Media
	catalog.FingerprintReader
}, buyers *buyer.Module, queue jobs.Enqueuer, now func() time.Time) *catalog.Module {
	p := catalogPorts(d, bus, med, buyers, nil, queue, nil, now)
	none := noCatalogSeller{}
	p.HasActiveMeasure, p.HasOpenMatchReview, p.ShippingFeeConfigured = none.hasActive, none.hasOpenReview, none.shippingFeeConfigured
	p.ShippingProfileInStore, p.AssessRepost, p.MeasureLinkedAccountIDs = none.shippingProfileInStore, none.assessRepost, none.linkedAccountIDs
	p.RecordMissingEvidence, p.StoreCurrency = none.recordMissingEvidence, none.storeCurrency
	p.ContentMatch, p.MatchCandidates = noCatalogMatcher{}, noCatalogMatcher{}
	p.StoreAccount, p.LockStoreNotRetired = noStoreAccount, noLockStore
	return catalog.NewWithPorts(p)
}

func orderingWithFakes(p ordering.Ports) *ordering.Module {
	p.NewID, p.Now = uuid.NewV7, time.Now
	return ordering.NewWithPorts(p)
}

func reviewWithFakes(d *db.DB, bus *events.Bus, queue jobs.Enqueuer, buyers *buyer.Module, sellers *seller.Module, cat *catalog.Module, med review.Media, orders review.OrderReader, log *slog.Logger) *review.Module {
	p := review.PortsOf(review.Deps{DB: d, Events: bus, Buyers: buyers, Stores: sellers, Catalog: cat, NewID: uuid.NewV7, Now: time.Now, Logger: log})
	p.Jobs, p.Media, p.Orders = queue, med, review.OrdersFrom(orders)
	return review.NewWithPorts(p)
}

func socialWithFakes(d *db.DB, bus *events.Bus, queue jobs.Enqueuer, buyers *buyer.Module, sellers *seller.Module, med social.Media, fingerprints social.FingerprintReader, cat *catalog.Module, log *slog.Logger) *social.Module {
	matcher := contentmatch.New(d, time.Now, uuid.NewV7)
	p := social.PortsOf(social.Deps{DB: d, Events: bus, Buyers: buyers, Sellers: sellers, Catalog: cat, ContentMatch: matcher, NewID: uuid.NewV7, Now: time.Now, Logger: log})
	p.Jobs, p.Media, p.Fingerprints = queue, med, fingerprints
	return social.NewWithPorts(p)
}

func imWithFakes(d *db.DB, bus *events.Bus, queue jobs.Enqueuer, buyers im.Buyers, sellers im.Stores, med im.Media, orders im.Orders, log *slog.Logger) *im.Module {
	p := im.PortsOf(im.Deps{DB: d, Events: bus, NewID: uuid.NewV7, Now: time.Now, Logger: log})
	p.Jobs, p.Buyers, p.Stores, p.Media, p.Orders = queue, buyers, sellers, med, orders
	return im.NewWithPorts(p)
}

func crmWithFakes(d *db.DB, queue jobs.Enqueuer, buyers *buyer.Module, sellers *seller.Module, log *slog.Logger) *crm.Module {
	p := crm.PortsOf(crm.Deps{DB: d, Buyers: buyers, Stores: sellers, NewID: uuid.NewV7, Now: time.Now, Logger: log})
	p.Jobs = queue
	return crm.NewWithPorts(p)
}
