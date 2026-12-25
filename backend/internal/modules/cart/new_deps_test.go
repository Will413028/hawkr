package cart

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

type stubCatalog struct{}

func (stubCatalog) SkuCartInfo(context.Context, []uuid.UUID) (map[uuid.UUID]catalog.SkuSnapshot, error) {
	return nil, nil
}

type stubStores struct{}

func (stubStores) StoreIDsByAccount(context.Context, int64) ([]int64, error) { return nil, nil }

func (stubStores) QuoteStoreShippingFee(context.Context, int64, []seller.ShippingQuoteLine, postaladdr.Address) (seller.ShippingQuote, error) {
	return seller.ShippingQuote{}, nil
}

type stubBuyers struct{}

func (stubBuyers) DefaultAddress(context.Context, int64) (buyer.Address, bool, error) {
	return buyer.Address{}, false, nil
}

func (stubBuyers) AccountIDByBuyerID(context.Context, int64) (int64, error) { return 1, nil }

func (stubBuyers) LockNotClosed(context.Context, int64) error { return nil }

type stubJobs struct{}

func (stubJobs) Enqueue(context.Context, river.JobArgs, *river.InsertOpts) error { return nil }

func TestNewFailsAtConstructionWithoutRequiredDependencies(t *testing.T) {
	full := func() ports {
		return ports{DB: &db.DB{}, Catalog: stubCatalog{}, Stores: stubStores{}, Buyers: stubBuyers{}, Jobs: stubJobs{}, Now: time.Now, BuyerAccounts: unitParties().Buyers}
	}
	for name, mutate := range map[string]func(*ports){
		"DB":      func(d *ports) { d.DB = nil },
		"Catalog": func(d *ports) { d.Catalog = nil },
		"Stores":  func(d *ports) { d.Stores = nil },
		"Buyers":  func(d *ports) { d.Buyers = nil },
		"Jobs":    func(d *ports) { d.Jobs = nil },
		"Now":     func(d *ports) { d.Now = nil },
	} {
		d := full()
		mutate(&d)
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("缺 %s 時 New 要在建構時 panic，不能等到第一次讀購物車", name)
				}
			}()
			newModule(d)
		}()
	}
	if newModule(full()) == nil {
		t.Fatal("依賴齊全時 New 要成功")
	}
}

func unitParties() preservation.PartyAccounts {
	none := func(context.Context, []int64) (map[int64]int64, error) { return nil, nil }
	return preservation.PartyAccounts{Buyers: none, Stores: none}
}

func TestUnbuiltDependenciesStayNil(t *testing.T) {
	t.Parallel()
	p := portsOf(Deps{})
	if p.Catalog != nil {
		t.Errorf("Catalog = %#v，預期 nil", p.Catalog)
	}
	if p.Stores != nil {
		t.Errorf("Stores = %#v，預期 nil", p.Stores)
	}
	if p.Buyers != nil {
		t.Errorf("Buyers = %#v，預期 nil", p.Buyers)
	}
	if p.Jobs != nil {
		t.Errorf("Jobs = %#v，預期 nil", p.Jobs)
	}
}
