package app

import (
	"context"
	"errors"

	"github.com/Will413028/hawkr/backend/internal/legacy/paymentrelay"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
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

func subscribePaymentRelay(bus *events.Bus, queue jobs.Enqueuer, owner paymentrelay.OrderOwner) {
	events.Subscribe(bus, paymentrelay.OnPaymentChanged(queue, owner))
	events.Subscribe(bus, paymentrelay.OnRefundChanged(queue, owner))
}
