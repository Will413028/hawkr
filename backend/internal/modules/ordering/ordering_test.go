package ordering

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

type stubCalendar struct{}

func (stubCalendar) Load(context.Context) (*bizcalendar.Calendar, error) {
	return &bizcalendar.Calendar{}, nil
}

type stubBuyers struct{}

func (stubBuyers) LockActive(context.Context, int64) error { return nil }

type stubStores struct{}

func (stubStores) StoreIDsByAccount(context.Context, int64) ([]int64, error) { return nil, nil }
func (stubStores) QuoteStoreShippingFee(context.Context, int64, []seller.ShippingQuoteLine, postaladdr.Address) (seller.ShippingQuote, error) {
	return seller.ShippingQuote{}, nil
}

type stubCatalog struct{}

func (stubCatalog) CheckoutSnapshot(context.Context, []uuid.UUID) (map[uuid.UUID]catalog.SkuSnapshot, error) {
	return nil, nil
}
func (stubCatalog) DeductStock(context.Context, string, []catalog.StockItem) error { return nil }

type stubCart struct{}

func (stubCart) RemovePurchased(context.Context, int64, []cart.Purchased) error { return nil }

type stubCoupon struct{}

func (stubCoupon) Quote(context.Context, coupon.LockInput) (coupon.LockResult, error) {
	return coupon.LockResult{}, nil
}
func (stubCoupon) Lock(context.Context, coupon.LockInput) (coupon.LockResult, error) {
	return coupon.LockResult{}, nil
}

func TestNewFailsAtConstructionWithoutRequiredDependencies(t *testing.T) {
	t.Parallel()
	full := func() Deps {
		return Deps{
			DB:       &db.DB{},
			Calendar: stubCalendar{},
			Buyers:   stubBuyers{},
			Stores:   stubStores{},
			Catalog:  stubCatalog{},
			Cart:     stubCart{},
			Coupon:   stubCoupon{},
			NewID:    uuid.NewV7,
			Now:      time.Now,
		}
	}
	for name, mutate := range map[string]func(*Deps){
		"DB":       func(d *Deps) { d.DB = nil },
		"Calendar": func(d *Deps) { d.Calendar = nil },
		"Buyers":   func(d *Deps) { d.Buyers = nil },
		"Stores":   func(d *Deps) { d.Stores = nil },
		"Catalog":  func(d *Deps) { d.Catalog = nil },
		"Cart":     func(d *Deps) { d.Cart = nil },
		"Coupon":   func(d *Deps) { d.Coupon = nil },
		"NewID":    func(d *Deps) { d.NewID = nil },
		"Now":      func(d *Deps) { d.Now = nil },
	} {
		d := full()
		mutate(&d)
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("缺 %s 時 New 要在建構時 panic", name)
				}
			}()
			New(d)
		}()
	}
	if New(full()) == nil {
		t.Fatal("依賴齊全時 New 要成功")
	}
}
