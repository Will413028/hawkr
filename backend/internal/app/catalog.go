package app

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func newCatalogWithContentMatch(d *db.DB, bus *events.Bus, med interface {
	catalog.Media
	catalog.FingerprintReader
}, buyers *buyer.Module, jc jobs.Enqueuer, lookup catalogSeller, matcher interface {
	catalog.ContentMatcher
	catalog.MatchCandidates
}, now func() time.Time, storeAccount func(context.Context, int64) (int64, error), lockStore func(context.Context, int64) error) *catalog.Module {
	return catalog.New(catalog.Deps{
		Parties: accountParties(d),
		DB:      d, Events: bus, NewID: uuid.NewV7, Now: now, Media: med, Fingerprints: med, Jobs: jc,
		ContentMatch: matcher, MatchCandidates: matcher, MeasureLinkedAccountIDs: lookup.linkedAccountIDs, Restock: catalogRestock{buyer: buyers},
		HasActiveMeasure: lookup.hasActive, HasOpenMatchReview: lookup.hasOpenReview, ShippingFeeConfigured: lookup.shippingFeeConfigured, ShippingProfileInStore: lookup.shippingProfileInStore, AssessRepost: lookup.assessRepost, StoreCurrency: lookup.storeCurrency,
		StoreAccount: storeAccount, LockStoreNotRetired: lockStore, RecordMissingEvidence: lookup.recordMissingEvidence,
	})
}

type catalogSeller interface {
	hasActive(context.Context, uuid.UUID) (bool, error)
	hasOpenReview(context.Context, uuid.UUID) (bool, error)
	shippingFeeConfigured(context.Context, int64) (bool, error)
	shippingProfileInStore(context.Context, int64, int64) (bool, error)
	assessRepost(context.Context, seller.AssessRepostInput) (seller.AssessRepostResult, error)
	linkedAccountIDs(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error)
	storeCurrency(context.Context, int64) (string, error)
	recordMissingEvidence(context.Context, uuid.UUID, []uuid.UUID) error
}

type sellerMeasureLookup struct{ module *seller.Module }

func (l *sellerMeasureLookup) bind(module *seller.Module) { l.module = module }

func (l *sellerMeasureLookup) hasActive(ctx context.Context, productID uuid.UUID) (bool, error) {
	if l.module == nil {
		return false, errors.New("catalog: seller measure lookup is not bound")
	}
	measureID, err := l.module.ActiveTakedownOfContent(ctx, seller.ContentRef{Kind: seller.ContentProduct, ID: productID})
	return measureID != nil, err
}

func (l *sellerMeasureLookup) hasOpenReview(ctx context.Context, productID uuid.UUID) (bool, error) {
	if l.module == nil {
		return false, errors.New("catalog: seller match review lookup is not bound")
	}
	return l.module.HasOpenMatchReview(ctx, seller.ContentRef{Kind: seller.ContentProduct, ID: productID})
}

func (l *sellerMeasureLookup) shippingFeeConfigured(ctx context.Context, storeID int64) (bool, error) {
	if l.module == nil {
		return false, errors.New("catalog: seller shipping fee lookup is not bound")
	}
	return l.module.ShippingFeeConfigured(ctx, storeID)
}

func (l *sellerMeasureLookup) shippingProfileInStore(ctx context.Context, storeID, profileID int64) (bool, error) {
	if l.module == nil {
		return false, errors.New("catalog: seller shipping profile lookup is not bound")
	}
	return l.module.ShippingProfileInStore(ctx, storeID, profileID)
}

func (l *sellerMeasureLookup) assessRepost(ctx context.Context, in seller.AssessRepostInput) (seller.AssessRepostResult, error) {
	if l.module == nil {
		return seller.AssessRepostResult{}, errors.New("catalog: seller repost assessment is not bound")
	}
	return l.module.AssessRepostInTx(ctx, in)
}

func (l *sellerMeasureLookup) storeCurrency(ctx context.Context, storeID int64) (string, error) {
	if l.module == nil {
		return "", errors.New("catalog: seller store currency lookup is not bound")
	}
	return l.module.StoreCurrency(ctx, storeID)
}

func (l *sellerMeasureLookup) recordMissingEvidence(ctx context.Context, orderID uuid.UUID, productIDs []uuid.UUID) error {
	if l.module == nil {
		return errors.New("catalog: seller missing evidence record is not bound")
	}
	return l.module.RecordAuthorityOrderMissingEvidence(ctx, orderID, productIDs)
}

func (l *sellerMeasureLookup) linkedAccountIDs(ctx context.Context, q db.DBTX, measureID uuid.UUID, accountID int64) ([]int64, error) {
	if l.module == nil {
		return nil, errors.New("catalog: seller identity lookup is not bound")
	}
	return l.module.MeasureLinkedAccountIDs(ctx, q, measureID, accountID)
}

type sellerStoreAccountLookup struct{ module *seller.Module }

func (l *sellerStoreAccountLookup) bind(module *seller.Module) { l.module = module }

func (l *sellerStoreAccountLookup) accountID(ctx context.Context, storeID int64) (int64, error) {
	if l.module == nil {
		return 0, errors.New("catalog: seller store account lookup is not bound")
	}
	store, err := l.module.Store(ctx, storeID)
	if err != nil {
		return 0, err
	}
	return store.AccountID, nil
}

func (l *sellerStoreAccountLookup) lockNotRetired(ctx context.Context, storeID int64) error {
	if l.module == nil {
		return errors.New("catalog: seller store guard is not bound")
	}
	return l.module.LockNotRetired(ctx, storeID)
}

type restockBuyers interface {
	FanOut(ctx context.Context, input buyer.FanOutInput) (int, bool, error)
	PurgeRestockSKUs(ctx context.Context, skuIDs []uuid.UUID, release func(context.Context, []int64) ([]int64, error)) error
	RestockSubscribedSKUs(ctx context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error)
}

var errNoRestockProgress = errors.New("補貨通知這一批沒有進展")

type catalogRestock struct{ buyer restockBuyers }

func (r catalogRestock) NotifyRestocked(ctx context.Context, sku catalog.RestockedSKU) error {
	for {
		notified, more, err := r.buyer.FanOut(ctx, buyer.FanOutInput{
			ProductID: sku.ProductID, SKUID: sku.SKUID, Limit: buyer.MaxBatchSize,
			ProductName: sku.Name, ImageKey: sku.ImageKey, OccurredAt: sku.OccurredAt,
		})
		if err != nil || !more {
			return err
		}
		if notified == 0 {
			return errNoRestockProgress
		}
	}
}

func (r catalogRestock) PurgeSKUSubscriptions(ctx context.Context, skuIDs []uuid.UUID, release func(context.Context, []int64) ([]int64, error)) error {
	return r.buyer.PurgeRestockSKUs(ctx, skuIDs, release)
}

func (r catalogRestock) SubscribedSKUs(ctx context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error) {
	return r.buyer.RestockSubscribedSKUs(ctx, after, limit)
}

func subscribeCatalogFavorites(bus *events.Bus, module *catalog.Module) {
	events.Subscribe(bus, func(ctx context.Context, e buyer.FavoriteAdded) error {
		err := module.AddFavorite(ctx, e.ProductID)
		if errors.Is(err, catalog.ErrProductNotFound) {
			return apperr.NotFound("找不到商品")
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
