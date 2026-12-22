package app

import (
	"context"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

type couponStores struct{ sellers storeReader }

type storeReader interface {
	StoreFacts(ctx context.Context, storeID int64) (seller.StoreFacts, error)
}

func (s couponStores) StoreFacts(ctx context.Context, storeID int64) (coupon.StoreFact, error) {
	facts, err := s.sellers.StoreFacts(ctx, storeID)
	if err != nil {
		return coupon.StoreFact{}, err
	}
	return coupon.StoreFact{
		StoreID: facts.StoreID, Currency: facts.Currency, Exists: facts.Exists, Closed: facts.Closed,
		FirstExposed: facts.FirstExposed, Suspended: facts.Suspended, PendingDeletion: facts.PendingDeletion,
	}, nil
}

type couponBuyers struct{ buyers buyerReader }

type buyerReader interface {
	BatchMeta(ctx context.Context, ids []int64) ([]buyer.Profile, error)
}

func (b couponBuyers) Existing(ctx context.Context, ids []int64) ([]int64, error) {
	out := make([]int64, 0, len(ids))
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

func newCoupon(d *db.DB, sellers *seller.Module, buyers *buyer.Module, spending coupon.Spending, bus *events.Bus) *coupon.Module {
	stores := couponStores{sellers}
	return coupon.New(coupon.Deps{DB: d, StoreFacts: stores, Spending: spending, Buyers: couponBuyers{buyers}, Events: bus, NewID: uuid.NewV7, Now: time.Now})
}

func subscribeCouponEvents(bus *events.Bus, m *coupon.Module) {
	events.SubscribeNamed(bus, "coupon.buyer_deleted", m.OnBuyerDeleted)
}
