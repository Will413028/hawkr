package coupon

import (
	"context"
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeStoreReader struct {
	facts seller.StoreFacts
	err   error
	reads int
}

func (f *fakeStoreReader) StoreFacts(context.Context, ids.StoreID) (seller.StoreFacts, error) {
	f.reads++
	return f.facts, f.err
}

func TestCouponStoreFactsComposesSellerStateAndSuspension(t *testing.T) {
	for name, test := range map[string]struct {
		reader  fakeStoreReader
		want    StoreFact
		wantErr bool
	}{
		"missing": {reader: fakeStoreReader{facts: seller.StoreFacts{StoreID: idfixture.Store(1)}}, want: StoreFact{StoreID: idfixture.Store(1)}},
		"currency carried": {
			reader: fakeStoreReader{facts: seller.StoreFacts{StoreID: idfixture.Store(1), Currency: "TWD", Exists: true, FirstExposed: true}},
			want:   StoreFact{StoreID: idfixture.Store(1), Currency: "TWD", Exists: true, FirstExposed: true},
		},
		"never public": {
			reader: fakeStoreReader{facts: seller.StoreFacts{StoreID: idfixture.Store(1), Exists: true}},
			want:   StoreFact{StoreID: idfixture.Store(1), Exists: true},
		},
		"public and suspended": {
			reader: fakeStoreReader{facts: seller.StoreFacts{StoreID: idfixture.Store(1), Exists: true, FirstExposed: true, Suspended: true}},
			want:   StoreFact{StoreID: idfixture.Store(1), Exists: true, FirstExposed: true, Suspended: true},
		},
		"pending deletion": {
			reader: fakeStoreReader{facts: seller.StoreFacts{StoreID: idfixture.Store(1), Exists: true, FirstExposed: true, Closing: true}},
			want:   StoreFact{StoreID: idfixture.Store(1), Exists: true, FirstExposed: true, Closing: true},
		},
		"closed public": {
			reader: fakeStoreReader{facts: seller.StoreFacts{StoreID: idfixture.Store(1), Exists: true, Closed: true, FirstExposed: true}},
			want:   StoreFact{StoreID: idfixture.Store(1), Exists: true, Closed: true, FirstExposed: true},
		},
		"read failure": {reader: fakeStoreReader{err: errors.New("seller down")}, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			reader := test.reader
			got, err := couponStores{sellers: &reader}.StoreFacts(context.Background(), idfixture.Store(1))
			if (err != nil) != test.wantErr || got != test.want || reader.reads != 1 {
				t.Fatalf("facts=%+v err=%v reads=%d, want %+v err=%v reads=1", got, err, reader.reads, test.want, test.wantErr)
			}
		})
	}
}
