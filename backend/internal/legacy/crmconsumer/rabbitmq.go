package crmconsumer

import (
	"context"
	"log/slog"

	"github.com/Will413028/hawkr/backend/internal/legacy/rabbitmq"
)

func (c Consumer) Run(ctx context.Context, url string, log *slog.Logger) {
	rabbitmq.Run(ctx, url, []rabbitmq.Binding{
		{Queue: "hawkr.monolith.crm.order.completed", Exchange: "hawkr.order", Key: "order.completed", Handle: c.OrderCompleted},
		{Queue: "hawkr.monolith.crm.refund.completed", Exchange: "aftersales.events", Key: "aftersales.refund.completed", Handle: c.RefundCompleted},
	}, isPermanent, log)
}
