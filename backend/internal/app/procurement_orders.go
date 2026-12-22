package app

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/legacy/orderservice"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
)

const rfqOrderLane = "PLATFORM"

type orderClientOpener func(addr, secret string) (*orderservice.Client, error)

func openOrderClient(addr, secret string) (*orderservice.Client, error) {
	return orderservice.New(addr, secret)
}

type procurementOrders struct{ client rfqOrderCreator }

type rfqOrderCreator interface {
	CreateRfqOrder(ctx context.Context, cmd orderservice.RfqOrderCommand) (orderservice.RfqOrderResult, error)
	OrderParties(ctx context.Context, orderNo string) (orderservice.OrderParties, error)
}

var _ procurement.OrderCreator = procurementOrders{}

func (p procurementOrders) CreateOrder(ctx context.Context, cmd procurement.OrderCommand) (procurement.OrderResult, error) {
	res, err := p.client.CreateRfqOrder(ctx, orderservice.RfqOrderCommand{
		AcceptanceID: cmd.OrderRef, BuyerID: cmd.BuyerID, StoreID: cmd.StoreID, TotalAmount: cmd.TotalAmount,
		ShippingFee: cmd.ShippingFee, UnitPrice: cmd.UnitPrice, SkuName: cmd.ItemName, Lane: rfqOrderLane,
	})
	if err != nil {
		return procurement.OrderResult{}, err
	}
	return procurement.OrderResult{Code: res.Code, Message: res.Message, OrderNo: res.OrderNo, PaymentDeadline: res.PaymentDeadline, Replayed: res.Replayed}, nil
}

func (p procurementOrders) OrderParties(ctx context.Context, orderNo string) (procurement.OrderParties, error) {
	parties, err := p.client.OrderParties(ctx, orderNo)
	if err != nil {
		return procurement.OrderParties{}, err
	}
	return procurement.OrderParties{BuyerID: parties.BuyerID, StoreID: parties.StoreID, Status: parties.Status}, nil
}
