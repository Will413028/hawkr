package catalogconsumer

import (
	"context"
	"log/slog"

	"github.com/Will413028/hawkr/backend/internal/legacy/rabbitmq"
)

func (c Consumer) Bindings() []rabbitmq.Binding {
	return []rabbitmq.Binding{
		{Queue: "hawkr.monolith.catalog.order.cancelled", Exchange: "hawkr.order", Key: "order.cancelled", Handle: c.OrderCancelled},
		{Queue: "hawkr.monolith.catalog.order.sales.accumulated", Exchange: "hawkr.order", Key: "order.sales.accumulated", Handle: c.OrderSalesAccumulated},
	}
}

func (c Consumer) Run(ctx context.Context, url string, log *slog.Logger) {
	rabbitmq.Run(ctx, url, c.Bindings(), isPermanent, log)
}
