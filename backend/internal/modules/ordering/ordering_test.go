package ordering

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	platformretention "github.com/Will413028/hawkr/backend/internal/platform/retention"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type stubCalendar struct{}

func (stubCalendar) Load(context.Context) (*bizcalendar.Calendar, error) {
	return &bizcalendar.Calendar{}, nil
}

type stubBuyers struct{}

func (stubBuyers) LockActive(context.Context, ids.BuyerID) error { return nil }

func (stubBuyers) RequireUnrestricted(context.Context, ids.BuyerID) error { return nil }

func (stubBuyers) AccountIDByBuyerID(_ context.Context, buyerID ids.BuyerID) (ids.AccountID, error) {
	return idfixture.Account(idfixture.Number(buyerID.UUID())), nil
}

type stubStores struct{}

func (stubStores) LockOpen(context.Context, []ids.StoreID) error { return nil }
func (stubStores) StoreIDsByAccount(context.Context, ids.AccountID) ([]ids.StoreID, error) {
	return nil, nil
}
func (stubStores) QuoteStoreShippingFee(context.Context, ids.StoreID, []shipping.ShippingQuoteLine, postaladdr.Address) (shipping.ShippingQuote, error) {
	return shipping.ShippingQuote{}, nil
}

func (stubStores) Store(context.Context, ids.StoreID) (seller.Store, error) {
	return seller.Store{}, nil
}

type stubCatalog struct{}

func (stubCatalog) CheckoutSnapshot(context.Context, []ids.SkuID) (map[ids.SkuID]catalog.SkuSnapshot, error) {
	return nil, nil
}
func (stubCatalog) RecordSales(context.Context, string, []catalog.SalesItem) error { return nil }
func (stubCatalog) DeductStock(context.Context, string, []catalog.StockItem) error { return nil }
func (stubCatalog) RestoreStock(context.Context, string, string, []catalog.StockItem) error {
	return nil
}

type stubCart struct{}

func (stubCart) RemovePurchased(context.Context, ids.BuyerID, []cart.Purchased) error { return nil }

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

func (stubPayments) CreatePayment(context.Context, ids.BuyerID, []payment.PaymentOrder) (payment.Payment, error) {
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
func (stubPayments) RefundByID(context.Context, ids.RefundID) (payment.PaymentRefund, error) {
	return payment.PaymentRefund{}, nil
}
func (stubPayments) WaiveRefund(context.Context, adminaudit.Actor, ids.RefundID, string) error {
	return nil
}
func (stubPayments) CloseOrderPayment(context.Context, string) (bool, error) { return true, nil }

func TestNewFailsAtConstructionWithoutRequiredDependencies(t *testing.T) {
	t.Parallel()
	full := func() ports {
		return ports{
			Logger:       slog.New(slog.DiscardHandler),
			Preservation: &preservation.Module{},
			DB:           &db.DB{},
			Jobs:         stubJobs{},
			Calendar:     stubCalendar{},
			Buyers:       stubBuyers{},
			Stores:       stubStores{},
			Shipping:     stubStores{},
			Parties:      platformretention.PartyAccounts{Buyers: noBuyerAccounts, Stores: noAccounts},
			Catalog:      stubCatalog{},
			Cart:         stubCart{},
			Coupon:       stubCoupon{},
			Payments:     stubPayments{},
			Media:        mediatest.NewFake(),
			Events:       events.NewBus(),
			NewID:        uuid.NewV7,
			Now:          time.Now,
		}
	}
	for name, mutate := range map[string]func(*ports){
		"DB":       func(d *ports) { d.DB = nil },
		"Jobs":     func(d *ports) { d.Jobs = nil },
		"Calendar": func(d *ports) { d.Calendar = nil },
		"Buyers":   func(d *ports) { d.Buyers = nil },
		"Stores":   func(d *ports) { d.Stores = nil },
		"Parties":  func(d *ports) { d.Parties = platformretention.PartyAccounts{} },
		"Catalog":  func(d *ports) { d.Catalog = nil },
		"Cart":     func(d *ports) { d.Cart = nil },
		"Events":   func(d *ports) { d.Events = nil },
		"Coupon":   func(d *ports) { d.Coupon = nil },
		"Payments": func(d *ports) { d.Payments = nil },
		"Media":    func(d *ports) { d.Media = nil },
		"NewID":    func(d *ports) { d.NewID = nil },
		"Now":      func(d *ports) { d.Now = nil },
	} {
		d := full()
		mutate(&d)
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("缺 %s 時 New 要在建構時 panic", name)
				}
			}()
			newModule(d)
		}()
	}
	if newModule(full()) == nil {
		t.Fatal("依賴齊全時 New 要成功")
	}
}

func noBuyerAccounts(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
	return nil, nil
}

func noAccounts(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) {
	return map[ids.StoreID]ids.AccountID{}, nil
}
