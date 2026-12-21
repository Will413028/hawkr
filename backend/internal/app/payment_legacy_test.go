package app

import (
	"context"
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/legacy/orderservice"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type fixedOrders struct{ order orderservice.PaymentOrder }

func (f fixedOrders) OrderForPayment(context.Context, string) (orderservice.PaymentOrder, error) {
	return f.order, nil
}

type lookupByStore map[int64]string

func (l lookupByStore) StoreCurrency(_ context.Context, storeID int64) (string, error) {
	if c, ok := l[storeID]; ok {
		return c, nil
	}
	return "", errors.New("no such store")
}

func TestTheLegacyOrderCarriesTheCurrencyOfItsStore(t *testing.T) {
	orders := paymentOrders{
		client:     fixedOrders{orderservice.PaymentOrder{OrderNo: "A1", StoreID: 7, Amount: 100}},
		currencies: lookupByStore{7: "USD", 8: "TWD"},
	}
	got, err := orders.OrderForPayment(context.Background(), "A1")
	if err != nil || got.Currency != "USD" {
		t.Fatalf("currency = %q, err = %v, want the store's USD", got.Currency, err)
	}
}

func TestTheLegacyOrderFailsWhenTheStoreCurrencyCannotBeRead(t *testing.T) {
	orders := paymentOrders{
		client:     fixedOrders{orderservice.PaymentOrder{OrderNo: "A1", StoreID: 9, Amount: 100}},
		currencies: lookupByStore{},
	}
	if _, err := orders.OrderForPayment(context.Background(), "A1"); err == nil {
		t.Fatal("an order whose store currency is unknown must not be defaulted to TWD")
	}
}

type fakeOrderingPaymentOrders struct {
	order payment.PaymentOrder
	err   error
}

func (f fakeOrderingPaymentOrders) OrderForPayment(context.Context, string) (payment.PaymentOrder, error) {
	return f.order, f.err
}

func TestPaymentOrdersPrefersOrderingAndFallsBackOnlyOnNotFound(t *testing.T) {
	orders := &paymentOrders{
		client:     fixedOrders{orderservice.PaymentOrder{OrderNo: "LEGACY-1", StoreID: 7, Amount: 100}},
		currencies: lookupByStore{7: "TWD"},
	}
	orders.bindOrdering(fakeOrderingPaymentOrders{
		order: payment.PaymentOrder{OrderNo: "ORD-1", BuyerID: 10, StoreID: 20, Amount: 500, Currency: "TWD", Payable: true},
	})
	got, err := orders.OrderForPayment(context.Background(), "ORD-1")
	if err != nil || got.OrderNo != "ORD-1" || got.Amount != 500 {
		t.Fatalf("expected ordering order first, got %+v err=%v", got, err)
	}

	orders.bindOrdering(fakeOrderingPaymentOrders{err: apperr.NotFound("missing")})
	got, err = orders.OrderForPayment(context.Background(), "LEGACY-1")
	if err != nil || got.OrderNo != "LEGACY-1" {
		t.Fatalf("expected legacy fallback on NotFound, got %+v err=%v", got, err)
	}

	boom := errors.New("db down")
	orders.bindOrdering(fakeOrderingPaymentOrders{err: boom})
	if _, err := orders.OrderForPayment(context.Background(), "ORD-1"); !errors.Is(err, boom) {
		t.Fatalf("non-NotFound error must not fall back to legacy: %v", err)
	}
}
