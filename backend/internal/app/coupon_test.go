package app

import (
	"context"
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type fakeStoreReader struct {
	store seller.Store
	state seller.StoreState
	err   error
}

func (f fakeStoreReader) Store(context.Context, int64) (seller.Store, error) { return f.store, f.err }

func (f fakeStoreReader) StoreState(context.Context, int64) (seller.StoreState, error) {
	return f.state, f.err
}

// 停權的店家回 true、沒有生效中停權的回 false；讀不到店家原樣回錯誤，不當成沒有停權（BD28）。
func TestCouponStoresReportsSuspensionAndFailsClosed(t *testing.T) {
	open := seller.Store{Sanctions: seller.NoSanctions()}
	suspended := seller.Store{Sanctions: seller.SanctionedBy(seller.EffectiveMeasure{})}
	for name, c := range map[string]struct {
		reader  fakeStoreReader
		want    bool
		wantErr bool
	}{
		"not suspended": {reader: fakeStoreReader{store: open}},
		"suspended":     {reader: fakeStoreReader{store: suspended}, want: true},
		"not derived":   {reader: fakeStoreReader{store: seller.Store{}}, want: true},
		"read failure":  {reader: fakeStoreReader{err: errors.New("seller down")}, wantErr: true},
	} {
		got, err := couponStores{c.reader}.StoreSuspended(context.Background(), 1)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("%s：suspended=%v err=%v，預期 %v、錯誤=%v", name, got, err, c.want, c.wantErr)
		}
	}
}

func TestCouponStoreStateUsesSellerPublicCardExposure(t *testing.T) {
	for name, test := range map[string]struct {
		reader fakeStoreReader
		want   coupon.StoreState
	}{
		"not found":          {},
		"never public":       {reader: fakeStoreReader{state: seller.StoreState{StoreID: 1, Exists: true}}, want: coupon.StoreState{StoreID: 1, Exists: true}},
		"public card":        {reader: fakeStoreReader{state: seller.StoreState{StoreID: 1, Exists: true, FirstExposed: true, HasPublicCard: true}}, want: coupon.StoreState{StoreID: 1, Exists: true, FirstExposed: true, HasPublicCard: true}},
		"closed public card": {reader: fakeStoreReader{state: seller.StoreState{StoreID: 1, Exists: true, Closed: true, FirstExposed: true, HasPublicCard: true}}, want: coupon.StoreState{StoreID: 1, Exists: true, Closed: true, FirstExposed: true, HasPublicCard: true}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := couponStores{test.reader}.StoreState(context.Background(), 1)
			if err != nil || got != test.want {
				t.Fatalf("StoreState=%+v err=%v，預期 %+v", got, err, test.want)
			}
		})
	}
}
