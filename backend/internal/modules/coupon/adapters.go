package coupon

import (
	"context"
	"slices"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type couponStores struct{ sellers storeReader }

type storeReader interface {
	StoreFacts(ctx context.Context, storeID uuid.UUID) (seller.StoreFacts, error)
}

func (s couponStores) StoreFacts(ctx context.Context, storeID uuid.UUID) (StoreFact, error) {
	facts, err := s.sellers.StoreFacts(ctx, storeID)
	if err != nil {
		return StoreFact{}, err
	}
	return StoreFact{
		StoreID: facts.StoreID, Currency: facts.Currency, Exists: facts.Exists, Closed: facts.Closed,
		FirstExposed: facts.FirstExposed, Suspended: facts.Suspended, Closing: facts.Closing,
	}, nil
}

type couponBuyers struct{ buyers buyerReader }

type buyerReader interface {
	BatchMeta(ctx context.Context, buyerIDs []ids.BuyerID) ([]buyer.Profile, error)
	LockExisting(ctx context.Context, buyerIDs []ids.BuyerID) ([]ids.BuyerID, error)
	RequireUnrestricted(ctx context.Context, buyerID ids.BuyerID) error
}

func (b couponBuyers) RequireUnrestricted(ctx context.Context, buyerID ids.BuyerID) error {
	return b.buyers.RequireUnrestricted(ctx, buyerID)
}

func (b couponBuyers) Existing(ctx context.Context, buyerIDs []ids.BuyerID) ([]ids.BuyerID, error) {
	out := make([]ids.BuyerID, 0, len(buyerIDs))
	for chunk := range slices.Chunk(buyerIDs, buyer.MaxBatchSize) {
		ps, err := b.buyers.BatchMeta(ctx, chunk)
		if err != nil {
			return nil, err
		}
		for _, p := range ps {
			out = append(out, p.BuyerID)
		}
	}
	return out, nil
}

func (b couponBuyers) LockExisting(ctx context.Context, buyerIDs []ids.BuyerID) ([]ids.BuyerID, error) {
	out := make([]ids.BuyerID, 0, len(buyerIDs))
	for chunk := range slices.Chunk(slices.SortedFunc(slices.Values(buyerIDs), ids.BuyerID.Compare), buyer.MaxBatchSize) {
		existing, err := b.buyers.LockExisting(ctx, chunk)
		if err != nil {
			return nil, err
		}
		out = append(out, existing...)
	}
	return out, nil
}
