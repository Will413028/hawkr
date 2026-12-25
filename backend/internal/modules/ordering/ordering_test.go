package ordering

import (
	"context"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/preservation"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

type stubCalendar struct{}

func (stubCalendar) Load(context.Context) (*bizcalendar.Calendar, error) {
	return &bizcalendar.Calendar{}, nil
}

type recordingWorkspace struct {
	mu     sync.Mutex
	stores []int64
}

func (w *recordingWorkspace) SellerOrdersChanged(_ context.Context, storeID int64) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.stores = append(w.stores, storeID)
	return nil
}

func (w *recordingWorkspace) Stores() []int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]int64(nil), w.stores...)
}

type stubBuyers struct{}

func (stubBuyers) LockActive(context.Context, int64) error { return nil }

func (stubBuyers) AccountIDByBuyerID(_ context.Context, buyerID int64) (int64, error) {
	return buyerID, nil
}

type stubStores struct{}

func (stubStores) LockOpen(context.Context, []int64) error                   { return nil }
func (stubStores) StoreIDsByAccount(context.Context, int64) ([]int64, error) { return nil, nil }
func (stubStores) QuoteStoreShippingFee(context.Context, int64, []seller.ShippingQuoteLine, postaladdr.Address) (seller.ShippingQuote, error) {
	return seller.ShippingQuote{}, nil
}

func (stubStores) Store(context.Context, int64) (seller.Store, error) { return seller.Store{}, nil }

type stubCatalog struct{}

func (stubCatalog) CheckoutSnapshot(context.Context, []uuid.UUID) (map[uuid.UUID]catalog.SkuSnapshot, error) {
	return nil, nil
}
func (stubCatalog) RecordSales(context.Context, string, []catalog.SalesItem) error { return nil }
func (stubCatalog) DeductStock(context.Context, string, []catalog.StockItem) error { return nil }
func (stubCatalog) RestoreStock(context.Context, string, string, []catalog.StockItem) error {
	return nil
}

type stubCart struct{}

func (stubCart) RemovePurchased(context.Context, int64, []cart.Purchased) error { return nil }

type stubCoupon struct{}

func (stubCoupon) Quote(context.Context, coupon.LockInput) (coupon.LockResult, error) {
	return coupon.LockResult{}, nil
}
func (stubCoupon) Lock(context.Context, coupon.LockInput) (coupon.LockResult, error) {
	return coupon.LockResult{}, nil
}
func (stubCoupon) Redeem(context.Context, string) (coupon.RedeemResult, error) {
	return coupon.RedeemResult{}, nil
}
func (stubCoupon) Release(context.Context, string) (coupon.ReleaseResult, error) {
	return coupon.ReleaseResult{}, nil
}

type stubJobs struct{}

func (stubJobs) Enqueue(context.Context, river.JobArgs, *river.InsertOpts) error { return nil }

type stubPayments struct{}

func (stubPayments) RefundClosureByOrderNos(context.Context, []string) ([]payment.OrderRefundClosure, error) {
	return nil, nil
}

func (stubPayments) DisputesByOrderNos(context.Context, []string) ([]payment.OrderDisputes, error) {
	return nil, nil
}

func (stubPayments) CreatePayment(context.Context, int64, []payment.PaymentOrder) (payment.Payment, error) {
	return payment.Payment{}, nil
}
func (stubPayments) CreatePaymentRefund(context.Context, payment.RefundRequest) (payment.PaymentRefund, error) {
	return payment.PaymentRefund{}, nil
}
func (stubPayments) PaymentsByOrderNos(context.Context, []string) ([]payment.OrderPayment, error) {
	return nil, nil
}

func (stubPayments) ReleaseOrderSettlement(context.Context, string) (payment.SettlementRelease, error) {
	return payment.SettlementRelease{}, nil
}
func (stubPayments) RefundsByRequestKeys(context.Context, []string) ([]payment.PaymentRefund, error) {
	return nil, nil
}
func (stubPayments) RefundByID(context.Context, uuid.UUID) (payment.PaymentRefund, error) {
	return payment.PaymentRefund{}, nil
}
func (stubPayments) WaiveRefund(context.Context, adminaudit.Actor, uuid.UUID, string) error {
	return nil
}
func (stubPayments) CloseOrderPayment(context.Context, string) (bool, error) { return true, nil }

func TestNewFailsAtConstructionWithoutRequiredDependencies(t *testing.T) {
	t.Parallel()
	full := func() Deps {
		return Deps{
			DB:        &db.DB{},
			Jobs:      stubJobs{},
			Calendar:  stubCalendar{},
			Buyers:    stubBuyers{},
			Stores:    stubStores{},
			Parties:   preservation.PartyAccounts{Buyers: noAccounts, Stores: noAccounts},
			Catalog:   stubCatalog{},
			Cart:      stubCart{},
			Coupon:    stubCoupon{},
			Payments:  stubPayments{},
			Media:     media.NewFake(),
			Events:    events.NewBus(),
			Workspace: &recordingWorkspace{},
			NewID:     uuid.NewV7,
			Now:       time.Now,
		}
	}
	for name, mutate := range map[string]func(*Deps){
		"DB":        func(d *Deps) { d.DB = nil },
		"Jobs":      func(d *Deps) { d.Jobs = nil },
		"Calendar":  func(d *Deps) { d.Calendar = nil },
		"Buyers":    func(d *Deps) { d.Buyers = nil },
		"Stores":    func(d *Deps) { d.Stores = nil },
		"Parties":   func(d *Deps) { d.Parties = preservation.PartyAccounts{} },
		"Catalog":   func(d *Deps) { d.Catalog = nil },
		"Cart":      func(d *Deps) { d.Cart = nil },
		"Events":    func(d *Deps) { d.Events = nil },
		"Workspace": func(d *Deps) { d.Workspace = nil },
		"Coupon":    func(d *Deps) { d.Coupon = nil },
		"Payments":  func(d *Deps) { d.Payments = nil },
		"Media":     func(d *Deps) { d.Media = nil },
		"NewID":     func(d *Deps) { d.NewID = nil },
		"Now":       func(d *Deps) { d.Now = nil },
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

func noAccounts(context.Context, []int64) (map[int64]int64, error) { return map[int64]int64{}, nil }
