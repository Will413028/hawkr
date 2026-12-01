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
	Store(ctx context.Context, storeID int64) (seller.Store, error)
	StoresWithExposure(ctx context.Context, storeIDs []int64) ([]seller.StoreExposure, error)
}

func (s couponStores) StoreSuspended(ctx context.Context, storeID int64) (bool, error) {
	st, err := s.sellers.Store(ctx, storeID)
	if err != nil {
		return false, err
	}
	return st.Suspended(), nil
}

// StoreState 是 coupon 的 StoreDirectory port 的 adapter：店家不存在（NotFound）回 Exists=false，其他讀取失敗原樣回錯誤；停權不看。
func (s couponStores) StoreState(ctx context.Context, storeID int64) (coupon.StoreState, error) {
	stores, err := s.sellers.StoresWithExposure(ctx, []int64{storeID})
	if err != nil {
		return coupon.StoreState{}, err
	}
	if len(stores) == 0 {
		return coupon.StoreState{}, nil
	}
	st := stores[0]
	return coupon.StoreState{Exists: true, Closed: st.Store.Status == seller.Closed, HasPublicCard: st.HasPublicCard}, nil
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

func newCoupon(d *db.DB, sellers *seller.Module, buyers *buyer.Module, bus *events.Bus) *coupon.Module {
	stores := couponStores{sellers}
	return coupon.New(coupon.Deps{DB: d, Stores: stores, Buyers: couponBuyers{buyers}, StoreDirectory: stores, Events: bus, NewID: uuid.NewV7, Now: time.Now})
}

func subscribeCouponEvents(bus *events.Bus, m *coupon.Module) {
	events.SubscribeNamed(bus, "coupon.buyer_deleted", m.OnBuyerDeleted)
}
