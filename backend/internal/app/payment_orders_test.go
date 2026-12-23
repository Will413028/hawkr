package app

import (
	"context"
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/payment"
)

type fakeOrderingPaymentOrders struct {
	order payment.PaymentOrder
	err   error
}

func (f fakeOrderingPaymentOrders) OrderForPayment(context.Context, string) (payment.PaymentOrder, error) {
	return f.order, f.err
}

func TestPaymentOrdersReadsOrdering(t *testing.T) {
	orders := &paymentOrders{}
	orders.bindOrdering(fakeOrderingPaymentOrders{
		order: payment.PaymentOrder{OrderNo: "ORD-1", BuyerID: 10, StoreID: 20, Amount: 500, Currency: "TWD", Payable: true},
	})
	got, err := orders.OrderForPayment(context.Background(), "ORD-1")
	if err != nil || got.OrderNo != "ORD-1" || got.Amount != 500 {
		t.Fatalf("got %+v err=%v", got, err)
	}

	boom := errors.New("db down")
	orders.bindOrdering(fakeOrderingPaymentOrders{err: boom})
	if _, err := orders.OrderForPayment(context.Background(), "ORD-1"); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
}

func TestUnboundPaymentOrdersFails(t *testing.T) {
	if _, err := (&paymentOrders{}).OrderForPayment(context.Background(), "ORD-1"); err == nil {
		t.Fatal("an unbound order lookup must fail instead of reporting an order")
	}
}
