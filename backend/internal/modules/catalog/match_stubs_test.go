package catalog

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/preservation"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/evidence"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type noCandidates struct{}

func (noCandidates) Candidates(context.Context, db.DBTX, time.Time, int64, contentkind.Kind) ([]contentmatch.Candidate, error) {
	return nil, nil
}

func withMatchStubs(d ports) ports {
	if d.StoreAccounts == nil {
		d.StoreAccounts = unitParties().Stores
	}
	if fr, ok := d.Media.(evidence.FingerprintReader); ok && d.Fingerprints == nil {
		d.Fingerprints = fr
	}
	if d.MatchCandidates == nil {
		d.MatchCandidates = noCandidates{}
	}
	if d.ShippingProfileInStore == nil {
		d.ShippingProfileInStore = func(context.Context, int64, int64) (bool, error) { return true, nil }
	}
	if d.StoreCurrency == nil {
		d.StoreCurrency = func(context.Context, int64) (string, error) { return "TWD", nil }
	}
	if d.LockStoreNotRetired == nil {
		d.LockStoreNotRetired = func(context.Context, int64) error { return nil }
	}
	if d.StoreAccount == nil {
		d.StoreAccount = func(context.Context, int64) (int64, error) { return 0, nil }
	}
	return d
}

func unitParties() preservation.PartyAccounts {
	none := func(context.Context, []int64) (map[int64]int64, error) { return nil, nil }
	return preservation.PartyAccounts{Buyers: none, Stores: none}
}
