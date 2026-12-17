package app

import (
	"context"
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type fakeStoreReader struct {
	facts seller.StoreFacts
	err   error
	reads int
}

func (f *fakeStoreReader) StoreFacts(context.Context, int64) (seller.StoreFacts, error) {
	f.reads++
	return f.facts, f.err
}

func TestCouponStoreFactsComposesSellerStateAndSuspension(t *testing.T) {
	for name, test := range map[string]struct {
		reader  fakeStoreReader
		want    coupon.StoreFact
		wantErr bool
	}{
		"missing": {reader: fakeStoreReader{facts: seller.StoreFacts{StoreID: 1}}, want: coupon.StoreFact{StoreID: 1}},
		"currency carried": {
			reader: fakeStoreReader{facts: seller.StoreFacts{StoreID: 1, Currency: "TWD", Exists: true, FirstExposed: true}},
			want:   coupon.StoreFact{StoreID: 1, Currency: "TWD", Exists: true, FirstExposed: true},
		},
		"never public": {
			reader: fakeStoreReader{facts: seller.StoreFacts{StoreID: 1, Exists: true}},
			want:   coupon.StoreFact{StoreID: 1, Exists: true},
		},
		"public and suspended": {
			reader: fakeStoreReader{facts: seller.StoreFacts{StoreID: 1, Exists: true, FirstExposed: true, Suspended: true}},
			want:   coupon.StoreFact{StoreID: 1, Exists: true, FirstExposed: true, Suspended: true},
		},
		"pending deletion": {
			reader: fakeStoreReader{facts: seller.StoreFacts{StoreID: 1, Exists: true, FirstExposed: true, PendingDeletion: true}},
			want:   coupon.StoreFact{StoreID: 1, Exists: true, FirstExposed: true, PendingDeletion: true},
		},
		"closed public": {
			reader: fakeStoreReader{facts: seller.StoreFacts{StoreID: 1, Exists: true, Closed: true, FirstExposed: true}},
			want:   coupon.StoreFact{StoreID: 1, Exists: true, Closed: true, FirstExposed: true},
		},
		"read failure": {reader: fakeStoreReader{err: errors.New("seller down")}, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			reader := test.reader
			got, err := couponStores{sellers: &reader}.StoreFacts(context.Background(), 1)
			if (err != nil) != test.wantErr || got != test.want || reader.reads != 1 {
				t.Fatalf("facts=%+v err=%v reads=%d, want %+v err=%v reads=1", got, err, reader.reads, test.want, test.wantErr)
			}
		})
	}
}
