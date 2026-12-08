package mq

import (
	"context"

	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"github.com/Will413028/hawkr/invoice-service/internal/config"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

const ConsumerMaxRetries = 3

var Module = fx.Module("mq",
	fx.Provide(newEventPublisher),
	fx.Provide(newAdjustmentApplier),
	fx.Provide(fx.Annotate(newIssuancePreparer, fx.As(new(IssuancePreparer)))),
	fx.Provide(NewOrderPaidConsumer),
	fx.Provide(NewRefundFinalizedConsumer),
	fx.Provide(NewOrderCancelledConsumer),
	fx.Invoke(startConsumers),
)

func newEventPublisher(cfg *config.Config, log *zap.Logger, lc fx.Lifecycle) *EventPublisher {
	p := NewEventPublisher(cfg.MQ.URL, log)
	lc.Append(fx.Hook{OnStop: func(context.Context) error { return p.Close() }})
	return p
}

func newIssuancePreparer(u *usecase.Issuance) *usecase.Issuance { return u }

func newAdjustmentApplier(uc *usecase.RefundAdjustment) AdjustmentApplier {
	return refundAdjustmentApplier{uc: uc}
}

type refundAdjustmentApplier struct{ uc *usecase.RefundAdjustment }

func (a refundAdjustmentApplier) ApplyRefund(
	ctx context.Context, in RefundFinalized, doc domain.Document,
) (*RefundDisposition, error) {
	skip, err := a.uc.Apply(ctx, usecase.RefundAdjustmentInput{
		OrderNo:                in.OrderNo,
		RefundRef:              in.RefundRef,
		RefundAmount:           in.RefundAmount,
		CumulativeRefundAmount: in.CumulativeRefundAmount,
		OrderTotalActualAmount: in.OrderTotalActualAmount,
		OccurredAt:             in.OccurredAt,
	}, doc)
	if err != nil || skip == nil {
		return nil, err
	}
	return &RefundDisposition{Disposition: skip.Disposition, Reason: skip.Reason}, nil
}

func Subscriptions(
	paid *OrderPaidConsumer,
	refund *RefundFinalizedConsumer,
	cancelled *OrderCancelledConsumer,
) []pkgmq.Subscription {
	return []pkgmq.Subscription{
		{
			Exchange:    pkgmq.ExchangeOrder,
			Queue:       pkgmq.QueueInvoiceOrderPaid,
			RoutingKeys: []string{pkgmq.RoutingKeyOrderPaid},
			Handler:     paid.Handle,
			MaxRetries:  ConsumerMaxRetries,
		},
		{
			Exchange:    pkgmq.ExchangeOrder,
			Queue:       pkgmq.QueueInvoiceOrderRefundFinalized,
			RoutingKeys: []string{pkgmq.RoutingKeyOrderRefundFinalized},
			Handler:     refund.Handle,
			MaxRetries:  ConsumerMaxRetries,
		},
		{
			Exchange:    pkgmq.ExchangeOrder,
			Queue:       pkgmq.QueueInvoiceOrderCancelled,
			RoutingKeys: []string{pkgmq.RoutingKeyOrderCancelled},
			Handler:     cancelled.Handle,
			MaxRetries:  ConsumerMaxRetries,
		},
	}
}

func startConsumers(
	lc fx.Lifecycle,
	cfg *config.Config,
	paid *OrderPaidConsumer,
	refund *RefundFinalizedConsumer,
	cancelled *OrderCancelledConsumer,
	log *zap.Logger,
) {
	l := orNopLogger(log)
	if cfg.MQ.URL == "" {
		l.Error("invoice.mq.consumers_disabled", zap.String("reason", "RABBITMQ_URL is empty"))
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	consumer := pkgmq.NewResilientConsumer(cfg.MQ.URL, Subscriptions(paid, refund, cancelled))

	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			go consumer.Run(ctx)
			return nil
		},
		OnStop: func(context.Context) error {
			cancel()
			return nil
		},
	})
}

var _ IssuancePreparer = (*usecase.Issuance)(nil)
