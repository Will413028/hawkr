package catalog

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/evidence"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
)

type noMatches struct{}

func (noMatches) Register(context.Context, contentmatch.Registration) error { return nil }

func (noMatches) RegisterViolating(context.Context, contentmatch.ViolatingImages) (int, error) {
	return 0, nil
}

func (noMatches) AlignContentSamples(context.Context, uuid.UUID, contentkind.Kind, uuid.UUID, []pdq.Hash, []contentkind.Kind) (contentmatch.SampleAlignment, error) {
	return contentmatch.SampleAlignment{}, nil
}

func (noMatches) Match(context.Context, contentmatch.Content, ids.MeasureID, ...ids.BankEntryID) (contentmatch.MatchHit, bool, error) {
	return contentmatch.MatchHit{}, false, nil
}

func (noMatches) MatchesHigh(context.Context, contentmatch.Content) (bool, error) {
	return false, nil
}

func withMatchStubs(d ports) ports {
	if d.StoreAccounts == nil {
		d.StoreAccounts = unitParties().Stores
	}
	if fr, ok := d.Media.(evidence.FingerprintReader); ok && d.Fingerprints == nil {
		d.Fingerprints = fr
	}
	if d.ContentMatch == nil {
		d.ContentMatch = noMatches{}
	}
	if d.StoreIDsByAccount == nil {
		d.StoreIDsByAccount = func(context.Context, ids.AccountID) ([]ids.StoreID, error) { return nil, nil }
	}
	if d.ShippingProfileInStore == nil {
		d.ShippingProfileInStore = func(context.Context, ids.StoreID, ids.ShippingProfileID) (bool, error) { return true, nil }
	}
	if d.StoreCurrency == nil {
		d.StoreCurrency = func(context.Context, ids.StoreID) (string, error) { return "TWD", nil }
	}
	if d.RequireStoreNotRetired == nil {
		d.RequireStoreNotRetired = func(context.Context, ids.StoreID) error { return nil }
	}
	if d.StoreAccount == nil {
		d.StoreAccount = func(context.Context, ids.StoreID) (ids.AccountID, error) { return ids.AccountID{}, nil }
	}
	return d
}

func unitParties() retention.PartyAccounts {
	none := func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) { return nil, nil }
	buyers := func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) { return nil, nil }
	return retention.PartyAccounts{Buyers: buyers, Stores: none}
}
