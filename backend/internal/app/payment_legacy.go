package app

import (
	"context"
	"errors"

	"github.com/Will413028/hawkr/backend/internal/legacy/orderservice"
	"github.com/Will413028/hawkr/backend/internal/legacy/paymentrelay"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type paymentOrdersClient interface {
	OrderForPayment(ctx context.Context, orderNo string) (orderservice.PaymentOrder, error)
}

type storeCurrencies interface {
	StoreCurrency(ctx context.Context, storeID int64) (string, error)
}

type sellerStoreCurrencies struct{ module *seller.Module }

func (l *sellerStoreCurrencies) bind(module *seller.Module) { l.module = module }

func (l *sellerStoreCurrencies) StoreCurrency(ctx context.Context, storeID int64) (string, error) {
	if l.module == nil {
		return "", errors.New("payment: store currency lookup is not bound")
	}
	return l.module.StoreCurrency(ctx, storeID)
}

type orderingPaymentOrders interface {
	OrderForPayment(ctx context.Context, orderNo string) (payment.PaymentOrder, error)
}

type paymentOrders struct {
	ordering   orderingPaymentOrders
	client     paymentOrdersClient
	currencies storeCurrencies
}

func (o *paymentOrders) bindOrdering(m orderingPaymentOrders) { o.ordering = m }

func (o *paymentOrders) OrderForPayment(ctx context.Context, orderNo string) (payment.PaymentOrder, error) {
	if o.ordering != nil {
		po, err := o.ordering.OrderForPayment(ctx, orderNo)
		if err == nil {
			return po, nil
		}
		if apperr.KindOf(err) != apperr.KindNotFound {
			return payment.PaymentOrder{}, err
		}
	}
	if o.client == nil {
		return payment.PaymentOrder{}, apperr.NotFound("找不到這張訂單")
	}
	order, err := o.client.OrderForPayment(ctx, orderNo)
	if errors.Is(err, orderservice.ErrOrderNotFound) {
		return payment.PaymentOrder{}, apperr.NotFound("找不到這張訂單")
	}
	if err != nil {
		return payment.PaymentOrder{}, apperr.Unavailable("訂單服務暫時無法使用：%v", err)
	}
	currency, err := o.currencies.StoreCurrency(ctx, order.StoreID)
	if err != nil {
		return payment.PaymentOrder{}, err
	}
	return payment.PaymentOrder{
		OrderNo: order.OrderNo, BuyerID: order.BuyerID, StoreID: order.StoreID, Amount: order.Amount, Currency: currency, Payable: order.Payable, Description: order.ProductName,
	}, nil
}

func subscribePaymentRelay(bus *events.Bus, queue jobs.Enqueuer, owner paymentrelay.OrderOwner) {
	events.Subscribe(bus, paymentrelay.OnPaymentChanged(queue, owner))
	events.Subscribe(bus, paymentrelay.OnRefundChanged(queue, owner))
}
