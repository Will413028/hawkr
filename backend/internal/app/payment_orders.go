package app

import (
	"context"
	"errors"

	"github.com/Will413028/hawkr/backend/internal/modules/payment"
)

type orderingPaymentOrders interface {
	OrderForPayment(ctx context.Context, orderNo string) (payment.PaymentOrder, error)
}

type paymentOrders struct{ ordering orderingPaymentOrders }

func (o *paymentOrders) bindOrdering(m orderingPaymentOrders) { o.ordering = m }

func (o *paymentOrders) OrderForPayment(ctx context.Context, orderNo string) (payment.PaymentOrder, error) {
	if o.ordering == nil {
		return payment.PaymentOrder{}, errors.New("payment: order lookup is not bound")
	}
	return o.ordering.OrderForPayment(ctx, orderNo)
}
