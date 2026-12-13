package grpc

import (
	"context"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

var Module = fx.Module("grpc",
	fx.Provide(NewAccountClient),
	fx.Provide(NewSellerClient),
	fx.Provide(NewBuyerClient),
	fx.Provide(NewOrderClient),
	fx.Provide(NewAftersalesClient),
	fx.Provide(NewInvoiceServiceClient),
	fx.Invoke(registerLifecycle),
)

type clientClosers struct {
	fx.In
	Account    *AccountClient
	Seller     *SellerClient
	Buyer      *BuyerClient
	Order      *OrderClient
	Aftersales *AftersalesClient
	Invoice    *InvoiceServiceClient
}

func registerLifecycle(lc fx.Lifecycle, l *zap.Logger, c clientClosers) {
	lc.Append(fx.Hook{
		OnStop: func(_ context.Context) error {
			l.Info("Closing gRPC client connections")
			closers := []interface{ Close() error }{
				c.Account, c.Seller, c.Buyer, c.Order,
				c.Aftersales,
				c.Invoice,
			}
			for _, cl := range closers {
				if err := cl.Close(); err != nil {
					l.Warn("failed to close gRPC conn", zap.Error(err))
				}
			}
			return nil
		},
	})
}
