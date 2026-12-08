package couponconsumer

import (
	"context"
	"log/slog"

	"github.com/Will413028/hawkr/backend/internal/legacy/rabbitmq"
)

func (c Consumer) Run(ctx context.Context, url string, log *slog.Logger) {
	rabbitmq.Run(ctx, url, []rabbitmq.Binding{
		{Queue: "hawkr.monolith.coupon.order.completed", Exchange: "hawkr.order", Key: "order.completed", Handle: c.OrderCompleted},
	}, isPermanent, log)
}
