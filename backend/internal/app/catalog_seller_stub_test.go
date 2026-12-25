//go:build integration

package app

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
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

func withScreenStubs(d catalog.Deps) catalog.Deps {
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
