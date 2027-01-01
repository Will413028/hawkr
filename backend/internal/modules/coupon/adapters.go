package coupon

import (
	"context"
	"slices"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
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
	BatchMeta(ctx context.Context, ids []uuid.UUID) ([]buyer.Profile, error)
	LockExisting(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)
	RequireUnrestricted(ctx context.Context, buyerID uuid.UUID) error
}

func (b couponBuyers) RequireUnrestricted(ctx context.Context, buyerID uuid.UUID) error {
	return b.buyers.RequireUnrestricted(ctx, buyerID)
}

func (b couponBuyers) Existing(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(ids))
	for chunk := range slices.Chunk(ids, buyer.MaxBatchSize) {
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

func (b couponBuyers) LockExisting(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(ids))
	for chunk := range slices.Chunk(slices.SortedFunc(slices.Values(ids), uuid.UUID.Compare), buyer.MaxBatchSize) {
		existing, err := b.buyers.LockExisting(ctx, chunk)
		if err != nil {
			return nil, err
		}
		out = append(out, existing...)
	}
	return out, nil
}
