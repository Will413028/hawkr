package app

import (
	"context"
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/legacy/orderservice"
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
